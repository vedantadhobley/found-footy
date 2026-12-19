// Search vendors supply only wire encoding and decoding; HTTP safety and retry ownership are shared.
package twitterapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

const (
	apiOrigin        = "https://api.twitterapi.io"
	searchPath       = "/twitter/tweet/advanced_search"
	maxPageBodyBytes = 4 << 20
	maxCursorBytes   = 8 << 10
	maxQueryBytes    = 4 << 10
)

// Client has no mutable pagination or retry state. Its only credential-bearing
// destination is the fixed official HTTPS origin; redirects are never followed.
type Client struct {
	provider  discovery.TwitterProvider
	request   func(context.Context, string, string, string) (*http.Request, error)
	decode    func([]byte, string) (Page, error)
	http      *http.Client
	ins       *Instruments
	apiKey    string
	accountID string
	timeout   time.Duration
	now       func() time.Time
}

// NewClient validates local inputs without probing the provider or admitting
// paid work. Enablement and durable rate/spend policy belong to its caller.
func NewClient(cfg config.TwitterAPIConfig, ins *Instruments) (*Client, error) {
	provider := cfg.Provider.Effective()
	key, request, decode := cfg.APIKey, twitterAPIRequest, decodePage
	switch provider {
	case discovery.TwitterProviderIO:
	case discovery.TwitterProviderSocialData:
		key, request, decode = cfg.SocialDataKey, socialDataRequest, decodeSocialDataPage
	default:
		return nil, &APIError{Class: ClassInvalidRequest}
	}
	if ins == nil || ins.log == nil || ins.calls == nil || ins.callDuration == nil ||
		key == "" || len(key) > 4096 || strings.IndexFunc(key, unicode.IsSpace) >= 0 ||
		strings.IndexFunc(key, unicode.IsControl) >= 0 || cfg.RequestTimeout <= 0 {
		return nil, &APIError{Class: ClassInvalidRequest}
	}
	// Legacy gates were keyed by the bare credential. Never move those gates
	// or share their cooldowns with a vendor that happens to use the same key.
	scope := key
	if provider != discovery.TwitterProviderIO {
		scope = string(provider) + "\x00" + key
	}
	fingerprint := sha256.Sum256([]byte(scope))
	return &Client{
		provider: provider, request: request, decode: decode,
		http: &http.Client{CheckRedirect: refuseRedirect}, ins: ins,
		apiKey: key, accountID: hex.EncodeToString(fingerprint[:]),
		timeout: cfg.RequestTimeout, now: time.Now,
	}, nil
}

// refuseRedirect keeps the credential at the reviewed origin without opening
// a second request, even for same-origin or HTTPS-only redirects.
func refuseRedirect(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }

// AccountID returns a private credential-derived scope for the durable rate
// gate. It must never become a public identifier, log field or metric label.
func (c *Client) AccountID() string { return c.accountID }

// twitterAPIRequest preserves the original explicit empty first cursor and vendor header.
func twitterAPIRequest(ctx context.Context, key, query, cursor string) (*http.Request, error) {
	params := url.Values{"query": {query}, "queryType": {"Latest"}, "cursor": {cursor}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiOrigin+searchPath+"?"+params.Encode(), nil)
	if err != nil {
		return nil, &APIError{Class: ClassInvalidRequest}
	}
	req.Header.Set("X-API-Key", key)
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// SearchPage makes one explicit-Latest request and never returns raw transport errors.
func (c *Client) SearchPage(ctx context.Context, query, cursor string) (page Page, retErr error) {
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if strings.TrimSpace(query) == "" || len(query) > maxQueryBytes || !validCursor(cursor, true) {
		return Page{}, &APIError{Class: ClassInvalidRequest}
	}
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := c.request(callCtx, c.apiKey, query, cursor)
	if err != nil {
		return Page{}, &APIError{Class: ClassInvalidRequest}
	}
	started := c.now()
	status := 0
	defer func() {
		outcome := "success"
		var apiErr *APIError
		switch {
		case errors.As(retErr, &apiErr):
			outcome = string(apiErr.Class)
		case retErr != nil:
			outcome = "canceled"
		}
		c.ins.observe(ctx, c.provider, c.now().Sub(started), outcome, status)
	}()
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Page{}, ctx.Err()
		}
		if errors.Is(err, context.Canceled) {
			return Page{}, context.Canceled
		}
		class := ClassTransport
		if callCtx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			class = ClassTimeout
		}
		return Page{}, &APIError{Class: class, Retryable: true}
	}
	defer func() { _ = resp.Body.Close() }()
	status = resp.StatusCode
	if status < 200 || status >= 300 {
		return Page{}, responseError(status, parseRetryAfter(resp.Header.Get("Retry-After"), c.now()))
	}
	if resp.ContentLength > maxPageBodyBytes {
		return Page{}, &APIError{Class: ClassBodyLimit, StatusCode: status, Retryable: true}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBodyBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return Page{}, ctx.Err()
		}
		if errors.Is(err, context.Canceled) {
			return Page{}, context.Canceled
		}
		class := ClassTransport
		if callCtx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
			class = ClassTimeout
		}
		return Page{}, &APIError{Class: class, StatusCode: status, Retryable: true}
	}
	if len(body) > maxPageBodyBytes {
		return Page{}, &APIError{Class: ClassBodyLimit, StatusCode: status, Retryable: true}
	}
	page, err = c.decode(body, cursor)
	if err != nil {
		return Page{}, &APIError{Class: ClassInvalidResponse, StatusCode: status, Retryable: true}
	}
	return page, nil
}

// validCursor bounds opaque state without interpreting provider internals.
func validCursor(cursor string, allowEmpty bool) bool {
	return (allowEmpty || cursor != "") && len(cursor) <= maxCursorBytes &&
		strings.TrimSpace(cursor) == cursor && strings.IndexFunc(cursor, unicode.IsControl) < 0
}

// responseError maps only HTTP status, never provider body text, to policy.
func responseError(status int, retryAfter time.Duration) *APIError {
	err := &APIError{Class: ClassInvalidRequest, StatusCode: status, RetryAfter: retryAfter}
	switch {
	case status >= 300 && status < 400:
		err.Class = ClassRedirect
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		err.Class = ClassUnauthorized
	case status == http.StatusPaymentRequired:
		err.Class = ClassCreditsExhausted
	case status == http.StatusGone:
		err.Class = ClassGone
	case status == http.StatusTooManyRequests:
		err.Class, err.Retryable = ClassRateLimited, true
	case status == http.StatusRequestTimeout:
		err.Class, err.Retryable = ClassTimeout, true
	case status >= 500:
		err.Class, err.Retryable = ClassUpstream, true
	}
	return err
}

// parseRetryAfter preserves every representable provider hold. Invalid,
// negative and overflowing values remain unknown instead of shortening a
// valid long hold to the caller's local retry-wait ceiling.
func parseRetryAfter(raw string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil {
		if seconds <= 0 || seconds > math.MaxInt64/int64(time.Second) {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(raw); err == nil {
		hold := date.Sub(now)
		if hold <= 0 || !now.Add(hold).Equal(date) {
			return 0
		}
		return hold
	}
	return 0
}
