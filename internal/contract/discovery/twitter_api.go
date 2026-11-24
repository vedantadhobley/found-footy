// API-search receipts keep paid page ownership and retry budgets durable without storing delivery URLs.
package discovery

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// TwitterAPISearchVersion identifies the independently recoverable X API lane.
	TwitterAPISearchVersion = 1
	// TwitterAPICursorLimit bounds opaque provider state in Postgres and Temporal.
	TwitterAPICursorLimit = 8192
)

var twitterIDPattern = regexp.MustCompile(`^[1-9][0-9]{17,21}$`)
var twitterAccountPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// TwitterTweetID recognizes platform identity across historical author/domain URLs.
func TwitterTweetID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	switch strings.ToLower(u.Host) {
	case "x.com", "www.x.com", "twitter.com", "www.twitter.com", "mobile.twitter.com":
	default:
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 3 || parts[1] != "status" || !twitterIDPattern.MatchString(parts[2]) {
		return ""
	}
	return parts[2]
}

// TwitterTweetURL is the one API candidate identity used by existing uniqueness checks.
func TwitterTweetURL(id string) string {
	if !twitterIDPattern.MatchString(id) {
		return ""
	}
	return "https://x.com/i/status/" + id
}

// TwitterAPISearchPolicy pins bounds across failed execution replacement.
type TwitterAPISearchPolicy struct {
	MaxAttempts            int           `json:"max_attempts"`
	MaxUnavailableAttempts int           `json:"max_unavailable_attempts"`
	AttemptSpacing         time.Duration `json:"attempt_spacing"`
	MaxPages               int           `json:"max_pages"`
	// MaxPageAttempts bounds a fast retry burst. Exhaustion abandons only the
	// partial scan so normal cadence can observe a fresh Latest head; cumulative
	// request and unavailable budgets never reset.
	MaxPageAttempts int           `json:"max_page_attempts"`
	RequestTimeout  time.Duration `json:"request_timeout"`
	RequestInterval time.Duration `json:"request_interval"`
	// MaxDuration preserves a finite discovery lifetime when shared quota
	// deferrals themselves consume no provider-attempt budget.
	MaxDuration time.Duration `json:"max_duration,omitempty"`
}

// Validate rejects unsafe or accidentally unbounded policy snapshots.
func (p TwitterAPISearchPolicy) Validate() error {
	if p.MaxAttempts < 1 || p.MaxAttempts > 100 || p.MaxUnavailableAttempts < 1 || p.MaxUnavailableAttempts > 100 ||
		p.AttemptSpacing <= 0 || p.MaxPages < 1 || p.MaxPages > 10 || p.MaxPageAttempts < 1 || p.MaxPageAttempts > 3 ||
		p.RequestTimeout <= 0 || p.RequestTimeout > time.Minute || p.RequestInterval <= 0 || p.MaxDuration < 0 {
		return fmt.Errorf("invalid Twitter API search policy")
	}
	return nil
}

// TwitterAPIPageReceipt retains sanitized results before activity completion.
// Candidates contain platform pages and text, never expiring MP4 locators.
type TwitterAPIPageReceipt struct {
	Candidates    []CandidateEvidence `json:"candidates"`
	VideoTweetIDs []string            `json:"video_tweet_ids"`
	TweetsParsed  int                 `json:"tweets_parsed"`
	HasNextPage   bool                `json:"has_next_page"`
	NextCursor    string              `json:"next_cursor,omitempty"`
	ReachedFloor  bool                `json:"reached_floor"`
	Unordered     bool                `json:"unordered"`
	ReceivedAt    time.Time           `json:"received_at"`
}

// TwitterAPISearchState fences execution owners and carries a single pending page.
// Revision never resets. Acknowledgement advances pagination; an exhausted
// unavailable burst may abandon its partial cursor without completing a scan.
type TwitterAPISearchState struct {
	Version                  int                    `json:"version"`
	Revision                 int64                  `json:"revision"`
	OwnerRunID               string                 `json:"owner_run_id"`
	AccountID                string                 `json:"account_id"`
	Query                    string                 `json:"query"`
	QueryType                string                 `json:"query_type"`
	EarliestTweetAt          time.Time              `json:"earliest_tweet_at"`
	DeadlineAt               time.Time              `json:"deadline_at,omitempty"`
	Policy                   TwitterAPISearchPolicy `json:"policy"`
	CompletedAttempts        int                    `json:"completed_attempts"`
	UnavailableAttempts      int                    `json:"unavailable_attempts"`
	PagesCompleted           int                    `json:"pages_completed"`
	PageAttempts             int                    `json:"page_attempts"`
	RequestsMade             int                    `json:"requests_made"`
	MaxRequests              int                    `json:"max_requests"`
	Cursor                   string                 `json:"cursor,omitempty"`
	SeenCursors              []string               `json:"seen_cursors,omitempty"`
	AllowSeenStop            bool                   `json:"allow_seen_stop"`
	NextRequestAt            time.Time              `json:"next_request_at,omitempty"`
	RequestInFlight          bool                   `json:"request_in_flight"`
	LastRequestRevision      int64                  `json:"last_request_revision"`
	LastAcknowledgedRevision int64                  `json:"last_acknowledged_revision"`
	LastErrorClass           string                 `json:"last_error_class,omitempty"`
	Stopped                  bool                   `json:"stopped"`
	Receipt                  *TwitterAPIPageReceipt `json:"receipt,omitempty"`
}

// YieldUnavailablePage returns a deterministic workflow-owned retry delay.
// Within a burst it retains pagination; exhaustion abandons only that partial
// scan so the next cadence can observe fresh Latest results. A committed page
// receipt must be processed instead and makes this transition a complete no-op.
// Failure backoff starts at one second independently of healthy account pacing;
// increasing paid throughput must not turn failures into millisecond retry bursts.
// The caller owns failure counters, in-flight status, timestamps and revisions.
func (s *TwitterAPISearchState) YieldUnavailablePage() time.Duration {
	if s.Receipt != nil {
		return 0
	}
	s.AllowSeenStop = false
	if s.PageAttempts >= s.Policy.MaxPageAttempts {
		s.PageAttempts = 0
		s.Cursor = ""
		s.SeenCursors = nil
		s.PagesCompleted = 0
		return s.Policy.AttemptSpacing
	}
	delay := min(time.Second, s.Policy.AttemptSpacing)
	for attempt := 1; attempt < s.PageAttempts && delay < s.Policy.AttemptSpacing; attempt++ {
		if delay >= s.Policy.AttemptSpacing-delay {
			delay = s.Policy.AttemptSpacing
		} else {
			delay *= 2
		}
	}
	return delay
}

// Validate checks durable shape without including queries, cursors or key fingerprints in errors.
func (s TwitterAPISearchState) Validate() error {
	if s.Version != TwitterAPISearchVersion || s.Revision < 1 || s.OwnerRunID == "" || len(s.OwnerRunID) > 128 ||
		!twitterAccountPattern.MatchString(s.AccountID) || s.Query == "" || len(s.Query) > 512 || s.QueryType != "Latest" ||
		s.EarliestTweetAt.IsZero() || s.CompletedAttempts < 0 || s.UnavailableAttempts < 0 ||
		s.PagesCompleted < 0 || s.PagesCompleted > s.Policy.MaxPages || s.PageAttempts < 0 || s.PageAttempts > s.Policy.MaxPageAttempts ||
		s.RequestsMade < 0 || s.MaxRequests < 1 || s.RequestsMade > s.MaxRequests ||
		len(s.Cursor) > TwitterAPICursorLimit || len(s.SeenCursors) > s.Policy.MaxPages ||
		s.LastRequestRevision < 0 || s.LastRequestRevision > s.Revision ||
		s.LastAcknowledgedRevision < 0 || s.LastAcknowledgedRevision > s.Revision {
		return fmt.Errorf("invalid durable Twitter API search state")
	}
	if err := s.Policy.Validate(); err != nil {
		return err
	}
	for _, cursor := range s.SeenCursors {
		if len(cursor) > TwitterAPICursorLimit {
			return fmt.Errorf("invalid durable Twitter API cursor history")
		}
	}
	if s.Receipt != nil {
		r := s.Receipt
		if s.RequestInFlight || r.ReceivedAt.IsZero() || r.TweetsParsed < 0 || r.TweetsParsed > 100 ||
			len(r.Candidates) > 100 || len(r.VideoTweetIDs) > 100 || len(r.NextCursor) > TwitterAPICursorLimit ||
			(r.HasNextPage && r.NextCursor == "") {
			return fmt.Errorf("invalid durable Twitter API page receipt")
		}
		for _, id := range r.VideoTweetIDs {
			if !twitterIDPattern.MatchString(id) {
				return fmt.Errorf("invalid durable Twitter API tweet identity")
			}
		}
		for _, candidate := range r.Candidates {
			id := TwitterTweetID(candidate.TweetURL)
			if id == "" || candidate.TweetURL != TwitterTweetURL(id) || candidate.VideoPageURL != candidate.TweetURL || candidate.Reference != nil || len(candidate.TweetText) > 16384 || candidate.Query != s.Query || candidate.SearchAttempt != s.CompletedAttempts+1 {
				return fmt.Errorf("invalid durable Twitter API candidate")
			}
		}
	}
	return nil
}
