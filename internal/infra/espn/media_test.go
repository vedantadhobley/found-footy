// Offline media tests preserve optional-source restrictions without downloading video or contacting ESPN.
package espn

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	mediaTestMatch = football.MatchID("401000001")
	mediaTestMP4   = "https://espnmedia-cdn.akamaized.net/espn/media/16x9/wsc/2026/1121/example/example.mp4?token=private-query"
	mediaTestPage  = "https://www.espn.com/video/clip/_/id/50000001/example-goal"
)

// mediaDocument models the observed summary envelope with synthetic metadata only.
func mediaDocument() map[string]any {
	return map[string]any{
		"header": map[string]any{"id": string(mediaTestMatch)},
		"videos": []any{mediaClipDocument()},
	}
}

// mediaClipDocument mirrors ESPN's observed restriction and delivery-slot shapes.
func mediaClipDocument() map[string]any {
	return map[string]any{
		"id": 50000001, "headline": "Example scores goal", "description": "Synthetic sporting metadata",
		"originalPublishDate": "2026-11-21T16:05:53Z", "lastModified": "2026-11-21T16:05:58Z", "duration": 57.5,
		"geoRestrictions":    map[string]any{"type": "whitelist", "countries": []string{"US", "CA"}},
		"deviceRestrictions": map[string]any{"type": "whitelist", "devices": []string{"settop", "tablet", "handset", "ipad", "desktop"}},
		"timeRestrictions":   map[string]any{"embargoDate": "2026-11-21T16:05:52Z", "expirationDate": "2029-07-31T04:00:00Z"},
		"links": map[string]any{
			"web": map[string]any{"href": mediaTestPage},
			"source": map[string]any{
				"href": mediaTestMP4, "HD": map[string]any{"href": mediaTestMP4}, "full": map[string]any{"href": mediaTestMP4},
				"mezzanine": map[string]any{"href": "https://espnmedia-cdn.akamaized.net/espn/media/raw/master.mp4"},
				"HLS":       map[string]any{"href": "https://watch.auth.api.espn.com/private/playlist.m3u8"},
			},
			"api":    map[string]any{"$ref": "https://untrusted.invalid/private"},
			"mobile": map[string]any{"href": "https://watch.auth.api.espn.com/private/asset"},
		},
	}
}

// TestMediaAcquisitionUsesOnePinnedSummary verifies identity, typed metadata and no source-URL traversal.
func TestMediaAcquisitionUsesOnePinnedSummary(t *testing.T) {
	calls := 0
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/apis/site/v2/sports/soccer/all/summary" || r.URL.Query().Get("event") != string(mediaTestMatch) || len(r.URL.Query()) != 1 {
			t.Errorf("unexpected media route: %s", r.URL.Path)
		}
		scheduleJSON(t, w, mediaDocument())
	})
	clips, err := client.Media(context.Background(), mediaTestMatch)
	if err != nil || len(clips) != 1 || calls != 1 {
		t.Fatalf("Media = %+v, %v; calls=%d", clips, err, calls)
	}
	c := clips[0]
	if c.ID != "50000001" || c.MatchID != mediaTestMatch || c.Title != "Example scores goal" || c.Description != "Synthetic sporting metadata" || c.PageURL != mediaTestPage || c.DurationSeconds != 57.5 {
		t.Fatalf("incorrect media identity/metadata: %+v", c)
	}
	if !c.PublishedAt.Equal(time.Date(2026, 11, 21, 16, 5, 53, 0, time.UTC)) || !c.UpdatedAt.Equal(time.Date(2026, 11, 21, 16, 5, 58, 0, time.UTC)) {
		t.Fatal("publication/update time changed")
	}
	if !reflect.DeepEqual(c.Variants, []MediaVariant{{URL: mediaTestMP4, Label: "default"}}) {
		t.Fatal("did not collapse repeated delivery slots or included raw/auth/HLS locators")
	}
	if c.GeoRestrictions.Type != "whitelist" || !reflect.DeepEqual(c.GeoRestrictions.Countries, []string{"US", "CA"}) || c.DeviceRestrictions.Type != "whitelist" || len(c.DeviceRestrictions.Devices) != 5 {
		t.Fatal("source policies changed")
	}
	if c.Embargo == nil || c.Expiry == nil || c.Eligibility("US", "desktop", c.PublishedAt) != MediaEligible {
		t.Fatal("explicit eligible context did not pass")
	}
}

// TestMediaEmptyInventoryAndMissingOptionalMetadata keeps absence distinct from explicit emptiness.
func TestMediaEmptyInventoryAndMissingOptionalMetadata(t *testing.T) {
	document := mediaDocument()
	document["videos"] = []any{}
	clips, err := decodeMedia(nativeBytes(t, document), mediaTestMatch)
	if err != nil || clips == nil || len(clips) != 0 {
		t.Fatalf("explicit empty inventory = %+v, %v", clips, err)
	}
	document["videos"] = []any{map[string]any{"id": "50000001"}}
	clips, err = decodeMedia(nativeBytes(t, document), mediaTestMatch)
	if err != nil || len(clips) != 1 {
		t.Fatalf("optional metadata absence = %+v, %v", clips, err)
	}
	c := clips[0]
	if c.Title != "" || c.Description != "" || c.PageURL != "" || !c.PublishedAt.IsZero() || !c.UpdatedAt.IsZero() || c.DurationSeconds != 0 || c.Embargo != nil || c.Expiry != nil || c.GeoRestrictions != nil || c.DeviceRestrictions != nil || len(c.Variants) != 0 {
		t.Fatal("absent metadata was invented")
	}
	if c.Eligibility("US", "desktop", time.Now()) != MediaNoDelivery {
		t.Fatal("missing delivery metadata gained a playable locator")
	}
}

// TestMediaRejectsInvalidRequestsBeforeHTTP prevents caller-provided route authority.
func TestMediaRejectsInvalidRequestsBeforeHTTP(t *testing.T) {
	calls := 0
	client := newScheduleMock(t, func(http.ResponseWriter, *http.Request) { calls++ })
	for _, id := range []football.MatchID{"", "0", "01", "401000001?event=2", "https://untrusted.invalid", "1234567890123"} {
		got, err := client.Media(context.Background(), id)
		requireScheduleFailure(t, err, "media", ScheduleInvalidRequest)
		if got != nil {
			t.Fatal("invalid input returned partial media")
		}
	}
	if calls != 0 {
		t.Fatal("invalid IDs reached HTTP")
	}
}

// TestMediaEnvelopeAndClipFailuresRemainIsolated rejects partial or contradictory inventories.
func TestMediaEnvelopeAndClipFailuresRemainIsolated(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]any)
		reason ScheduleFailure
	}{
		{"missing_header", func(d map[string]any) { delete(d, "header") }, ScheduleDocument},
		{"wrong_header", func(d map[string]any) { d["header"] = map[string]any{"id": "401000002"} }, ScheduleConflict},
		{"missing_videos", func(d map[string]any) { delete(d, "videos") }, ScheduleInventory},
		{"null_videos", func(d map[string]any) { d["videos"] = nil }, ScheduleInventory},
		{"wrong_videos_type", func(d map[string]any) { d["videos"] = map[string]any{} }, ScheduleDocument},
		{"null_clip", func(d map[string]any) { d["videos"] = []any{nil} }, ScheduleDocument},
		{"duplicate_clip_identity", func(d map[string]any) { d["videos"] = []any{mediaClipDocument(), mediaClipDocument()} }, ScheduleConflict},
		{"clip_bound", func(d map[string]any) { d["videos"] = make([]any, mediaClipLimit+1) }, ScheduleLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			document := mediaDocument()
			tc.mutate(document)
			got, err := decodeMedia(nativeBytes(t, document), mediaTestMatch)
			requireScheduleFailure(t, err, "media", tc.reason)
			if got != nil {
				t.Fatal("invalid inventory returned partial media")
			}
		})
	}
	for _, mutate := range []func(map[string]any){
		func(c map[string]any) { c["id"] = "50000001/private-query" },
		func(c map[string]any) { c["headline"] = map[string]any{"$ref": "private-query"} },
		func(c map[string]any) { c["description"] = strings.Repeat("a", mediaTextLimit+1) },
		func(c map[string]any) { c["duration"] = -1 },
		func(c map[string]any) { c["duration"] = "57" },
		func(c map[string]any) { c["duration"] = 24*60*60 + 1 },
		func(c map[string]any) { c["originalPublishDate"] = "private-query" },
		func(c map[string]any) { c["lastModified"] = 2 },
		func(c map[string]any) { c["geoRestrictions"] = map[string]any{"type": "whitelist"} },
		func(c map[string]any) {
			c["geoRestrictions"] = map[string]any{"type": "whitelist", "countries": []string{"world"}}
		},
		func(c map[string]any) {
			c["geoRestrictions"] = map[string]any{"type": "whitelist", "countries": make([]string, mediaPolicyEntryLimit+1)}
		},
		func(c map[string]any) { c["deviceRestrictions"] = map[string]any{"type": "whitelist", "devices": nil} },
		func(c map[string]any) { c["timeRestrictions"] = map[string]any{"embargoDate": "private-query"} },
		func(c map[string]any) {
			c["timeRestrictions"] = map[string]any{"embargoDate": "2026-11-21T16:00:00Z", "expirationDate": "2026-11-21T15:00:00Z"}
		},
		func(c map[string]any) { c["links"] = "private-query" },
		func(c map[string]any) {
			c["links"] = map[string]any{"source": map[string]any{"href": []string{"private-query"}}}
		},
	} {
		clip := mediaClipDocument()
		mutate(clip)
		got, err := decodeMedia(nativeBytes(t, map[string]any{"header": map[string]any{"id": string(mediaTestMatch)}, "videos": []any{clip}}), mediaTestMatch)
		requireScheduleFailure(t, err, "media", ScheduleDocument)
		if got != nil || strings.Contains(err.Error(), "private-query") {
			t.Fatal("invalid clip leaked partial metadata or private source prose")
		}
	}
}

// TestMediaHTTPFailuresDoNotRetryFollowRedirectsOrExposeSourceText uses only localhost responses.
func TestMediaHTTPFailuresDoNotRetryFollowRedirectsOrExposeSourceText(t *testing.T) {
	for _, tc := range []struct {
		code   int
		reason ScheduleFailure
	}{{302, ScheduleHTTP}, {401, ScheduleAccess}, {403, ScheduleAccess}, {429, ScheduleRateLimited}, {503, ScheduleHTTP}} {
		calls := 0
		client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Header().Set("Location", "https://untrusted.invalid/private-query")
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(tc.code)
			_, _ = io.WriteString(w, "private-query")
		})
		got, err := client.Media(context.Background(), mediaTestMatch)
		requireScheduleFailure(t, err, "media", tc.reason)
		var failure *ScheduleError
		if !errors.As(err, &failure) || failure.HTTPStatus != tc.code || calls != 1 || got != nil || strings.Contains(err.Error(), "private-query") {
			t.Fatalf("unsafe HTTP failure: got=%v, err=%v, calls=%d", got, err, calls)
		}
		if tc.code == 429 && failure.RetryAfter != 2*time.Minute {
			t.Fatal("rate-limit timing was lost")
		}
	}
}

// TestMediaDocumentBoundsAndCancellationReuseScheduleGuards exercises the shared transport boundary.
func TestMediaDocumentBoundsAndCancellationReuseScheduleGuards(t *testing.T) {
	for _, body := range []string{`{"header":{"id":"401000001"},"videos":[],"videos":[]}`, `null`, `[]`, `{} {}`, strings.Repeat("x", scheduleBodyLimit+1)} {
		client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, body) })
		got, err := client.Media(context.Background(), mediaTestMatch)
		requireScheduleFailure(t, err, "media", ScheduleDocument)
		if got != nil {
			t.Fatal("invalid JSON returned partial media")
		}
	}
	client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) { t.Error("canceled context reached HTTP") })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := client.Media(ctx, mediaTestMatch)
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v, %v", got, err)
	}
}
