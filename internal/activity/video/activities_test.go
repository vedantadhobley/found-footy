// Unit tests for the V-phase per-candidate activities, driven by fakes for
// all three deps (syndication / ffmpeg / s3) — no real Twitter, ffmpeg, or
// Garage. Covers the outcome-vs-error split + the pre-download-filter skip.
package video

import (
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"

	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/infra/syndication"
)

// --- fakes ---

type fakeSynd struct {
	rv             *syndication.ResolvedVideo
	rvErr          error
	dlBytes        []byte
	dlErr          error
	downloadCalled bool
	downloadURL    string
	resolveCalled  bool
}

func (f *fakeSynd) ResolveVideo(context.Context, string) (*syndication.ResolvedVideo, error) {
	f.resolveCalled = true
	return f.rv, f.rvErr
}
func (f *fakeSynd) Download(_ context.Context, url string, w io.Writer) (int64, error) {
	f.downloadCalled = true
	f.downloadURL = url
	if f.dlErr != nil {
		return 0, f.dlErr
	}
	n, _ := w.Write(f.dlBytes)
	return int64(n), nil
}

type fakeFFmpeg struct {
	md                *ffmpeg.VideoMetadata
	mdErr             error
	fingerprint       string
	fingerprintErr    error
	fingerprintCalled bool
	frames            []ffmpeg.Frame
	framesErr         error
	workWidth         int
}

func (f *fakeFFmpeg) ProbeMetadata(context.Context, string) (*ffmpeg.VideoMetadata, error) {
	return f.md, f.mdErr
}
func (f *fakeFFmpeg) MediaFingerprint(context.Context, string) (string, error) {
	f.fingerprintCalled = true
	return f.fingerprint, f.fingerprintErr
}
func (f *fakeFFmpeg) ExtractDenseFrames(_ context.Context, _ string, _ float64, workingWidth int, onFrame func(ffmpeg.Frame) error) error {
	f.workWidth = workingWidth
	if f.framesErr != nil {
		return f.framesErr
	}
	for _, fr := range f.frames {
		if err := onFrame(fr); err != nil {
			return err
		}
	}
	return nil
}

type fakeS3 struct {
	uploaded map[string][]byte
	upErr    error
	dlData   []byte
	dlErr    error
}

func (f *fakeS3) Upload(_ context.Context, key string, body io.Reader, _ int64, _ string) error {
	if f.upErr != nil {
		return f.upErr
	}
	b, _ := io.ReadAll(body)
	if f.uploaded == nil {
		f.uploaded = map[string][]byte{}
	}
	f.uploaded[key] = b
	return nil
}
func (f *fakeS3) Download(context.Context, string) (io.ReadCloser, int64, error) {
	if f.dlErr != nil {
		return nil, 0, f.dlErr
	}
	return io.NopCloser(bytes.NewReader(f.dlData)), int64(len(f.dlData)), nil
}

// --- helpers ---

func thresholds() dvideo.FilterThresholds {
	return dvideo.FilterThresholds{
		MinDurationSecs: 3, MaxDurationSecs: 90,
		MinAspectRatio: 1.73, MaxAspectRatio: 1.82,
		MinShortEdge: 600, MinFrameRate: 20,
	}
}

func newActs(t *testing.T, s *fakeSynd, ff *fakeFFmpeg, s3 *fakeS3) *Activities {
	t.Helper()
	return &Activities{
		Syndication: s, FFmpeg: ff, S3: s3,
		ScratchDir: t.TempDir(), StagingPrefix: "staging",
		Thresholds: thresholds(), FrameIntervalSecs: 0.25, MinHashFrames: 2,
	}
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func input() DownloadAndStageInput {
	return DownloadAndStageInput{EventID: uuid.New(), FixtureID: 1589332, TweetURL: "https://x.com/u/status/123"}
}

func requireDownloadFailure(
	t *testing.T,
	err error,
	wantStage DownloadFailureStage,
	wantClass DownloadFailureClass,
) {
	t.Helper()
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) {
		t.Fatalf("error = %T %v, want ApplicationError", err, err)
	}
	if applicationErr.Type() != DownloadFailureErrorType || applicationErr.NonRetryable() {
		t.Fatalf("type/nonretryable = %q/%v, want %q/false",
			applicationErr.Type(), applicationErr.NonRetryable(), DownloadFailureErrorType)
	}
	var detail DownloadFailureDetail
	if err := applicationErr.Details(&detail); err != nil {
		t.Fatalf("decode failure detail: %v", err)
	}
	if detail.Stage != wantStage || detail.Class != wantClass || !detail.Valid() {
		t.Fatalf("detail = %+v, want stage=%q class=%q", detail, wantStage, wantClass)
	}
}

// --- DownloadAndStage ---

// TestDownloadAndStage_DirectMP4 skips only metadata, not prefilter,
// post-probe validation, hashing or staging. No denial retries via metadata.
func TestDownloadAndStage_DirectMP4(t *testing.T) {
	const mp4 = "https://video.twimg.com/amplify_video/123/vid/avc1/1920x1080/clip.mp4?tag=12"
	for _, tc := range []struct {
		name, url, reject string
		download, denied  bool
	}{
		{"ok", mp4, "", true, false},
		{"browser author permalink", mp4, "", true, false},
		{"malformed", mp4 + "&sig=secret", "invalid_media_reference", false, false},
		{"portrait", strings.Replace(mp4, "1920x1080", "720x1280", 1), "aspect_too_narrow", false, false},
		{"denied", mp4, "", true, true},
		{"probe disagrees", mp4, "aspect_too_narrow", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := input()
			in.TweetURL = "https://x.com/i/status/1790000000000000001"
			if tc.name == "browser author permalink" {
				in.TweetURL = "https://x.com/example/status/1790000000000000001"
			}
			in.TwitterMP4 = &TwitterRendition{URL: tc.url, DurationSeconds: 11.5}
			s := &fakeSynd{rvErr: syndication.ErrMetadataForbidden, dlBytes: []byte("test-video")}
			if tc.denied {
				s.dlErr = syndication.ErrCDNForbidden
			}
			ff := &fakeFFmpeg{md: &ffmpeg.VideoMetadata{Width: 1280, Height: 720, DurationSecs: 11.5, FrameRate: 25, Bitrate: 2_000_000}}
			if tc.download && tc.reject != "" {
				ff.md.Width, ff.md.Height = 720, 1280
			}
			storage := &fakeS3{}
			out, err := newActs(t, s, ff, storage).DownloadAndStage(context.Background(), in)
			if s.resolveCalled || s.downloadCalled != tc.download || (tc.download && s.downloadURL != mp4) {
				t.Fatal("unexpected metadata or CDN request")
			}
			switch {
			case tc.denied:
				requireDownloadFailure(t, err, DownloadFailureCDNDownload, DownloadFailureForbidden)
			case tc.reject != "":
				if err != nil || out.Outcome != OutcomeRejected || !strings.Contains(out.RejectReason, tc.reject) || len(storage.uploaded) > 0 {
					t.Fatalf("want rejection %s, got %+v, %v", tc.reject, out, err)
				}
			default:
				if err != nil || out.Outcome != OutcomePassed || out.MD5 == "" || out.Width != 1280 || len(storage.uploaded) != 1 {
					t.Fatalf("expected probed, staged video, got %+v, %v", out, err)
				}
			}
		})
	}
}

func TestDownloadAndStage_Passed(t *testing.T) {
	body := []byte("fake-mp4-bytes")
	s := &fakeSynd{
		rv:      &syndication.ResolvedVideo{TweetID: "123", VariantURL: "https://v/hi.mp4", Width: 1280, Height: 720, DurationMS: 11500},
		dlBytes: body,
	}
	ff := &fakeFFmpeg{md: &ffmpeg.VideoMetadata{Width: 1280, Height: 720, DurationSecs: 11.5, FrameRate: 25, Bitrate: 2_000_000}}
	s3 := &fakeS3{}
	out, err := newActs(t, s, ff, s3).DownloadAndStage(context.Background(), input())
	if err != nil {
		t.Fatalf("DownloadAndStage: %v", err)
	}
	if out.Outcome != OutcomePassed {
		t.Fatalf("outcome=%q reason=%q, want passed", out.Outcome, out.RejectReason)
	}
	if out.StagingKey == "" {
		t.Error("passed clip should have a staging key")
	}
	if _, ok := s3.uploaded[out.StagingKey]; !ok {
		t.Errorf("bytes not staged at %q", out.StagingKey)
	}
	if want := fmt.Sprintf("%x", md5.Sum(body)); out.MD5 != want {
		t.Errorf("md5=%s, want %s", out.MD5, want)
	}
	if ff.fingerprintCalled {
		t.Fatal("legacy activity input unexpectedly computed media identity")
	}
}

func TestDownloadAndStage_MediaIdentityOptInAndSafeFallback(t *testing.T) {
	s := &fakeSynd{rv: &syndication.ResolvedVideo{TweetID: "123", VariantURL: "https://v/hi.mp4", Width: 1280, Height: 720, DurationMS: 11500}, dlBytes: []byte("mp4")}
	ff := &fakeFFmpeg{md: &ffmpeg.VideoMetadata{Width: 1280, Height: 720, DurationSecs: 11.5, FrameRate: 25}, fingerprint: "media-v1:" + strings.Repeat("a", 64)}
	in := input()
	in.ComputeMediaFingerprint = true
	out, err := newActs(t, s, ff, &fakeS3{}).DownloadAndStage(context.Background(), in)
	if err != nil || !ff.fingerprintCalled || out.MediaFingerprint != ff.fingerprint {
		t.Fatalf("fingerprint opt-in = %+v, called=%v, err=%v", out, ff.fingerprintCalled, err)
	}
	ff.fingerprintErr = errors.New("unsupported media evidence")
	out, err = newActs(t, s, ff, &fakeS3{}).DownloadAndStage(context.Background(), in)
	if err != nil || out.Outcome != OutcomePassed || out.MediaFingerprint != "" || out.MD5 == "" {
		t.Fatalf("safe raw-MD5 fallback = %+v, err=%v", out, err)
	}
}

func TestDownloadAndStage_PreFilterSkipsDownload(t *testing.T) {
	s := &fakeSynd{rv: &syndication.ResolvedVideo{TweetID: "1", Width: 720, Height: 1280, DurationMS: 24800}} // portrait
	out, err := newActs(t, s, &fakeFFmpeg{}, &fakeS3{}).DownloadAndStage(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeRejected || !strings.Contains(out.RejectReason, "aspect_too_narrow") {
		t.Fatalf("out=%+v, want rejected aspect_too_narrow", out)
	}
	if s.downloadCalled {
		t.Error("pre-filter should have skipped the download entirely")
	}
}

// TestDownloadAndStage_MetadataForbidden rejects without scheduling retries
// or inferring geographic restrictions from a metadata status code.
func TestDownloadAndStage_MetadataForbidden(t *testing.T) {
	s := &fakeSynd{rvErr: fmt.Errorf("resolve: %w", syndication.ErrMetadataForbidden)}
	ff, storage := &fakeFFmpeg{}, &fakeS3{}
	out, err := newActs(t, s, ff, storage).DownloadAndStage(context.Background(), input())
	if err != nil || out.Outcome != OutcomeRejected || out.RejectReason != "metadata_forbidden" {
		t.Fatalf("metadata denial = %+v, %v; want rejected/metadata_forbidden", out, err)
	}
	if s.downloadCalled || out.MD5 != "" || out.StagingKey != "" || len(storage.uploaded) != 0 || ff.fingerprintCalled {
		t.Fatalf("denied candidate reached downstream processing: %+v", out)
	}
}

func TestDownloadAndStage_RateLimitIsError(t *testing.T) {
	s := &fakeSynd{rvErr: syndication.ErrRateLimited}
	_, err := newActs(t, s, &fakeFFmpeg{}, &fakeS3{}).DownloadAndStage(context.Background(), input())
	if err == nil {
		t.Fatal("rate-limit should be a (retryable) error, not an outcome")
	}
	requireDownloadFailure(t, err, DownloadFailureResolve, DownloadFailureRateLimited)
}

func TestDownloadAndStage_CDNForbiddenIsError(t *testing.T) {
	s := &fakeSynd{
		rv:    &syndication.ResolvedVideo{TweetID: "123", VariantURL: "https://v/expired.mp4"},
		dlErr: syndication.ErrCDNForbidden,
	}
	out, err := newActs(t, s, &fakeFFmpeg{}, &fakeS3{}).DownloadAndStage(context.Background(), input())
	if err == nil {
		t.Fatal("CDN forbidden should be a retryable error, not a terminal outcome")
	}
	if out.Outcome != "" {
		t.Fatalf("CDN forbidden outcome=%q, want empty retryable result", out.Outcome)
	}
	requireDownloadFailure(t, err, DownloadFailureCDNDownload, DownloadFailureForbidden)
}

// TestDownloadAndStage_CDNGeoIsOutcomeNotError stops only explicit geographic
// denial before probe, fingerprinting, or staging, and removes scratch files.
func TestDownloadAndStage_CDNGeoIsOutcomeNotError(t *testing.T) {
	s := &fakeSynd{
		rv: &syndication.ResolvedVideo{
			TweetID: "123", VariantURL: "https://v/hi.mp4",
			Width: 1920, Height: 1080, DurationMS: 21360,
		},
		dlErr: fmt.Errorf("download: %w", syndication.ErrCDNGeoRestricted),
	}
	ff, storage := &fakeFFmpeg{}, &fakeS3{}
	acts, in := newActs(t, s, ff, storage), input()
	out, err := acts.DownloadAndStage(context.Background(), in)
	if err != nil || out.Outcome != OutcomeRejected || out.RejectReason != RejectCDNGeoRestricted {
		t.Fatalf("explicit CDN denial = %+v, %v; want rejected/%s", out, err, RejectCDNGeoRestricted)
	}
	if !s.downloadCalled || out.MD5 != "" || out.StagingKey != "" || len(storage.uploaded) != 0 || ff.fingerprintCalled {
		t.Fatalf("denied candidate reached downstream processing: %+v", out)
	}
	dir := filepath.Join(acts.ScratchDir, fmt.Sprint(in.FixtureID), in.EventID.String(), s.rv.TweetID)
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("denied candidate scratch remains: %v", err)
	}
}

func TestDownloadAndStage_ProbeFailureCarriesDetail(t *testing.T) {
	s := &fakeSynd{
		rv:      &syndication.ResolvedVideo{TweetID: "1", Width: 1280, Height: 720, DurationMS: 11000},
		dlBytes: []byte("x"),
	}
	_, err := newActs(t, s, &fakeFFmpeg{mdErr: ffmpeg.ErrExtractionTimeout}, &fakeS3{}).
		DownloadAndStage(context.Background(), input())
	requireDownloadFailure(t, err, DownloadFailureProbe, DownloadFailureTimeout)
}

func TestDownloadAndStage_StagingFailureCarriesDetail(t *testing.T) {
	s := &fakeSynd{
		rv:      &syndication.ResolvedVideo{TweetID: "1", Width: 1280, Height: 720, DurationMS: 11000},
		dlBytes: []byte("x"),
	}
	ff := &fakeFFmpeg{md: &ffmpeg.VideoMetadata{
		Width: 1280, Height: 720, DurationSecs: 11, FrameRate: 25,
	}}
	_, err := newActs(t, s, ff, &fakeS3{upErr: errors.New("garage unavailable")}).
		DownloadAndStage(context.Background(), input())
	requireDownloadFailure(t, err, DownloadFailureStagingUpload, DownloadFailureStorage)
}

func TestDownloadAndStage_PostProbeReject(t *testing.T) {
	// Unknown resolve dims (0) → pre-filter falls through → download → probe
	// returns a too-low framerate → HardFilter rejects, no stage.
	s := &fakeSynd{rv: &syndication.ResolvedVideo{TweetID: "1"}, dlBytes: []byte("x")}
	ff := &fakeFFmpeg{md: &ffmpeg.VideoMetadata{Width: 1280, Height: 720, DurationSecs: 11, FrameRate: 12}}
	s3 := &fakeS3{}
	out, err := newActs(t, s, ff, s3).DownloadAndStage(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	if out.Outcome != OutcomeRejected || !strings.Contains(out.RejectReason, "framerate_too_low") {
		t.Fatalf("out=%+v, want rejected framerate_too_low", out)
	}
	if !s.downloadCalled {
		t.Error("unknown dims should have led to a download")
	}
	if len(s3.uploaded) != 0 {
		t.Error("rejected clip must not be staged")
	}
}

func TestDownloadAndStage_CorruptIsReject(t *testing.T) {
	s := &fakeSynd{rv: &syndication.ResolvedVideo{TweetID: "1", Width: 1280, Height: 720, DurationMS: 11000}, dlBytes: []byte("x")}
	ff := &fakeFFmpeg{mdErr: ffmpeg.ErrInputCorrupted}
	out, err := newActs(t, s, ff, &fakeS3{}).DownloadAndStage(context.Background(), input())
	if err != nil {
		t.Fatalf("corrupt should be an outcome: %v", err)
	}
	if out.Outcome != OutcomeRejected || out.RejectReason != "corrupt" {
		t.Fatalf("out=%+v, want rejected corrupt", out)
	}
}

// --- HashVideo ---

func TestHashVideo_Success(t *testing.T) {
	ff := &fakeFFmpeg{frames: []ffmpeg.Frame{
		{PositionSecs: 0, Data: tinyPNG(t)},
		{PositionSecs: 0.25, Data: tinyPNG(t)},
	}}
	s3 := &fakeS3{dlData: []byte("staged-bytes")}
	out, err := newActs(t, &fakeSynd{}, ff, s3).HashVideo(context.Background(), HashVideoInput{StagingKey: "staging/1/e/1.mp4"})
	if err != nil {
		t.Fatalf("HashVideo: %v", err)
	}
	if len(out.FrameHashes) != 2 {
		t.Fatalf("got %d hashes, want 2", len(out.FrameHashes))
	}
	if out.Outcome != OutcomePassed || out.HashVersion != dvideo.CurrentFrameHashVersion(0.25) {
		t.Fatalf("outcome/version = %q/%q, want passed/%q", out.Outcome, out.HashVersion, dvideo.CurrentFrameHashVersion(0.25))
	}
	if ff.workWidth != dvideo.FrameHashWorkingWidth {
		t.Fatalf("working width = %d, want %d", ff.workWidth, dvideo.FrameHashWorkingWidth)
	}
}

func TestHashVideo_RejectsInsufficientSequenceWithoutError(t *testing.T) {
	ff := &fakeFFmpeg{frames: []ffmpeg.Frame{{PositionSecs: 0, Data: tinyPNG(t)}}}
	out, err := newActs(t, &fakeSynd{}, ff, &fakeS3{dlData: []byte("staged-bytes")}).HashVideo(
		context.Background(), HashVideoInput{StagingKey: "staging/1/e/1.mp4"})
	if err != nil {
		t.Fatalf("HashVideo deterministic reject: %v", err)
	}
	if out.Outcome != OutcomeRejected || out.RejectReason != RejectInsufficientHashFrames {
		t.Fatalf("out = %+v, want rejected/%s", out, RejectInsufficientHashFrames)
	}
}

func TestHashVideo_FetchError(t *testing.T) {
	s3 := &fakeS3{dlErr: errors.New("garage down")}
	if _, err := newActs(t, &fakeSynd{}, &fakeFFmpeg{}, s3).HashVideo(context.Background(), HashVideoInput{StagingKey: "k"}); err == nil {
		t.Fatal("a fetch error should propagate (retryable)")
	}
}
