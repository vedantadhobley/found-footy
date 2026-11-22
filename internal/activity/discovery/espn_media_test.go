// Offline catalog tests pin matching, independent fixture caching and cancellation.
package discovery

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// TestESPNClipNomination pins target identity without pretending summary names,
// timestamps or headlines prove content. Fresh detail gates precede bytes.
func TestESPNClipNomination(t *testing.T) {
	now := time.Date(2026, 11, 21, 16, 6, 0, 0, time.UTC)
	clip := espn.MediaClip{ID: "50550290", MatchID: "401882799", Title: "José Copete scores goal for Valencia", PublishedAt: now.Add(-time.Minute),
		Variants:           []espn.MediaVariant{{URL: "https://espnmedia-cdn.akamaized.net/espn/media/test.mp4?private=secret"}},
		GeoRestrictions:    &espn.MediaGeoRestrictions{Type: "whitelist", Countries: []string{"US"}},
		DeviceRestrictions: &espn.MediaDeviceRestrictions{Type: "whitelist", Devices: []string{"desktop"}}}
	in := SearchESPNInput{EventID: uuid.New(), FixtureID: 123, Attempt: 1}
	out := nominateESPNClips([]espn.MediaClip{clip, clip}, in, clip.MatchID, "55461856", "US", "desktop", now)
	require.Len(t, out.Candidates, 1)
	require.Equal(t, "50550290", out.Candidates[0].Reference.ID)
	require.Equal(t, "55461856", out.Candidates[0].Reference.PlayID)
	require.NotContains(t, out.Candidates[0].TweetURL, "private")
	for _, country := range []string{"GB", ""} {
		require.Empty(t, nominateESPNClips([]espn.MediaClip{clip}, in, clip.MatchID, "55461856", country, "desktop", now).Candidates)
	}
	require.Empty(t, nominateESPNClips([]espn.MediaClip{clip}, in, "401882800", "55461856", "US", "desktop", now).Candidates)
	require.Empty(t, nominateESPNClips([]espn.MediaClip{clip}, in, clip.MatchID, "", "US", "desktop", now).Candidates)
	// A delayed API observation or different headline no longer hides a clip;
	// only the resolver's exact native binding can authorize its byte download.
	clip.PublishedAt = now.Add(-time.Hour)
	clip.Title = "Joaquín Valiente slots in the goal for FC Dallas"
	require.Len(t, nominateESPNClips([]espn.MediaClip{clip}, in, clip.MatchID, "55461856", "US", "desktop", now).Candidates, 1)
}

// catalogStub makes concurrent same-fixture reads visible without public HTTP.
type catalogStub struct {
	calls          atomic.Int32
	start, release chan struct{}
	once           sync.Once
	fail           error
}

// Media waits only when a test supplies a release channel.
func (s *catalogStub) Media(ctx context.Context, id football.MatchID) ([]espn.MediaClip, error) {
	s.calls.Add(1)
	if s.start != nil {
		s.once.Do(func() { close(s.start) })
	}
	if s.release != nil {
		select {
		case <-s.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []espn.MediaClip{{ID: "1", MatchID: id}}, s.fail
}

// TestESPNCatalogCoalescing shares one read, expires it, and never caches forever.
func TestESPNCatalogCoalescing(t *testing.T) {
	clock := time.Date(2026, 11, 21, 16, 0, 0, 0, time.UTC)
	source := &catalogStub{start: make(chan struct{}), release: make(chan struct{})}
	a := &ESPNActivities{Source: source, now: func() time.Time { return clock }}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := a.catalog(context.Background(), "401882799")
			require.NoError(t, err)
		}()
	}
	<-source.start
	close(source.release)
	wg.Wait()
	require.Equal(t, int32(1), source.calls.Load())
	clock = clock.Add(time.Minute)
	_, err := a.catalog(context.Background(), "401882799")
	require.NoError(t, err)
	require.Equal(t, int32(2), source.calls.Load())
	_, err = a.catalog(context.Background(), "401882800")
	require.NoError(t, err)
	require.Equal(t, int32(3), source.calls.Load())
}

// TestESPNCatalogFailureAndBounds keeps unavailable distinct from empty data.
func TestESPNCatalogFailureAndBounds(t *testing.T) {
	source := &catalogStub{fail: errors.New("unavailable")}
	a := &ESPNActivities{Source: source}
	for range 2 {
		_, err := a.catalog(context.Background(), "1")
		require.Error(t, err)
	}
	require.Equal(t, int32(1), source.calls.Load())
	a.cache = make(map[football.MatchID]*mediaCatalogEntry)
	for i := range 128 {
		a.cache[football.MatchID(time.Unix(int64(i), 0).String())] = &mediaCatalogEntry{}
	}
	_, err := a.catalog(context.Background(), "2")
	require.ErrorContains(t, err, "capacity")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.cache = map[football.MatchID]*mediaCatalogEntry{"1": {done: make(chan struct{})}}
	_, err = a.catalog(ctx, "1")
	require.ErrorIs(t, err, context.Canceled)
}

// TestESPNCatalogRetryAfter preserves source-directed waits without blocking a worker.
func TestESPNCatalogRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 21, 16, 0, 0, 0, time.UTC)
	source := &catalogStub{fail: &espn.ScheduleError{Reason: espn.ScheduleRateLimited, RetryAfter: 10 * time.Minute, Stage: "media"}}
	a := &ESPNActivities{Source: source, now: func() time.Time { return now }}
	_, err := a.catalog(context.Background(), "1")
	require.Error(t, err)
	now = now.Add(2 * time.Minute)
	_, err = a.catalog(context.Background(), "1")
	require.Error(t, err)
	require.Equal(t, int32(1), source.calls.Load())
	now = now.Add(8 * time.Minute)
	_, err = a.catalog(context.Background(), "1")
	require.Error(t, err)
	require.Equal(t, int32(2), source.calls.Load())
}
