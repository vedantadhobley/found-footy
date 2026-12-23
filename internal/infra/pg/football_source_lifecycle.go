// Native fixture projection and completion share the event transaction and never substitute timers for source health.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// projectNativeFixtureTx proves canonical orientation before projecting source
// facts. A valid but unknown status holds fixture presentation, not valid events.
func projectNativeFixtureTx(ctx context.Context, tx pgx.Tx, current *fixture.Fixture, state football.SourceState, now time.Time, allowRegression bool) (*fixture.Fixture, bool, bool, error) {
	match := state.Observation.Match
	home, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Home.ID), "team_source_refs", "team_id")
	if err != nil {
		return nil, false, false, err
	}
	away, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Away.ID), "team_source_refs", "team_id")
	if err != nil {
		return nil, false, false, err
	}
	competition, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Competition.ID), "competition_source_refs", "competition_id")
	if err != nil {
		return nil, false, false, err
	}
	if home != current.Home.ID || away != current.Away.ID || competition != current.League.ID {
		return nil, false, false, football.ErrSourceConflict
	}
	next, err := fixture.RefreshFootballMatch(current, match, now, allowRegression)
	if errors.Is(err, fixture.ErrFootballStatusUnavailable) {
		return current, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	if next.APIStatus.Terminal() && current.TerminalObservedAt == nil && state.TerminalSince != nil {
		// Retirement uses the raw source episode below. Recency records only
		// the accepted first final-whistle observation, never later retirement.
		next.TerminalObservedAt = normalizedTimeCopy(state.TerminalSince)
		if state.WireMID == 0 {
			// Only terminal HTTP can deliver a ready document without a MID.
			// A historical repair is not new match activity. Keep activation
			// as the lifecycle floor; surviving events still count normally.
			next.LastActivityAt = normalizedTimeCopy(current.ActivatedAt)
		}
	} else if !next.APIStatus.Terminal() {
		next.LastActivityAt = nil
	}
	if err := updateActiveFixtureTx(ctx, tx, next); err != nil {
		return nil, false, false, err
	}
	return next, true, fixturePubliclyChanged(current, next), nil
}

// completeNativeFixtureTx assesses the final canonical state after incident
// transitions. Permission, source/terminal evidence, pending work and elapsed
// grace are independent gates; parity remains only audit evidence.
func completeNativeFixtureTx(ctx context.Context, tx pgx.Tx, state football.SourceState, occurrences []football.SourceOccurrence, now time.Time, options NativeReconcileOptions, result *NativeReconcileResult) error {
	f := result.Fixture
	var downstream, pendingLegacy bool
	if err := tx.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM event_downstream_workflows d JOIN events e ON e.id=d.event_id WHERE e.fixture_id=$1 AND d.completed_at IS NULL),
		EXISTS(SELECT 1 FROM events e WHERE e.fixture_id=$1 AND NOT e.removed AND NOT e.downstream_triggered AND e.source_occurrence_id IS NULL AND e.debounce_count>0),
		CASE WHEN f.api_status_short IN ('canc','abd','wo','awd') THEN NULL ELSE
			f.home_score IS NOT NULL AND f.away_score IS NOT NULL
			AND f.home_score=(SELECT count(*) FROM events e WHERE e.fixture_id=f.id AND e.event_type='goal' AND e.team_id=f.home_team_id AND NOT e.removed)
			AND f.away_score=(SELECT count(*) FROM events e WHERE e.fixture_id=f.id AND e.event_type='goal' AND e.team_id=f.away_team_id AND NOT e.removed) END
		FROM fixtures f WHERE f.id=$1`, f.ID).Scan(&downstream, &pendingLegacy, &result.Completion.DurableScoreEventParity); err != nil {
		return err
	}
	debt, err := nativeFixtureCompletionDebt(ctx, tx, state.Observation.Inventory, occurrences)
	if err != nil {
		return err
	}
	terminal := result.ProjectionKnown && f.APIStatus.Terminal() && nativeMatchTerminal(state.Observation.Match.Phase) && state.TerminalSince != nil
	if terminal {
		deadline := state.TerminalSince.Add(options.TerminalGracePeriod)
		if now.Before(deadline) {
			if result.NextDeadline == nil || deadline.Before(*result.NextDeadline) {
				result.NextDeadline = &deadline
			}
			return nil
		}
	}
	result.Completion.Ready = terminal && options.DestructiveAllowed && !debt && !pendingLegacy && !downstream
	if !result.Completion.Ready {
		return nil
	}
	if f.TerminalObservedAt == nil {
		return football.ErrSourceConflict
	}
	if err := f.Complete(now); err != nil {
		return err
	}
	var penaltyDecided *bool
	if f.APIStatus.Short == apifootball.StatusPenaltyDone {
		decided := f.HomePenalty != nil && f.AwayPenalty != nil && *f.HomePenalty != *f.AwayPenalty
		penaltyDecided = &decided
	}
	record, err := auditlog.New(auditlog.KindFixtureCompleted, uuid.Nil, f.ID, auditlog.FixtureCompletedPayload{
		FixtureID: f.ID, TerminalObservedAt: *f.TerminalObservedAt, CompletedAt: now,
		GraceSeconds: int64(options.TerminalGracePeriod / time.Second), ProviderScoreEventParity: nativeInventoryParity(*state.Observation),
		DurableScoreEventParity: result.Completion.DurableScoreEventParity, PenaltyResultDecided: penaltyDecided})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=$2 WHERE id=$1 AND state='active'`, f.ID, now); err != nil {
		return err
	}
	if err := insertAuditLog(ctx, tx, record); err != nil {
		return err
	}
	result.Completed, result.PublicChanged = true, true
	return nil
}

// nativeFixtureCompletionDebt recognizes search/correction/removal obligations
// independently of a qualifying timer. A policy-held contradiction must not
// disappear merely because the pure planner correctly returns no deadline.
func nativeFixtureCompletionDebt(ctx context.Context, tx pgx.Tx, inventory football.IncidentInventory, occurrences []football.SourceOccurrence) (bool, error) {
	observed := make(map[football.PlayID]*football.Incident, len(inventory.Incidents))
	for i := range inventory.Incidents {
		incident := &inventory.Incidents[i]
		observed[incident.Ref.PlayID] = incident
	}
	seen := make(map[football.PlayID]bool, len(occurrences))
	for _, occurrence := range occurrences {
		seen[occurrence.Ref.PlayID] = true
		current, err := lockedNativeGeneration(ctx, tx, occurrence)
		if err != nil {
			return false, err
		}
		incident := observed[occurrence.Ref.PlayID]
		if current == nil || current.Removed {
			if nativeSearchCandidate(incident) {
				return true, nil
			}
			continue
		}
		if current.Player.Searchable() && !current.DownstreamTriggered {
			return true, nil
		}
		if incident == nil {
			if inventory.State == football.InventoryComplete {
				return true, nil
			}
			continue
		}
		if incident.State == football.IncidentWithdrawn || nativeUntrackedMeaning(*incident) {
			return true, nil
		}
		if incident.State == football.IncidentProvisional && (current.Player.Searchable() || nativeSearchCandidate(incident)) {
			return true, nil
		}
		if occurrence.AcceptedIncident == nil {
			return false, football.ErrInvalidStability
		}
		change, err := football.CompareIncident(*occurrence.AcceptedIncident, *incident)
		if err != nil {
			return false, err
		}
		if change.SemanticChanged || change.Actor == football.ActorAmbiguous || (!current.DownstreamTriggered && nativeSearchCandidate(incident)) {
			return true, nil
		}
	}
	for _, incident := range inventory.Incidents {
		if !seen[incident.Ref.PlayID] && nativeSearchCandidate(&incident) {
			return true, nil
		}
	}
	return false, nil
}

// nativeSearchCandidate includes provisional named plays without pretending
// they are already confirmed; unknown-actor placeholders stay nonblocking.
func nativeSearchCandidate(incident *football.Incident) bool {
	return incident != nil && incident.State != football.IncidentWithdrawn && incident.Trackable() && incident.TeamID != "" && incident.Actor.Searchable()
}

// nativeUntrackedMeaning requires positively known untracked semantics, not a
// missing scope/type that happened to fail the tracked-event predicate.
func nativeUntrackedMeaning(incident football.Incident) bool {
	return incident.Kind == football.KindOther || ((incident.Kind == football.KindGoal || incident.Kind == football.KindMissedPenalty) && incident.Scope == football.ScopeShootout)
}

// nativeMatchTerminal distinguishes an actual final observation from a held
// canonical terminal projection during a source phase regression.
func nativeMatchTerminal(phase football.Phase) bool {
	return phase == football.PhaseFinished || phase == football.PhaseCancelled || phase == football.PhaseAbandoned || phase == football.PhaseAwarded
}

// nativeInventoryParity records only explicit complete source coverage; it is
// never permission to erase missing goals or a fixture-retirement requirement.
func nativeInventoryParity(observation football.Observation) *bool {
	if observation.Match.Phase == football.PhaseCancelled || observation.Match.Phase == football.PhaseAbandoned || observation.Match.Phase == football.PhaseAwarded {
		return nil
	}
	if observation.Inventory.State != football.InventoryComplete || observation.Match.Score.Home == nil || observation.Match.Score.Away == nil {
		return nil
	}
	home, away := 0, 0
	for _, incident := range observation.Inventory.Incidents {
		if incident.Kind != football.KindGoal || incident.Scope != football.ScopeMatch || incident.State != football.IncidentConfirmed {
			continue
		}
		switch incident.TeamID {
		case observation.Match.Home.ID:
			home++
		case observation.Match.Away.ID:
			away++
		}
	}
	parity := home == *observation.Match.Score.Home && away == *observation.Match.Score.Away
	return &parity
}
