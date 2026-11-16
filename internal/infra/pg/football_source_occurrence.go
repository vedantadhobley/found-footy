// Source occurrence storage recognizes native plays without guessing occurrence identity from mutable actor or clock fields.
package pg

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// EnsureSourceOccurrence stores identity only under a live source fence. It
// never creates, confirms, removes or chooses a public event generation.
func (r *FootballSourceRepo) EnsureSourceOccurrence(ctx context.Context, fence football.SourceFence, playID football.PlayID) (football.SourceOccurrence, error) {
	var out football.SourceOccurrence
	ref := football.OccurrenceRef{Match: fence.Authority.Match, PlayID: playID}
	if !ref.Valid() || ref.Match.Source != football.SourceESPN {
		return out, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSourceAuthority(ctx, tx, fence.Authority); err != nil {
		return out, err
	}
	current, live, _, err := loadSourceState(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return out, err
	}
	if !live || current.Fence != fence {
		return out, football.ErrSourceFence
	}
	_, err = tx.Exec(ctx, `INSERT INTO source_occurrences(id,fixture_id,source,external_match_id,play_id)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(source,external_match_id,play_id) DO NOTHING`,
		uuid.New(), fence.Authority.FixtureID, ref.Match.Source, ref.Match.ID, playID)
	if err != nil {
		return out, err
	}
	// Recheck after the INSERT: a blocked constraint/trigger must not let an
	// owner that expired during the statement commit a newly created identity.
	var stillLive bool
	err = tx.QueryRow(ctx, `SELECT session_generation=$2 AND session_id=$3
		AND authority_epoch=$4 AND lease_until>clock_timestamp()
		FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID,
		fence.Generation, fence.SessionID, fence.Authority.Epoch).Scan(&stillLive)
	if err != nil {
		return out, err
	}
	if !stillLive {
		return out, football.ErrSourceFence
	}
	out, err = resolveSourceOccurrence(ctx, tx, ref)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// ResolveSourceOccurrence returns retained identity and current generation without changing them.
func (r *FootballSourceRepo) ResolveSourceOccurrence(ctx context.Context, ref football.OccurrenceRef) (football.SourceOccurrence, error) {
	return resolveSourceOccurrence(ctx, r.pool, ref)
}

// resolveSourceOccurrence shares one correlated projection across pool and transaction reads.
func resolveSourceOccurrence(ctx context.Context, q sourceQuerier, ref football.OccurrenceRef) (football.SourceOccurrence, error) {
	out := football.SourceOccurrence{Ref: ref}
	var evidence, accepted []byte
	err := q.QueryRow(ctx, `SELECT id,fixture_id,last_generation,current_event_id,current_generation,evidence,accepted_incident
		FROM source_occurrences WHERE source=$1 AND external_match_id=$2 AND play_id=$3`,
		ref.Match.Source, ref.Match.ID, ref.PlayID).Scan(&out.ID, &out.FixtureID, &out.LastGeneration, &out.CurrentEventID, &out.CurrentGeneration, &evidence, &accepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, football.ErrSourceNotFound
	}
	if err != nil {
		return out, err
	}
	out.Evidence, err = decodeIncidentEvidence(evidence)
	if err != nil || (out.Evidence != nil && out.Evidence.Ref != ref) {
		return out, football.ErrInvalidObservation
	}
	out.AcceptedIncident, err = decodeAcceptedIncident(accepted)
	if err != nil || (out.AcceptedIncident != nil && out.AcceptedIncident.Ref != ref) {
		return out, football.ErrInvalidObservation
	}
	return out, nil
}
