// Native event creation binds one ordinary event generation to fresh source evidence without casting confirmation votes.
package pg

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// SourceEventResult distinguishes an initial insertion from a fenced retry.
// No effects are dispatched here; the event remains unconfirmed in both cases.
type SourceEventResult struct {
	Event   *event.Event
	Created bool
}

// CreateSourceEvent atomically allocates a generation, creates its ordinary
// event/audit and selects the occurrence pointer. It accepts only a confirmed
// tracked play in the pinned ready snapshot. Existing live generations require
// the reconciler's explicit correction/removal transition, never a silent replacement.
func (r *FootballSourceRepo) CreateSourceEvent(ctx context.Context, fence football.SourceFence, command football.SourceEventCreate) (SourceEventResult, error) {
	var result SourceEventResult
	if command.EventID == uuid.Nil || command.OccurrenceID == uuid.Nil || command.ExpectedGeneration < 0 || command.ExpectedGeneration == math.MaxInt64 || command.ExpectedRevision < 1 {
		return result, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return result, err
	}
	if err := lockSourceAuthority(ctx, tx, fence.Authority); err != nil {
		return result, err
	}
	// This isolated creation primitive cannot bypass runtime health or
	// confirmation. Health-aware callers create through ReconcileSourceFixture.
	var tracked bool
	if err := tx.QueryRow(ctx, `SELECT health_evidence IS NOT NULL FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&tracked); err != nil {
		return result, err
	}
	if tracked || r.healthMode != "" {
		return result, football.ErrSourceFence
	}
	state, live, _, err := loadSourceState(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return result, err
	}
	if !live || state.Fence != fence || state.State != football.AcquisitionReady || state.Revision != command.ExpectedRevision || state.Observation == nil {
		return result, football.ErrSourceFence
	}
	f, err := lockedFixture(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return result, err
	}
	if f.State != fixture.StateActive {
		return result, football.ErrSourceConflict
	}
	var playID football.PlayID
	var last int64
	var current *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT play_id,last_generation,current_event_id FROM source_occurrences
		WHERE id=$1 AND fixture_id=$2 AND source=$3 AND external_match_id=$4 FOR UPDATE`,
		command.OccurrenceID, f.ID, fence.Authority.Match.Source, fence.Authority.Match.ID).Scan(&playID, &last, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, football.ErrSourceConflict
	}
	if err != nil {
		return result, err
	}
	if current != nil && *current == command.EventID && last == command.ExpectedGeneration+1 {
		result.Event, err = scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id=$1`, command.EventID))
		if err != nil {
			return result, err
		}
		if result.Event.Native == nil || result.Event.Native.OccurrenceID != command.OccurrenceID || result.Event.Native.Generation != command.ExpectedGeneration+1 {
			return SourceEventResult{}, football.ErrSourceFence
		}
		if err := checkNativeEventFence(ctx, tx, fence, command.ExpectedRevision); err != nil {
			return SourceEventResult{}, err
		}
		return result, tx.Commit(ctx)
	}
	if last != command.ExpectedGeneration {
		return result, football.ErrSourceFence
	}
	var liveGeneration bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE source_occurrence_id=$1 AND NOT removed)`, command.OccurrenceID).Scan(&liveGeneration)
	if err != nil {
		return result, err
	}
	if liveGeneration {
		return result, football.ErrSourceConflict
	}
	var incident *football.Incident
	for i := range state.Observation.Inventory.Incidents {
		candidate := &state.Observation.Inventory.Incidents[i]
		if candidate.Ref.PlayID == playID {
			incident = candidate
			break
		}
	}
	if incident == nil || incident.State != football.IncidentConfirmed {
		return result, football.ErrSourceConflict
	}
	created, err := nativeEventFromIncident(ctx, tx, f, fence.Authority.Match.Source, command, last+1, *incident)
	if err != nil {
		return result, err
	}
	if err := insertNativeSourceEventTx(ctx, tx, created, *incident); err != nil {
		return result, err
	}
	result.Event, err = scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id=$1`, created.ID))
	if err != nil {
		return result, err
	}
	if err := checkNativeEventFence(ctx, tx, fence, command.ExpectedRevision); err != nil {
		return SourceEventResult{}, err
	}
	result.Created = true
	return result, tx.Commit(ctx)
}

// insertNativeSourceEventTx commits a generation and its accepted source facts
// inside the caller's identity/fixture/occurrence lock boundary. It casts no vote.
func insertNativeSourceEventTx(ctx context.Context, tx pgx.Tx, created *event.Event, incident football.Incident) error {
	accepted, err := encodeAcceptedIncident(incident)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO events(id,fixture_id,natural_key,source_occurrence_id,source_generation,
		event_type,detail,team_id,team_name,player_id,player_name,assist_id,assist_name,
		minute,extra,event_period,first_seen_at,created_at,updated_at,debounce_count)
		VALUES($1,$2,NULL,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$17,0)`,
		created.ID, created.FixtureID, created.Native.OccurrenceID, created.Native.Generation,
		created.Type, created.Detail, created.Team.ID, created.Team.Name, created.Player.ID, created.Player.Name,
		created.Assist.ID, created.Assist.Name, created.Minute, created.Extra, created.Period, created.FirstSeenAt, created.CreatedAt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE source_occurrences SET last_generation=$2,current_event_id=$3,current_generation=$2,accepted_incident=$4 WHERE id=$1`,
		created.Native.OccurrenceID, created.Native.Generation, created.ID, accepted)
	if err != nil {
		return err
	}
	record, err := auditlog.New(auditlog.KindEventDetected, created.ID, created.FixtureID, map[string]any{
		"event_id": created.ID, "fixture_id": created.FixtureID, "source": incident.Ref.Match.Source,
		"source_occurrence_id": created.Native.OccurrenceID, "generation": created.Native.Generation,
		"event_type": created.Type, "detail": created.Detail, "minute": created.Minute,
		"extra": created.Extra, "period": created.Period, "player_name": created.Player.Name,
		"team_id": created.Team.ID, "team_name": created.Team.Name, "counter": 0,
	})
	if err != nil {
		return err
	}
	return insertAuditLog(ctx, tx, record)
}

// checkNativeEventFence runs after any blocking work and before new or cached results leave the transaction.
func checkNativeEventFence(ctx context.Context, tx pgx.Tx, fence football.SourceFence, revision int64) error {
	var valid bool
	err := tx.QueryRow(ctx, `SELECT session_generation=$2 AND session_id=$3 AND authority_epoch=$4
		AND lease_until>clock_timestamp() AND readiness='ready' AND revision=$5
		FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID, fence.Generation,
		fence.SessionID, fence.Authority.Epoch, revision).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return football.ErrSourceFence
	}
	return nil
}

// nativeEventFromIncident resolves canonical identities without requiring a player ID for a usable name.
func nativeEventFromIncident(ctx context.Context, tx pgx.Tx, f *fixture.Fixture, source football.Source, command football.SourceEventCreate, generation int64, incident football.Incident) (*event.Event, error) {
	typeValue, detail, err := nativeEventClassification(incident)
	if err != nil {
		return nil, err
	}
	teamID, err := resolveFootballIdentity(ctx, tx, source, string(incident.TeamID), "team_source_refs", "team_id")
	if err != nil {
		return nil, err
	}
	team := f.Home
	if teamID == f.Away.ID {
		team = f.Away
	} else if teamID != f.Home.ID {
		return nil, football.ErrSourceConflict
	}
	player, err := nativeEventPlayer(ctx, tx, source, incident.Actor)
	if err != nil {
		return nil, err
	}
	assist, err := nativeEventPlayer(ctx, tx, source, incident.Assist)
	if err != nil {
		return nil, err
	}
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&at); err != nil {
		return nil, err
	}
	created := &event.Event{ID: command.EventID, FixtureID: f.ID,
		Native: &event.SourceBinding{OccurrenceID: command.OccurrenceID, Generation: generation},
		Type:   typeValue, Detail: detail, Team: event.Team{ID: teamID, Name: team.Name}, Player: player, Assist: assist,
		Minute: incident.Clock.Minute, Extra: incident.Clock.Extra, Period: incident.Clock.Period,
		FirstSeenAt: at, CreatedAt: at, UpdatedAt: at}
	return created, created.ValidateInvariants()
}

// nativeEventPlayer resolves or allocates a supplied source ID under the caller's
// identity lock; absent IDs stay null rather than becoming invented players.
func nativeEventPlayer(ctx context.Context, tx pgx.Tx, source football.Source, actor *football.Actor) (event.Player, error) {
	var player event.Player
	if actor == nil {
		return player, nil
	}
	if actor.ID != "" {
		id, err := createFootballIdentity(ctx, tx, source, string(actor.ID), "football_players", "player_source_refs", "player_id", 0)
		if err != nil {
			return player, err
		}
		player.ID = &id
	}
	if strings.TrimSpace(actor.Name) != "" {
		name := actor.Name
		player.Name = &name
	}
	return player, nil
}

// nativeEventClassification maps normalized meanings to retained storage labels, never a fake API-Football wire event.
func nativeEventClassification(i football.Incident) (event.Type, apifootball.APIEventDetail, error) {
	switch {
	case i.Kind == football.KindGoal && i.Scope == football.ScopeMatch:
		detail := apifootball.APIEventDetail("goal")
		switch i.GoalType {
		case football.GoalNormal:
			detail = apifootball.DetailNormalGoal
		case football.GoalPenalty:
			detail = apifootball.DetailPenalty
		case football.GoalOwn:
			detail = apifootball.DetailOwnGoal
		}
		return event.TypeGoal, detail, nil
	case i.Kind == football.KindMissedPenalty && i.Scope == football.ScopeMatch:
		return event.TypeMissedPenalty, apifootball.DetailMissedPenalty, nil
	case i.Kind == football.KindDismissal && (i.Scope == football.ScopeMatch || i.Scope == football.ScopeShootout):
		if i.DismissalType == football.DismissalSecondYellow {
			return event.TypeCard, apifootball.DetailYellowRedCard, nil
		}
		return event.TypeCard, apifootball.DetailRedCard, nil
	default:
		return "", "", football.ErrSourceConflict
	}
}
