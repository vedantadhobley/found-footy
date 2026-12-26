// persist_test.go — unit tests for the consumer-queue persist activities
// with in-memory fakes for S3 + the asset/share repos. Focus: the
// promote→insert→share→rank→cleanup flow, deterministic-UUID retry
// idempotency (double PromoteAndPersist mints exactly one asset + one share),
// failure repair across the durable tail, and the thin bump/delete activities.
package video

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
)

type fakePromoter struct {
	copies         [][2]string
	deletes        []string
	copyErr        error
	deleteFailures int
}

func (f *fakePromoter) Copy(_ context.Context, src, dst string) error {
	f.copies = append(f.copies, [2]string{src, dst})
	return f.copyErr
}
func (f *fakePromoter) Delete(_ context.Context, key string) error {
	f.deletes = append(f.deletes, key)
	if f.deleteFailures > 0 {
		f.deleteFailures--
		return errors.New("injected delete failure")
	}
	return nil
}

type fakeAssetStore struct {
	byID       map[uuid.UUID]*dvideo.Asset
	byEventMD5 map[string]uuid.UUID
}

func newFakeAssetStore() *fakeAssetStore {
	return &fakeAssetStore{byID: map[uuid.UUID]*dvideo.Asset{}, byEventMD5: map[string]uuid.UUID{}}
}
func (f *fakeAssetStore) Get(_ context.Context, id uuid.UUID) (*dvideo.Asset, error) {
	if a, ok := f.byID[id]; ok {
		return a, nil
	}
	return nil, dvideo.ErrNotFound
}
func (f *fakeAssetStore) ListByEvent(_ context.Context, eventID uuid.UUID) ([]*dvideo.Asset, error) {
	var out []*dvideo.Asset
	for _, asset := range f.byID {
		if asset.EventID == eventID {
			out = append(out, asset)
		}
	}
	return out, nil
}
func (f *fakeAssetStore) InsertAsset(_ context.Context, a *dvideo.Asset) (bool, error) {
	key := a.EventID.String() + ":" + hex.EncodeToString(a.MD5)
	if _, exists := f.byEventMD5[key]; exists {
		return false, nil // ON CONFLICT (event_id, md5)
	}
	cp := *a
	f.byID[a.ID] = &cp
	f.byEventMD5[key] = a.ID
	return true, nil
}
func (f *fakeAssetStore) AddPopularity(_ context.Context, id uuid.UUID, n int) error {
	if n < 1 {
		n = 1
	}
	if a, ok := f.byID[id]; ok {
		a.Popularity += n
		return nil
	}
	return dvideo.ErrNotFound
}
func (f *fakeAssetStore) Supersede(_ context.Context, loserID, winnerID uuid.UUID) error {
	if loserID == winnerID {
		return nil
	}
	loser, ok := f.byID[loserID]
	if !ok || loser.SupersededBy != nil {
		return nil // missing or already superseded — idempotent no-op
	}
	w := winnerID
	loser.SupersededBy = &w
	if winner, ok := f.byID[winnerID]; ok {
		winner.Popularity += loser.Popularity
	}
	return nil
}
func (f *fakeAssetStore) ListUnreclaimedObjectsByEvent(_ context.Context, eventID uuid.UUID) ([]dvideo.ObjectRef, error) {
	var out []dvideo.ObjectRef
	for _, a := range f.byID {
		if a.EventID == eventID && a.ObjectReclaimedAt == nil {
			out = append(out, dvideo.ObjectRef{AssetID: a.ID, Bucket: a.S3Bucket, Key: a.S3Key})
		}
	}
	return out, nil
}

func (f *fakeAssetStore) MarkObjectReclaimed(_ context.Context, assetID uuid.UUID) error {
	a, ok := f.byID[assetID]
	if !ok {
		return dvideo.ErrNotFound
	}
	if a.ObjectReclaimedAt == nil {
		stamp := time.Now().UTC()
		a.ObjectReclaimedAt = &stamp
	}
	return nil
}

func (f *fakeAssetStore) ListUnreclaimedEventIDsBefore(context.Context, time.Time) ([]uuid.UUID, error) {
	return nil, nil
}

type fakeShareStore struct {
	shares            []*dvideo.Share
	rebalanceCalls    int
	rebalanceFailures int
}

type fakePlacementStore struct {
	assets       *fakeAssetStore
	inputs       []dvideo.ClipPlacement
	share        string
	eventRemoved bool
}

func (f *fakePlacementStore) CommitClipPlacement(_ context.Context, in dvideo.ClipPlacement) (dvideo.ClipPlacementResult, error) {
	f.inputs = append(f.inputs, in)
	if f.eventRemoved {
		return dvideo.ClipPlacementResult{EventRemoved: true}, nil
	}
	winnerCreated := false
	observedCreated := false
	winnerID := in.WinnerAssetID
	if in.Winner != nil {
		winnerID = in.Winner.ID
		if _, exists := f.assets.byID[winnerID]; !exists {
			cp := *in.Winner
			f.assets.byID[winnerID] = &cp
			f.assets.byEventMD5[in.EventID.String()+":"+hex.EncodeToString(in.Winner.MD5)] = winnerID
			winnerCreated = true
		}
	}
	if in.Variant != nil {
		if _, exists := f.assets.byID[in.Variant.ID]; !exists {
			cp := *in.Variant
			f.assets.byID[in.Variant.ID] = &cp
			f.assets.byEventMD5[in.EventID.String()+":"+hex.EncodeToString(in.Variant.MD5)] = in.Variant.ID
			observedCreated = true
		}
	}
	if f.share == "" {
		f.share = "s_atomic00001"
	}
	return dvideo.ClipPlacementResult{
		WinnerAssetID:        winnerID,
		ShareID:              f.share,
		WinnerCreated:        winnerCreated,
		ObservedAssetCreated: winnerCreated || observedCreated,
	}, nil
}

func (f *fakeShareStore) Get(_ context.Context, id string) (*dvideo.Share, error) {
	for _, s := range f.shares {
		if s.ID == id {
			return s, nil
		}
	}
	return nil, dvideo.ErrNotFound
}
func (f *fakeShareStore) GetByEvent(_ context.Context, eventID uuid.UUID) ([]*dvideo.Share, error) {
	var out []*dvideo.Share
	for _, s := range f.shares {
		if s.EventID == eventID {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeShareStore) Insert(_ context.Context, s *dvideo.Share) error {
	f.shares = append(f.shares, s)
	return nil
}
func (f *fakeShareStore) Upsert(_ context.Context, s *dvideo.Share) error {
	for i, ex := range f.shares {
		if ex.ID == s.ID {
			f.shares[i] = s
			return nil
		}
	}
	f.shares = append(f.shares, s)
	return nil
}
func (f *fakeShareStore) RebalanceRanks(_ context.Context, _ uuid.UUID) (int, error) {
	f.rebalanceCalls++
	if f.rebalanceFailures > 0 {
		f.rebalanceFailures--
		return 0, errors.New("injected rebalance failure")
	}
	return 0, nil // ordering is covered by the pg RebalanceRanks test
}
func (f *fakeShareStore) MarkSuperseded(_ context.Context, id string) error {
	for _, s := range f.shares {
		if s.ID == id && s.State == dvideo.ShareStateActive {
			s.State = dvideo.ShareStateSuperseded
		}
	}
	return nil
}
func (f *fakeShareStore) RemoveByEvent(_ context.Context, eventID uuid.UUID, reason dvideo.RemovalReason) error {
	for _, s := range f.shares {
		if s.EventID == eventID && s.State != dvideo.ShareStateRemoved {
			s.State = dvideo.ShareStateRemoved
			r := reason
			s.RemovedReason = &r
			now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
			s.RemovedAt = &now
		}
	}
	return nil
}

func newPersist() (*PersistActivities, *fakePromoter, *fakeAssetStore, *fakeShareStore) {
	s3, assets, shares := &fakePromoter{}, newFakeAssetStore(), &fakeShareStore{}
	return &PersistActivities{
		S3: s3, Assets: assets, Shares: shares,
		Bucket: "found-footy", AssetsPrefix: "assets",
	}, s3, assets, shares
}

func stdPromoteInput(eventID uuid.UUID) PromoteAndPersistInput {
	return PromoteAndPersistInput{
		EventID: eventID, FixtureID: 1583467,
		StagingKey:  "staging/1583467/e/t.mp4",
		MD5:         hex.EncodeToString([]byte("md5md5md5md5md5m")),
		HashVersion: dvideo.CurrentFrameHashVersion(0.1),
		FrameHashes: []uint64{1, 2, 4, 8}, Width: 1280, Height: 720,
		DurationMS: 6677, FileSizeBytes: 1_000_000, FrameRate: floatp(59.94),
		Verified: true, ExtractedMinute: intp(91),
	}
}

func stdPlacementInput(eventID uuid.UUID) CommitClipPlacementInput {
	evidence := discoverycontract.CandidateEvidence{
		EventID: eventID, FixtureID: 1583467, SearchAttempt: 1,
		Query: "Liverpool goal filter:videos", TweetURL: "https://x.com/u/status/1001",
		VideoPageURL: "https://video.twimg.com/1001.m3u8", DurationSeconds: 7,
	}
	return CommitClipPlacementInput{
		EventID: eventID, FixtureID: 1583467, CaptureVariant: true, NewWinner: true,
		StagingKey:  "staging/1583467/e/t.mp4",
		MD5:         hex.EncodeToString([]byte("md5md5md5md5md5m")),
		HashVersion: dvideo.CurrentFrameHashVersion(0.1),
		FrameHashes: []uint64{1, 2, 4, 8}, Width: 1280, Height: 720,
		DurationMS: 6677, FileSizeBytes: 1_000_000, FrameRate: floatp(59.94), Verified: true,
		Candidates: []PlacementCandidateInput{{
			Evidence: evidence, Outcome: discoverycontract.OutcomePromoted,
		}},
	}
}

func intp(i int) *int { return &i }

func floatp(value float64) *float64 { return &value }

func TestCommitClipPlacement_CompletesRetrySafeDurableTail(t *testing.T) {
	a, s3, assets, _ := newPersist()
	placements := &fakePlacementStore{assets: assets}
	a.Placements = placements
	in := stdPlacementInput(uuid.New())

	first, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatalf("first placement: %v", err)
	}
	if !first.WinnerCreated || !first.Announce || first.ShareID == "" {
		t.Fatalf("first output = %+v, want created announceable share", first)
	}
	if len(placements.inputs) != 1 || placements.inputs[0].Winner == nil ||
		placements.inputs[0].Winner.Popularity != 1 || len(placements.inputs[0].Candidates) != 1 {
		t.Fatalf("placement input = %+v, want one seeded vote plus one attributed candidate", placements.inputs)
	}
	if len(s3.copies) != 1 {
		t.Fatalf("copies = %v, want one", s3.copies)
	}
	if len(s3.deletes) != 1 || s3.deletes[0] != in.StagingKey {
		t.Fatalf("deletes = %v, want staging cleanup only", s3.deletes)
	}

	// Model a retry after the first durable commit and staging cleanup. The
	// existing deterministic asset must suppress a second S3 copy, while the
	// transaction and cleanup tail run again and remain announceable.
	s3.copyErr = errors.New("staging source is gone")
	retry, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatalf("retry placement: %v", err)
	}
	if retry.WinnerCreated || !retry.Announce || retry.ShareID != first.ShareID {
		t.Fatalf("retry output = %+v, want same existing announceable share", retry)
	}
	if len(s3.copies) != 1 {
		t.Errorf("retry copied staging again: %v", s3.copies)
	}
	if len(placements.inputs) != 2 {
		t.Errorf("placement transaction calls = %d, want 2", len(placements.inputs))
	}
	if got := placements.inputs[0].Winner.FrameRate; got == nil || *got != 59.94 {
		t.Errorf("placement winner frame rate = %v, want 59.94", got)
	}
}

func TestCommitClipPlacement_RetainsLosingVariantUntilOrdinaryRetention(t *testing.T) {
	a, s3, assets, _ := newPersist()
	eventID := uuid.New()
	winnerID := uuid.New()
	assets.byID[winnerID] = &dvideo.Asset{ID: winnerID, EventID: eventID, FixtureID: 1583467}
	a.Placements = &fakePlacementStore{assets: assets}
	in := stdPlacementInput(eventID)
	in.NewWinner = false
	in.WinnerAssetID = winnerID

	first, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatalf("first placement: %v", err)
	}
	observedID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(eventID.String()+":"+in.MD5))
	observed := assets.byID[observedID]
	if !first.ObservedAssetCreated || observed == nil {
		t.Fatalf("first output/asset = %+v/%+v, want retained observed variant", first, observed)
	}
	if observed.SupersededBy == nil || *observed.SupersededBy != winnerID {
		t.Fatalf("observed successor = %v, want %s", observed.SupersededBy, winnerID)
	}
	wantKey := "assets/1583467/" + eventID.String() + "/" + observedID.String() + ".mp4"
	if len(s3.copies) != 1 || s3.copies[0] != [2]string{in.StagingKey, wantKey} {
		t.Fatalf("copies = %v, want retained variant copy", s3.copies)
	}
	if len(s3.deletes) != 1 || s3.deletes[0] != in.StagingKey {
		t.Fatalf("deletes = %v, want staging only", s3.deletes)
	}
	if observed.ObjectReclaimedAt != nil {
		t.Fatal("observed variant was reclaimed before the fixture retention cutoff")
	}

	s3.copyErr = errors.New("staging source is gone")
	retry, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatalf("retry placement: %v", err)
	}
	if retry.ObservedAssetCreated || retry.WinnerAssetID != winnerID {
		t.Fatalf("retry output = %+v, want existing observation and winner", retry)
	}
	if len(s3.copies) != 1 {
		t.Fatalf("retry copied staging again: %v", s3.copies)
	}
}

func TestCommitClipPlacement_ReusesEventMediaWithoutCopyingAnotherAsset(t *testing.T) {
	a, s3, assets, _ := newPersist()
	eventID := uuid.New()
	assetID := uuid.New()
	fingerprint := "media-v1:" + strings.Repeat("a", 64)
	assets.byID[assetID] = &dvideo.Asset{
		ID: assetID, EventID: eventID, FixtureID: 1583467,
		MediaFingerprint: fingerprint,
	}
	placements := &fakePlacementStore{assets: assets}
	a.Placements = placements
	in := stdPlacementInput(eventID)
	in.NewWinner = false
	in.WinnerAssetID = assetID
	in.ReuseObservedAssetID = assetID
	in.MediaFingerprint = fingerprint
	in.FrameHashes = nil // no second hash or vision call for exact media
	in.Candidates[0].Outcome = discoverycontract.OutcomeDuplicate
	in.Candidates[0].RawMD5 = in.MD5

	out, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ObservedAssetCreated || len(assets.byID) != 1 || len(s3.copies) != 0 || len(s3.deletes) != 1 {
		t.Fatalf("reuse stored second asset or copied media: out=%+v assets=%d copies=%v deletes=%v", out, len(assets.byID), s3.copies, s3.deletes)
	}
	got := placements.inputs[0]
	if got.ObservedAssetID != assetID || got.Candidates[0].RawMD5 != in.MD5 {
		t.Fatalf("lost observed asset or source MD5: %+v", got)
	}

	// The same content in another event cannot reuse this event's asset.
	other := stdPlacementInput(uuid.New())
	other.NewWinner, other.WinnerAssetID = false, assetID
	other.ReuseObservedAssetID, other.MediaFingerprint = assetID, fingerprint
	if _, err := a.CommitClipPlacement(context.Background(), other); err == nil {
		t.Fatal("cross-event media reuse must fail")
	}
}

// reusedPlacement supplies independent posts and attribution for one retained file.
func reusedPlacement(t *testing.T, assets *fakeAssetStore) CommitClipPlacementInput {
	t.Helper()
	src := stdPlacementInput(uuid.New())
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(src.EventID.String()+":"+src.MD5))
	raw, err := hex.DecodeString(src.MD5)
	require.NoError(t, err)
	assets.byID[id] = &dvideo.Asset{
		ID: id, EventID: src.EventID, FixtureID: src.FixtureID, MD5: raw,
		S3Bucket: "found-footy", S3Key: "assets/1583467/" + src.EventID.String() + "/" + id.String() + ".mp4",
		MediaFingerprint: "media-v1:" + strings.Repeat("a", 64),
	}
	in := CommitClipPlacementInput{
		EventID: src.EventID, FixtureID: src.FixtureID, CaptureVariant: true,
		ReusedRendition: true, WinnerAssetID: id, MD5: src.MD5,
	}
	for i := range 2 {
		e := src.Candidates[0].Evidence
		e.TweetURL = fmt.Sprintf("https://x.com/user/status/123456789012345678%d", i)
		e.VideoPageURL = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4"
		e.BrowserMedia = &discoverycontract.BrowserMedia{
			MediaID: "1234567890123456789", Decision: "shared",
			SourceStatusID: fmt.Sprintf("223456789012345678%d", i),
		}
		in.Candidates = append(in.Candidates, PlacementCandidateInput{
			Evidence: e, Outcome: discoverycontract.OutcomeDuplicate, RawMD5: in.MD5,
		})
	}
	return in
}

// TestCommitClipPlacement_ReusedRendition proves neither retries nor removal
// touch the original transfer, including when tags changed the raw MD5.
func TestCommitClipPlacement_ReusedRendition(t *testing.T) {
	for _, encoded := range []bool{false, true} {
		t.Run(fmt.Sprintf("encoded=%t", encoded), func(t *testing.T) {
			a, s3, assets, _ := newPersist()
			store := &fakePlacementStore{assets: assets}
			a.Placements = store
			in := reusedPlacement(t, assets)
			if encoded {
				in.ReuseObservedAssetID = in.WinnerAssetID
				in.MediaFingerprint = assets.byID[in.WinnerAssetID].MediaFingerprint
				in.MD5 = strings.Repeat("b", 32)
				for i := range in.Candidates {
					in.Candidates[i].RawMD5 = in.MD5
				}
			}
			for i := range 2 {
				out, err := a.CommitClipPlacement(t.Context(), in)
				require.NoError(t, err)
				require.True(t, out.Announce)
				require.Equal(t, in.WinnerAssetID, out.WinnerAssetID)
				got := store.inputs[i]
				require.Nil(t, got.Winner)
				require.Nil(t, got.Variant)
				require.Equal(t, in.WinnerAssetID, got.ObservedAssetID)
				require.Len(t, got.Candidates, 2)
				for j, c := range got.Candidates {
					require.Equal(t, in.Candidates[j].Evidence, c.Evidence)
					require.Equal(t, in.MD5, c.RawMD5)
				}
			}
			store.eventRemoved = true
			out, err := a.CommitClipPlacement(t.Context(), in)
			require.NoError(t, err)
			require.Equal(t, CommitClipPlacementOutput{EventRemoved: true}, out)
			require.Empty(t, s3.copies)
			require.Empty(t, s3.deletes)
		})
	}
}

// TestCommitClipPlacement_InvalidReuse rejects missing proof before any write.
func TestCommitClipPlacement_InvalidReuse(t *testing.T) {
	for name, mutate := range map[string]func(*CommitClipPlacementInput){
		"missing flag":     func(in *CommitClipPlacementInput) { in.ReusedRendition = false },
		"staged":           func(in *CommitClipPlacementInput) { in.StagingKey = "staging/other" },
		"no attribution":   func(in *CommitClipPlacementInput) { in.CaptureVariant = false },
		"new winner":       func(in *CommitClipPlacementInput) { in.NewWinner = true },
		"no winner":        func(in *CommitClipPlacementInput) { in.WinnerAssetID = uuid.Nil },
		"supersession":     func(in *CommitClipPlacementInput) { in.LoserAssetIDs = []uuid.UUID{uuid.New()} },
		"hashes":           func(in *CommitClipPlacementInput) { in.FrameHashes = []uint64{1} },
		"verdict":          func(in *CommitClipPlacementInput) { in.Verified = true },
		"wrong fixture":    func(in *CommitClipPlacementInput) { in.Candidates[1].Evidence.FixtureID++ },
		"promoted":         func(in *CommitClipPlacementInput) { in.Candidates[1].Outcome = discoverycontract.OutcomePromoted },
		"wrong raw MD5":    func(in *CommitClipPlacementInput) { in.Candidates[1].RawMD5 = strings.Repeat("c", 32) },
		"no evidence":      func(in *CommitClipPlacementInput) { in.Candidates[0].Evidence.BrowserMedia = nil },
		"missing media ID": func(in *CommitClipPlacementInput) { in.Candidates[0].Evidence.BrowserMedia.MediaID = "" },
		"different media": func(in *CommitClipPlacementInput) {
			in.Candidates[1].Evidence.BrowserMedia.MediaID = "3234567890123456789"
		},
		"different file": func(in *CommitClipPlacementInput) { in.Candidates[1].Evidence.VideoPageURL += "?tag=1" },
		"different hint": func(in *CommitClipPlacementInput) { in.Candidates[1].Evidence.DurationSeconds++ },
		"missing asset": func(in *CommitClipPlacementInput) {
			in.MD5 = strings.Repeat("b", 32)
			for i := range in.Candidates {
				in.Candidates[i].RawMD5 = in.MD5
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, s3, assets, _ := newPersist()
			store := &fakePlacementStore{assets: assets}
			a.Placements = store
			in := reusedPlacement(t, assets)
			mutate(&in)
			_, err := a.CommitClipPlacement(t.Context(), in)
			require.Error(t, err)
			require.Empty(t, store.inputs)
			require.Empty(t, s3.copies)
			require.Empty(t, s3.deletes)
		})
	}
}

func TestCommitClipPlacement_RemovedEventReclaimsBothObjectKeys(t *testing.T) {
	a, s3, assets, _ := newPersist()
	a.Placements = &fakePlacementStore{assets: assets, eventRemoved: true}
	in := stdPlacementInput(uuid.New())

	out, err := a.CommitClipPlacement(context.Background(), in)
	if err != nil {
		t.Fatalf("removed placement: %v", err)
	}
	if !out.EventRemoved || out.Announce || out.WinnerAssetID != uuid.Nil || out.ShareID != "" {
		t.Fatalf("removed output = %+v, want non-public removal result", out)
	}
	assetID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(in.EventID.String()+":"+in.MD5))
	wantDestination := "assets/1583467/" + in.EventID.String() + "/" + assetID.String() + ".mp4"
	if len(s3.copies) != 1 || s3.copies[0] != [2]string{in.StagingKey, wantDestination} {
		t.Fatalf("copies = %v, want staging to deterministic destination", s3.copies)
	}
	if len(s3.deletes) != 2 || s3.deletes[0] != wantDestination || s3.deletes[1] != in.StagingKey {
		t.Fatalf("deletes = %v, want destination then staging", s3.deletes)
	}
	if len(assets.byID) != 0 {
		t.Fatalf("durable assets = %d, want none", len(assets.byID))
	}
}

func TestPromoteAndPersist_HappyPath(t *testing.T) {
	a, s3, assets, shares := newPersist()
	eventID := uuid.New()
	in := stdPromoteInput(eventID)

	out, err := a.PromoteAndPersist(context.Background(), in)
	if err != nil {
		t.Fatalf("PromoteAndPersist: %v", err)
	}
	if !out.Inserted {
		t.Error("Inserted = false, want true")
	}
	// copied staging → the deterministic assets key
	if len(s3.copies) != 1 || s3.copies[0][0] != "staging/1583467/e/t.mp4" {
		t.Fatalf("copies = %v", s3.copies)
	}
	wantKey := "assets/1583467/" + eventID.String() + "/" + out.AssetID.String() + ".mp4"
	if s3.copies[0][1] != wantKey || out.S3Key != wantKey {
		t.Errorf("dst key = %q / %q, want %q", s3.copies[0][1], out.S3Key, wantKey)
	}
	if len(assets.byID) != 1 {
		t.Errorf("assets stored = %d, want 1", len(assets.byID))
	}
	if got := assets.byID[out.AssetID].FrameRate; got == nil || *got != 59.94 {
		t.Errorf("stored frame rate = %v, want 59.94", got)
	}
	if len(shares.shares) != 1 || out.ShareID == "" {
		t.Errorf("shares = %d, shareID = %q; want 1 share + non-empty id", len(shares.shares), out.ShareID)
	}
	if !out.Minted {
		t.Error("Minted = false, want true (workflow still owes the dirty signal)")
	}
	if shares.rebalanceCalls != 1 {
		t.Errorf("rebalance calls = %d, want 1", shares.rebalanceCalls)
	}
	if len(s3.deletes) != 1 || s3.deletes[0] != in.StagingKey {
		t.Errorf("staging deletes = %v, want [%s]", s3.deletes, in.StagingKey)
	}
}

func TestLoadEventAssets_RestoresLiveAssetsAndRetiredAliases(t *testing.T) {
	a, _, assets, shares := newPersist()
	eventID := uuid.New()
	liveID, supersededID, removedID := uuid.New(), uuid.New(), uuid.New()
	bitrate := 4_000_000
	frameRate := 59.94
	assets.byID[liveID] = &dvideo.Asset{
		ID: liveID, EventID: eventID, MD5: []byte("0123456789abcdef"),
		FrameHashVersion: dvideo.CurrentFrameHashVersion(0.1),
		FrameHashes:      []uint64{1, 2, 3}, Width: 1280, Height: 720,
		DurationMS: 8_000, FileSizeBytes: 900_000, Bitrate: &bitrate, FrameRate: &frameRate, Popularity: 4,
	}
	assets.byID[supersededID] = &dvideo.Asset{
		ID: supersededID, EventID: eventID, MD5: []byte("fedcba9876543210"), SupersededBy: &liveID,
	}
	assets.byID[removedID] = &dvideo.Asset{
		ID: removedID, EventID: eventID, MD5: []byte("aaaaaaaaaaaaaaaa"),
	}
	shares.shares = []*dvideo.Share{
		{ID: "s_live", AssetID: liveID, EventID: eventID, State: dvideo.ShareStateActive, TimestampVerified: true, Rank: 1},
		{ID: "s_superseded_asset", AssetID: supersededID, EventID: eventID, State: dvideo.ShareStateActive, Rank: 2},
		{ID: "s_removed", AssetID: removedID, EventID: eventID, State: dvideo.ShareStateRemoved, Rank: 3},
	}

	out, err := a.LoadEventAssets(context.Background(), LoadEventAssetsInput{EventID: eventID})
	if err != nil {
		t.Fatalf("LoadEventAssets: %v", err)
	}
	if len(out.Assets) != 1 {
		t.Fatalf("restored assets = %d, want 1", len(out.Assets))
	}
	got := out.Assets[0]
	if got.AssetID != liveID || got.MD5 != hex.EncodeToString([]byte("0123456789abcdef")) ||
		got.HashVersion != dvideo.CurrentFrameHashVersion(0.1) || !got.Verified ||
		got.Popularity != 4 || got.Bitrate == nil || *got.Bitrate != bitrate ||
		got.FrameRate == nil || *got.FrameRate != frameRate {
		t.Errorf("restored asset = %+v, want live verified asset", got)
	}
	wantAliases := map[string]uuid.UUID{
		hex.EncodeToString([]byte("0123456789abcdef")): liveID,
		hex.EncodeToString([]byte("fedcba9876543210")): liveID,
	}
	if len(out.ExactAliases) != len(wantAliases) {
		t.Fatalf("exact aliases = %+v, want %d live-root aliases", out.ExactAliases, len(wantAliases))
	}
	for _, alias := range out.ExactAliases {
		if wantAliases[alias.MD5] != alias.AssetID {
			t.Errorf("exact alias = %+v, want live root %s", alias, liveID)
		}
	}
}

func TestLoadEventAssets_RejectsSupersessionCycle(t *testing.T) {
	a, _, assets, shares := newPersist()
	eventID := uuid.New()
	aID, bID, cID := uuid.New(), uuid.New(), uuid.New()
	assets.byID[aID] = &dvideo.Asset{
		ID: aID, EventID: eventID, MD5: []byte("aaaaaaaaaaaaaaaa"), SupersededBy: &bID,
	}
	assets.byID[bID] = &dvideo.Asset{
		ID: bID, EventID: eventID, MD5: []byte("bbbbbbbbbbbbbbbb"), SupersededBy: &cID,
	}
	assets.byID[cID] = &dvideo.Asset{
		ID: cID, EventID: eventID, MD5: []byte("cccccccccccccccc"), SupersededBy: &aID,
	}
	shares.shares = []*dvideo.Share{
		{ID: "s_a", AssetID: aID, EventID: eventID, State: dvideo.ShareStateSuperseded},
		{ID: "s_b", AssetID: bID, EventID: eventID, State: dvideo.ShareStateSuperseded},
		{ID: "s_c", AssetID: cID, EventID: eventID, State: dvideo.ShareStateSuperseded},
	}

	_, err := a.LoadEventAssets(context.Background(), LoadEventAssetsInput{EventID: eventID})
	if err == nil || !strings.Contains(err.Error(), "supersession cycle") {
		t.Fatalf("LoadEventAssets error = %v, want supersession cycle", err)
	}
}

func TestPromoteAndPersist_Idempotent(t *testing.T) {
	a, s3, assets, shares := newPersist()
	eventID := uuid.New()
	in := stdPromoteInput(eventID)

	first, err := a.PromoteAndPersist(context.Background(), in)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	// The first completion deleted staging. If a retry attempts Copy again,
	// model the missing source as a hard failure.
	s3.copyErr = errors.New("staging source is gone")
	second, err := a.PromoteAndPersist(context.Background(), in) // retry
	if err != nil {
		t.Fatalf("second: %v", err)
	}

	// Same deterministic asset id; second reports not-inserted; no dupes.
	if first.AssetID != second.AssetID {
		t.Errorf("asset id not stable: %s vs %s", first.AssetID, second.AssetID)
	}
	if second.Inserted {
		t.Error("second Inserted = true, want false (ON CONFLICT)")
	}
	if first.ShareID != second.ShareID {
		t.Errorf("share id not stable: %s vs %s", first.ShareID, second.ShareID)
	}
	if len(assets.byID) != 1 {
		t.Errorf("assets = %d, want 1 (no dupe on retry)", len(assets.byID))
	}
	if len(shares.shares) != 1 {
		t.Errorf("shares = %d, want 1 (no double-mint on retry)", len(shares.shares))
	}
	if len(s3.copies) != 1 {
		t.Errorf("copies = %v, want one (retry must trust durable asset)", s3.copies)
	}
	if len(s3.deletes) != 2 {
		t.Errorf("staging deletes = %v, want two idempotent attempts", s3.deletes)
	}
	if shares.rebalanceCalls != 2 {
		t.Errorf("rebalance calls = %d, want 2 (existing share still repairs ranks)", shares.rebalanceCalls)
	}
	if !first.Minted || !second.Minted {
		t.Errorf("Minted = %v/%v, want true/true so final activity success announces", first.Minted, second.Minted)
	}
}

func TestPromoteAndPersist_RejectsMismatchedDeterministicAsset(t *testing.T) {
	a, s3, assets, shares := newPersist()
	eventID := uuid.New()
	in := stdPromoteInput(eventID)
	assetID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(eventID.String()+":"+in.MD5))
	assets.byID[assetID] = &dvideo.Asset{
		ID: assetID, EventID: eventID, FixtureID: in.FixtureID,
		S3Bucket: a.Bucket, S3Key: "assets/wrong.mp4",
		MD5: []byte("md5md5md5md5md5m"),
	}

	if _, err := a.PromoteAndPersist(context.Background(), in); err == nil {
		t.Fatal("mismatched deterministic asset should fail closed")
	}
	if len(s3.copies) != 0 || len(s3.deletes) != 0 || len(shares.shares) != 0 {
		t.Errorf("side effects after identity mismatch: copies=%v deletes=%v shares=%d",
			s3.copies, s3.deletes, len(shares.shares))
	}
}

// A delete may succeed remotely while its response is lost. The retry must
// not need the now-missing staging source: the deterministic asset row proves
// destination bytes were copied before persistence.
func TestPromoteAndPersist_DeleteFailureRetrySkipsCopy(t *testing.T) {
	a, s3, assets, shares := newPersist()
	eventID := uuid.New()
	in := stdPromoteInput(eventID)
	s3.deleteFailures = 1

	if _, err := a.PromoteAndPersist(context.Background(), in); err == nil {
		t.Fatal("first attempt should fail at staging delete")
	}
	if len(assets.byID) != 1 || len(shares.shares) != 1 {
		t.Fatalf("durable progress = %d assets/%d shares, want 1/1", len(assets.byID), len(shares.shares))
	}
	if shares.rebalanceCalls != 1 {
		t.Fatalf("rebalance calls = %d, want 1 before delete failure", shares.rebalanceCalls)
	}

	s3.copyErr = errors.New("staging source is gone")
	out, err := a.PromoteAndPersist(context.Background(), in)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if out.Inserted {
		t.Error("retry Inserted = true, want false")
	}
	if !out.Minted {
		t.Error("retry Minted = false, want true")
	}
	if len(s3.copies) != 1 {
		t.Errorf("copies = %v, want one (no retry copy after uncertain delete)", s3.copies)
	}
	if len(s3.deletes) != 2 {
		t.Errorf("deletes = %v, want failed attempt + retry", s3.deletes)
	}
	if shares.rebalanceCalls != 2 {
		t.Errorf("rebalance calls = %d, want 2", shares.rebalanceCalls)
	}
}

// FF-023: once Insert has committed, a transient rank failure leaves a share
// for the retry to find. Finding it must not short-circuit rank repair or
// staging cleanup, and it must not mint a second share.
func TestPromoteAndPersist_RebalanceFailureRetryRepairs(t *testing.T) {
	a, s3, _, shares := newPersist()
	eventID := uuid.New()
	in := stdPromoteInput(eventID)
	shares.rebalanceFailures = 1

	if _, err := a.PromoteAndPersist(context.Background(), in); err == nil {
		t.Fatal("first attempt should fail at rank rebalance")
	}
	if len(shares.shares) != 1 {
		t.Fatalf("shares after failed rebalance = %d, want 1", len(shares.shares))
	}
	if len(s3.deletes) != 0 {
		t.Fatalf("staging deleted before durable tail completed: %v", s3.deletes)
	}

	s3.copyErr = errors.New("retry must not copy")
	out, err := a.PromoteAndPersist(context.Background(), in)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(shares.shares) != 1 {
		t.Errorf("shares after retry = %d, want 1", len(shares.shares))
	}
	if shares.rebalanceCalls != 2 {
		t.Errorf("rebalance calls = %d, want failed call + repair", shares.rebalanceCalls)
	}
	if len(s3.copies) != 1 || len(s3.deletes) != 1 {
		t.Errorf("S3 operations copies=%v deletes=%v, want one copy + one cleanup", s3.copies, s3.deletes)
	}
	if !out.Minted {
		t.Error("retry Minted = false, want final success to announce durable share")
	}
}

func TestBumpAndDelete(t *testing.T) {
	a, s3, assets, _ := newPersist()
	eventID := uuid.New()
	out, _ := a.PromoteAndPersist(context.Background(), stdPromoteInput(eventID))

	if err := a.BumpAssetPopularity(context.Background(), BumpAssetPopularityInput{AssetID: out.AssetID}); err != nil {
		t.Fatalf("BumpAssetPopularity: %v", err)
	}
	if got := assets.byID[out.AssetID].Popularity; got != 2 {
		t.Errorf("popularity = %d, want 2", got)
	}
	// Count>1 — a pending clip that absorbed gate md5-dups transfers them (#180).
	if err := a.BumpAssetPopularity(context.Background(), BumpAssetPopularityInput{AssetID: out.AssetID, Count: 3}); err != nil {
		t.Fatalf("BumpAssetPopularity Count=3: %v", err)
	}
	if got := assets.byID[out.AssetID].Popularity; got != 5 {
		t.Errorf("popularity after +3 = %d, want 5", got)
	}
	if err := a.BumpAssetPopularity(context.Background(), BumpAssetPopularityInput{AssetID: uuid.New()}); err == nil {
		t.Error("bump on missing asset should error")
	}

	s3.deletes = nil // isolate this activity from PromoteAndPersist's cleanup
	if err := a.DeleteStaging(context.Background(), DeleteStagingInput{StagingKey: "staging/x.mp4"}); err != nil {
		t.Fatalf("DeleteStaging: %v", err)
	}
	if len(s3.deletes) != 1 || s3.deletes[0] != "staging/x.mp4" {
		t.Errorf("deletes = %v", s3.deletes)
	}
}

// TestSupersedeAssets — the consolidate activity (#171): each loser gets
// superseded_by=winner + popularity merged, its active share flips to
// 'superseded', and its Garage bytes are reclaimed; the winner is untouched.
// A retry must not double-merge popularity.
func TestSupersedeAssets(t *testing.T) {
	a, s3, assets, shares := newPersist()
	ctx := context.Background()
	eventID := uuid.New()
	winnerID, loserID := uuid.New(), uuid.New()

	assets.byID[winnerID] = &dvideo.Asset{ID: winnerID, EventID: eventID, Popularity: 2, S3Key: "assets/w.mp4"}
	assets.byID[loserID] = &dvideo.Asset{ID: loserID, EventID: eventID, Popularity: 3, S3Key: "assets/l.mp4"}
	winShare := &dvideo.Share{ID: "s_win", AssetID: winnerID, EventID: eventID, State: dvideo.ShareStateActive, Rank: 1}
	loseShare := &dvideo.Share{ID: "s_lose", AssetID: loserID, EventID: eventID, State: dvideo.ShareStateActive, Rank: 2}
	shares.shares = []*dvideo.Share{winShare, loseShare}

	in := SupersedeAssetsInput{EventID: eventID, WinnerAssetID: winnerID, LoserAssetIDs: []uuid.UUID{loserID}}
	if err := a.SupersedeAssets(ctx, in); err != nil {
		t.Fatalf("SupersedeAssets: %v", err)
	}

	if sb := assets.byID[loserID].SupersededBy; sb == nil || *sb != winnerID {
		t.Errorf("loser.SupersededBy = %v, want %v", sb, winnerID)
	}
	if got := assets.byID[winnerID].Popularity; got != 5 { // 2 + merged 3
		t.Errorf("winner.Popularity = %d, want 5", got)
	}
	if assets.byID[winnerID].SupersededBy != nil {
		t.Error("winner must stay live")
	}
	if loseShare.State != dvideo.ShareStateSuperseded {
		t.Errorf("loser share = %q, want superseded", loseShare.State)
	}
	if winShare.State != dvideo.ShareStateActive {
		t.Errorf("winner share = %q, want active (untouched)", winShare.State)
	}
	if len(s3.deletes) != 1 || s3.deletes[0] != "assets/l.mp4" {
		t.Errorf("byte reclaim = %v, want [assets/l.mp4] (loser only)", s3.deletes)
	}
	if assets.byID[loserID].ObjectReclaimedAt == nil {
		t.Fatal("loser reclaim was not recorded")
	}

	// Retry: idempotent — popularity must not double-merge.
	if err := a.SupersedeAssets(ctx, in); err != nil {
		t.Fatalf("SupersedeAssets retry: %v", err)
	}
	if got := assets.byID[winnerID].Popularity; got != 5 {
		t.Errorf("winner.Popularity after retry = %d, want 5 (no double-merge)", got)
	}
}

// TestDestroyEvent — the VAR teardown activity (#172): every share of the event
// (active + superseded) → 'removed' with reason var, every asset object
// reclaimed; a share from ANOTHER event is untouched; retry is a no-op.
func TestDestroyEvent(t *testing.T) {
	a, s3, assets, shares := newPersist()
	ctx := context.Background()
	eventID, otherID := uuid.New(), uuid.New()

	liveID, supID := uuid.New(), uuid.New()
	assets.byID[liveID] = &dvideo.Asset{ID: liveID, EventID: eventID, S3Key: "assets/live.mp4"}
	sup := &dvideo.Asset{ID: supID, EventID: eventID, S3Key: "assets/sup.mp4"}
	w := liveID
	sup.SupersededBy = &w
	assets.byID[supID] = sup

	liveShare := &dvideo.Share{ID: "s_live", AssetID: liveID, EventID: eventID, State: dvideo.ShareStateActive, Rank: 1}
	supShare := &dvideo.Share{ID: "s_sup", AssetID: supID, EventID: eventID, State: dvideo.ShareStateSuperseded, Rank: 2}
	otherShare := &dvideo.Share{ID: "s_other", AssetID: uuid.New(), EventID: otherID, State: dvideo.ShareStateActive, Rank: 1}
	shares.shares = []*dvideo.Share{liveShare, supShare, otherShare}

	if err := a.DestroyEvent(ctx, DestroyEventInput{EventID: eventID}); err != nil {
		t.Fatalf("DestroyEvent: %v", err)
	}

	if liveShare.State != dvideo.ShareStateRemoved || supShare.State != dvideo.ShareStateRemoved {
		t.Errorf("shares not removed: live=%q sup=%q", liveShare.State, supShare.State)
	}
	if liveShare.RemovedReason == nil || *liveShare.RemovedReason != dvideo.RemovalVAR {
		t.Errorf("live share reason = %v, want var", liveShare.RemovedReason)
	}
	if otherShare.State != dvideo.ShareStateActive {
		t.Errorf("other-event share clobbered to %q", otherShare.State)
	}
	if len(s3.deletes) != 2 {
		t.Errorf("byte reclaim = %v, want 2 (live + sup)", s3.deletes)
	}
	if assets.byID[liveID].ObjectReclaimedAt == nil || assets.byID[supID].ObjectReclaimedAt == nil {
		t.Fatal("successful object deletes were not recorded")
	}

	// Idempotent: a retry leaves the already-removed shares as-is.
	if err := a.DestroyEvent(ctx, DestroyEventInput{EventID: eventID}); err != nil {
		t.Fatalf("DestroyEvent retry: %v", err)
	}
	if liveShare.State != dvideo.ShareStateRemoved {
		t.Errorf("retry mutated a removed share")
	}
}

func TestDestroyEvent_DeleteFailureRetriesAfterRevocation(t *testing.T) {
	a, s3, assets, shares := newPersist()
	eventID := uuid.New()
	for i, key := range []string{"assets/one.mp4", "assets/two.mp4", "assets/three.mp4"} {
		assetID := uuid.New()
		assets.byID[assetID] = &dvideo.Asset{ID: assetID, EventID: eventID, S3Key: key}
		shares.shares = append(shares.shares, &dvideo.Share{
			ID: fmt.Sprintf("s_delete_%d", i), AssetID: assetID, EventID: eventID,
			State: dvideo.ShareStateActive, Rank: i + 1,
		})
	}
	s3.deleteFailures = 2

	err := a.DestroyEvent(context.Background(), DestroyEventInput{EventID: eventID})
	if err == nil || !strings.Contains(err.Error(), "reclaim objects") {
		t.Fatalf("first DestroyEvent error = %v, want aggregate reclaim failure", err)
	}
	if len(s3.deletes) != 3 {
		t.Fatalf("first delete attempts = %v, want every object attempted", s3.deletes)
	}
	for _, share := range shares.shares {
		if share.State != dvideo.ShareStateRemoved {
			t.Fatalf("share %s state = %s, want removed before retry", share.ID, share.State)
		}
	}

	if err := a.DestroyEvent(context.Background(), DestroyEventInput{EventID: eventID}); err != nil {
		t.Fatalf("DestroyEvent retry: %v", err)
	}
	if len(s3.deletes) != 5 {
		t.Fatalf("delete attempts after retry = %v, want only the two unconfirmed keys retried", s3.deletes)
	}
}
