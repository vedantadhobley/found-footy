// Package twittersearch owns the stable wire contract between the browser
// service, its HTTP client, and discovery activities.
package twittersearch

import "github.com/vedantadhobley/found-footy/internal/contract/discovery"

// ResultState classifies whether a browser search produced a usable
// observation, independently of the candidates it extracted before a failure.
// Keep this set bounded: values are also Prometheus labels.
type ResultState string

const (
	ResultRendered       ResultState = "rendered"
	ResultExplicitEmpty  ResultState = "explicit_empty"
	ResultLogin          ResultState = "login"
	ResultUpstreamError  ResultState = "upstream_error"
	ResultUnknownTimeout ResultState = "unknown_timeout"
)

// Usable reports whether this state may consume one logical discovery search.
func (s ResultState) Usable() bool {
	return s == ResultRendered || s == ResultExplicitEmpty
}

// Known reports whether the state belongs to the bounded wire/metric enum.
func (s ResultState) Known() bool {
	switch s {
	case ResultRendered, ResultExplicitEmpty, ResultLogin, ResultUpstreamError, ResultUnknownTimeout:
		return true
	default:
		return false
	}
}

// SearchEvidence is the bounded, secret-free browser and upstream evidence
// retained for one search. It deliberately excludes response bodies, request
// headers, cookies, and authorization data.
type SearchEvidence struct {
	// AccountStopped also covers a sibling's refusal without fabricating an HTTP status.
	AccountStopped  bool   `json:"account_stopped,omitempty"`
	FinalURL        string `json:"final_url,omitempty"`
	PageTitle       string `json:"page_title,omitempty"`
	AppShell        bool   `json:"app_shell"`
	EmptyState      bool   `json:"empty_state"`
	ErrorState      bool   `json:"error_state"`
	TimelineSeen    bool   `json:"timeline_seen"`
	TimelineStatus  int    `json:"timeline_status,omitempty"`
	TimelineFailure string `json:"timeline_failure,omitempty"`
	RateLimitLimit  string `json:"rate_limit_limit,omitempty"`
	RateLimitRemain string `json:"rate_limit_remaining,omitempty"`
	RateLimitReset  string `json:"rate_limit_reset,omitempty"`
	// Timeline is passive per-request evidence. Nil means an older producer,
	// not proof that the scan sent zero timeline requests.
	Timeline *TimelineAccounting `json:"timeline,omitempty"`
}

// RefusesAccount separates provider restrictions from ordinary outages.
func RefusesAccount(status int) bool {
	return status == 401 || status == 403 || status == 429
}

// VideoRef is one tweet carrying a video that passed browser extraction.
type VideoRef struct {
	TweetURL        string                  `json:"tweet_url"`
	TweetText       string                  `json:"tweet_text"`
	VideoPageURL    string                  `json:"video_page_url"`
	DurationSeconds float64                 `json:"duration_seconds"`
	Username        string                  `json:"username,omitempty"`
	AgeMinutes      float64                 `json:"age_minutes,omitempty"`
	Media           *discovery.BrowserMedia `json:"media,omitempty"`
}

// SearchRequest is the JSON body of POST /search.
type SearchRequest struct {
	// RequireEventTarget is a local transport constraint, not part of the browser wire protocol.
	RequireEventTarget bool     `json:"-"`
	Query              string   `json:"query"`
	ExcludeURLs        []string `json:"exclude_urls,omitempty"`
	// RecheckURLs are already excluded, but an exact repeat can supply a file.
	RecheckURLs      []string      `json:"recheck_urls,omitempty"`
	AllowSharedMedia bool          `json:"allow_shared_media,omitempty"`
	MaxAgeMinutes    int           `json:"max_age_minutes,omitempty"`
	Window           *SearchWindow `json:"window,omitempty"`
}

// SearchResponse is returned for every browser page result, including an
// unavailable page. Videos may contain partial candidates even when ResultState
// is unavailable. HTTP/transport failures still use SearchErrorBody.
type SearchResponse struct {
	Status          string            `json:"status"`
	ResultState     ResultState       `json:"result_state,omitempty"`
	Evidence        SearchEvidence    `json:"evidence"`
	Videos          []VideoRef        `json:"videos"`
	Count           int               `json:"count"`
	Query           string            `json:"query,omitempty"`
	StopReason      string            `json:"stop_reason,omitempty"`
	Scrolls         int               `json:"scrolls,omitempty"`
	InitialArticles int               `json:"initial_articles,omitempty"`
	TweetsParsed    int               `json:"tweets_parsed,omitempty"`
	VideoTweets     int               `json:"video_tweets,omitempty"`
	Elapsed         string            `json:"elapsed,omitempty"`
	Media           *MediaDiagnostics `json:"media,omitempty"`
	Window          *SearchWindow     `json:"window,omitempty"`
}

// MediaDiagnostics survives event-browser cleanup via the worker's search log.
// Rechecks count sightings, not new candidates or additional requests.
type MediaDiagnostics struct {
	Outcomes       map[string]int `json:"outcomes"`
	PreservedRoots int            `json:"preserved_roots"`
	Rechecked      int            `json:"rechecked"`
	Resolved       int            `json:"resolved"`
}

// SearchErrorBody is the structured non-2xx response. ResultState is present
// when the service observed a classified page state such as a login redirect.
type SearchErrorBody struct {
	Status      string         `json:"status"`
	ErrorClass  string         `json:"error_class"`
	Message     string         `json:"message"`
	ReauthURL   string         `json:"reauth_url,omitempty"`
	ResultState ResultState    `json:"result_state,omitempty"`
	Evidence    SearchEvidence `json:"evidence"`
}
