// Live-search transitions prioritize fresh ranges without refunding paid work or certifying unfinished coverage.
package discovery

import (
	"fmt"
	"slices"
	"time"
)

// Clone isolates slice-backed checkpoints before a caller mutates the proposed next revision.
func (s TwitterLiveSearchState) Clone() TwitterLiveSearchState {
	next := s
	next.Policy = s.Policy.Clone()
	next.Windows = slices.Clone(s.Windows)
	for i := range next.Windows {
		next.Windows[i].SeenCursorHashes = slices.Clone(s.Windows[i].SeenCursorHashes)
	}
	if s.Receipt != nil {
		r := *s.Receipt
		r.Witnesses = slices.Clone(s.Receipt.Witnesses)
		r.Page.VideoTweetIDs = slices.Clone(s.Receipt.Page.VideoTweetIDs)
		r.Page.Candidates = slices.Clone(s.Receipt.Page.Candidates)
		for i := range r.Page.Candidates {
			if ref := r.Page.Candidates[i].Reference; ref != nil {
				copyRef := *ref
				r.Page.Candidates[i].Reference = &copyRef
			}
		}
		next.Receipt = &r
	}
	return next
}

// Prepare returns a durable wait deadline or selects work without authorizing an HTTP send.
// A receipt always wins over expiry; missed unstarted ticks are recorded instead of burst-replayed.
func (s *TwitterLiveSearchState) Prepare(now time.Time) (time.Time, error) {
	if s.Receipt != nil || s.Stopped {
		return time.Time{}, nil
	}
	if s.RequestInFlight {
		return time.Time{}, fmt.Errorf("twitter live-search request needs uncertainty recovery")
	}
	if !now.Before(s.DeadlineAt) {
		s.stop("deadline")
		return time.Time{}, nil
	}
	if s.RequestsMade >= s.Policy.MaxRequests {
		s.stop("request_limit")
		return time.Time{}, nil
	}
	if s.UnavailableAttempts >= s.Policy.MaxUnavailableAttempts {
		s.stop("unavailable_limit")
		return time.Time{}, nil
	}
	latest := -1
	for i := range s.Windows {
		w := &s.Windows[i]
		if w.Status == TwitterLiveWindowPending && w.RequestsMade == 0 && !now.Before(w.DueAt) {
			latest = i
		}
	}
	if latest >= 0 {
		for i := 0; i < latest; i++ {
			w := &s.Windows[i]
			if w.Status == TwitterLiveWindowPending && w.RequestsMade == 0 && !now.Before(w.DueAt) {
				w.Status = TwitterLiveWindowMissed
			}
		}
		s.ActiveOrdinal = s.Windows[latest].Ordinal
		return time.Time{}, nil
	}
	nextDue := s.DeadlineAt
	futureHeads := 0
	for _, w := range s.Windows {
		if w.Status == TwitterLiveWindowPending && w.RequestsMade == 0 && now.Before(w.DueAt) {
			futureHeads++
			if w.DueAt.Before(nextDue) {
				nextDue = w.DueAt
			}
		}
	}
	// Only continuation/recovery pages yield their budget to future first pages.
	if s.Policy.MaxRequests-s.RequestsMade > futureHeads {
		for i := len(s.Windows) - 1; i >= 0; i-- {
			w := &s.Windows[i]
			if w.Status != TwitterLiveWindowPending || w.RequestsMade == 0 {
				continue
			}
			if now.Before(w.RetryAt) {
				if w.RetryAt.Before(nextDue) {
					nextDue = w.RetryAt
				}
				continue
			}
			s.ActiveOrdinal = w.Ordinal
			return time.Time{}, nil
		}
	}
	s.ActiveOrdinal = 0
	if futureHeads == 0 {
		pending := false
		for _, w := range s.Windows {
			pending = pending || w.Status == TwitterLiveWindowPending
		}
		if !pending {
			s.stop("complete")
			return time.Time{}, nil
		}
	}
	return nextDue, nil
}

// Reserve consumes a unique page allowance before the caller commits its owner/revision fence.
// The caller increments Revision after this method and never retries HTTP from a repeated reservation.
func (s *TwitterLiveSearchState) Reserve(now time.Time) error {
	w := s.ActiveWindow()
	if w == nil || s.Stopped || s.Receipt != nil || s.RequestInFlight || !now.Before(s.DeadlineAt) ||
		now.Before(w.DueAt) || now.Before(w.RetryAt) || w.Status != TwitterLiveWindowPending ||
		s.RequestsMade >= s.Policy.MaxRequests || s.UnavailableAttempts >= s.Policy.MaxUnavailableAttempts ||
		w.PageAttempts >= s.Policy.MaxPageAttempts {
		return fmt.Errorf("invalid Twitter live-search reservation")
	}
	if w.Catchup && w.RequestsMade == 0 {
		if err := s.resolveFinalRange(w); err != nil {
			return err
		}
	}
	s.RequestsMade++
	w.RequestsMade++
	w.PageAttempts++
	s.LastRequestRevision = s.Revision
	s.RequestInFlight = true
	return nil
}

// resolveFinalRange moves only the lower bound, and only if prior scans enumerated the whole excluded interval.
// The caller persists the choice with the first reservation, before any HTTP send.
func (s TwitterLiveSearchState) resolveFinalRange(w *TwitterLiveWindow) error {
	if !s.Policy.GuardedFinalCutoff || !w.Catchup || len(s.Windows) < 2 {
		return nil
	}
	lower := s.StartedAt.Truncate(time.Second).Add(2 * time.Minute)
	ordinary := s.Windows[:len(s.Windows)-1]
	if !lower.After(w.Lower) || !lower.Before(w.Upper) || ordinary[len(ordinary)-1].Upper.Before(lower) {
		return nil
	}
	for _, prior := range ordinary {
		if prior.Status != TwitterLiveWindowEnumerated {
			return nil
		}
	}
	query, err := TwitterLiveQuery(s.BaseQuery, lower, w.Upper)
	if err == nil {
		w.Query, w.Lower = query, lower
	}
	return err
}

// RecordFailure preserves the exact cursor while applying a bounded retry burst and cumulative failure limit.
func (s *TwitterLiveSearchState) RecordFailure(class string, retryable bool, now time.Time) {
	if s.Receipt != nil {
		return
	}
	w := s.ActiveWindow()
	s.RequestInFlight = false
	s.UnavailableAttempts++
	s.LastErrorClass = class
	if !retryable || w == nil {
		s.stop("source_failure")
		return
	}
	cooldown := s.Policy.retryCooldown()
	delay := time.Second
	if w.PageAttempts >= s.Policy.MaxPageAttempts {
		w.PageAttempts = 0
		delay = cooldown
	} else {
		for attempt := 1; attempt < w.PageAttempts && delay < cooldown; attempt++ {
			delay = min(2*delay, cooldown)
		}
	}
	w.RetryAt = now.Add(delay)
	if s.UnavailableAttempts >= s.Policy.MaxUnavailableAttempts {
		s.stop("unavailable_limit")
	}
}

// Acknowledge advances only the active frozen query after all nominated candidates have durable ownership.
func (s *TwitterLiveSearchState) Acknowledge(now time.Time) error {
	r := s.Receipt
	w := s.ActiveWindow()
	if r == nil || w == nil || r.WindowOrdinal != w.Ordinal || s.RequestInFlight || w.Status != TwitterLiveWindowPending {
		return fmt.Errorf("invalid Twitter live-search receipt acknowledgement")
	}
	if r.Page.HasNextPage {
		if r.Page.NextCursor == "" || r.Page.NextCursor == w.Cursor {
			return fmt.Errorf("invalid Twitter live-search receipt cursor")
		}
		for _, previous := range w.SeenCursorHashes {
			if previous == TwitterLiveCursorHash(r.Page.NextCursor) {
				return fmt.Errorf("invalid Twitter live-search receipt cursor loop")
			}
		}
	}
	s.LastAcknowledgedRevision = s.Revision
	s.LastAcknowledgedOrdinal = w.Ordinal
	s.Receipt = nil
	s.ReturnedItems += r.RawReturnedCount
	w.ReturnedItems += r.RawReturnedCount
	w.PagesCompleted++
	w.PageAttempts = 0
	w.RetryAt = time.Time{}
	if !r.BoundsValid {
		w.Status = TwitterLiveWindowInvalid
	} else if !r.Page.HasNextPage {
		w.Status = TwitterLiveWindowEnumerated
	} else if !w.Catchup && w.PagesCompleted >= s.Policy.MaxPages {
		w.Status = TwitterLiveWindowCapped
	} else {
		w.SeenCursorHashes = append(w.SeenCursorHashes, TwitterLiveCursorHash(w.Cursor))
		w.Cursor = r.Page.NextCursor
	}
	if w.Catchup && w.Status == TwitterLiveWindowEnumerated {
		s.stop("catchup_enumerated")
	} else if !now.Before(s.DeadlineAt) {
		s.stop("deadline")
	}
	return nil
}

// stop retains explicit unresolved ranges rather than labeling capped or skipped work exhausted.
func (s *TwitterLiveSearchState) stop(reason string) {
	s.Stopped = true
	s.FinalReason = reason
	s.RequestInFlight = false
	for i := range s.Windows {
		if s.Windows[i].Status == TwitterLiveWindowPending {
			s.Windows[i].Status = TwitterLiveWindowUnresolved
		}
	}
}

// TwitterLiveSummary reports acquisition independently of whether any candidate reached public placement.
type TwitterLiveSummary struct {
	Windows             int    `json:"windows"`
	EnumeratedWindows   int    `json:"enumerated_windows"`
	UnresolvedWindows   int    `json:"unresolved_windows"`
	RequestsMade        int    `json:"requests_made"`
	UnavailableAttempts int    `json:"unavailable_attempts"`
	ReturnedItems       int    `json:"returned_items"`
	FinalReason         string `json:"final_reason"`
}

// Summary never infers acquisition completeness from an assets-surfaced pipeline result.
func (s TwitterLiveSearchState) Summary() TwitterLiveSummary {
	out := TwitterLiveSummary{Windows: len(s.Windows), RequestsMade: s.RequestsMade,
		UnavailableAttempts: s.UnavailableAttempts, ReturnedItems: s.ReturnedItems, FinalReason: s.FinalReason}
	for _, w := range s.Windows {
		if w.Status == TwitterLiveWindowEnumerated {
			out.EnumeratedWindows++
		} else {
			out.UnresolvedWindows++
		}
	}
	return out
}
