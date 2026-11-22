// Media delivery re-resolves native game/play identities and enforces policy before bounded bytes.
package espn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	mediaDownloadMaxBytes = 100 << 20
	mediaDownloadTimeout  = 2 * time.Minute
)

// MediaFailure is bounded source-resolution/CDN evidence, never a signed locator.
type MediaFailure string

const (
	MediaFailureInvalidReference MediaFailure = "invalid_reference"
	MediaFailureUnboundPlay      MediaFailure = "unbound_play"
	MediaFailureWrongPlay        MediaFailure = "wrong_play"
	MediaFailureNotAvailable     MediaFailure = "not_available"
	MediaFailurePolicy           MediaFailure = "policy"
	MediaFailureForbidden        MediaFailure = "forbidden"
	MediaFailureRateLimited      MediaFailure = "rate_limited"
	MediaFailureTimeout          MediaFailure = "timeout"
	MediaFailureTransport        MediaFailure = "transport"
	MediaFailureInvalidResponse  MediaFailure = "invalid_response"
	MediaFailureTooLarge         MediaFailure = "too_large"
	MediaFailureStream           MediaFailure = "stream"
)

// MediaError carries safe numeric/policy evidence and standard cancellation only.
// Raw transport errors can contain signed URLs and deliberately are not retained.
type MediaError struct {
	Reason      MediaFailure
	Eligibility MediaEligibility
	HTTPStatus  int
	cause       error
}

// Error excludes source bodies, delivery URLs, identities and arbitrary error text.
func (e *MediaError) Error() string {
	reason := e.Reason
	switch reason {
	case MediaFailureInvalidReference, MediaFailureUnboundPlay, MediaFailureWrongPlay, MediaFailureNotAvailable, MediaFailurePolicy,
		MediaFailureForbidden, MediaFailureRateLimited, MediaFailureTimeout, MediaFailureTransport,
		MediaFailureInvalidResponse, MediaFailureTooLarge, MediaFailureStream:
	default:
		reason = MediaFailureInvalidResponse
	}
	status := e.HTTPStatus
	if status < 100 || status > 599 {
		status = 0
	}
	return fmt.Sprintf("espn: media %s (HTTP %d)", reason, status)
}

// Unwrap preserves cancellation/deadline identity without exposing transport URLs.
func (e *MediaError) Unwrap() error { return e.cause }

// mediaMetadataSource permits isolated resolution tests without network acquisition.
type mediaMetadataSource interface {
	MediaDetail(context.Context, string) (MediaClip, error)
}

// MediaClient owns one explicit delivery context and a cookieless, no-redirect client.
type MediaClient struct {
	schedule mediaMetadataSource
	http     *http.Client
	ins      *Instruments
	country  string
	device   string
	now      func() time.Time
}

// NewMediaClient copies HTTP settings while refusing cookies, redirects and unbounded timeouts.
func NewMediaClient(schedule *ScheduleClient, country, device string, client *http.Client) (*MediaClient, error) {
	country, device = strings.ToUpper(strings.TrimSpace(country)), strings.ToLower(strings.TrimSpace(device))
	if schedule == nil || schedule.ins == nil || !mediaCountry(country) || !mediaToken(device) {
		return nil, &MediaError{Reason: MediaFailureInvalidReference}
	}
	c := http.Client{Timeout: mediaDownloadTimeout}
	if client != nil {
		c = *client
		if c.Timeout <= 0 || c.Timeout > mediaDownloadTimeout {
			c.Timeout = mediaDownloadTimeout
		}
	}
	c.Jar = nil
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if c.Transport == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.MaxIdleConns, transport.MaxIdleConnsPerHost = 8, 4
		transport.IdleConnTimeout = time.Minute
		c.Transport = transport
	}
	return &MediaClient{schedule: schedule, http: &c, ins: schedule.ins, country: country, device: device, now: time.Now}, nil
}

// Close releases only idle transport resources; request lifetime belongs to contexts.
func (c *MediaClient) Close() { c.http.CloseIdleConnections() }

// ResolveMedia reacquires native clip details on every attempt and requires the
// exact game/play binding. No headline fallback or signed workflow URL is accepted.
func (c *MediaClient) ResolveMedia(ctx context.Context, matchID football.MatchID, clipID string, playID football.PlayID) (MediaClip, error) {
	if err := ctx.Err(); err != nil {
		return MediaClip{}, mediaContextFailure(ctx, ctx, err, MediaFailureTransport)
	}
	if !readerMatchPattern.MatchString(string(matchID)) || !readerMatchPattern.MatchString(clipID) || !readerMatchPattern.MatchString(string(playID)) {
		return MediaClip{}, &MediaError{Reason: MediaFailureInvalidReference}
	}
	clip, err := c.schedule.MediaDetail(ctx, clipID)
	if err != nil {
		return MediaClip{}, classifyMediaMetadata(ctx, err)
	}
	if clip.ID != clipID || clip.MatchID != matchID {
		return MediaClip{}, &MediaError{Reason: MediaFailureInvalidReference}
	}
	if len(clip.PlayIDs) == 0 {
		return MediaClip{}, &MediaError{Reason: MediaFailureUnboundPlay}
	}
	if !clip.HasPlay(playID) {
		return MediaClip{}, &MediaError{Reason: MediaFailureWrongPlay}
	}
	if eligibility := clip.Eligibility(c.country, c.device, c.now()); eligibility != MediaEligible {
		return MediaClip{}, &MediaError{Reason: MediaFailurePolicy, Eligibility: eligibility}
	}
	variant, ok := selectedMediaVariant(clip.Variants)
	if !ok {
		return MediaClip{}, &MediaError{Reason: MediaFailurePolicy, Eligibility: MediaNoDelivery}
	}
	// Source-slot priority is only a delivery hint; measured quality comes
	// from the common activity's ffprobe after the bytes have arrived.
	clip.Variants = []MediaVariant{variant}
	return clip, nil
}

// DownloadMedia rechecks current policy/time and streams at most 100 MiB into w.
func (c *MediaClient) DownloadMedia(ctx context.Context, clip MediaClip, w io.Writer) (written int64, err error) {
	started, outcome := time.Now(), "success"
	defer func() {
		c.ins.httpRequests.WithLabelValues("media_download", outcome).Inc()
		c.ins.httpDuration.WithLabelValues("media_download", outcome).Observe(time.Since(started).Seconds())
	}()
	fail := func(reason MediaFailure, status int, cause error) (int64, error) {
		outcome = string(reason)
		return written, &MediaError{Reason: reason, HTTPStatus: status, cause: cause}
	}
	if err := ctx.Err(); err != nil {
		failure := mediaContextFailure(ctx, ctx, err, MediaFailureTransport)
		return fail(failure.Reason, 0, failure.cause)
	}
	if !readerMatchPattern.MatchString(clip.ID) || !readerMatchPattern.MatchString(string(clip.MatchID)) || w == nil {
		return fail(MediaFailureInvalidReference, 0, nil)
	}
	if len(clip.PlayIDs) == 0 {
		return fail(MediaFailureUnboundPlay, 0, nil)
	}
	if eligibility := clip.Eligibility(c.country, c.device, c.now()); eligibility != MediaEligible {
		outcome = string(MediaFailurePolicy)
		return 0, &MediaError{Reason: MediaFailurePolicy, Eligibility: eligibility}
	}
	variant, ok := selectedMediaVariant(clip.Variants)
	if !ok {
		return fail(MediaFailureInvalidReference, 0, nil)
	}
	callCtx, cancel := context.WithTimeout(ctx, mediaDownloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, variant.URL, nil)
	if err != nil {
		return fail(MediaFailureInvalidReference, 0, nil)
	}
	req.Header.Set("Accept", "video/mp4, application/octet-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		failure := mediaContextFailure(ctx, callCtx, err, MediaFailureTransport)
		return fail(failure.Reason, 0, failure.cause)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		reason := MediaFailureInvalidResponse
		switch resp.StatusCode {
		case http.StatusForbidden, http.StatusUnauthorized:
			reason = MediaFailureForbidden
		case http.StatusTooManyRequests:
			reason = MediaFailureRateLimited
		}
		return fail(reason, resp.StatusCode, nil)
	}
	contentType, _, contentErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if contentErr != nil || (contentType != "video/mp4" && contentType != "application/octet-stream") || resp.ContentLength == 0 {
		return fail(MediaFailureInvalidResponse, resp.StatusCode, nil)
	}
	if resp.ContentLength > mediaDownloadMaxBytes {
		return fail(MediaFailureTooLarge, resp.StatusCode, nil)
	}
	limited := &mediaLimitWriter{writer: w, remaining: mediaDownloadMaxBytes}
	written, err = io.Copy(limited, io.LimitReader(resp.Body, mediaDownloadMaxBytes+1))
	if err != nil {
		if errors.Is(err, errMediaTooLarge) {
			return fail(MediaFailureTooLarge, resp.StatusCode, nil)
		}
		failure := mediaContextFailure(ctx, callCtx, err, MediaFailureStream)
		return fail(failure.Reason, resp.StatusCode, failure.cause)
	}
	if written == 0 || (resp.ContentLength > 0 && written != resp.ContentLength) {
		return fail(MediaFailureInvalidResponse, resp.StatusCode, nil)
	}
	return written, nil
}

// selectedMediaVariant accepts only observed CDN MP4 paths, not arbitrary source links.
func selectedMediaVariant(variants []MediaVariant) (MediaVariant, bool) {
	for _, label := range []string{"HD", "full", "default"} {
		for _, variant := range variants {
			u, ok := mediaURL(variant.URL)
			if variant.Label == label && ok && u.Host == "espnmedia-cdn.akamaized.net" &&
				strings.HasPrefix(u.Path, "/espn/media/") && strings.HasSuffix(u.Path, ".mp4") {
				return variant, true
			}
		}
	}
	return MediaVariant{}, false
}

// classifyMediaMetadata converts safe schedule failures into the media taxonomy.
func classifyMediaMetadata(ctx context.Context, err error) *MediaError {
	failure := mediaContextFailure(ctx, ctx, err, MediaFailureTransport)
	if failure.cause != nil {
		return failure
	}
	var source *ScheduleError
	if !errors.As(err, &source) {
		return &MediaError{Reason: MediaFailureTransport}
	}
	reason := MediaFailureInvalidResponse
	switch source.Reason {
	case ScheduleInventory:
		reason = MediaFailureNotAvailable
	case ScheduleTransport:
		reason = MediaFailureTransport
	case ScheduleAccess:
		reason = MediaFailureForbidden
	case ScheduleRateLimited:
		reason = MediaFailureRateLimited
	}
	return &MediaError{Reason: reason, HTTPStatus: source.HTTPStatus}
}

// mediaContextFailure keeps only standard context identities, never raw transport errors.
func mediaContextFailure(ctx, callCtx context.Context, err error, fallback MediaFailure) *MediaError {
	cause := scheduleCancellation(ctx, callCtx, err)
	if errors.Is(cause, context.DeadlineExceeded) {
		return &MediaError{Reason: MediaFailureTimeout, cause: cause}
	}
	return &MediaError{Reason: fallback, cause: cause}
}

var errMediaTooLarge = errors.New("espn: media byte limit exceeded")

// mediaLimitWriter prevents an unknown-length response writing past the byte ceiling.
type mediaLimitWriter struct {
	writer    io.Writer
	remaining int64
}

// Write caps bytes given to the destination even when the server omitted Content-Length.
func (w *mediaLimitWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		n, err := w.writer.Write(p[:int(w.remaining)])
		w.remaining -= int64(n)
		if err != nil {
			return n, err
		}
		return n, errMediaTooLarge
	}
	n, err := w.writer.Write(p)
	w.remaining -= int64(n)
	return n, err
}
