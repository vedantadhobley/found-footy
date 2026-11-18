// Reviewed cutover apply commits immutable mappings, never-played ownership and one retry receipt together.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ApplyFootballCutover requires a reviewed snapshot and externally drained writers.
// It does not select a runtime, probe ESPN, start readers or publish public updates.
func (r *FootballSourceRepo) ApplyFootballCutover(ctx context.Context, request FootballCutoverRequest) (FootballCutoverResult, error) {
	var result FootballCutoverResult
	manifest, err := request.Manifest.Normalize()
	if err != nil {
		return result, err
	}
	request.Manifest = manifest
	if !request.MappingsReviewed || !request.WritersDrained || request.OperationID == uuid.Nil || !validCutoverHash(request.ExpectedToken) {
		return result, football.ErrSourceConflict
	}
	requestHash, err := cutoverDigest(request)
	if err != nil {
		return result, err
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := r.pool.Begin(bounded)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(bounded) }()
	if _, err := tx.Exec(bounded, `SET LOCAL lock_timeout='5s'; SET LOCAL statement_timeout='10s'`); err != nil {
		return result, err
	}
	// This is the existing import/reconciliation order. The namespace lock also
	// serializes concurrent retries before they inspect the durable receipt.
	if _, err := tx.Exec(bounded, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return result, err
	}
	var source string
	if err := tx.QueryRow(bounded, `SELECT source FROM football_source_health WHERE source='espn' FOR UPDATE`).Scan(&source); err != nil {
		return result, err
	}
	for _, input := range manifest.Fixtures {
		if err := lockFixtureMutation(bounded, tx, input.FixtureID); err != nil {
			return result, err
		}
		// Ordinary row writers must also finish before the manifest can be accepted.
		var id int64
		err := tx.QueryRow(bounded, `SELECT id FROM fixtures WHERE id=$1 FOR UPDATE`, input.FixtureID).Scan(&id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return result, err
		}
	}
	result.Current, err = loadFootballCutoverPlan(bounded, tx, manifest)
	if err != nil {
		return result, err
	}
	var raw []byte
	var fixtureID *int64
	var eventID *uuid.UUID
	err = tx.QueryRow(bounded, `SELECT fixture_id,event_id,payload FROM event_log
		WHERE event_type=$1 AND payload->>'operation_id'=$2`, auditlog.KindFootballCutoverApplied.String(), request.OperationID.String()).Scan(&fixtureID, &eventID, &raw)
	if err == nil {
		if len(raw) > MaximumFootballCutoverBytes || json.Unmarshal(raw, &result.Receipt) != nil || fixtureID != nil || eventID != nil ||
			result.Receipt.Version != 1 || result.Receipt.OperationID != request.OperationID || result.Receipt.RequestHash != requestHash ||
			result.Receipt.ManifestHash != result.Current.ManifestHash || result.Receipt.ExpectedToken != request.ExpectedToken ||
			result.Receipt.AppliedAt.IsZero() || len(result.Receipt.Committed) != len(manifest.Fixtures) {
			return FootballCutoverResult{}, football.ErrSourceConflict
		}
		result.AlreadyApplied = true
		return result, tx.Commit(bounded)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	if !result.Current.Eligible || result.Current.ExpectedToken != request.ExpectedToken {
		return result, football.ErrSourceFence
	}
	var appliedAt time.Time
	if err := tx.QueryRow(bounded, `SELECT clock_timestamp()`).Scan(&appliedAt); err != nil {
		return result, err
	}
	policy := football.FeedPolicy{At: appliedAt.UTC(), ActivationWindow: time.Duration(manifest.ActivationWindowSeconds) * time.Second,
		UnstartedGrace: time.Duration(manifest.UnstartedGraceSeconds) * time.Second}
	for _, input := range manifest.Fixtures {
		if err := bindFootballCutoverTx(bounded, tx, input); err != nil {
			return result, err
		}
		if input.Action == CutoverTransferUnplayed {
			_, err := reviewFixtureTransferTx(bounded, tx, football.FixtureTransfer{
				Binding:       football.FixtureBinding{FixtureID: input.FixtureID, Match: input.Match.Ref},
				ExpectedEpoch: input.ExpectedEpoch, NeverPlayedReviewed: true, Match: input.Match, ObservedAt: input.ObservedAt}, policy)
			if err != nil {
				return result, err
			}
		}
	}
	result.Current, err = loadFootballCutoverPlan(bounded, tx, manifest)
	if err != nil {
		return result, err
	}
	// A late legacy ingest must not leave an unreviewed new fixture behind.
	// This recheck complements, but cannot replace, the external pause/drain gate.
	if len(result.Current.Blocked) > 0 {
		return result, football.ErrSourceFence
	}
	result.Receipt = FootballCutoverReceipt{Version: 1, OperationID: request.OperationID, RequestHash: requestHash,
		ManifestHash: result.Current.ManifestHash, ExpectedToken: request.ExpectedToken,
		AppliedAt: appliedAt.UTC(), Committed: result.Current.Items}
	audit, err := auditlog.New(auditlog.KindFootballCutoverApplied, uuid.Nil, 0, result.Receipt)
	if err != nil {
		return result, err
	}
	if err := insertAuditLog(bounded, tx, audit); err != nil {
		return result, err
	}
	if err := tx.Commit(bounded); err != nil {
		return FootballCutoverResult{}, err
	}
	result.Applied = true
	return result, nil
}

// bindFootballCutoverTx preserves canonical IDs, names, priorities, event/media history and all existing source refs.
func bindFootballCutoverTx(ctx context.Context, tx pgx.Tx, input FootballCutoverFixture) error {
	for _, parent := range []struct {
		external      string
		id            int
		table, column string
	}{
		{string(input.Match.Home.ID), input.HomeTeamID, "team_source_refs", "team_id"},
		{string(input.Match.Away.ID), input.AwayTeamID, "team_source_refs", "team_id"},
		{string(input.Match.Competition.ID), input.CompetitionID, "competition_source_refs", "competition_id"},
	} {
		if err := bindFootballIdentityTx(ctx, tx, football.SourceESPN, parent.external, parent.id, parent.table, parent.column); err != nil {
			return err
		}
	}
	return bindFootballFixtureTx(ctx, tx, football.FixtureBinding{FixtureID: input.FixtureID, Match: input.Match.Ref})
}
