// Native event transitions commit canonical flags, accepted facts, audit and downstream ownership together.
package pg

import (
	"context"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// confirmNativeSourceEventTx latches once without manufacturing a poll counter.
// The checklist exists in the same commit, before any owner can launch discovery.
func confirmNativeSourceEventTx(ctx context.Context, tx pgx.Tx, current *event.Event, evidence football.IncidentEvidence, now time.Time) error {
	tag, err := tx.Exec(ctx, `UPDATE events SET downstream_triggered=true
		WHERE id=$1 AND NOT removed AND NOT downstream_triggered`, current.ID)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	record, err := auditlog.New(auditlog.KindEventStable, current.ID, current.FixtureID, map[string]any{
		"source_occurrence_id": current.Native.OccurrenceID, "generation": current.Native.Generation,
		"since": evidence.Since, "confirmed_at": now,
	})
	if err != nil {
		return err
	}
	if err := insertAuditLog(ctx, tx, record); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
		VALUES($1,'discovery',$2,jsonb_build_object('discovery_purpose',$3::text,'twitter_route',jsonb_build_object('version',1))) ON CONFLICT DO NOTHING`,
		current.ID, nativeEventWorkflowID(current.ID), string(event.DiscoveryPurposeNaturalLive))
	return err
}

// removeNativeSourceEventTx holds the event lock inherited from reconciliation.
// Candidate/checklist closure is the correctness boundary; canceling Temporal
// and deleting Garage bytes happen only as idempotent post-commit effects.
func removeNativeSourceEventTx(ctx context.Context, tx pgx.Tx, current *event.Event, evidence football.IncidentEvidence, now time.Time, correction bool) error {
	tag, err := tx.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=$2
		WHERE id=$1 AND NOT removed`, current.ID, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if _, err := terminalizePendingCandidatesForRemovedEvent(ctx, tx, current.ID, "", now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=$2,outcome_class=$3
		WHERE event_id=$1 AND completed_at IS NULL`, current.ID, now, string(event.OutcomeEventRemoved)); err != nil {
		return err
	}
	reason := "source_" + string(evidence.State)
	since := evidence.Since
	if correction {
		reason = "source_correction"
		since = evidence.DestructiveSince
	}
	record, err := auditlog.New(auditlog.KindEventRemoved, current.ID, current.FixtureID, map[string]any{
		"source_occurrence_id": current.Native.OccurrenceID, "generation": current.Native.Generation,
		"reason": reason, "since": since, "removed_at": now,
	})
	if err != nil {
		return err
	}
	return insertAuditLog(ctx, tx, record)
}

// refineNativeSourceEventTx preserves UUID and known metadata when a source
// field becomes unavailable. Actual actor/team/kind corrections never enter
// here; the pure policy requires a confirmed successor generation instead.
func refineNativeSourceEventTx(ctx context.Context, tx pgx.Tx, f *fixture.Fixture, current *event.Event, observed football.Incident) (bool, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT accepted_incident FROM source_occurrences WHERE id=$1`, current.Native.OccurrenceID).Scan(&raw); err != nil {
		return false, err
	}
	accepted, err := decodeAcceptedIncident(raw)
	if err != nil || accepted == nil {
		return false, football.ErrInvalidStability
	}
	incident := mergeNativeIncidentFacts(*accepted, observed)
	if reflect.DeepEqual(*accepted, incident) {
		return false, nil
	}
	fresh, err := nativeEventFromIncident(ctx, tx, f, incident.Ref.Match.Source,
		football.SourceEventCreate{EventID: current.ID, OccurrenceID: current.Native.OccurrenceID}, current.Native.Generation, incident)
	if err != nil {
		return false, err
	}
	encoded, err := encodeAcceptedIncident(incident)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `UPDATE events SET event_type=$2,detail=$3,team_id=$4,team_name=$5,
		player_id=$6,player_name=$7,assist_id=$8,assist_name=$9,minute=$10,extra=$11,event_period=$12 WHERE id=$1`,
		current.ID, fresh.Type, fresh.Detail, fresh.Team.ID, fresh.Team.Name, fresh.Player.ID, fresh.Player.Name,
		fresh.Assist.ID, fresh.Assist.Name, fresh.Minute, fresh.Extra, fresh.Period); err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE source_occurrences SET accepted_incident=$2 WHERE id=$1`, current.Native.OccurrenceID, encoded)
	return err == nil, err
}

// mergeNativeIncidentFacts retains unavailable metadata without copying old
// source identification onto a newly attributed actor or changing search context.
func mergeNativeIncidentFacts(accepted, observed football.Incident) football.Incident {
	if observed.Clock.Minute == nil {
		observed.Clock = accepted.Clock
	} else if observed.Clock.Period == football.PeriodUnknown {
		observed.Clock.Period = accepted.Clock.Period
	}
	if observed.Assist == nil {
		observed.Assist = accepted.Assist
	} else if accepted.Assist != nil && observed.Assist.ID == "" &&
		strings.EqualFold(strings.TrimSpace(accepted.Assist.Name), strings.TrimSpace(observed.Assist.Name)) {
		assist := *observed.Assist
		assist.ID = accepted.Assist.ID
		observed.Assist = &assist
	} else if accepted.Assist != nil && observed.Assist.ID == accepted.Assist.ID &&
		strings.TrimSpace(observed.Assist.Name) == "" {
		assist := *observed.Assist
		assist.Name = accepted.Assist.Name
		observed.Assist = &assist
	}
	if observed.ScoreAfter.Home == nil {
		observed.ScoreAfter.Home = accepted.ScoreAfter.Home
	}
	if observed.ScoreAfter.Away == nil {
		observed.ScoreAfter.Away = accepted.ScoreAfter.Away
	}
	if observed.SourceOrder == nil {
		observed.SourceOrder = accepted.SourceOrder
	}
	return observed
}
