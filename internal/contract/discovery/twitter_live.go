// Frozen live-search windows bound repeat retrieval while keeping paid-page recovery independent of clip processing.
package discovery

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// TwitterLiveSearchVersion selects the new source protocol without changing retained v1 histories.
const TwitterLiveSearchVersion = 2

// TwitterLiveWindowStatus distinguishes exhausted enumeration from work that never completed.
type TwitterLiveWindowStatus string

const (
	TwitterLiveWindowPending    TwitterLiveWindowStatus = "pending"
	TwitterLiveWindowEnumerated TwitterLiveWindowStatus = "enumerated"
	TwitterLiveWindowCapped     TwitterLiveWindowStatus = "capped"
	TwitterLiveWindowMissed     TwitterLiveWindowStatus = "missed"
	TwitterLiveWindowInvalid    TwitterLiveWindowStatus = "invalid"
	TwitterLiveWindowUnresolved TwitterLiveWindowStatus = "unresolved"
)

// TwitterLivePolicy pins wall-clock collection and finite allowances independently of usable-scan counters.
type TwitterLivePolicy struct {
	// Absent in retained TwitterAPI.io policies; cursors and paid receipts never move between vendors.
	Provider               TwitterProvider `json:"provider,omitempty"`
	Cadence                time.Duration   `json:"cadence"`
	CollectionDuration     time.Duration   `json:"collection_duration"`
	Overlap                time.Duration   `json:"overlap"`
	CatchupDelay           time.Duration   `json:"catchup_delay"`
	Grace                  time.Duration   `json:"grace"`
	RequestTimeout         time.Duration   `json:"request_timeout"`
	RequestInterval        time.Duration   `json:"request_interval"`
	MaxRequests            int             `json:"max_requests"`
	MaxUnavailableAttempts int             `json:"max_unavailable_attempts"`
	MaxPages               int             `json:"max_pages"`
	MaxPageAttempts        int             `json:"max_page_attempts"`
	// Absent in retained fixed-cadence policies; explicit offsets never inherit process defaults.
	ScheduleMinutes []int         `json:"schedule_minutes,omitempty"`
	RetryCooldown   time.Duration `json:"retry_cooldown,omitempty"`
	// Absent in older policies: only newly opted-in searches can shorten the final revisit.
	GuardedFinalCutoff bool `json:"guarded_final_cutoff,omitempty"`
	// Keep the prior two-minute rule for already-pinned guarded operations.
	ESPNFinalCutoff bool `json:"espn_final_cutoff,omitempty"`
}

// DefaultTwitterLivePolicy keeps the accepted collection horizon separate from account pacing.
func DefaultTwitterLivePolicy(interval, timeout time.Duration) TwitterLivePolicy {
	return TwitterLivePolicy{
		Cadence: time.Minute, CollectionDuration: 15 * time.Minute, Overlap: time.Minute,
		CatchupDelay: 3 * time.Minute, Grace: 2 * time.Minute, RequestTimeout: timeout,
		RequestInterval: interval, MaxRequests: 165, MaxUnavailableAttempts: 15,
		MaxPages: 10, MaxPageAttempts: 3,
	}
}

// Validate rejects unbounded or subsecond query geometry before any paid send.
func (p TwitterLivePolicy) Validate() error {
	if !p.Provider.Valid() {
		return fmt.Errorf("invalid Twitter live-search provider")
	}
	if p.ESPNFinalCutoff && !p.GuardedFinalCutoff {
		return fmt.Errorf("ESPN final cutoff requires guarded Twitter coverage")
	}
	if p.GuardedFinalCutoff && !p.SupportsGuardedFinalCutoff() {
		return fmt.Errorf("guarded Twitter final cutoff requires the measured schedule")
	}
	if p.Overlap < 0 || p.Overlap > 3*time.Minute || p.Overlap%time.Second != 0 ||
		p.Grace < time.Second || p.Grace > 5*time.Minute || p.Grace%time.Second != 0 ||
		p.RequestTimeout <= 0 || p.RequestTimeout > time.Minute || p.RequestInterval <= 0 ||
		p.MaxRequests < 1 || p.MaxRequests > 165 || p.MaxUnavailableAttempts < 1 || p.MaxUnavailableAttempts > 15 ||
		p.MaxPages < 1 || p.MaxPages > 10 || p.MaxPageAttempts < 1 || p.MaxPageAttempts > 3 {
		return fmt.Errorf("invalid Twitter live-search policy")
	}
	if p.ScheduleMinutes != nil {
		if err := ValidateTwitterLiveSchedule(p.ScheduleMinutes); err != nil {
			return err
		}
		// Fail closed in older readers, which ignore unknown JSON fields.
		if p.Cadence != 0 || p.CollectionDuration != 0 || p.CatchupDelay != 0 ||
			p.RetryCooldown < time.Second || p.RetryCooldown > time.Minute || p.RetryCooldown%time.Second != 0 {
			return fmt.Errorf("invalid scheduled Twitter live-search policy")
		}
		return nil
	}
	if p.RetryCooldown != 0 || p.Cadence < time.Second || p.Cadence > time.Minute || p.Cadence%time.Second != 0 ||
		p.CollectionDuration < 15*time.Minute || p.CollectionDuration > 30*time.Minute || p.CollectionDuration%p.Cadence != 0 ||
		p.CollectionDuration/p.Cadence+2 > 20 || p.CatchupDelay < p.Cadence || p.CatchupDelay > 5*time.Minute || p.CatchupDelay%time.Second != 0 {
		return fmt.Errorf("invalid fixed-cadence Twitter live-search policy")
	}
	return nil
}

// TwitterLiveWindow owns the exact query and cursor chain for one stable candidate ordinal.
type TwitterLiveWindow struct {
	Ordinal          int                     `json:"ordinal"`
	DueAt            time.Time               `json:"due_at"`
	Lower            time.Time               `json:"lower"`
	Upper            time.Time               `json:"upper"`
	Query            string                  `json:"query"`
	Catchup          bool                    `json:"catchup"`
	Status           TwitterLiveWindowStatus `json:"status"`
	Cursor           string                  `json:"cursor,omitempty"`
	SeenCursorHashes []string                `json:"seen_cursor_hashes,omitempty"`
	PagesCompleted   int                     `json:"pages_completed"`
	PageAttempts     int                     `json:"page_attempts"`
	RequestsMade     int                     `json:"requests_made"`
	ReturnedItems    int                     `json:"returned_items"`
	RetryAt          time.Time               `json:"retry_at,omitempty"`
}

// TwitterLiveTweetWitness preserves bounds evidence even for nonvideo or previously owned posts.
type TwitterLiveTweetWitness struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

// TwitterLivePageReceipt binds durable candidate ownership to one immutable window, never a current clock.
type TwitterLivePageReceipt struct {
	WindowOrdinal    int                       `json:"window_ordinal"`
	Page             TwitterAPIPageReceipt     `json:"page"`
	RawReturnedCount int                       `json:"raw_returned_count"`
	BoundsValid      bool                      `json:"bounds_valid"`
	Witnesses        []TwitterLiveTweetWitness `json:"witnesses,omitempty"`
}

// TwitterLiveSearchState keeps one outstanding receipt and a bounded fixed schedule in the existing source lane.
type TwitterLiveSearchState struct {
	Version                  int                     `json:"version"`
	Revision                 int64                   `json:"revision"`
	OwnerRunID               string                  `json:"owner_run_id"`
	AccountID                string                  `json:"account_id"`
	BaseQuery                string                  `json:"base_query"`
	QueryType                string                  `json:"query_type"`
	EarliestTweetAt          time.Time               `json:"earliest_tweet_at"`
	StartedAt                time.Time               `json:"started_at"`
	DeadlineAt               time.Time               `json:"deadline_at"`
	Policy                   TwitterLivePolicy       `json:"policy"`
	Windows                  []TwitterLiveWindow     `json:"windows"`
	ActiveOrdinal            int                     `json:"active_ordinal"`
	RequestsMade             int                     `json:"requests_made"`
	UnavailableAttempts      int                     `json:"unavailable_attempts"`
	ReturnedItems            int                     `json:"returned_items"`
	LastRequestRevision      int64                   `json:"last_request_revision"`
	LastAcknowledgedRevision int64                   `json:"last_acknowledged_revision"`
	LastAcknowledgedOrdinal  int                     `json:"last_acknowledged_ordinal"`
	RequestInFlight          bool                    `json:"request_in_flight"`
	LastErrorClass           string                  `json:"last_error_class,omitempty"`
	Stopped                  bool                    `json:"stopped"`
	FinalReason              string                  `json:"final_reason,omitempty"`
	Receipt                  *TwitterLivePageReceipt `json:"receipt,omitempty"`
}

// NewTwitterLiveSearch freezes scheduled ranges; the guarded final range can narrow once at first reservation.
func NewTwitterLiveSearch(account, query string, floor, started time.Time, policy TwitterLivePolicy) (TwitterLiveSearchState, error) {
	if err := policy.Validate(); err != nil {
		return TwitterLiveSearchState{}, err
	}
	started = started.UTC()
	floor = floor.UTC()
	if floor.IsZero() || started.IsZero() || !floor.Before(started.Truncate(time.Second)) || query == "" {
		return TwitterLiveSearchState{}, fmt.Errorf("invalid Twitter live-search initialization")
	}
	policy = policy.Clone()
	offsets := policy.searchOffsets()
	s := TwitterLiveSearchState{
		Version: TwitterLiveSearchVersion, Revision: 1, AccountID: account, BaseQuery: query, QueryType: "Latest",
		EarliestTweetAt: floor, StartedAt: started, DeadlineAt: started.Add(offsets[len(offsets)-1] + policy.Grace), Policy: policy,
	}
	for i, offset := range offsets {
		due := started.Add(offset)
		catchup := i == len(offsets)-1
		upper := due.Truncate(time.Second)
		lower := floor
		if i > 0 && !catchup {
			lower = started.Add(offsets[i-1]).Truncate(time.Second).Add(-policy.Overlap)
			if lower.Before(floor) {
				lower = floor
			}
		}
		// Flooring the lower bound includes its fractional second; intake still checks the original event floor.
		lower = lower.Truncate(time.Second)
		effective, err := TwitterLiveQuery(query, lower, upper)
		if err != nil {
			return TwitterLiveSearchState{}, err
		}
		s.Windows = append(s.Windows, TwitterLiveWindow{Ordinal: i + 1, DueAt: due, Lower: lower, Upper: upper, Query: effective, Catchup: catchup, Status: TwitterLiveWindowPending})
	}
	return s, nil
}

// TwitterLiveQuery uses provider-supported Unix seconds and rejects truncation or competing bounds.
func TwitterLiveQuery(base string, lower, upper time.Time) (string, error) {
	for _, term := range strings.Fields(strings.ToLower(base)) {
		if strings.HasPrefix(term, "since_time:") || strings.HasPrefix(term, "until_time:") || strings.HasPrefix(term, "since_id:") {
			return "", fmt.Errorf("twitter live-search base query already has bounds")
		}
	}
	if base == "" || lower.IsZero() || upper.IsZero() || !lower.Before(upper) || lower.Nanosecond() != 0 || upper.Nanosecond() != 0 {
		return "", fmt.Errorf("invalid Twitter live-search query bounds")
	}
	query := base + " since_time:" + strconv.FormatInt(lower.Unix(), 10) + " until_time:" + strconv.FormatInt(upper.Unix(), 10)
	if len(query) > 512 {
		return "", fmt.Errorf("twitter live-search bounded query exceeds limit")
	}
	return query, nil
}

// TwitterLiveCursorHash bounds cursor-loop witnesses without retaining every opaque provider token.
func TwitterLiveCursorHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ActiveWindow returns only the selected stable ordinal; no cursor can migrate to another query.
func (s *TwitterLiveSearchState) ActiveWindow() *TwitterLiveWindow {
	if s.ActiveOrdinal < 1 || s.ActiveOrdinal > len(s.Windows) {
		return nil
	}
	return &s.Windows[s.ActiveOrdinal-1]
}

// SameTwitterLiveImmutable compares exact pinned geometry, including the final range chosen for pagination.
func SameTwitterLiveImmutable(current, next TwitterLiveSearchState) bool {
	return sameTwitterLiveGeometry(current, next, false)
}

// sameTwitterLiveGeometry checks all immutable fields, resolving the final range only on its first reservation.
func sameTwitterLiveGeometry(current, next TwitterLiveSearchState, reserveFinal bool) bool {
	if current.Version != next.Version || current.AccountID != next.AccountID || current.BaseQuery != next.BaseQuery ||
		current.QueryType != next.QueryType || !current.EarliestTweetAt.Equal(next.EarliestTweetAt) ||
		!current.StartedAt.Equal(next.StartedAt) || !current.DeadlineAt.Equal(next.DeadlineAt) ||
		!current.Policy.Equal(next.Policy) || len(current.Windows) != len(next.Windows) {
		return false
	}
	for i, a := range current.Windows {
		b := next.Windows[i]
		if reserveFinal && i == len(current.Windows)-1 && a.RequestsMade == 0 {
			if err := current.resolveFinalRange(&a, b.Lower.Equal(current.espnFinalLower())); err != nil {
				return false
			}
		}
		if a.Ordinal != b.Ordinal || a.Catchup != b.Catchup || a.Query != b.Query || !a.Lower.Equal(b.Lower) || !a.Upper.Equal(b.Upper) || !a.DueAt.Equal(b.DueAt) {
			return false
		}
	}
	return true
}

// MonotonicTwitterLiveState prevents refunded budgets, rewritten receipts and revived terminal windows.
func MonotonicTwitterLiveState(current, next TwitterLiveSearchState) bool {
	reserved := next.RequestsMade == current.RequestsMade+1
	if !sameTwitterLiveGeometry(current, next, reserved && next.ActiveOrdinal == len(current.Windows)) ||
		next.RequestsMade < current.RequestsMade || next.RequestsMade > current.RequestsMade+1 ||
		next.UnavailableAttempts < current.UnavailableAttempts || next.UnavailableAttempts > current.UnavailableAttempts+1 ||
		next.ReturnedItems < current.ReturnedItems || next.LastRequestRevision < current.LastRequestRevision ||
		next.LastAcknowledgedRevision < current.LastAcknowledgedRevision ||
		(current.Stopped && (!next.Stopped || next.FinalReason != current.FinalReason)) {
		return false
	}
	acknowledged := current.Receipt != nil && next.Receipt == nil
	if reserved != (!current.RequestInFlight && next.RequestInFlight) ||
		(reserved && (current.Receipt != nil || next.LastRequestRevision != current.Revision)) ||
		(current.RequestInFlight && next.ActiveOrdinal != current.ActiveOrdinal) ||
		(next.UnavailableAttempts > current.UnavailableAttempts && (!current.RequestInFlight || next.RequestInFlight)) ||
		(current.Receipt == nil && next.Receipt != nil && (!current.RequestInFlight || next.RequestInFlight || next.ActiveOrdinal != current.ActiveOrdinal)) ||
		(!acknowledged && (next.LastAcknowledgedRevision != current.LastAcknowledgedRevision || next.LastAcknowledgedOrdinal != current.LastAcknowledgedOrdinal)) {
		return false
	}
	if current.Receipt != nil && next.Receipt != nil && !reflect.DeepEqual(current.Receipt, next.Receipt) {
		return false
	}
	if acknowledged && (next.LastAcknowledgedRevision != current.Revision || next.LastAcknowledgedOrdinal != current.Receipt.WindowOrdinal) {
		return false
	}
	returned := current.ReturnedItems
	if acknowledged {
		returned += current.Receipt.RawReturnedCount
	}
	if next.ReturnedItems != returned {
		return false
	}
	for i, a := range current.Windows {
		b := next.Windows[i]
		activeReservation := reserved && next.ActiveOrdinal == a.Ordinal
		activeAck := acknowledged && current.Receipt.WindowOrdinal == a.Ordinal
		if b.RequestsMade < a.RequestsMade || b.RequestsMade > a.RequestsMade+1 || b.PagesCompleted < a.PagesCompleted ||
			b.PagesCompleted > a.PagesCompleted+1 || b.ReturnedItems < a.ReturnedItems ||
			(a.Status != TwitterLiveWindowPending && b.Status != a.Status) ||
			(b.RequestsMade == a.RequestsMade+1) != activeReservation ||
			(b.PagesCompleted == a.PagesCompleted+1) != activeAck ||
			(b.Cursor != a.Cursor && !activeAck) {
			return false
		}
		items := a.ReturnedItems
		if activeAck {
			items += current.Receipt.RawReturnedCount
		}
		if b.ReturnedItems != items {
			return false
		}
		if len(b.SeenCursorHashes) < len(a.SeenCursorHashes) || len(b.SeenCursorHashes) > len(a.SeenCursorHashes)+1 {
			return false
		}
		for j, hash := range a.SeenCursorHashes {
			if b.SeenCursorHashes[j] != hash {
				return false
			}
		}
		if len(b.SeenCursorHashes) > len(a.SeenCursorHashes) && (!activeAck || b.SeenCursorHashes[len(a.SeenCursorHashes)] != TwitterLiveCursorHash(a.Cursor)) {
			return false
		}
	}
	return true
}
