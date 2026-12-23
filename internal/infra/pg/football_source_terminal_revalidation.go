// Terminal HTTP revalidation restores acquisition only for settled facts, never historical incident repair.
package pg

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// PersistTerminalRevalidation accepts one fresh, complete final document under
// a real reader claim. HTTP has no Fastcast MID: both MID fields remain zero.
// Unsettled or changed canonical facts require separate reviewed recovery.
func (r *FootballSourceRepo) PersistTerminalRevalidation(ctx context.Context, fence football.SourceFence, delivery football.SourceDelivery, lease, grace time.Duration) (football.SourceState, error) {
	if grace <= 0 || r.healthMode != providerintegrity.EnforcementEnforce {
		return football.SourceState{}, football.ErrTerminalRevalidation
	}
	return r.persistSourceDelivery(ctx, fence, delivery, lease, grace)
}

// validateTerminalRevalidationTx checks current canonical facts under the same
// fixture lock as delivery/reconciliation, before health or incident evidence
// can observe the HTTP document. A header-only summary cannot pass this gate.
func validateTerminalRevalidationTx(ctx context.Context, tx pgx.Tx, state football.SourceState, delivery football.SourceDelivery, grace time.Duration) error {
	if state.State != football.AcquisitionCatchingUp || state.Observation != nil || state.WireMID != 0 ||
		delivery.State != football.AcquisitionReady || delivery.Observation == nil || !delivery.DestructiveAllowed ||
		delivery.WireMID != 0 || delivery.CheckpointMID != 0 || delivery.WireReceivedAt != nil ||
		delivery.Observation.Inventory.State != football.InventoryComplete {
		return football.ErrTerminalRevalidation
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return err
	}
	f, err := lockedFixture(ctx, tx, state.Fence.Authority.FixtureID)
	if err != nil {
		return err
	}
	m := delivery.Observation.Match
	if f.State != fixture.StateActive || !nativeMatchTerminal(m.Phase) {
		return football.ErrTerminalRevalidation
	}
	firstFinal := f.StalledRegulationEnd(now)
	if firstFinal {
		if m.Phase != football.PhaseFinished || m.FinalStage != football.FinalStageRegulation ||
			m.Shootout.Home != nil || m.Shootout.Away != nil || f.HomePenalty != nil || f.AwayPenalty != nil ||
			(m.ReportedWinner == m.Home.ID && (f.HomeWinner == nil || !*f.HomeWinner)) ||
			(m.ReportedWinner == m.Away.ID && (f.AwayWinner == nil || !*f.AwayWinner)) {
			return football.ErrTerminalRevalidation
		}
		health, err := loadNativeHealthTx(ctx, tx, f.ID)
		if err != nil {
			return err
		}
		// If the owner crashed after accepting the document but before
		// projection, a fresh identical final can resume that same episode.
		if state.TerminalSince == nil {
			if state.LastFailure != football.SourceFailureProtocol || !health.State.StalledRegulationEnd(now) {
				return football.ErrTerminalRevalidation
			}
		} else if health.State.Match == nil || health.State.Match.Phase != football.PhaseFinished ||
			health.State.Match.FinalStage != football.FinalStageRegulation {
			return football.ErrTerminalRevalidation
		}
	} else if !f.APIStatus.Terminal() || f.TerminalObservedAt == nil || state.TerminalSince == nil ||
		now.Before(f.TerminalObservedAt.Add(grace)) || now.Before(state.TerminalSince.Add(grace)) {
		return football.ErrTerminalRevalidation
	}
	// Prove reviewed orientation, then compare the pure projection without
	// applying it. A newer score, clock or final stage is a repair, not refresh.
	if m.Phase == football.PhaseFinished && (m.Score.Home == nil || m.Score.Away == nil ||
		(m.FinalStage == football.FinalStagePenalties && (m.Shootout.Home == nil || m.Shootout.Away == nil))) {
		// A projection preserves missing values; revalidation must actually
		// corroborate the ordinary result and any decided shootout instead.
		return football.ErrTerminalRevalidation
	}
	for _, parent := range []struct {
		sourceID string
		table    string
		column   string
		want     int
	}{{string(m.Home.ID), "team_source_refs", "team_id", f.Home.ID}, {string(m.Away.ID), "team_source_refs", "team_id", f.Away.ID}, {string(m.Competition.ID), "competition_source_refs", "competition_id", f.League.ID}} {
		id, err := resolveFootballIdentity(ctx, tx, m.Ref.Source, parent.sourceID, parent.table, parent.column)
		if err != nil {
			return err
		}
		if id != parent.want {
			return football.ErrTerminalRevalidation
		}
	}
	projected, err := fixture.RefreshFootballMatch(f, m, now, true)
	if err != nil || (!firstFinal && projected.APIStatus != f.APIStatus) || !projected.Kickoff.Equal(f.Kickoff) ||
		!reflect.DeepEqual(projected.APIElapsed, f.APIElapsed) || !reflect.DeepEqual(projected.APIExtra, f.APIExtra) ||
		!reflect.DeepEqual(projected.HomeScore, f.HomeScore) || !reflect.DeepEqual(projected.AwayScore, f.AwayScore) ||
		!reflect.DeepEqual(projected.HomePenalty, f.HomePenalty) || !reflect.DeepEqual(projected.AwayPenalty, f.AwayPenalty) ||
		!reflect.DeepEqual(projected.HomeWinner, f.HomeWinner) || !reflect.DeepEqual(projected.AwayWinner, f.AwayWinner) {
		return football.ErrTerminalRevalidation
	}
	occurrences, err := lockNativeOccurrences(ctx, tx, state.Fence.Authority)
	if err != nil {
		return err
	}
	settled := make(map[football.PlayID]football.Incident, len(occurrences))
	for _, occurrence := range occurrences {
		current, err := lockedNativeGeneration(ctx, tx, occurrence)
		if err != nil {
			return err
		}
		if current == nil || current.Removed {
			continue
		}
		if occurrence.AcceptedIncident == nil {
			return football.ErrTerminalRevalidation
		}
		settled[occurrence.Ref.PlayID] = *occurrence.AcceptedIncident
	}
	if !corroborateTerminalIncidents(delivery.Observation.Inventory.Incidents, settled) {
		return football.ErrTerminalRevalidation
	}
	debt, err := nativeFixtureCompletionDebt(ctx, tx, delivery.Observation.Inventory, occurrences)
	if err != nil {
		return err
	}
	var downstream, legacyDebt bool
	if err := tx.QueryRow(ctx, `SELECT
		EXISTS(SELECT 1 FROM event_downstream_workflows d JOIN events e ON e.id=d.event_id WHERE e.fixture_id=$1 AND d.completed_at IS NULL),
		EXISTS(SELECT 1 FROM events e WHERE e.fixture_id=$1 AND NOT e.removed AND NOT e.downstream_triggered AND e.source_occurrence_id IS NULL AND e.debounce_count>0)`, f.ID).Scan(&downstream, &legacyDebt); err != nil {
		return err
	}
	if debt || downstream || legacyDebt {
		return football.ErrTerminalRevalidation
	}
	return nil
}

// corroborateTerminalIncidents preserves accepted spellings and offsets before
// reconciliation. Extra untracked archive rows may shift absolute offsets but
// may not reorder tracked plays. Both inventories must prove the same order.
func corroborateTerminalIncidents(archive []football.Incident, settled map[football.PlayID]football.Incident) bool {
	var positions [][2]int
	tracked := len(settled)
	shifted := false
	for idx, observed := range archive {
		before, ok := settled[observed.Ref.PlayID]
		if !ok {
			if !nativeUntrackedMeaning(observed) {
				return false
			}
			continue
		}
		if before.SourceOrder != nil && observed.SourceOrder != nil {
			positions = append(positions, [2]int{*observed.SourceOrder, *before.SourceOrder})
			shifted = shifted || *observed.SourceOrder != *before.SourceOrder
			observed.SourceOrder = before.SourceOrder
		}
		observed.Actor = terminalActor(before.Actor, observed.Actor)
		observed.Assist = terminalActor(before.Assist, observed.Assist)
		change, err := football.CompareIncident(before, observed)
		if err != nil || change.LifecycleChanged || change.SemanticChanged || change.MetadataChanged {
			return false
		}
		archive[idx] = observed
		delete(settled, observed.Ref.PlayID)
	}
	if shifted {
		if len(positions) != tracked {
			return false
		}
		slices.SortFunc(positions, func(a, b [2]int) int { return a[0] - b[0] })
		for i := 1; i < len(positions); i++ {
			if positions[i][0] == positions[i-1][0] || positions[i][1] <= positions[i-1][1] {
				return false
			}
		}
	}
	return len(settled) == 0
}

// terminalActor accepts a spelling difference only for the same identified
// player and affiliation. Missing names, IDs or a team change are not aliases.
func terminalActor(before, observed *football.Actor) *football.Actor {
	if before.Searchable() && observed.Searchable() && before.ID != "" &&
		before.ID == observed.ID && before.TeamID != "" && before.TeamID == observed.TeamID {
		return before
	}
	return observed
}
