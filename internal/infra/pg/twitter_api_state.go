// TwitterAPI.io search state fences execution owners and preserves paid page progress in downstream metadata.
package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
)

// ErrTwitterAPIStateConflict rejects stale executions and incompatible paid-search checkpoints.
var ErrTwitterAPIStateConflict = errors.New("twitter API search state conflict")

// twitterAPIStateReader shares exact checklist reads between pools and locked transactions.
type twitterAPIStateReader interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// twitterAPIStateMetadata keeps sibling source data opaque and decodes the selected source protocol only.
type twitterAPIStateMetadata struct {
	root    map[string]json.RawMessage
	sources map[string]json.RawMessage
	state   *discoverycontract.TwitterAPISearchState
	live    *discoverycontract.TwitterLiveSearchState
	pending bool
}

// LoadTwitterAPISearch reads v1 without claiming its execution. A v2 lane is
// nil here so version-aware recovery can load it separately; v1 Start refuses
// to overwrite it. An absent exact checklist is a typed missing identity.
func (p *Pool) LoadTwitterAPISearch(ctx context.Context, eventID uuid.UUID, workflowID string) (*discoverycontract.TwitterAPISearchState, error) {
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, ""); err != nil {
		return nil, err
	}
	metadata, err := loadTwitterAPIStateMetadata(ctx, p, eventID, workflowID, false)
	if err != nil {
		return nil, err
	}
	return metadata.state, nil
}

// StartTwitterAPISearch pins the first query and budgets or claims an existing
// lane without discarding its receipt. Replacement executions cannot reset a
// possibly sent request, and every subsequent write must use the new owner.
// Initial OwnerRunID/Revision fence the expected previous claim; both are empty
// for a new lane. A retry by the current owner remains idempotent.
func (p *Pool) StartTwitterAPISearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, initial discoverycontract.TwitterAPISearchState) (discoverycontract.TwitterAPISearchState, error) {
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, runID); err != nil || runID == "" {
		return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("invalid Twitter API search execution identity")
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("begin Twitter API search ownership: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if !metadata.pending {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	route, _, err := twitterPinnedRoute(metadata.root)
	if err != nil || (route.Mode != "" && (route.Mode != discoverycontract.TwitterAPI || route.Provider != discoverycontract.TwitterProviderIO)) {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterRouteConflict
	}
	if metadata.live != nil {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	if metadata.state == nil {
		pinned, _, err := twitterLivePinnedPolicy(metadata.root)
		if err != nil || pinned != nil {
			return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
		}
	}
	var next discoverycontract.TwitterAPISearchState
	var revision int64
	var owner string
	if metadata.state == nil {
		next, err = initialTwitterAPISearchState(ctx, tx, metadata, initial, runID)
	} else {
		next, revision, owner, err = claimTwitterAPISearchState(ctx, tx, *metadata.state, initial, runID)
	}
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if err := validateTwitterAPISearchState(next, eventID); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if err := validateTwitterAPIFixedFloor(metadata.root, next); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if metadata.state == nil || metadata.state.OwnerRunID != runID {
		if err := writeTwitterAPIState(ctx, tx, eventID, workflowID, metadata, revision, owner, next); err != nil {
			return discoverycontract.TwitterAPISearchState{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("commit Twitter API search ownership: %w", err)
	}
	return next, nil
}

// SaveTwitterAPISearch atomically replaces one owner's exact revision. The same
// committed payload can be retried, but neither an old owner nor a different
// payload at that revision can overwrite progress or restore a spent budget.
func (p *Pool) SaveTwitterAPISearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterAPISearchState) (discoverycontract.TwitterAPISearchState, error) {
	return p.saveTwitterAPISearch(ctx, eventID, workflowID, runID, expectedRevision, next, true)
}

// ReserveTwitterAPIPage authorizes a physical request only for a newly committed
// reservation. Unlike an ordinary checkpoint retry, an identical reservation
// that another delivery already committed is conflict, never a second permit.
func (p *Pool) ReserveTwitterAPIPage(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterAPISearchState) (discoverycontract.TwitterAPISearchState, error) {
	return p.saveTwitterAPISearch(ctx, eventID, workflowID, runID, expectedRevision, next, false)
}

// saveTwitterAPISearch shares immutable-state and owner checks while keeping
// physical-request authorization stricter than repeatable receipt checkpoints.
func (p *Pool) saveTwitterAPISearch(ctx context.Context, eventID uuid.UUID, workflowID, runID string, expectedRevision int64, next discoverycontract.TwitterAPISearchState, allowIdempotent bool) (discoverycontract.TwitterAPISearchState, error) {
	if err := validateTwitterAPIStateIdentity(eventID, workflowID, runID); err != nil || runID == "" ||
		expectedRevision < 1 || expectedRevision == math.MaxInt64 || next.Revision != expectedRevision+1 || next.OwnerRunID != runID {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	if err := validateTwitterAPISearchState(next, eventID); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("begin Twitter API search checkpoint: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	metadata, err := loadTwitterAPIStateMetadata(ctx, tx, eventID, workflowID, true)
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	current := metadata.state
	if !metadata.pending || current == nil || current.OwnerRunID != runID || !sameTwitterAPIImmutableState(*current, next) {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	if err := validateTwitterAPIFixedFloor(metadata.root, next); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if allowIdempotent && current.Revision == next.Revision && equalTwitterAPIState(*current, next) {
		return next, nil
	}
	if current.Revision != expectedRevision || !monotonicTwitterAPIState(*current, next) {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	if err := writeTwitterAPIState(ctx, tx, eventID, workflowID, metadata, expectedRevision, runID, next); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("commit Twitter API search checkpoint: %w", err)
	}
	return next, nil
}

// initialTwitterAPISearchState derives remaining allowance from existing browser progress, not caller counters.
func initialTwitterAPISearchState(ctx context.Context, tx pgx.Tx, metadata twitterAPIStateMetadata, initial discoverycontract.TwitterAPISearchState, runID string) (discoverycontract.TwitterAPISearchState, error) {
	if initial.OwnerRunID != "" || initial.Revision != 0 {
		return discoverycontract.TwitterAPISearchState{}, ErrTwitterAPIStateConflict
	}
	completed, err := twitterAPIStateCounter(metadata.root, "attempts_completed")
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	unavailable, err := twitterAPIStateCounter(metadata.root, "unavailable_attempts")
	if err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	if err := initial.Policy.Validate(); err != nil {
		return discoverycontract.TwitterAPISearchState{}, err
	}
	state := discoverycontract.TwitterAPISearchState{
		Version: initial.Version, Revision: 1, OwnerRunID: runID,
		AccountID: initial.AccountID, Query: initial.Query, QueryType: initial.QueryType,
		EarliestTweetAt: initial.EarliestTweetAt, Policy: initial.Policy,
		CompletedAttempts: completed, UnavailableAttempts: unavailable,
		MaxRequests: max(1, (initial.Policy.MaxAttempts-completed)*initial.Policy.MaxPages+(initial.Policy.MaxUnavailableAttempts-unavailable)),
	}
	if initial.Policy.MaxDuration > 0 {
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()+($1::bigint::text || ' microseconds')::interval`, twitterAPIMicroseconds(initial.Policy.MaxDuration)).Scan(&state.DeadlineAt); err != nil {
			return discoverycontract.TwitterAPISearchState{}, fmt.Errorf("read Twitter API search deadline: %w", err)
		}
		state.DeadlineAt = state.DeadlineAt.UTC()
	}
	state.Stopped = exhaustedTwitterAPIState(state)
	return state, nil
}

// claimTwitterAPISearchState preserves the pinned policy and pending receipt while fencing a replacement run.
func claimTwitterAPISearchState(ctx context.Context, tx pgx.Tx, current, initial discoverycontract.TwitterAPISearchState, runID string) (discoverycontract.TwitterAPISearchState, int64, string, error) {
	if current.AccountID != initial.AccountID || !current.EarliestTweetAt.Equal(initial.EarliestTweetAt) {
		return discoverycontract.TwitterAPISearchState{}, 0, "", ErrTwitterAPIStateConflict
	}
	if current.OwnerRunID == runID {
		return current, current.Revision, runID, nil
	}
	if current.Revision == math.MaxInt64 || current.OwnerRunID != initial.OwnerRunID || current.Revision != initial.Revision {
		return discoverycontract.TwitterAPISearchState{}, 0, "", ErrTwitterAPIStateConflict
	}
	next := current
	next.Revision++
	next.OwnerRunID = runID
	next.AllowSeenStop = false
	if current.RequestInFlight {
		next.RequestInFlight = false
		next.UnavailableAttempts++
		next.LastErrorClass = "uncertain_request"
		delay := next.YieldUnavailablePage()
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()+($1::bigint::text || ' microseconds')::interval`, twitterAPIMicroseconds(delay)).Scan(&next.NextRequestAt); err != nil {
			return discoverycontract.TwitterAPISearchState{}, 0, "", fmt.Errorf("read Twitter API request recovery time: %w", err)
		}
		next.NextRequestAt = next.NextRequestAt.UTC()
	}
	next.Stopped = next.Stopped || exhaustedTwitterAPIState(next)
	return next, current.Revision, current.OwnerRunID, nil
}

// loadTwitterAPIStateMetadata reads the exact checklist, locking it only for a bounded metadata mutation.
func loadTwitterAPIStateMetadata(ctx context.Context, db twitterAPIStateReader, eventID uuid.UUID, workflowID string, lock bool) (twitterAPIStateMetadata, error) {
	var metadata twitterAPIStateMetadata
	var raw []byte
	query := `SELECT metadata, completed_at IS NULL FROM event_downstream_workflows
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	if err := db.QueryRow(ctx, query, eventID, workflowID).Scan(&raw, &metadata.pending); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return metadata, event.ErrDownstreamWorkflowNotFound
		}
		return metadata, fmt.Errorf("read Twitter API search checkpoint: %w", err)
	}
	return decodeTwitterAPIStateMetadata(raw, eventID, metadata.pending)
}

// decodeTwitterAPIStateMetadata also validates evidence from a single-snapshot browser ownership query.
func decodeTwitterAPIStateMetadata(raw []byte, eventID uuid.UUID, pending bool) (twitterAPIStateMetadata, error) {
	metadata := twitterAPIStateMetadata{pending: pending}
	metadata.root = make(map[string]json.RawMessage)
	if len(raw) != 0 && !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &metadata.root); err != nil {
			return metadata, fmt.Errorf("invalid Twitter API checklist metadata")
		}
	}
	metadata.sources = make(map[string]json.RawMessage)
	if source, ok := metadata.root["sources"]; ok && !bytes.Equal(source, []byte("null")) {
		if err := json.Unmarshal(source, &metadata.sources); err != nil {
			return metadata, fmt.Errorf("invalid Twitter API source metadata")
		}
	}
	if state, ok := metadata.sources["twitterapi"]; ok {
		var header struct {
			Version int `json:"version"`
		}
		if bytes.Equal(state, []byte("null")) || json.Unmarshal(state, &header) != nil {
			return metadata, fmt.Errorf("invalid durable Twitter API search state")
		}
		switch header.Version {
		case discoverycontract.TwitterAPISearchVersion:
			if json.Unmarshal(state, &metadata.state) != nil || metadata.state == nil {
				return metadata, fmt.Errorf("invalid durable Twitter API search state")
			}
			if err := validateTwitterAPISearchState(*metadata.state, eventID); err != nil {
				return metadata, err
			}
		case discoverycontract.TwitterLiveSearchVersion:
			if json.Unmarshal(state, &metadata.live) != nil || metadata.live == nil {
				return metadata, fmt.Errorf("invalid durable live Twitter search state")
			}
			if err := validateTwitterLiveSearchState(*metadata.live, eventID); err != nil {
				return metadata, err
			}
		default:
			return metadata, fmt.Errorf("unsupported durable Twitter API search state")
		}
	}
	return metadata, nil
}

// writeTwitterAPIState preserves opaque siblings and mirrors legacy recovery counters in the same fenced update.
func writeTwitterAPIState(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, workflowID string, metadata twitterAPIStateMetadata, expectedRevision int64, expectedOwner string, state discoverycontract.TwitterAPISearchState) error {
	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode Twitter API search checkpoint")
	}
	metadata.root["attempts_completed"], _ = json.Marshal(state.CompletedAttempts)
	metadata.root["unavailable_attempts"], _ = json.Marshal(state.UnavailableAttempts)
	searchState := "rendered"
	if state.LastErrorClass != "" {
		searchState = "upstream_error"
	}
	metadata.root["last_search_state"], _ = json.Marshal(searchState)
	return writeTwitterAPILane(ctx, tx, eventID, workflowID, metadata, expectedRevision, expectedOwner, encoded)
}

// writeTwitterAPILane shares only fenced JSON persistence; each version owns its own progress semantics.
func writeTwitterAPILane(ctx context.Context, tx pgx.Tx, eventID uuid.UUID, workflowID string, metadata twitterAPIStateMetadata, expectedRevision int64, expectedOwner string, lane json.RawMessage) error {
	metadata.sources["twitterapi"] = lane
	sources, err := json.Marshal(metadata.sources)
	if err != nil {
		return fmt.Errorf("encode Twitter API source checkpoint")
	}
	metadata.root["sources"] = sources
	encoded, err := json.Marshal(metadata.root)
	if err != nil {
		return fmt.Errorf("encode Twitter API checklist checkpoint")
	}
	tag, err := tx.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=$3::jsonb
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2 AND completed_at IS NULL
		AND COALESCE((metadata#>>'{sources,twitterapi,revision}')::bigint,0)=$4
		AND COALESCE(metadata#>>'{sources,twitterapi,owner_run_id}','')=$5`, eventID, workflowID, encoded, expectedRevision, expectedOwner)
	if err != nil {
		return fmt.Errorf("write Twitter API search checkpoint: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrTwitterAPIStateConflict
	}
	return nil
}

// validateTwitterAPIStateIdentity checks stable parent identities without including private state in errors.
func validateTwitterAPIStateIdentity(eventID uuid.UUID, workflowID, runID string) error {
	if eventID == uuid.Nil || workflowID == "" || len(runID) > 128 {
		return fmt.Errorf("invalid Twitter API search execution identity")
	}
	return nil
}

// validateTwitterAPISearchState binds every retained candidate to the owning event.
func validateTwitterAPISearchState(state discoverycontract.TwitterAPISearchState, eventID uuid.UUID) error {
	if err := state.Validate(); err != nil {
		return err
	}
	if state.Receipt != nil {
		for _, candidate := range state.Receipt.Candidates {
			if candidate.EventID != eventID {
				return fmt.Errorf("twitter API receipt candidate has another parent event")
			}
		}
	}
	return nil
}

// validateTwitterAPIFixedFloor preserves a previously established browser/API boundary without adding time policy.
func validateTwitterAPIFixedFloor(root map[string]json.RawMessage, state discoverycontract.TwitterAPISearchState) error {
	return validateTwitterSearchFixedFloor(root, state.EarliestTweetAt)
}

// validateTwitterSearchFixedFloor shares only the immutable event boundary across source protocols.
func validateTwitterSearchFixedFloor(root map[string]json.RawMessage, floor time.Time) error {
	if raw, ok := root["search_window"]; ok {
		var window twittercontract.SearchWindow
		if json.Unmarshal(raw, &window) != nil || window.Validate() != nil || !window.EarliestTweetAt.Equal(floor) {
			return ErrTwitterAPIStateConflict
		}
	}
	return nil
}

// twitterAPIStateCounter accepts the same absent/null zero counters as legacy recovery reads.
func twitterAPIStateCounter(root map[string]json.RawMessage, key string) (int, error) {
	var value int
	if raw, ok := root[key]; ok && !bytes.Equal(raw, []byte("null")) {
		if json.Unmarshal(raw, &value) != nil || value < 0 {
			return 0, fmt.Errorf("invalid Twitter API recovery counter")
		}
	}
	return value, nil
}

// sameTwitterAPIImmutableState prevents query correction or config changes from silently replacing a paid scan.
func sameTwitterAPIImmutableState(current, next discoverycontract.TwitterAPISearchState) bool {
	return current.Version == next.Version && current.AccountID == next.AccountID && current.Query == next.Query &&
		current.QueryType == next.QueryType && current.EarliestTweetAt.Equal(next.EarliestTweetAt) &&
		current.DeadlineAt.Equal(next.DeadlineAt) && current.Policy == next.Policy && current.MaxRequests == next.MaxRequests
}

// monotonicTwitterAPIState protects cumulative budgets; page-local counters may reset after acknowledgement.
func monotonicTwitterAPIState(current, next discoverycontract.TwitterAPISearchState) bool {
	return next.CompletedAttempts >= current.CompletedAttempts && next.UnavailableAttempts >= current.UnavailableAttempts &&
		next.RequestsMade >= current.RequestsMade && next.LastRequestRevision >= current.LastRequestRevision &&
		next.LastAcknowledgedRevision >= current.LastAcknowledgedRevision && (!current.Stopped || next.Stopped)
}

// equalTwitterAPIState compares JSON structure, independent of PostgreSQL object-key ordering.
func equalTwitterAPIState(current, next discoverycontract.TwitterAPISearchState) bool {
	left, leftErr := json.Marshal(current)
	right, rightErr := json.Marshal(next)
	return leftErr == nil && rightErr == nil && bytes.Equal(left, right)
}

// exhaustedTwitterAPIState closes production after any pinned total allowance is spent.
func exhaustedTwitterAPIState(state discoverycontract.TwitterAPISearchState) bool {
	return state.CompletedAttempts >= state.Policy.MaxAttempts || state.UnavailableAttempts >= state.Policy.MaxUnavailableAttempts || state.RequestsMade >= state.MaxRequests
}
