// Stable page results and bounded failures exclude signed media locators and provider bodies.
package twitterapi

import (
	"fmt"
	"time"
)

// Tweet retains nonvideo posts too: missing video metadata does not prove that
// an API page is empty or that discovery reached its fixed time boundary.
type Tweet struct {
	ID              string
	Text            string
	CreatedAt       time.Time
	HasVideo        bool
	DurationSeconds float64
	MP4             string
	bitrate         int64
}

// Page contains one complete provider response, never an accumulated scan.
type Page struct {
	Tweets      []Tweet
	HasNextPage bool
	NextCursor  string
	// RawReturnedCount preserves billed inventory before repeated IDs merge.
	RawReturnedCount int
}

// ErrorClass is deliberately bounded for logs, metrics and durable retry policy.
type ErrorClass string

const (
	ClassInvalidRequest   ErrorClass = "invalid_request"
	ClassGone             ErrorClass = "endpoint_gone"
	ClassUnauthorized     ErrorClass = "unauthorized"
	ClassCreditsExhausted ErrorClass = "credits_exhausted"
	ClassRateLimited      ErrorClass = "rate_limited"
	ClassUpstream         ErrorClass = "upstream_error"
	ClassTransport        ErrorClass = "transport_error"
	ClassTimeout          ErrorClass = "timeout"
	ClassInvalidResponse  ErrorClass = "invalid_response"
	ClassBodyLimit        ErrorClass = "body_limit"
	ClassRedirect         ErrorClass = "redirect"
)

// APIError carries only reviewed classifications. It intentionally has no raw
// cause: net/http transport errors can contain the query and opaque cursor.
type APIError struct {
	Class      ErrorClass
	StatusCode int
	RetryAfter time.Duration
	Retryable  bool
}

// Error never renders provider-controlled text, credentials or request URLs.
func (e *APIError) Error() string {
	return fmt.Sprintf("twitterapi search: class=%s status=%d", e.Class, e.StatusCode)
}
