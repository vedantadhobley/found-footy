// Media delivery tests enforce private locators, pinned identity, policy and bounded streaming offline.
package espn

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// mediaMetadataFake supplies only synthetic metadata and records fresh acquisition.
type mediaMetadataFake struct {
	clips []MediaClip
	err   error
	calls int
	id    string
}

// MediaDetail records the native clip identity without following any locator.
func (f *mediaMetadataFake) MediaDetail(_ context.Context, id string) (MediaClip, error) {
	f.calls++
	f.id = id
	if len(f.clips) == 0 {
		return MediaClip{}, f.err
	}
	return f.clips[0], f.err
}

// mediaTestClip is explicitly playable only in the supplied US desktop context.
func mediaTestClip() MediaClip {
	return MediaClip{
		ID: "123", MatchID: "401884736", PlayIDs: []football.PlayID{"55509650"}, DurationSeconds: 900,
		Variants:           []MediaVariant{{Label: "HD", URL: "https://espnmedia-cdn.akamaized.net/espn/media/example.mp4?signature=private"}},
		GeoRestrictions:    &MediaGeoRestrictions{Type: "whitelist", Countries: []string{"US"}},
		DeviceRestrictions: &MediaDeviceRestrictions{Type: "whitelist", Devices: []string{"desktop"}},
	}
}

// newMediaTestClient injects all network I/O while retaining real production policy.
func newMediaTestClient(t *testing.T, transport scheduleRoundTripFunc) (*MediaClient, *mediaMetadataFake) {
	t.Helper()
	schedule := &ScheduleClient{ins: RegisterMetrics(metrics.New(), &logging.TestEmitter{})}
	c, err := NewMediaClient(schedule, "us", "DESKTOP", &http.Client{Transport: transport})
	require.NoError(t, err)
	f := &mediaMetadataFake{clips: []MediaClip{mediaTestClip()}}
	c.schedule = f
	c.now = func() time.Time { return time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(c.Close)
	return c, f
}

// mediaTestResponse creates one bounded fake CDN response with no external socket.
func mediaTestResponse(status int, body io.Reader, length int64) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"video/mp4"}}, Body: io.NopCloser(body), ContentLength: length}
}

// requireMediaFailure checks only the safe typed error rather than parsing diagnostics.
func requireMediaFailure(t *testing.T, err error, reason MediaFailure) *MediaError {
	t.Helper()
	var failure *MediaError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, reason, failure.Reason)
	require.NotContains(t, err.Error(), "signature")
	require.NotContains(t, err.Error(), "private")
	return failure
}

// TestMediaDeliveryFreshResolution proves retry freshness and measured-quality independence.
func TestMediaDeliveryFreshResolution(t *testing.T) {
	calls := 0
	c, metadata := newMediaTestClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "https", r.URL.Scheme)
		require.Equal(t, "espnmedia-cdn.akamaized.net", r.URL.Host)
		require.Empty(t, r.Header.Get("Cookie"))
		require.Empty(t, r.Header.Get("Authorization"))
		return mediaTestResponse(http.StatusOK, strings.NewReader("video"), 5), nil
	})
	for range 2 {
		clip, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
		require.NoError(t, err)
		require.Len(t, clip.Variants, 1)
		var output strings.Builder
		n, err := c.DownloadMedia(context.Background(), clip, &output)
		require.NoError(t, err)
		require.Equal(t, int64(5), n)
		require.Equal(t, "video", output.String())
	}
	require.Equal(t, 2, metadata.calls)
	require.Equal(t, "123", metadata.id)
	require.Equal(t, 2, calls)
}

// TestMediaDeliveryClientRefusesCookiesRedirectsAndUnboundedTimeouts locks the RPC boundary.
func TestMediaDeliveryClientRefusesCookiesRedirectsAndUnboundedTimeouts(t *testing.T) {
	schedule := &ScheduleClient{ins: RegisterMetrics(metrics.New(), &logging.TestEmitter{})}
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	original := &http.Client{Jar: jar, Timeout: time.Hour, CheckRedirect: func(*http.Request, []*http.Request) error { return nil }}
	c, err := NewMediaClient(schedule, "US", "desktop", original)
	require.NoError(t, err)
	t.Cleanup(c.Close)
	require.Nil(t, c.http.Jar)
	require.Equal(t, mediaDownloadTimeout, c.http.Timeout)
	require.ErrorIs(t, c.http.CheckRedirect(nil, nil), http.ErrUseLastResponse)
	require.Same(t, jar, original.Jar)
	require.Equal(t, time.Hour, original.Timeout)
	for _, country := range []string{"", "USA", "../"} {
		_, err := NewMediaClient(schedule, country, "desktop", nil)
		requireMediaFailure(t, err, MediaFailureInvalidReference)
	}
}

// TestMediaDeliveryPinnedIdentity rejects mismatched or unbound native identities.
func TestMediaDeliveryPinnedIdentity(t *testing.T) {
	for _, name := range []string{"wrong clip", "missing binding", "wrong play", "wrong match"} {
		t.Run(name, func(t *testing.T) {
			c, metadata := newMediaTestClient(t, nil)
			reason := MediaFailureInvalidReference
			switch name {
			case "wrong clip":
				metadata.clips[0].ID = "456"
			case "missing binding":
				metadata.clips[0].PlayIDs = nil
				reason = MediaFailureUnboundPlay
			case "wrong play":
				metadata.clips[0].PlayIDs = []football.PlayID{"55509653"}
				reason = MediaFailureWrongPlay
			case "wrong match":
				metadata.clips[0].MatchID = "401884737"
			}
			_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
			requireMediaFailure(t, err, reason)
		})
	}
}

// TestMediaDeliveryNativeBindingsPrecedeBytes rejects 53 for 55 without touching
// the CDN, while a multi-play highlight can serve either explicitly bound play.
func TestMediaDeliveryNativeBindingsPrecedeBytes(t *testing.T) {
	calls := 0
	c, metadata := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
		calls++
		return mediaTestResponse(http.StatusOK, strings.NewReader("video"), 5), nil
	})
	metadata.clips[0].PlayIDs = []football.PlayID{"55509653"}
	_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
	requireMediaFailure(t, err, MediaFailureWrongPlay)
	require.Zero(t, calls)
	metadata.clips[0].PlayIDs = []football.PlayID{"55509653", "55509650"}
	metadata.clips[0].GeoRestrictions, metadata.clips[0].DeviceRestrictions = nil, nil
	clip, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
	require.NoError(t, err)
	require.Equal(t, MediaEligible, clip.Eligibility("US", "desktop", c.now()))
	_, err = c.DownloadMedia(context.Background(), clip, io.Discard)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	metadata.clips[0].PlayIDs = nil
	_, err = c.DownloadMedia(context.Background(), metadata.clips[0], io.Discard)
	requireMediaFailure(t, err, MediaFailureUnboundPlay)
	require.Equal(t, 1, calls)
}

// TestMediaDeliveryPolicyStopsBeforeBytes includes expiry between resolution and delivery.
func TestMediaDeliveryPolicyStopsBeforeBytes(t *testing.T) {
	tests := []struct {
		name string
		edit func(*MediaClip, time.Time)
		want MediaEligibility
	}{
		{"premium", func(c *MediaClip, _ time.Time) { value := true; c.Premium = &value }, MediaPremiumRestricted},
		{"region", func(c *MediaClip, _ time.Time) { c.GeoRestrictions.Countries = []string{"CA"} }, MediaRegionRestricted},
		{"device", func(c *MediaClip, _ time.Time) { c.DeviceRestrictions.Devices = []string{"mobile"} }, MediaDeviceRestricted},
		{"embargo", func(c *MediaClip, now time.Time) { x := now.Add(time.Minute); c.Embargo = &x }, MediaEmbargoed},
		{"expired", func(c *MediaClip, now time.Time) { c.Expiry = &now }, MediaExpired},
		{"unsupported", func(c *MediaClip, _ time.Time) { c.GeoRestrictions.Type = "other" }, MediaUnsupportedRestriction},
		{"delivery", func(c *MediaClip, _ time.Time) { c.Variants = nil }, MediaNoDelivery},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c, metadata := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
				t.Fatal("policy violation fetched bytes")
				return nil, nil
			})
			test.edit(&metadata.clips[0], c.now())
			_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
			require.Equal(t, test.want, requireMediaFailure(t, err, MediaFailurePolicy).Eligibility)
			_, err = c.DownloadMedia(context.Background(), metadata.clips[0], io.Discard)
			require.Equal(t, test.want, requireMediaFailure(t, err, MediaFailurePolicy).Eligibility)
		})
	}
	c, metadata := newMediaTestClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("expired clip fetched bytes"); return nil, nil })
	expiry := c.now().Add(time.Second)
	metadata.clips[0].Expiry = &expiry
	clip, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
	require.NoError(t, err)
	c.now = func() time.Time { return expiry }
	_, err = c.DownloadMedia(context.Background(), clip, io.Discard)
	require.Equal(t, MediaExpired, requireMediaFailure(t, err, MediaFailurePolicy).Eligibility)
}

// TestMediaDeliveryRejectsForgedLocators ensures signed queries cannot grant URL authority.
func TestMediaDeliveryRejectsForgedLocators(t *testing.T) {
	for _, locator := range []string{
		"http://espnmedia-cdn.akamaized.net/espn/media/a.mp4",
		"https://user:password@espnmedia-cdn.akamaized.net/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net:443/espn/media/a.mp4",
		"https://example.com/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net/other/a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/a.m3u8",
		"https://espnmedia-cdn.akamaized.net/espn/media/../a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/%61.mp4",
	} {
		c, metadata := newMediaTestClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("forged URL fetched"); return nil, nil })
		metadata.clips[0].Variants[0].URL = locator
		_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
		require.Equal(t, MediaNoDelivery, requireMediaFailure(t, err, MediaFailurePolicy).Eligibility)
		_, err = c.DownloadMedia(context.Background(), metadata.clips[0], io.Discard)
		requireMediaFailure(t, err, MediaFailureInvalidReference)
	}
}

// TestMediaDeliveryHTTPFailuresAreTypedAndPrivate covers source denial without URL leakage.
func TestMediaDeliveryHTTPFailuresAreTypedAndPrivate(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests, http.StatusFound} {
		calls := 0
		c, _ := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
			calls++
			response := mediaTestResponse(status, strings.NewReader("private upstream body"), 21)
			response.Header.Set("Location", "https://example.com/private")
			return response, nil
		})
		_, err := c.DownloadMedia(context.Background(), mediaTestClip(), io.Discard)
		reason := MediaFailureInvalidResponse
		if status == http.StatusForbidden {
			reason = MediaFailureForbidden
		}
		if status == http.StatusTooManyRequests {
			reason = MediaFailureRateLimited
		}
		require.Equal(t, status, requireMediaFailure(t, err, reason).HTTPStatus)
		require.Equal(t, 1, calls)
	}
	c, _ := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: mediaTestClip().Variants[0].URL, Err: errors.New("private transport text")}
	})
	_, err := c.DownloadMedia(context.Background(), mediaTestClip(), io.Discard)
	requireMediaFailure(t, err, MediaFailureTransport)
	require.Nil(t, errors.Unwrap(err))
}

// TestMediaDeliveryMetadataErrorsRemainBounded preserves retry classes without response text.
func TestMediaDeliveryMetadataErrorsRemainBounded(t *testing.T) {
	for _, test := range []struct {
		source ScheduleFailure
		want   MediaFailure
	}{
		{ScheduleTransport, MediaFailureTransport},
		{ScheduleAccess, MediaFailureForbidden},
		{ScheduleRateLimited, MediaFailureRateLimited},
		{ScheduleDocument, MediaFailureInvalidResponse},
	} {
		c, metadata := newMediaTestClient(t, nil)
		metadata.err = &ScheduleError{Reason: test.source, Stage: "media", HTTPStatus: 403}
		_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
		requireMediaFailure(t, err, test.want)
	}
	c, metadata := newMediaTestClient(t, nil)
	metadata.err = &url.Error{Op: "Get", URL: "https://example.com/?signature=private", Err: context.DeadlineExceeded}
	_, err := c.ResolveMedia(context.Background(), "401884736", "123", "55509650")
	requireMediaFailure(t, err, MediaFailureTimeout)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// mediaZeroReader generates overflow evidence without allocating a large fixture.
type mediaZeroReader struct{}

// Read fills the existing buffer so the limiter can be tested at constant memory.
func (mediaZeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// mediaCountingWriter records the actual destination bytes accepted by bounded delivery.
type mediaCountingWriter struct{ bytes int64 }

// Write records only bytes that reached the destination.
func (w *mediaCountingWriter) Write(p []byte) (int, error) {
	w.bytes += int64(len(p))
	return len(p), nil
}

// TestMediaDeliveryByteAndContentBounds prevents both declared and chunked overflows.
func TestMediaDeliveryByteAndContentBounds(t *testing.T) {
	for _, known := range []bool{true, false} {
		c, _ := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
			length := int64(-1)
			if known {
				length = mediaDownloadMaxBytes + 1
			}
			return mediaTestResponse(http.StatusOK, io.LimitReader(mediaZeroReader{}, mediaDownloadMaxBytes+1), length), nil
		})
		var writer mediaCountingWriter
		n, err := c.DownloadMedia(context.Background(), mediaTestClip(), &writer)
		requireMediaFailure(t, err, MediaFailureTooLarge)
		require.LessOrEqual(t, writer.bytes, int64(mediaDownloadMaxBytes))
		require.Equal(t, writer.bytes, n)
		if known {
			require.Zero(t, n)
		} else {
			require.Equal(t, int64(mediaDownloadMaxBytes), n)
		}
	}
	for _, contentType := range []string{"text/html", "", "video/mp4; invalid"} {
		c, _ := newMediaTestClient(t, func(*http.Request) (*http.Response, error) {
			r := mediaTestResponse(http.StatusOK, strings.NewReader("private body"), 12)
			r.Header.Set("Content-Type", contentType)
			return r, nil
		})
		_, err := c.DownloadMedia(context.Background(), mediaTestClip(), io.Discard)
		requireMediaFailure(t, err, MediaFailureInvalidResponse)
	}
}

// mediaCancelReader reports cancellation from a blocked body read, as net/http does.
type mediaCancelReader struct {
	ctx     context.Context
	started chan struct{}
}

// Read waits only until cancellation after notifying the test that streaming started.
func (r *mediaCancelReader) Read([]byte) (int, error) {
	close(r.started)
	<-r.ctx.Done()
	return 0, r.ctx.Err()
}

// TestMediaDeliveryCancellationPreservesIdentity proves waiting/streaming cannot mask cancellation.
func TestMediaDeliveryCancellationPreservesIdentity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	c, metadata := newMediaTestClient(t, func(r *http.Request) (*http.Response, error) {
		return mediaTestResponse(http.StatusOK, &mediaCancelReader{ctx: r.Context(), started: started}, -1), nil
	})
	done := make(chan error, 1)
	go func() { _, err := c.DownloadMedia(ctx, mediaTestClip(), io.Discard); done <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("stream did not start")
	}
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
		requireMediaFailure(t, err, MediaFailureStream)
	case <-time.After(time.Second):
		t.Fatal("stream ignored cancellation")
	}
	_, err := c.ResolveMedia(ctx, "401884736", "123", "55509650")
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, metadata.calls)
	_, err = c.DownloadMedia(ctx, mediaTestClip(), io.Discard)
	require.ErrorIs(t, err, context.Canceled)
}
