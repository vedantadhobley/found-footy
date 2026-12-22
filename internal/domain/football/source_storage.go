// Source storage identities keep canonical ownership, reader claims and delivery order separate from football facts.
package football

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrSourceConflict rejects attempts to retarget an existing source identity.
	ErrSourceConflict = errors.New("football: source identity conflict")
	// ErrSourceFence rejects an expired, superseded or out-of-order source writer.
	ErrSourceFence = errors.New("football: source ownership fence rejected")
	// ErrSourceNotFound distinguishes an unmapped source match from unavailable transport.
	ErrSourceNotFound = errors.New("football: source binding not found")
	// ErrTerminalRevalidation keeps changed or unsettled historical finals parked;
	// a fresh HTTP document is not permission to repair their canonical history.
	ErrTerminalRevalidation = errors.New("football: terminal revalidation requires settled matching facts")
)

// FixtureBinding maps one reviewed external match to an existing canonical fixture.
// Binding does not establish provider authority or automatically match team names.
type FixtureBinding struct {
	FixtureID int64
	Match     MatchRef
}

// SourceOccurrence maps one immutable source match/play to one fixture. The
// optional current event is one ordinary application generation, not a second lifecycle.
type SourceOccurrence struct {
	ID                uuid.UUID
	FixtureID         int64
	Ref               OccurrenceRef
	LastGeneration    int64
	CurrentEventID    *uuid.UUID
	CurrentGeneration *int64
	Evidence          *IncidentEvidence
	AcceptedIncident  *Incident
}

// SourceEventCreate is an explicit canonical creation command, not a timer or
// correction policy. EventID is caller-owned for retries; source revision and
// generation expectations must still match before any cached result escapes.
type SourceEventCreate struct {
	EventID            uuid.UUID
	OccurrenceID       uuid.UUID
	ExpectedGeneration int64
	ExpectedRevision   int64
}

// SourceAuthority is an immutable fixture ownership assignment, not a reader process.
type SourceAuthority struct {
	FixtureBinding
	Epoch int64
}

// SourceFence identifies one admitted reader claim under one authority epoch.
// Generation is durable; an adapter's Run-local continuity cannot replace it.
type SourceFence struct {
	Authority  SourceAuthority
	Generation int64
	SessionID  uuid.UUID
}

// AcquisitionState is transport eligibility, independent of incident completeness or semantic health.
type AcquisitionState string

const (
	AcquisitionCatchingUp  AcquisitionState = "catching_up"
	AcquisitionReady       AcquisitionState = "ready"
	AcquisitionUnavailable AcquisitionState = "unavailable"
)

// SourceDelivery is one session-local ordered write. Ordinal advances for every
// update, including heartbeats/failures; wire MID alone cannot order them.
// Observation is optional on control traffic, never shorthand for empty inventory.
type SourceDelivery struct {
	Ordinal    int64
	Continuity int64
	State      AcquisitionState
	// MID fields remain zero for guarded terminal HTTP revalidation; a fresh
	// fetch is ordered by Ordinal, not a fabricated Fastcast message identity.
	WireMID        int64
	CheckpointMID  int64
	Baseline       bool
	ReceivedAt     time.Time
	WireReceivedAt *time.Time
	Observation    *Observation
	// DestructiveAllowed records application semantic eligibility for this
	// sample, not a source-provided field or permission to mutate canonical rows.
	// False stays omitted from legacy delivery hashes for retry compatibility.
	DestructiveAllowed bool `json:"destructive_allowed,omitempty"`
	// Failure is valid only on unavailable delivery. Omission preserves legacy
	// delivery hashes and never clears a previously recorded recovery hold.
	Failure *SourceFailure `json:"failure,omitempty"`
}

// SourceState is the latest-only durable acquisition record. State is effective
// at the database read: an expired lease is returned as unavailable. Retained
// Observation is diagnostic unless State is ready and the fence still holds.
type SourceState struct {
	Fence SourceFence
	SourceDelivery
	Revision   int64
	LeaseUntil *time.Time
	// TerminalSince anchors the current ordered terminal episode to database
	// receipt time. Gaps preserve it; a ready known nonterminal sample clears it.
	// This is retirement evidence, not the canonical display-recency timestamp.
	TerminalSince *time.Time
	// Recovery controls outlive a reader claim and release. RetryNotBefore uses
	// database receipt time; access refusal needs reviewed authority change or
	// exact-token operator recovery, never an automatic reader retry.
	RetryNotBefore *time.Time
	AccessRefused  bool
	LastFailure    SourceFailureReason
}

// ValidBinding checks identity shape without claiming a match crosswalk is correct.
func (b FixtureBinding) ValidBinding() bool {
	return b.FixtureID > 0 && validMatchRef(b.Match)
}

// Valid checks only source identity shape, never attribution, clock or chronology.
func (r OccurrenceRef) Valid() bool { return validMatchRef(r.Match) && validID(string(r.PlayID)) }
