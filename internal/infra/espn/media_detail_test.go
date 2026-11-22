// Native detail tests bind synthetic clip metadata to exact source game/play identities offline.
package espn

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// mediaDetailDocument mirrors the independently observed native content envelope.
func mediaDetailDocument() map[string]any {
	clip := mediaClipDocument()
	clip["gameId"] = 401000001
	clip["plays"] = []any{map[string]any{"id": 55509650}}
	return map[string]any{"resultsCount": 1, "status": "success", "videos": []any{clip}}
}

// mediaDetailClip selects one synthetic source item without introducing public requests.
func mediaDetailClip(document map[string]any) map[string]any {
	return document["videos"].([]any)[0].(map[string]any)
}

// newMediaDetailMock validates real request construction before returning injected bytes.
func newMediaDetailMock(t *testing.T, roundTrip scheduleRoundTripFunc) *ScheduleClient {
	t.Helper()
	client, err := NewScheduleClient(&http.Client{Transport: scheduleRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https", r.URL.Scheme)
		require.Equal(t, "content.core.api.espn.com", r.URL.Host)
		require.Equal(t, "/v1/video/clips/50000001", r.URL.Path)
		require.Empty(t, r.URL.RawQuery)
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "application/json", r.Header.Get("Accept"))
		deadline, ok := r.Context().Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), readerHTTPTimeout)
		return roundTrip(r)
	})}, RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return client
}

// mediaDetailResponse supplies metadata only; its body contains no real video or credentials.
func mediaDetailResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

// TestMediaDetailPinsNativeClipGameAndPlay does not derive binding from headline or requested match.
func TestMediaDetailPinsNativeClipGameAndPlay(t *testing.T) {
	calls := 0
	document := mediaDetailDocument()
	mediaDetailClip(document)["premium"] = false
	mediaDetailClip(document)["syndicatable"] = false
	client := newMediaDetailMock(t, func(*http.Request) (*http.Response, error) {
		calls++
		return mediaDetailResponse(string(nativeBytes(t, document))), nil
	})
	clip, err := client.MediaDetail(context.Background(), "50000001")
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, "50000001", clip.ID)
	require.Equal(t, mediaTestMatch, clip.MatchID)
	require.Equal(t, []football.PlayID{"55509650"}, clip.PlayIDs)
	require.True(t, clip.HasPlay("55509650"))
	require.False(t, clip.HasPlay("55509653"))
	require.False(t, clip.HasPlay(""))
	require.NotNil(t, clip.Premium)
	require.False(t, *clip.Premium)
	require.Equal(t, MediaEligible, clip.Eligibility("US", "desktop", clip.PublishedAt))
}

// TestMediaDetailUnboundAndMultiPlayHighlights retain explicit association inventories without guessing.
func TestMediaDetailUnboundAndMultiPlayHighlights(t *testing.T) {
	for _, value := range []struct {
		name string
		set  bool
		raw  any
		want []football.PlayID
	}{
		{"missing", false, nil, nil},
		{"null", true, nil, nil},
		{"explicit_empty", true, []any{}, []football.PlayID{}},
		{"multiple", true, []any{map[string]any{"id": "55509650"}, map[string]any{"id": 55509653}}, []football.PlayID{"55509650", "55509653"}},
	} {
		t.Run(value.name, func(t *testing.T) {
			document := mediaDetailDocument()
			clip := mediaDetailClip(document)
			delete(clip, "plays")
			if value.set {
				clip["plays"] = value.raw
			}
			got, err := decodeMediaDetail(nativeBytes(t, document), "50000001")
			require.NoError(t, err)
			require.True(t, reflect.DeepEqual(value.want, got.PlayIDs))
			require.Equal(t, len(value.want) > 0, got.HasPlay("55509650"))
		})
	}
}

// TestMediaDetailRejectsIdentityAndInventoryContradictions never returns partial associations.
func TestMediaDetailRejectsIdentityAndInventoryContradictions(t *testing.T) {
	for _, value := range []struct {
		name   string
		mutate func(map[string]any)
		reason ScheduleFailure
	}{
		{"missing_count", func(d map[string]any) { delete(d, "resultsCount") }, ScheduleDocument},
		{"empty", func(d map[string]any) { d["resultsCount"], d["videos"] = 0, []any{} }, ScheduleInventory},
		{"duplicate_clip", func(d map[string]any) {
			d["resultsCount"], d["videos"] = 2, []any{mediaDetailClip(d), mediaDetailClip(d)}
		}, ScheduleConflict},
		{"count_disagrees", func(d map[string]any) { d["resultsCount"] = 2 }, ScheduleConflict},
		{"wrong_clip", func(d map[string]any) { mediaDetailClip(d)["id"] = 50000002 }, ScheduleConflict},
		{"missing_game", func(d map[string]any) { delete(mediaDetailClip(d), "gameId") }, ScheduleDocument},
		{"zero_game", func(d map[string]any) { mediaDetailClip(d)["gameId"] = 0 }, ScheduleDocument},
		{"invalid_game", func(d map[string]any) { mediaDetailClip(d)["gameId"] = "private-query" }, ScheduleDocument},
		{"scalar_plays", func(d map[string]any) { mediaDetailClip(d)["plays"] = "private-query" }, ScheduleDocument},
		{"duplicate_play", func(d map[string]any) {
			mediaDetailClip(d)["plays"] = []any{map[string]any{"id": 55509650}, map[string]any{"id": "55509650"}}
		}, ScheduleDocument},
		{"play_bound", func(d map[string]any) { mediaDetailClip(d)["plays"] = make([]any, mediaPlayLimit+1) }, ScheduleLimit},
		{"null_play", func(d map[string]any) { mediaDetailClip(d)["plays"] = []any{nil} }, ScheduleDocument},
		{"referenced_play", func(d map[string]any) {
			mediaDetailClip(d)["plays"] = []any{map[string]any{"$ref": "https://untrusted.invalid/private-query"}}
		}, ScheduleDocument},
		{"invalid_play", func(d map[string]any) { mediaDetailClip(d)["plays"] = []any{map[string]any{"id": "055509650"}} }, ScheduleDocument},
		{"invalid_premium", func(d map[string]any) { mediaDetailClip(d)["premium"] = "private-query" }, ScheduleDocument},
	} {
		t.Run(value.name, func(t *testing.T) {
			document := mediaDetailDocument()
			value.mutate(document)
			got, err := decodeMediaDetail(nativeBytes(t, document), "50000001")
			requireScheduleFailure(t, err, "media_detail", value.reason)
			require.Empty(t, got.ID)
			require.NotContains(t, err.Error(), "private-query")
		})
	}
}

// TestMediaDetailHTTPGuardsAreBoundedTypedAndUnretried protects the new origin independently of summary HTTP.
func TestMediaDetailHTTPGuardsAreBoundedTypedAndUnretried(t *testing.T) {
	calls := 0
	client := newMediaDetailMock(t, func(*http.Request) (*http.Response, error) { calls++; return nil, nil })
	for _, id := range []string{"", "0", "050000001", "50000001?private-query", "1234567890123"} {
		_, err := client.MediaDetail(context.Background(), id)
		requireScheduleFailure(t, err, "media_detail", ScheduleInvalidRequest)
	}
	require.Zero(t, calls)
	for _, value := range []struct {
		status int
		reason ScheduleFailure
	}{{302, ScheduleHTTP}, {403, ScheduleAccess}, {429, ScheduleRateLimited}, {503, ScheduleHTTP}} {
		calls := 0
		client := newMediaDetailMock(t, func(*http.Request) (*http.Response, error) {
			calls++
			response := mediaDetailResponse("private-query")
			response.StatusCode = value.status
			response.Header.Set("Location", "https://untrusted.invalid/private-query")
			response.Header.Set("Retry-After", "120")
			return response, nil
		})
		_, err := client.MediaDetail(context.Background(), "50000001")
		requireScheduleFailure(t, err, "media_detail", value.reason)
		require.Equal(t, 1, calls)
		require.NotContains(t, err.Error(), "private-query")
	}
	for _, body := range []string{strings.Repeat("x", mediaDetailBodyLimit+1), `{"resultsCount":1,"resultsCount":1,"videos":[]}`, `null`, `[]`, `{} {}`} {
		client := newMediaDetailMock(t, func(*http.Request) (*http.Response, error) { return mediaDetailResponse(body), nil })
		_, err := client.MediaDetail(context.Background(), "50000001")
		requireScheduleFailure(t, err, "media_detail", ScheduleDocument)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client = newMediaDetailMock(t, func(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() })
	_, err := client.MediaDetail(ctx, "50000001")
	require.ErrorIs(t, err, context.Canceled)
}
