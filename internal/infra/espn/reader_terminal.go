// Terminal summaries reacquire complete same-match facts without inventing Fastcast message identity or event evidence.
package espn

import (
	"context"
	"errors"
	"net/url"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ReadTerminalSummary reacquires one official summary with bounded explicit-role
// lookups. It is not a live-stream substitute or canonical write permission.
func (r *Reader) ReadTerminalSummary(ctx context.Context, topic ReaderTopic) (Result, error) {
	if topic.Validate() != nil {
		return Result{}, &ReaderError{Reason: FailureProtocol}
	}
	endpoint := scheduleSiteBase + "all/summary?" + url.Values{"event": {string(topic.MatchID)}}.Encode()
	raw, err := r.readHTTP(ctx, endpoint, "terminal_summary", maxDocumentBytes)
	if err != nil {
		return Result{}, err
	}
	result, err := r.decodeTerminalSummary(ctx, topic, raw)
	if err != nil {
		var classified *ReaderError
		if errors.As(err, &classified) {
			return Result{}, classified
		}
		return Result{}, &ReaderError{Reason: FailureDocument}
	}
	if !terminalSummaryMatches(topic, result.Observation.Match) ||
		result.Observation.Inventory.State != football.InventoryComplete || result.IssuesTruncated {
		return Result{}, &ReaderError{Reason: FailureDocument}
	}
	return result, nil
}

// terminalSummaryMatches refuses new routes or live/regressed status before
// optional role lookups can spend requests on an ineligible archival document.
func terminalSummaryMatches(topic ReaderTopic, m football.Match) bool {
	return m.Ref == (football.MatchRef{Source: football.SourceESPN, ID: topic.MatchID}) && m.Competition.Slug == topic.League &&
		((m.Phase == football.PhaseFinished && m.FinalStage != football.FinalStageUnknown) ||
			m.Phase == football.PhaseCancelled || m.Phase == football.PhaseAbandoned || m.Phase == football.PhaseAwarded)
}
