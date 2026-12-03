// Strict live-state validation prevents mutable query boundaries and incompatible paid-page ownership.
package discovery

import (
	"encoding/json"
	"fmt"
)

// TwitterLiveStateSizeLimit leaves room for the enclosing Temporal activity payload under the service's limit.
const TwitterLiveStateSizeLimit = 1536 * 1024

// Validate checks the complete state without exposing queries, cursors or account fingerprints in errors.
func (s TwitterLiveSearchState) Validate() error {
	if s.Version != TwitterLiveSearchVersion || s.Revision < 1 || s.OwnerRunID == "" || len(s.OwnerRunID) > 128 ||
		!twitterAccountPattern.MatchString(s.AccountID) || s.QueryType != "Latest" ||
		s.RequestsMade < 0 || s.RequestsMade > s.Policy.MaxRequests || s.UnavailableAttempts < 0 ||
		s.UnavailableAttempts > s.RequestsMade || s.UnavailableAttempts > s.Policy.MaxUnavailableAttempts || s.ReturnedItems < 0 ||
		s.LastRequestRevision < 0 || s.LastRequestRevision > s.Revision ||
		s.LastAcknowledgedRevision < 0 || s.LastAcknowledgedRevision > s.Revision ||
		s.LastAcknowledgedOrdinal < 0 || s.LastAcknowledgedOrdinal > len(s.Windows) ||
		((s.LastAcknowledgedRevision == 0) != (s.LastAcknowledgedOrdinal == 0)) ||
		s.ActiveOrdinal < 0 || s.ActiveOrdinal > len(s.Windows) || len(s.LastErrorClass) > 64 ||
		(s.RequestInFlight && s.Receipt != nil) || (s.Stopped && s.RequestInFlight) ||
		(s.Stopped != (s.FinalReason != "")) {
		return fmt.Errorf("invalid Twitter live-search state")
	}
	expected, err := NewTwitterLiveSearch(s.AccountID, s.BaseQuery, s.EarliestTweetAt, s.StartedAt, s.Policy)
	// A broad reservation may outlive unfinished earlier work. Never infer a new range for it.
	// A claimed narrow reservation must be reproducible from policy and terminal enumeration.
	if err == nil && len(s.Windows) == len(expected.Windows) {
		last := len(s.Windows) - 1
		if w := s.Windows[last]; w.RequestsMade > 0 && !w.Lower.Equal(expected.Windows[last].Lower) {
			err = s.resolveFinalRange(&expected.Windows[last])
		}
	}
	if err != nil || !SameTwitterLiveImmutable(s, expected) {
		return fmt.Errorf("invalid Twitter live-search immutable geometry")
	}
	requests, returned := 0, 0
	for _, w := range s.Windows {
		limit := s.Policy.MaxPages
		if w.Catchup {
			limit = s.Policy.MaxRequests
		}
		if !validTwitterLiveWindowStatus(w.Status) || w.RequestsMade < 0 || w.RequestsMade > s.RequestsMade ||
			w.PagesCompleted < 0 || w.PagesCompleted > limit || w.PagesCompleted > w.RequestsMade ||
			w.PageAttempts < 0 || w.PageAttempts > s.Policy.MaxPageAttempts || w.PageAttempts > w.RequestsMade ||
			w.ReturnedItems < 0 || len(w.Cursor) > TwitterAPICursorLimit || len(w.SeenCursorHashes) > limit ||
			(w.Status == TwitterLiveWindowPending && w.PagesCompleted >= limit) ||
			(w.Status == TwitterLiveWindowEnumerated && w.PagesCompleted == 0) ||
			(w.Status == TwitterLiveWindowCapped && (w.Catchup || w.PagesCompleted != s.Policy.MaxPages)) ||
			(w.Status == TwitterLiveWindowMissed && w.RequestsMade != 0) {
			return fmt.Errorf("invalid Twitter live-search window progress")
		}
		seen := make(map[string]bool, len(w.SeenCursorHashes))
		for _, cursor := range w.SeenCursorHashes {
			if !twitterAccountPattern.MatchString(cursor) || seen[cursor] {
				return fmt.Errorf("invalid Twitter live-search cursor history")
			}
			seen[cursor] = true
		}
		requests += w.RequestsMade
		returned += w.ReturnedItems
	}
	if requests != s.RequestsMade || returned != s.ReturnedItems ||
		((s.RequestInFlight || s.Receipt != nil) && (s.ActiveOrdinal == 0 || s.Windows[s.ActiveOrdinal-1].Status != TwitterLiveWindowPending)) {
		return fmt.Errorf("invalid Twitter live-search page ownership")
	}
	if s.Receipt != nil {
		if err := s.validateReceipt(); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(s)
	if err != nil || len(encoded) > TwitterLiveStateSizeLimit {
		return fmt.Errorf("twitter live-search checkpoint exceeds size limit")
	}
	return nil
}

// validTwitterLiveWindowStatus accepts only explicit durable dispositions.
func validTwitterLiveWindowStatus(status TwitterLiveWindowStatus) bool {
	switch status {
	case TwitterLiveWindowPending, TwitterLiveWindowEnumerated, TwitterLiveWindowCapped,
		TwitterLiveWindowMissed, TwitterLiveWindowInvalid, TwitterLiveWindowUnresolved:
		return true
	default:
		return false
	}
}

// validateReceipt binds evidence, exact range checks and cursor progress before durable storage.
func (s TwitterLiveSearchState) validateReceipt() error {
	r := s.Receipt
	w := s.Windows[s.ActiveOrdinal-1]
	p := r.Page
	if r.WindowOrdinal != w.Ordinal || w.RequestsMade == 0 || p.ReceivedAt.IsZero() ||
		p.TweetsParsed < 0 || p.TweetsParsed > 100 || r.RawReturnedCount < p.TweetsParsed || r.RawReturnedCount > 100 ||
		len(r.Witnesses) != p.TweetsParsed || len(p.Candidates) > len(r.Witnesses) || len(p.VideoTweetIDs) > len(r.Witnesses) ||
		len(p.NextCursor) > TwitterAPICursorLimit ||
		(p.HasNextPage && (p.NextCursor == "" || p.NextCursor == w.Cursor || len(r.Witnesses) == 0)) {
		return fmt.Errorf("invalid Twitter live-search receipt")
	}
	if p.HasNextPage {
		for _, cursor := range w.SeenCursorHashes {
			if cursor == TwitterLiveCursorHash(p.NextCursor) {
				return fmt.Errorf("invalid Twitter live-search receipt cursor loop")
			}
		}
	}
	witnesses := make(map[string]TwitterLiveTweetWitness, len(r.Witnesses))
	boundsValid := true
	for _, witness := range r.Witnesses {
		if !twitterIDPattern.MatchString(witness.ID) || witness.CreatedAt.IsZero() {
			return fmt.Errorf("invalid Twitter live-search timestamp witness")
		}
		if _, duplicate := witnesses[witness.ID]; duplicate {
			return fmt.Errorf("duplicate Twitter live-search timestamp witness")
		}
		witnesses[witness.ID] = witness
		if witness.CreatedAt.Before(w.Lower) || !witness.CreatedAt.Before(w.Upper) {
			boundsValid = false
		}
	}
	if r.BoundsValid != boundsValid {
		return fmt.Errorf("invalid Twitter live-search range disposition")
	}
	for _, id := range p.VideoTweetIDs {
		if _, ok := witnesses[id]; !ok {
			return fmt.Errorf("invalid Twitter live-search video witness")
		}
	}
	for _, candidate := range p.Candidates {
		id := TwitterTweetID(candidate.TweetURL)
		witness, exists := witnesses[id]
		if !exists || id == "" || candidate.TweetURL != TwitterTweetURL(id) || candidate.VideoPageURL != candidate.TweetURL ||
			candidate.Reference != nil || len(candidate.TweetText) > 1024 || candidate.Query != w.Query || candidate.SearchAttempt != w.Ordinal ||
			witness.CreatedAt.Before(w.Lower) || !witness.CreatedAt.Before(w.Upper) || witness.CreatedAt.Before(s.EarliestTweetAt) {
			return fmt.Errorf("invalid Twitter live-search candidate evidence")
		}
	}
	return nil
}
