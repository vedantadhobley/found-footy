// Reader HTTP and discovery boundaries reconstruct trusted endpoints and discard source secrets and error bodies.
package espn

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var readerLeaguePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,15}(?:\.[a-z0-9_]{1,32}){1,3}$`)
var readerMatchPattern = regexp.MustCompile(`^[1-9][0-9]{0,11}$`)
var readerHostPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,120}\.fastcast\.semfs\.engsvc\.go\.com$`)

// Validate checks the fixed topic-routing contract before an owner claims a durable reader session.
func (topic ReaderTopic) Validate() error {
	_, err := readerTopicName(topic)
	return err
}

// readerTopicName validates source routing identifiers without permitting URL/path injection.
func readerTopicName(topic ReaderTopic) (string, error) {
	if len(topic.League) > 64 || !readerLeaguePattern.MatchString(topic.League) || !readerMatchPattern.MatchString(string(topic.MatchID)) {
		return "", &ReaderError{Reason: FailureProtocol}
	}
	return "gp-soccer-" + topic.League + "-" + string(topic.MatchID), nil
}

// readerCheckpointURL constructs only the reviewed HTTPS topic/checkpoint path.
func readerCheckpointURL(topic string, version int64) string {
	return readerCheckpointBase + topic + "/message/" + strconv.FormatInt(version, 10) + "/checkpoint"
}

// readerDiscoveryEndpoint permits one fixed suffix/port/path and URL-escapes the transient token.
func readerDiscoveryEndpoint(raw []byte) (string, error) {
	var d struct {
		IP         string `json:"ip"`
		Token      string `json:"token"`
		SecurePort int    `json:"securePort"`
	}
	if !uniqueJSON(raw) || !utf8.Valid(raw) || json.Unmarshal(raw, &d) != nil || !readerHostPattern.MatchString(d.IP) || d.SecurePort != 9573 || len(d.Token) == 0 || len(d.Token) > 1024 || strings.ContainsFunc(d.Token, unicode.IsControl) {
		return "", &ReaderError{Reason: FailureProtocol}
	}
	u := url.URL{Scheme: "wss", Host: d.IP + ":9573", Path: "/FastcastService/pubsub/profiles/12000"}
	q := url.Values{}
	q.Set("TrafficManager-Token", d.Token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// readerStatusError classifies status without consuming or retaining upstream bodies.
func readerStatusError(status int, retry string) *ReaderError {
	kind := FailureHTTP
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		kind = FailureAccess
	}
	if status == http.StatusTooManyRequests {
		kind = FailureRateLimited
	}
	return &ReaderError{Reason: kind, HTTPStatus: status, RetryAfter: readerRetryAfter(retry, time.Now())}
}

// readerRetryAfter preserves positive bounded-duration hints without retaining raw headers.
func readerRetryAfter(value string, now time.Time) time.Duration {
	if len(value) > 128 {
		return 0
	}
	value = strings.TrimSpace(value)
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 && seconds <= int64((time.Duration(1<<63-1))/time.Second) {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil && at.After(now) {
		return at.Sub(now)
	}
	return 0
}

// readHTTP bounds every GET, refuses redirects and never exposes arbitrary response bytes in diagnostics.
func (r *Reader) readHTTP(ctx context.Context, endpoint, stage string, limit int) ([]byte, error) {
	started := time.Now()
	outcome := "success"
	defer func() {
		r.ins.httpDuration.WithLabelValues(stage, outcome).Observe(time.Since(started).Seconds())
		r.ins.httpRequests.WithLabelValues(stage, outcome).Inc()
	}()
	callCtx, cancel := context.WithTimeout(ctx, readerHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		outcome = "protocol"
		return nil, &ReaderError{Reason: FailureProtocol}
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.http.Do(req)
	if err != nil {
		outcome = "transport"
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, &ReaderError{Reason: FailureTransport}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		failure := readerStatusError(resp.StatusCode, resp.Header.Get("Retry-After"))
		outcome = string(failure.Reason)
		return nil, failure
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit+1)))
	if err != nil {
		outcome = "transport"
		return nil, &ReaderError{Reason: FailureTransport}
	}
	if len(raw) > limit || !utf8.Valid(raw) || !uniqueJSON(raw) {
		outcome = "document"
		return nil, &ReaderError{Reason: FailureDocument}
	}
	if _, err := asObject(raw); err != nil {
		outcome = "document"
		return nil, &ReaderError{Reason: FailureDocument}
	}
	return raw, nil
}
