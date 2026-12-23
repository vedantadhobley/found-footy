// Reader claims and ordered deliveries use durable compare-and-swap fences and short database-time leases.
package pg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

const maximumSourceLease = 5 * time.Minute

// validSourceLease bounds crash-stale evidence; no default scheduling policy is installed here.
func validSourceLease(lease time.Duration) bool {
	return lease >= time.Second && lease <= maximumSourceLease
}

// ClaimSourceSession fences a successor with a caller-owned token and expected
// durable generation. Same-token retries are idempotent only while live; an
// expired or superseded token cannot silently claim another generation.
func (r *FootballSourceRepo) ClaimSourceSession(ctx context.Context, authority football.SourceAuthority, expectedGeneration int64, sessionID uuid.UUID, lease time.Duration) (football.SourceState, error) {
	var out football.SourceState
	if authority.Match.Source != football.SourceESPN || sessionID == uuid.Nil || expectedGeneration < 0 || expectedGeneration == math.MaxInt64 || !validSourceLease(lease) {
		return out, football.ErrSourceFence
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.lockNativeHealthTx(ctx, tx); err != nil {
		return out, err
	}
	if err := lockSourceAuthority(ctx, tx, authority); err != nil {
		return out, err
	}
	if err := requireManagedFeedActiveTx(ctx, tx, authority); err != nil {
		return out, err
	}
	if err := r.requireNativeHealthLane(ctx, tx, authority.FixtureID); err != nil {
		return out, err
	}
	current, live, _, err := loadSourceState(ctx, tx, authority.FixtureID)
	if err != nil {
		return out, err
	}
	if current.Fence.SessionID == sessionID {
		if !live || current.Fence.Generation != expectedGeneration+1 {
			return out, football.ErrSourceFence
		}
	} else if current.Fence.Generation != expectedGeneration {
		return out, football.ErrSourceFence
	}
	if held, err := sourceRecoveryHeld(ctx, tx, authority.FixtureID); err != nil {
		return out, err
	} else if held {
		return current, football.ErrSourceRecoveryHeld
	}
	if current.Fence.SessionID == sessionID {
		return current, tx.Commit(ctx)
	}
	_, err = tx.Exec(ctx, `UPDATE fixture_source_state SET session_generation=session_generation+1,
		session_id=$2,lease_until=clock_timestamp()+($3*interval '1 microsecond'),
		readiness='catching_up',destructive_allowed=false,continuity=0,delivery_ordinal=0,wire_mid=0,checkpoint_mid=0,
		baseline=true,normalized_observation=NULL,received_at=NULL,wire_received_at=NULL,delivery_hash=NULL
		WHERE fixture_id=$1`, authority.FixtureID, sessionID, lease.Microseconds())
	if err != nil {
		return out, err
	}
	var evidenceAt time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&evidenceAt); err != nil {
		return out, err
	}
	if err := resetNativeEvidenceTx(ctx, tx, authority.FixtureBinding, evidenceAt); err != nil {
		return out, err
	}
	out, live, _, err = loadSourceState(ctx, tx, authority.FixtureID)
	if err != nil {
		return out, err
	}
	if !live {
		return out, football.ErrSourceFence
	}
	return out, tx.Commit(ctx)
}

// PersistSourceDelivery validates the fence before duplicate handling. Replays
// of a committed ordinal cannot renew a lease or increment normalized revision.
func (r *FootballSourceRepo) PersistSourceDelivery(ctx context.Context, fence football.SourceFence, delivery football.SourceDelivery, lease time.Duration) (football.SourceState, error) {
	return r.persistSourceDelivery(ctx, fence, delivery, lease, 0)
}

// persistSourceDelivery shares receipts, health and the final lease fence with
// terminal HTTP revalidation. Only that guarded entry point accepts a document
// without a Fastcast MID; ordinary stream sequencing remains unchanged.
func (r *FootballSourceRepo) persistSourceDelivery(ctx context.Context, fence football.SourceFence, delivery football.SourceDelivery, lease, terminalGrace time.Duration) (football.SourceState, error) {
	var out football.SourceState
	if !validSourceLease(lease) || !validSourceDelivery(delivery) {
		return out, football.ErrSourceFence
	}
	if delivery.Observation != nil && (delivery.Observation.Validate() != nil || delivery.Observation.Match.Ref != fence.Authority.Match) {
		return out, football.ErrInvalidObservation
	}
	rawDelivery, err := json.Marshal(delivery)
	if err != nil {
		return out, err
	}
	hash := sha256.Sum256(rawDelivery)
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sourceHealth, err := r.lockNativeHealthTx(ctx, tx)
	if err != nil {
		return out, err
	}
	if err := lockSourceAuthority(ctx, tx, fence.Authority); err != nil {
		return out, err
	}
	if err := requireManagedFeedActiveTx(ctx, tx, fence.Authority); err != nil {
		return out, err
	}
	if err := r.requireNativeHealthLane(ctx, tx, fence.Authority.FixtureID); err != nil {
		return out, err
	}
	current, live, previousHash, err := loadSourceState(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return out, err
	}
	if !live || current.Fence != fence {
		return out, football.ErrSourceFence
	}
	if delivery.Ordinal == current.Ordinal && bytes.Equal(hash[:], previousHash) {
		return current, tx.Commit(ctx)
	}
	if delivery.State != football.AcquisitionUnavailable {
		if held, err := sourceRecoveryHeld(ctx, tx, fence.Authority.FixtureID); err != nil {
			return out, err
		} else if held {
			return current, football.ErrSourceRecoveryHeld
		}
	}
	if delivery.Ordinal != current.Ordinal+1 || delivery.Continuity < current.Continuity {
		return out, football.ErrSourceFence
	}
	if current.State == football.AcquisitionUnavailable && delivery.Continuity == current.Continuity && delivery.State != football.AcquisitionUnavailable {
		return out, football.ErrSourceFence
	}
	if delivery.Continuity > current.Continuity {
		if delivery.Continuity != current.Continuity+1 || delivery.State != football.AcquisitionCatchingUp || delivery.Observation != nil || delivery.WireMID != 0 {
			return out, football.ErrSourceFence
		}
		current.Observation = nil
	} else if delivery.WireMID < current.WireMID || (delivery.Observation != nil && delivery.WireMID <= current.WireMID && terminalGrace == 0) {
		return out, football.ErrSourceFence
	}
	if terminalGrace > 0 {
		if delivery.Observation == nil {
			return out, football.ErrTerminalRevalidation
		}
		// Keep the receipt hash over the original delivery. The archive guard
		// may preserve settled display fields in our private copy only.
		observation := *delivery.Observation
		observation.Inventory.Incidents = slices.Clone(observation.Inventory.Incidents)
		delivery.Observation = &observation
		if err := validateTerminalRevalidationTx(ctx, tx, current, delivery, terminalGrace); err != nil {
			return out, err
		}
	}
	var snapshot []byte
	revision := current.Revision
	if delivery.Observation != nil {
		before, _ := json.Marshal(current.Observation)
		after, _ := json.Marshal(delivery.Observation)
		if !bytes.Equal(before, after) {
			revision++
		}
		current.Observation = delivery.Observation
	}
	if current.Observation != nil {
		snapshot, err = json.Marshal(sourceObservation{Version: 1, Observation: *current.Observation})
		if err != nil {
			return out, err
		}
	}
	if delivery.State == football.AcquisitionReady && (current.State == football.AcquisitionUnavailable || current.Observation == nil || (delivery.Observation == nil && current.State != football.AcquisitionReady && delivery.WireMID <= current.WireMID)) {
		return out, football.ErrSourceFence
	}
	var evidenceAt time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&evidenceAt); err != nil {
		return out, err
	}
	if err := recordFixtureFeedPlayTx(ctx, tx, fence.Authority.FixtureBinding, delivery.Observation, evidenceAt); err != nil {
		return out, err
	}
	health, err := r.foldNativeHealthTx(ctx, tx, current, delivery, current.Observation, evidenceAt, sourceHealth, true)
	if err != nil {
		return out, err
	}
	if health != nil {
		if terminalGrace > 0 && health.AppliedPolicy != providerintegrity.PolicyTrusted {
			return out, football.ErrTerminalRevalidation
		}
		delivery.DestructiveAllowed = delivery.DestructiveAllowed && health.AppliedPolicy == providerintegrity.PolicyTrusted
	}
	if err := advanceNativeEvidenceTx(ctx, tx, fence, current, delivery, current.Observation, evidenceAt); err != nil {
		return out, err
	}
	terminalSince := sourceTerminalSince(current.TerminalSince, delivery.State, current.Observation, evidenceAt)
	failureReason, retryMicros := football.SourceFailureNone, int64(0)
	if delivery.Failure != nil {
		failureReason = delivery.Failure.Reason
		retryMicros = delivery.Failure.RetryAfter.Microseconds()
		// PostgreSQL timestamps have microsecond precision. Round a positive
		// fractional hint up rather than reconnecting before the source permits.
		if delivery.Failure.RetryAfter%time.Microsecond != 0 {
			retryMicros++
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE fixture_source_state SET continuity=$2,delivery_ordinal=$3,
		readiness=$4,wire_mid=$5,checkpoint_mid=$6,baseline=$7,received_at=$8,wire_received_at=$9,
		normalized_observation=$10,delivery_hash=$11,revision=$12,
		lease_until=clock_timestamp()+($13*interval '1 microsecond'),destructive_allowed=$14,
		retry_not_before=CASE WHEN $16::bigint>0 THEN GREATEST(retry_not_before,clock_timestamp()+($16::bigint*interval '1 microsecond'))
			WHEN $4='ready' THEN NULL ELSE retry_not_before END,
		access_refused=access_refused OR $15='access_denied',
		last_failure=CASE WHEN $15<>'' THEN $15 WHEN $4='ready' THEN '' ELSE last_failure END,
		terminal_since=$17
		WHERE fixture_id=$1 AND lease_until>clock_timestamp()`,
		fence.Authority.FixtureID, delivery.Continuity, delivery.Ordinal, delivery.State, delivery.WireMID,
		delivery.CheckpointMID, delivery.Baseline, delivery.ReceivedAt, delivery.WireReceivedAt,
		snapshot, hash[:], revision, lease.Microseconds(), delivery.DestructiveAllowed, failureReason, retryMicros, terminalSince)
	if err != nil {
		return out, err
	}
	if tag.RowsAffected() != 1 {
		return out, football.ErrSourceFence
	}
	out, live, _, err = loadSourceState(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return out, err
	}
	if !live {
		return out, football.ErrSourceFence
	}
	return out, tx.Commit(ctx)
}

// sourceTerminalSince folds every ready phase, including changes hidden between
// owner reads. Unknown facts and unavailable acquisition cannot prove resumption.
func sourceTerminalSince(previous *time.Time, state football.AcquisitionState, observation *football.Observation, at time.Time) *time.Time {
	if state != football.AcquisitionReady || observation == nil {
		return previous
	}
	switch observation.Match.Phase {
	case football.PhaseFinished, football.PhaseCancelled, football.PhaseAbandoned, football.PhaseAwarded:
		if previous == nil {
			return &at
		}
		return previous
	case football.PhaseUnknown:
		return previous
	default:
		return nil
	}
}

// ReleaseSourceSession removes eligibility and heavy state without touching a successor's claim.
func (r *FootballSourceRepo) ReleaseSourceSession(ctx context.Context, fence football.SourceFence) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := r.lockNativeHealthTx(ctx, tx); err != nil {
		return err
	}
	if err := lockSourceAuthority(ctx, tx, fence.Authority); err != nil {
		return err
	}
	current, _, _, err := loadSourceState(ctx, tx, fence.Authority.FixtureID)
	if err != nil {
		return err
	}
	if current.Fence != fence {
		return football.ErrSourceFence
	}
	_, err = tx.Exec(ctx, `UPDATE fixture_source_state SET readiness='unavailable',destructive_allowed=false,
		lease_until=LEAST(lease_until,clock_timestamp()),normalized_observation=NULL
		WHERE fixture_id=$1`, fence.Authority.FixtureID)
	if err != nil {
		return err
	}
	var evidenceAt time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&evidenceAt); err != nil {
		return err
	}
	if err := resetNativeEvidenceTx(ctx, tx, fence.Authority.FixtureBinding, evidenceAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// validSourceDelivery keeps persisted control/version metadata bounded and explicit.
func validSourceDelivery(d football.SourceDelivery) bool {
	if d.Ordinal < 1 || d.Continuity < 1 || d.ReceivedAt.IsZero() || d.WireMID < 0 || d.CheckpointMID < 0 || d.CheckpointMID > d.WireMID || d.WireMID > 999999999999 {
		return false
	}
	if d.Failure != nil && (d.State != football.AcquisitionUnavailable || !d.Failure.Valid()) {
		return false
	}
	return d.State == football.AcquisitionCatchingUp || d.State == football.AcquisitionReady || d.State == football.AcquisitionUnavailable
}

// sourceRecoveryHeld evaluates controls under the shared fixture lock using
// database time. Neither worker clock skew nor a fresh token bypasses a hold.
func sourceRecoveryHeld(ctx context.Context, tx sourceQuerier, fixtureID int64) (bool, error) {
	var held bool
	err := tx.QueryRow(ctx, `SELECT access_refused OR COALESCE(retry_not_before>clock_timestamp(),false)
		FROM fixture_source_state WHERE fixture_id=$1`, fixtureID).Scan(&held)
	return held, err
}
