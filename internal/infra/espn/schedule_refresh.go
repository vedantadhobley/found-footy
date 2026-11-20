// Exact-match schedule refresh reacquires verified routing without using an old scoreboard kickoff as truth.
package espn

import (
	"context"
	"net/url"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// Refresh reads one fixed header-only summary. A postponed kickoff may change;
// source identity, usable participant metadata and a complete season may not.
// Incidents never enter this result or establish acquisition readiness.
func (c *ScheduleClient) Refresh(ctx context.Context, ref football.MatchRef) (football.Match, error) {
	if ref.Source != football.SourceESPN || !readerMatchPattern.MatchString(string(ref.ID)) {
		return football.Match{}, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "summary"}
	}
	query := url.Values{"event": {string(ref.ID)}}
	raw, err := c.get(ctx, scheduleSiteBase+"all/summary?"+query.Encode(), "summary")
	if err != nil {
		return football.Match{}, err
	}
	root, err := asObject(raw)
	if err != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	d := decoder{root: root}
	match, err := d.decodeMatch()
	if err != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	if match.Ref != ref {
		return football.Match{}, &ScheduleError{Reason: ScheduleConflict, Stage: "summary"}
	}
	if !football.ValidFeedRoute(match.Ref, match.Competition.Slug) || !scheduleTeamText(match.Competition.Name) ||
		!scheduleTeamText(match.Home.Name) || !scheduleTeamText(match.Away.Name) ||
		match.Competition.Season == nil || match.Phase == football.PhaseUnknown {
		return football.Match{}, &ScheduleError{Reason: ScheduleInventory, Stage: "summary"}
	}
	match.Kickoff = match.Kickoff.UTC()
	if match.Validate() != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleDocument, Stage: "summary"}
	}
	c.enrichCompetition(ctx, &match)
	if err := ctx.Err(); err != nil {
		return football.Match{}, &ScheduleError{Reason: ScheduleTransport, Stage: "competition", cause: err}
	}
	return match, nil
}
