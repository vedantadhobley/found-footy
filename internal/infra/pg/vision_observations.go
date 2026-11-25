// Durable exact-input observations share finite inference attempts without sharing event verdicts.
package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	discovery "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// ErrVisionObservationConflict fences stale ownership and incompatible durable input.
var ErrVisionObservationConflict = errors.New("vision observation ownership conflict")

// ErrVisionObservationMissing rejects a lost bound generation instead of refunding its attempts.
var ErrVisionObservationMissing = errors.New("bound vision observation generation missing")

// VisionObservationState distinguishes extraction work from event-specific content decisions.
type VisionObservationState string

const (
	VisionObservationPending VisionObservationState = "pending"
	VisionObservationReady   VisionObservationState = "ready"
	VisionObservationFailed  VisionObservationState = "failed"
)

// AcquireVisionObservationInput supplies this caller's own prepared clip and event context.
type AcquireVisionObservationInput struct {
	Evidence   discovery.CandidateEvidence
	WorkflowID string
	Binding    vision.ObservationBinding
	OwnerToken uuid.UUID
}

// VisionObservationSnapshot contains reusable observations, never another event's verdict or binding.
type VisionObservationSnapshot struct {
	State               VisionObservationState
	Acquired            bool
	ProtectedGeneration bool
	Binding             vision.ObservationBinding
	Result              *vision.ObservationResult
	Attempts            int
	RequestTimeout      time.Duration
	NotBefore           time.Time
	LeaseUntil          time.Time
	FailureStage        string
	FailureClass        string
}

// observationRow is private database state; its first owner's runtime policy governs shared retries.
type observationRow struct {
	id           uuid.UUID
	key          string
	manifest     vision.ObservationManifest
	policy       vision.ObservationPolicy
	state        VisionObservationState
	owner        *uuid.UUID
	lease        *time.Time
	attempts     int
	notBefore    time.Time
	expires      time.Time
	result       *vision.ObservationResult
	stage, class string
}

// ResolveVisionObservationPolicy pins explicit disabled state and refuses to upgrade legacy progress.
func (p *Pool) ResolveVisionObservationPolicy(ctx context.Context, eventID uuid.UUID, workflowID string, proposed *vision.ObservationPolicy) (*vision.ObservationPolicy, error) {
	if eventID == uuid.Nil || workflowID == "" {
		return nil, ErrVisionObservationConflict
	}
	if proposed != nil {
		if err := proposed.Validate(); err != nil {
			return nil, err
		}
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var raw []byte
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT COALESCE(metadata,'{}'::jsonb),completed_at IS NULL FROM event_downstream_workflows WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2 FOR UPDATE`, eventID, workflowID).Scan(&raw, &pending); err != nil {
		return nil, err
	}
	if !pending {
		return nil, ErrVisionObservationConflict
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
		return nil, ErrVisionObservationConflict
	}
	if pinned, ok := metadata["vision_reuse"]; ok {
		if bytes.Equal(bytes.TrimSpace(pinned), []byte("null")) {
			return nil, tx.Commit(ctx)
		}
		var policy vision.ObservationPolicy
		if json.Unmarshal(pinned, &policy) != nil || policy.Validate() != nil {
			return nil, ErrVisionObservationConflict
		}
		return &policy, tx.Commit(ctx)
	}
	var candidates bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_search_candidates WHERE event_id=$1)`, eventID).Scan(&candidates); err != nil {
		return nil, err
	}
	legacy := candidates
	for _, name := range []string{"search_window", "sources", "attempts_completed", "unavailable_attempts"} {
		if _, ok := metadata[name]; ok {
			legacy = true
		}
	}
	var pinned *vision.ObservationPolicy
	if !legacy && proposed != nil && proposed.Enabled {
		pinned = proposed
	}
	encoded, err := json.Marshal(pinned)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(COALESCE(metadata,'{}'::jsonb),'{vision_reuse}',$3::jsonb,true) WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, eventID, workflowID, encoded); err != nil {
		return nil, err
	}
	return pinned, tx.Commit(ctx)
}

// AcquireVisionObservation ensures candidate ownership and binds its exact generation before inference.
func (p *Pool) AcquireVisionObservation(ctx context.Context, in AcquireVisionObservationInput) (VisionObservationSnapshot, error) {
	out, err := p.acquireVisionObservation(ctx, in)
	if err == nil {
		// Cleanup is best-effort after the ownership transaction has released its locks.
		// A cleanup outage cannot revoke an already-committed model reservation.
		_, _ = p.CleanupVisionObservations(ctx, 8)
	}
	return out, err
}

// acquireVisionObservation keeps reservation and pending-candidate binding in one short transaction.
func (p *Pool) acquireVisionObservation(ctx context.Context, in AcquireVisionObservationInput) (VisionObservationSnapshot, error) {
	var out VisionObservationSnapshot
	if in.OwnerToken == uuid.Nil || in.WorkflowID == "" || in.Binding.ValidatePrepared() != nil || in.Binding.EventID != in.Evidence.EventID || in.Binding.FixtureID != in.Evidence.FixtureID || in.Binding.TweetURL != in.Evidence.TweetURL {
		return out, ErrVisionObservationConflict
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	removed, err := lockCandidateEvent(ctx, tx, in.Evidence.EventID, in.Evidence.FixtureID)
	if err != nil {
		return out, err
	}
	if removed {
		return out, ErrVisionObservationConflict
	}
	var pinned []byte
	if err := tx.QueryRow(ctx, `SELECT metadata->'vision_reuse' FROM event_downstream_workflows WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2 AND completed_at IS NULL FOR UPDATE`, in.Evidence.EventID, in.WorkflowID).Scan(&pinned); err != nil {
		return out, err
	}
	if !sameObservationJSON(pinned, in.Binding.Policy) {
		return out, ErrVisionObservationConflict
	}
	if _, err := insertCandidateObservation(ctx, tx, in.Evidence); err != nil {
		return out, err
	}
	var bound *uuid.UUID
	var processing []byte
	var outcome string
	if err := tx.QueryRow(ctx, `SELECT vision_observation_id,vision_processing,outcome_class FROM event_search_candidates WHERE event_id=$1 AND tweet_url=$2 FOR UPDATE`, in.Evidence.EventID, in.Evidence.TweetURL).Scan(&bound, &processing, &outcome); err != nil {
		return out, err
	}
	if outcome != "pending" {
		return out, ErrVisionObservationConflict
	}
	if bound != nil {
		var binding vision.ObservationBinding
		if json.Unmarshal(processing, &binding) != nil || binding.Validate() != nil || binding.ObservationID != *bound || binding.Key != in.Binding.Key {
			return out, ErrVisionObservationConflict
		}
		prepared := binding
		prepared.ObservationID = in.Binding.ObservationID
		if !sameObservationJSON(mustObservationJSON(prepared), in.Binding) {
			return out, ErrVisionObservationConflict
		}
		in.Binding = binding
	} else if in.Binding.ObservationID != uuid.Nil {
		return out, ErrVisionObservationMissing
	}
	// Serialize absent-row creation and bounded replacement without a second cache table.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,704114))`, in.Binding.Key); err != nil {
		return out, err
	}
	row, err := loadObservationRow(ctx, tx, in.Binding.Key, uuid.Nil, true)
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return out, err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if bound != nil {
			return out, ErrVisionObservationMissing
		}
		row = observationRow{id: uuid.New(), key: in.Binding.Key, manifest: in.Binding.Manifest, policy: in.Binding.Policy, state: "pending", notBefore: now, expires: now.Add(in.Binding.Policy.ReuseTTL)}
		if err := insertObservationRow(ctx, tx, row, now); err != nil {
			return out, err
		}
	} else if err != nil {
		return out, err
	}
	if bound != nil && row.id != *bound {
		return out, ErrVisionObservationMissing
	}
	if !sameObservationJSON(mustObservationJSON(row.manifest), in.Binding.Manifest) {
		return out, ErrVisionObservationConflict
	}
	if bound == nil && ((row.state == "ready" && !now.Before(row.expires)) || (row.state == "failed" && !now.Before(row.notBefore))) {
		var protected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_search_candidates WHERE vision_observation_id=$1)`, row.id).Scan(&protected); err != nil {
			return out, err
		}
		if protected {
			out = snapshotObservation(row)
			out.State = "pending"
			out.Result = nil
			out.ProtectedGeneration = true
			out.Binding = in.Binding
			out.NotBefore = now.Add(in.Binding.Policy.PollInterval)
			return out, tx.Commit(ctx)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM vision_observations WHERE id=$1`, row.id); err != nil {
			return out, err
		}
		row = observationRow{id: uuid.New(), key: in.Binding.Key, manifest: in.Binding.Manifest, policy: in.Binding.Policy, state: "pending", notBefore: now, expires: now.Add(in.Binding.Policy.ReuseTTL)}
		if err := insertObservationRow(ctx, tx, row, now); err != nil {
			return out, err
		}
	}
	if row.state == "pending" && (row.lease == nil || !now.Before(*row.lease)) && !now.Before(row.notBefore) {
		if row.attempts >= row.policy.MaxModelAttempts {
			row.state = "failed"
			row.stage = "model_request"
			row.class = "timeout"
			row.lease = nil
			row.notBefore = now.Add(row.policy.FailureCooldown)
			row.expires = row.notBefore
			if _, err := tx.Exec(ctx, `UPDATE vision_observations SET state='failed',lease_until=NULL,not_before=$2,expires_at=$2,failure_stage=$3,failure_class=$4 WHERE id=$1`, row.id, row.notBefore, row.stage, row.class); err != nil {
				return out, err
			}
		} else {
			if row.owner != nil && *row.owner == in.OwnerToken {
				return out, ErrVisionObservationConflict
			}
			row.attempts++
			row.owner = &in.OwnerToken
			until := now.Add(row.policy.LeaseDuration)
			row.lease = &until
			if _, err := tx.Exec(ctx, `UPDATE vision_observations SET owner_token=$2,lease_until=$3,attempts=$4 WHERE id=$1`, row.id, in.OwnerToken, until, row.attempts); err != nil {
				return out, err
			}
			out.Acquired = true
		}
	}
	in.Binding.ObservationID = row.id
	if in.Binding.Validate() != nil {
		return out, ErrVisionObservationConflict
	}
	if bound == nil {
		if _, err := tx.Exec(ctx, `UPDATE event_search_candidates SET vision_processing=$3::jsonb,vision_observation_id=$4 WHERE event_id=$1 AND tweet_url=$2`, in.Evidence.EventID, in.Evidence.TweetURL, mustObservationJSON(in.Binding), row.id); err != nil {
			return out, err
		}
	}
	acquired := out.Acquired
	out = snapshotObservation(row)
	out.Acquired = acquired
	out.Binding = in.Binding
	return out, tx.Commit(ctx)
}

// ReadVisionObservation reads an exact retained generation even after its reuse expiry.
func (p *Pool) ReadVisionObservation(ctx context.Context, key string, id uuid.UUID) (VisionObservationSnapshot, error) {
	if id == uuid.Nil || len(key) != 64 {
		return VisionObservationSnapshot{}, ErrVisionObservationMissing
	}
	row, err := loadObservationRow(ctx, p, key, id, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return VisionObservationSnapshot{}, ErrVisionObservationMissing
	}
	if err != nil {
		return VisionObservationSnapshot{}, err
	}
	return snapshotObservation(row), nil
}

// CompleteVisionObservation commits only one live owner; identical lost-completion retries are idempotent.
func (p *Pool) CompleteVisionObservation(ctx context.Context, id, owner uuid.UUID, result vision.ObservationResult) (VisionObservationSnapshot, error) {
	if result.Validate() != nil || result.ID != id || owner == uuid.Nil {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return VisionObservationSnapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := loadObservationRow(ctx, tx, result.Key, id, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return VisionObservationSnapshot{}, ErrVisionObservationMissing
	}
	if err != nil {
		return VisionObservationSnapshot{}, err
	}
	if row.owner == nil || *row.owner != owner || !sameObservationJSON(mustObservationJSON(row.manifest), result.Manifest) {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	if row.state == "ready" {
		if !sameObservationJSON(mustObservationJSON(row.result), result) {
			return VisionObservationSnapshot{}, ErrVisionObservationConflict
		}
		return snapshotObservation(row), tx.Commit(ctx)
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return VisionObservationSnapshot{}, err
	}
	if row.state != "pending" || row.lease == nil || !now.Before(*row.lease) {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	row.state = "ready"
	row.result = &result
	row.lease = nil
	row.expires = now.Add(row.policy.ReuseTTL)
	row.stage = ""
	row.class = ""
	if _, err := tx.Exec(ctx, `UPDATE vision_observations SET state='ready',lease_until=NULL,result=$2::jsonb,expires_at=$3,completed_at=$4,failure_stage='',failure_class='' WHERE id=$1`, id, mustObservationJSON(result), row.expires, now); err != nil {
		return VisionObservationSnapshot{}, err
	}
	return snapshotObservation(row), tx.Commit(ctx)
}

// FailVisionObservation records infrastructure failure and preserves its already-reserved shared attempt.
func (p *Pool) FailVisionObservation(ctx context.Context, id, owner uuid.UUID, stage, class string, retryable bool, retryAfter time.Duration) (VisionObservationSnapshot, error) {
	if id == uuid.Nil || owner == uuid.Nil || len(stage) == 0 || len(stage) > 64 || len(class) == 0 || len(class) > 64 || retryAfter < 0 || retryAfter > time.Hour {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return VisionObservationSnapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := loadObservationRow(ctx, tx, "", id, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return VisionObservationSnapshot{}, ErrVisionObservationMissing
	}
	if err != nil {
		return VisionObservationSnapshot{}, err
	}
	if row.owner == nil || *row.owner != owner {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	if row.lease == nil {
		if row.stage != stage || row.class != class {
			return VisionObservationSnapshot{}, ErrVisionObservationConflict
		}
		return snapshotObservation(row), tx.Commit(ctx)
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return VisionObservationSnapshot{}, err
	}
	if row.state != "pending" || !now.Before(*row.lease) {
		return VisionObservationSnapshot{}, ErrVisionObservationConflict
	}
	row.stage = stage
	row.class = class
	row.lease = nil
	if !retryable || row.attempts >= row.policy.MaxModelAttempts {
		row.state = "failed"
		row.notBefore = now.Add(row.policy.FailureCooldown)
		row.expires = row.notBefore
	} else {
		delay := row.policy.RetryInitial
		for n := 1; n < row.attempts; n++ {
			delay = min(time.Hour, delay*2)
		}
		row.notBefore = now.Add(max(delay, retryAfter))
		if row.expires.Before(row.notBefore) {
			row.expires = row.notBefore
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE vision_observations SET state=$2,lease_until=NULL,not_before=$3,expires_at=$4,failure_stage=$5,failure_class=$6 WHERE id=$1`, id, row.state, row.notBefore, row.expires, row.stage, row.class); err != nil {
		return VisionObservationSnapshot{}, err
	}
	return snapshotObservation(row), tx.Commit(ctx)
}

// CleanupVisionObservations deletes a small expired, unleased, unreferenced batch without blocking owners.
func (p *Pool) CleanupVisionObservations(ctx context.Context, limit int) (int64, error) {
	if limit < 1 || limit > 100 {
		return 0, fmt.Errorf("invalid observation cleanup limit")
	}
	tag, err := p.Exec(ctx, `WITH doomed AS (SELECT o.id FROM vision_observations o WHERE o.expires_at<=clock_timestamp() AND o.not_before<=clock_timestamp() AND (o.lease_until IS NULL OR o.lease_until<=clock_timestamp()) AND NOT EXISTS(SELECT 1 FROM event_search_candidates c WHERE c.vision_observation_id=o.id) ORDER BY o.expires_at,o.id FOR UPDATE OF o SKIP LOCKED LIMIT $1) DELETE FROM vision_observations o USING doomed d WHERE o.id=d.id`, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// observationQuery shares row decoding across transactional ownership and read-only polling.
type observationQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// loadObservationRow validates every durable payload before a caller can reuse it.
func loadObservationRow(ctx context.Context, db observationQuery, key string, id uuid.UUID, lock bool) (observationRow, error) {
	var r observationRow
	var manifest, policy, result []byte
	query := `SELECT id,input_key,manifest,policy,state,owner_token,lease_until,attempts,not_before,expires_at,result,failure_stage,failure_class FROM vision_observations WHERE ($1='' OR input_key=$1) AND ($2::uuid IS NULL OR id=$2)`
	if lock {
		query += ` FOR UPDATE`
	}
	err := db.QueryRow(ctx, query, key, nullableUUID(id)).Scan(&r.id, &r.key, &manifest, &policy, &r.state, &r.owner, &r.lease, &r.attempts, &r.notBefore, &r.expires, &result, &r.stage, &r.class)
	if err != nil {
		return r, err
	}
	if json.Unmarshal(manifest, &r.manifest) != nil || json.Unmarshal(policy, &r.policy) != nil || r.manifest.Validate() != nil || r.policy.Validate() != nil {
		return r, ErrVisionObservationConflict
	}
	actual, err := r.manifest.Key()
	if err != nil || actual != r.key {
		return r, ErrVisionObservationConflict
	}
	if len(result) > 0 {
		var value vision.ObservationResult
		if json.Unmarshal(result, &value) != nil || value.Validate() != nil || value.ID != r.id || value.Key != r.key || !sameObservationJSON(manifest, value.Manifest) {
			return r, ErrVisionObservationConflict
		}
		r.result = &value
	}
	return r, nil
}

// insertObservationRow creates an unreserved generation; the enclosing transaction reserves its first attempt.
func insertObservationRow(ctx context.Context, tx pgx.Tx, r observationRow, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO vision_observations(id,input_key,manifest,policy,state,attempts,not_before,expires_at,created_at) VALUES($1,$2,$3::jsonb,$4::jsonb,'pending',0,$5,$6,$5)`, r.id, r.key, mustObservationJSON(r.manifest), mustObservationJSON(r.policy), now, r.expires)
	return err
}

// snapshotObservation deliberately excludes persisted policy and event-specific caller context.
func snapshotObservation(r observationRow) VisionObservationSnapshot {
	out := VisionObservationSnapshot{State: r.state, Result: r.result, Attempts: r.attempts, RequestTimeout: r.policy.RequestTimeout, NotBefore: r.notBefore, FailureStage: r.stage, FailureClass: r.class}
	if r.lease != nil {
		out.LeaseUntil = *r.lease
		if now := time.Now().UTC(); now.Before(*r.lease) {
			out.NotBefore = minObservationTime(*r.lease, now.Add(r.policy.PollInterval))
		}
	}
	return out
}

// minObservationTime bounds a waiter poll without reserving a second compute owner.
func minObservationTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// mustObservationJSON is used only after typed validation has excluded unsupported JSON values.
func mustObservationJSON(value any) []byte { data, _ := json.Marshal(value); return data }

// sameObservationJSON compares semantic JSON because PostgreSQL normalizes object ordering.
func sameObservationJSON(data []byte, value any) bool {
	var left, right any
	leftDecoder := json.NewDecoder(bytes.NewReader(data))
	rightDecoder := json.NewDecoder(bytes.NewReader(mustObservationJSON(value)))
	leftDecoder.UseNumber()
	rightDecoder.UseNumber()
	if leftDecoder.Decode(&left) != nil || rightDecoder.Decode(&right) != nil {
		return false
	}
	a, _ := json.Marshal(left)
	b, _ := json.Marshal(right)
	return bytes.Equal(a, b)
}
