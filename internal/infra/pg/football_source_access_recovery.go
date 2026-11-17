// Reviewed source-access recovery revokes one observed refusal atomically without changing authority or semantic health.
package pg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// SourceAccessExpectation is bounded compare-and-swap evidence, not a secret
// credential. A newer delivery, claim, authority, route or retry hint changes it.
type SourceAccessExpectation struct {
	Fence           football.SourceFence         `json:"fence"`
	Ordinal         int64                        `json:"ordinal"`
	DeliveryHash    string                       `json:"delivery_hash"`
	Failure         football.SourceFailureReason `json:"failure"`
	RetryNotBefore  *time.Time                   `json:"retry_not_before"`
	ReaderLeague    string                       `json:"reader_league"`
	RouteObservedAt time.Time                    `json:"route_observed_at"`
	AccessRefused   bool                         `json:"access_refused"`
}

// SourceAccessRecoveryPlan reports current admission independently of an old
// operation receipt. A cleared refusal may remain blocked by Retry-After.
type SourceAccessRecoveryPlan struct {
	FixtureID     int64                   `json:"fixture_id"`
	State         fixture.State           `json:"fixture_state"`
	Eligible      bool                    `json:"eligible"`
	ExpectedToken string                  `json:"expected_token"`
	Expected      SourceAccessExpectation `json:"expected"`
	Blocked       bool                    `json:"blocked"`
}

// SourceAccessRecoveryRequest requires explicit access review and the exact
// dry-run token. Apply never silently substitutes a fresh plan.
type SourceAccessRecoveryRequest struct {
	FixtureID      int64     `json:"fixture_id"`
	ExpectedToken  string    `json:"expected_token"`
	OperationID    uuid.UUID `json:"operation_id"`
	AccessReviewed bool      `json:"access_reviewed"`
}

// SourceAccessRecoveryReceipt is the typed fixture audit and durable retry
// receipt. Packet bodies and health envelopes never enter this record.
type SourceAccessRecoveryReceipt struct {
	Version       int                     `json:"version"`
	OperationID   uuid.UUID               `json:"operation_id"`
	RequestHash   string                  `json:"request_hash"`
	ExpectedToken string                  `json:"expected_token"`
	Before        SourceAccessExpectation `json:"before_expectation"`
	AfterFence    football.SourceFence    `json:"after_fence"`
	RecoveredAt   time.Time               `json:"recovered_at"`
}

// SourceAccessRecoveryResult distinguishes a new mutation from a historical
// receipt. AlreadyApplied does not mean that current source access is clear.
type SourceAccessRecoveryResult struct {
	Applied        bool                        `json:"applied"`
	AlreadyApplied bool                        `json:"already_applied"`
	Receipt        SourceAccessRecoveryReceipt `json:"receipt"`
	Current        SourceAccessRecoveryPlan    `json:"current"`
}

// PlanSourceAccessRecovery performs one read-only snapshot and generates no
// operation ID, reader, audit, source probe or acquisition credit.
func (r *FootballSourceRepo) PlanSourceAccessRecovery(ctx context.Context, fixtureID int64) (SourceAccessRecoveryPlan, error) {
	if fixtureID < 1 {
		return SourceAccessRecoveryPlan{}, football.ErrSourceConflict
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return loadSourceAccessRecoveryPlan(bounded, r.pool, fixtureID, false)
}

// RecoverSourceAccess clears only the reviewed refusal. Existing lock ordering
// serializes claims, delivery, authority and route changes with the receipt.
// A repeat returns its immutable receipt without touching any newer state.
func (r *FootballSourceRepo) RecoverSourceAccess(ctx context.Context, request SourceAccessRecoveryRequest) (SourceAccessRecoveryResult, error) {
	var result SourceAccessRecoveryResult
	if !validSourceAccessRecoveryRequest(request) {
		return result, football.ErrSourceConflict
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
	// The operation preserves policy bytes and never adopts a worker's shadow/
	// enforce mode. It still takes the same global-before-fixture lock order.
	var source string
	if err := tx.QueryRow(bounded, `SELECT source FROM football_source_health WHERE source='espn' FOR UPDATE`).Scan(&source); err != nil {
		return result, err
	}
	if err := lockFixtureMutation(bounded, tx, request.FixtureID); err != nil {
		return result, err
	}
	current, err := loadSourceAccessRecoveryPlan(bounded, tx, request.FixtureID, true)
	if err != nil {
		return result, err
	}
	requestHash, err := sourceAccessDigest(request)
	if err != nil {
		return result, err
	}
	var receiptFixture int64
	var raw []byte
	err = tx.QueryRow(bounded, `SELECT fixture_id,payload FROM event_log
		WHERE event_type=$1 AND payload->>'operation_id'=$2`,
		auditlog.KindFixtureSourceAccessRecovered.String(), request.OperationID.String()).Scan(&receiptFixture, &raw)
	if err == nil {
		if len(raw) > 16384 || json.Unmarshal(raw, &result.Receipt) != nil || receiptFixture != request.FixtureID ||
			result.Receipt.Version != 1 || result.Receipt.OperationID != request.OperationID || result.Receipt.RequestHash != requestHash ||
			result.Receipt.ExpectedToken != request.ExpectedToken || result.Receipt.AfterFence.Authority.FixtureID != request.FixtureID {
			return SourceAccessRecoveryResult{}, football.ErrSourceConflict
		}
		result.AlreadyApplied, result.Current = true, current
		return result, tx.Commit(bounded)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return result, err
	}
	if !current.Eligible || current.ExpectedToken != request.ExpectedToken {
		return result, football.ErrSourceFence
	}
	var recoveredAt time.Time
	if err := tx.QueryRow(bounded, `SELECT clock_timestamp()`).Scan(&recoveredAt); err != nil {
		return result, err
	}
	recoveredAt = recoveredAt.UTC()
	// A new nonlive fence prevents a released old reader or a replayed refusal
	// packet from becoming current again. Revision, health, terminal evidence,
	// source failure facts and every Retry-After timestamp remain untouched.
	_, err = tx.Exec(bounded, `UPDATE fixture_source_state SET
		session_generation=session_generation+1,session_id=$2,lease_until=clock_timestamp(),
		continuity=0,delivery_ordinal=0,wire_mid=0,checkpoint_mid=0,
		readiness='unavailable',destructive_allowed=false,baseline=true,
		normalized_observation=NULL,received_at=NULL,wire_received_at=NULL,delivery_hash=NULL,
		access_refused=false WHERE fixture_id=$1`, request.FixtureID, request.OperationID)
	if err != nil {
		return result, err
	}
	if err := resetNativeEvidenceTx(bounded, tx, current.Expected.Fence.Authority.FixtureBinding, recoveredAt); err != nil {
		return result, err
	}
	after, err := loadSourceAccessRecoveryPlan(bounded, tx, request.FixtureID, false)
	if err != nil {
		return result, err
	}
	result.Receipt = SourceAccessRecoveryReceipt{Version: 1, OperationID: request.OperationID,
		RequestHash: requestHash, ExpectedToken: request.ExpectedToken, Before: current.Expected,
		AfterFence: after.Expected.Fence, RecoveredAt: recoveredAt}
	audit, err := auditlog.New(auditlog.KindFixtureSourceAccessRecovered, uuid.Nil, request.FixtureID, result.Receipt)
	if err != nil {
		return result, err
	}
	if err := insertAuditLog(bounded, tx, audit); err != nil {
		return result, err
	}
	result.Applied, result.Current = true, after
	return result, tx.Commit(bounded)
}

// loadSourceAccessRecoveryPlan reads one MVCC snapshot; the apply caller also
// holds shared mutation locks and row-locks every mutable eligibility parent.
func loadSourceAccessRecoveryPlan(ctx context.Context, q sourceQuerier, fixtureID int64, lock bool) (SourceAccessRecoveryPlan, error) {
	plan := SourceAccessRecoveryPlan{FixtureID: fixtureID}
	plan.Expected.Fence.Authority.FixtureID = fixtureID
	var session *uuid.UUID
	var route *string
	var routeAt *time.Time
	var hash []byte
	var now time.Time
	query := `SELECT s.authority_epoch,a.source,a.external_id,s.session_generation,s.session_id,s.delivery_ordinal,
		s.delivery_hash,s.last_failure,s.retry_not_before,s.access_refused,r.reader_league,r.route_observed_at,f.state,clock_timestamp()
		FROM fixture_source_state s JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
		JOIN fixtures f ON f.id=s.fixture_id WHERE s.fixture_id=$1 AND r.is_current AND a.source='espn'`
	if lock {
		query += ` FOR UPDATE OF s,r,f`
	}
	err := q.QueryRow(ctx, query, fixtureID).Scan(&plan.Expected.Fence.Authority.Epoch, &plan.Expected.Fence.Authority.Match.Source,
		&plan.Expected.Fence.Authority.Match.ID, &plan.Expected.Fence.Generation, &session, &plan.Expected.Ordinal,
		&hash, &plan.Expected.Failure, &plan.Expected.RetryNotBefore, &plan.Expected.AccessRefused,
		&route, &routeAt, &plan.State, &now)
	if errors.Is(err, pgx.ErrNoRows) {
		return plan, football.ErrSourceFence
	}
	if err != nil {
		return plan, err
	}
	if session != nil {
		plan.Expected.Fence.SessionID = *session
	}
	if route != nil {
		plan.Expected.ReaderLeague = *route
	}
	if routeAt != nil {
		plan.Expected.RouteObservedAt = routeAt.UTC()
	}
	if plan.Expected.RetryNotBefore != nil {
		deadline := plan.Expected.RetryNotBefore.UTC()
		plan.Expected.RetryNotBefore = &deadline
	}
	plan.Expected.DeliveryHash = hex.EncodeToString(hash)
	plan.Blocked = plan.Expected.AccessRefused || (plan.Expected.RetryNotBefore != nil && plan.Expected.RetryNotBefore.After(now))
	plan.Eligible = plan.Expected.AccessRefused && plan.State != fixture.StateCompleted &&
		plan.Expected.Fence.Authority.ValidBinding() && plan.Expected.Fence.Authority.Epoch > 0 &&
		plan.Expected.Fence.Generation > 0 && plan.Expected.Fence.Generation < math.MaxInt64 && session != nil &&
		plan.Expected.Ordinal > 0 && len(hash) == sha256.Size && routeAt != nil &&
		football.ValidFeedRoute(plan.Expected.Fence.Authority.Match, plan.Expected.ReaderLeague)
	if plan.Eligible {
		plan.ExpectedToken, err = sourceAccessDigest(plan.Expected)
	}
	return plan, err
}

// validSourceAccessRecoveryRequest rejects malformed commands before any database access.
func validSourceAccessRecoveryRequest(request SourceAccessRecoveryRequest) bool {
	if len(request.ExpectedToken) != sha256.Size*2 {
		return false
	}
	decoded, err := hex.DecodeString(request.ExpectedToken)
	return request.FixtureID > 0 && request.AccessReviewed && request.OperationID != uuid.Nil &&
		err == nil && len(decoded) == sha256.Size && request.ExpectedToken == hex.EncodeToString(decoded)
}

// sourceAccessDigest hashes a canonical typed projection, not a raw source payload.
func sourceAccessDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}
