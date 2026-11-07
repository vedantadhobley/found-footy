// Package event is the domain layer for match events (goals, cards,
// substitutions, VAR reviews). Pure Go — no HTTP, no DB, no Temporal.
// Mirrors the schema's events + event_*_workflows tables.
//
// Every event has an immutable UUID referenced by media and workflows.
// Legacy events also have an immutable per-fixture natural key; native events
// instead bind one source occurrence and application generation. Native actor
// or clock refinements never rewrite that binding. The legacy reconciler keeps
// its existing remove/insert treatment of player-key changes.
package event

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"

	"github.com/google/uuid"
)

// Type is the API-Football event classification. Matches the event_type
// enum in the schema. API-Football sends lowercase (subst); ingest-side
// normalization title-cases before hitting the domain.
type Type string

const (
	TypeGoal          Type = "goal"
	TypeCard          Type = "card"
	TypeSubst         Type = "subst"
	TypeVar           Type = "var"
	TypeMissedPenalty Type = "missed penalty" // domain-only classification (vendor sends this under Type=Goal); see TrackableEventType
)

// Valid reports whether t is one of the known event types.
func (t Type) Valid() bool {
	switch t {
	case TypeGoal, TypeCard, TypeSubst, TypeVar, TypeMissedPenalty:
		return true
	}
	return false
}

// TrackableEventType classifies an already-decoded API-Football event
// by its typed Type + Detail + Comments, returning the domain
// event.Type to store OR the zero-value + false if we don't track
// this event.
//
// The Type + Detail params are the canonical enum values produced by
// apifootball.APIEventType / APIEventDetail — normalized at wire
// unmarshal so this function's switches use `==` on typed constants,
// no case-normalization needed. Comments stays a string (context-
// dependent per parent type); shootout filtering uses the typed
// predicate apifootball.HasPenaltyShootoutComment.
//
// Whitelist per docs/api-football/events-shape.md:
//
//	Goal + detail in {Normal Goal, Penalty, Own Goal} + no
//	  "Penalty Shootout" in comments                        → TypeGoal
//	Goal + detail = Missed Penalty + no "Penalty Shootout"  → TypeMissedPenalty
//	  (a saved penalty in open play is highlight-worthy;
//	  shootout misses are just shootout mechanics, filtered.)
//	Card + detail in {Red Card, Yellow-Red Card}             → TypeCard
//
// Everything else (yellow cards, substitutions, VAR events,
// penalty-shootout goals, or unknown enum values) → skip.
func TrackableEventType(apiType apifootball.APIEventType, apiDetail apifootball.APIEventDetail, apiComments string) (Type, bool) {
	switch apiType {
	case apifootball.EventTypeGoal:
		if apifootball.HasPenaltyShootoutComment(apiComments) {
			return "", false
		}
		switch apiDetail {
		case apifootball.DetailNormalGoal,
			apifootball.DetailPenalty,
			apifootball.DetailOwnGoal:
			return TypeGoal, true
		case apifootball.DetailMissedPenalty:
			return TypeMissedPenalty, true
		}
	case apifootball.EventTypeCard:
		if apiDetail == apifootball.DetailRedCard || apiDetail == apifootball.DetailYellowRedCard {
			return TypeCard, true
		}
	}
	return "", false
}

// RemovalReason captures why an event was marked removed. Matches the
// removal_reason enum in the schema.
type RemovalReason string

const (
	RemovalVAR       RemovalReason = "var"        // VAR reversed the call
	RemovalPolicy    RemovalReason = "policy"     // manual policy decision
	RemovalAssetGone RemovalReason = "asset_gone" // underlying asset deleted
)

// Valid reports whether r is one of the known removal reasons.
func (r RemovalReason) Valid() bool {
	switch r {
	case RemovalVAR, RemovalPolicy, RemovalAssetGone:
		return true
	}
	return false
}

// Team is a minimal team reference — just the fields events carry.
type Team struct {
	ID   int
	Name string
}

// Player is a possibly-unknown player reference. The API sometimes
// reports a goal with player.id = null before identifying the scorer;
// both fields are pointers to represent that legitimately-nullable
// state.
type Player struct {
	ID   *int
	Name *string
}

// Known retains the legacy player-key matcher/voting predicate. Native search
// and public presentation use Searchable instead of requiring identification.
func (p Player) Known() bool {
	return p.ID != nil && p.Name != nil
}

// Searchable requires a usable name, independently of optional provider identification.
// Known retains the legacy matcher contract until that provider path is retired.
func (p Player) Searchable() bool { return p.Name != nil && strings.TrimSpace(*p.Name) != "" }

// SourceBinding identifies one application generation of a native source occurrence.
// Player attribution and clock changes never manufacture or rewrite this identity.
type SourceBinding struct {
	OccurrenceID uuid.UUID
	Generation   int64
}

// Event is the domain type. Fields align with the events table for
// straightforward scanner mapping in the pg adapter. Nothing here
// depends on pgx or SQL.
type Event struct {
	ID         uuid.UUID
	FixtureID  int64
	NaturalKey string         // immutable after construction
	Native     *SourceBinding // mutually exclusive with the legacy natural key

	Type   Type
	Detail apifootball.APIEventDetail // canonical enum value from the vendor
	Team   Team
	Player Player
	// Assist — the assisting player (API-Football 'assist' field) when the
	// vendor reports one; zero-value Player (both nil) = no assist. Non-identity
	// metadata: deliberately NOT part of NaturalKey. Surfaced in the event DTO
	// and searchable via GET /api/v1/search alongside scorer/team/league.
	Assist Player
	Minute *int
	Extra  *int
	Period football.Period

	FirstSeenAt time.Time

	// Symmetric debounce counter, 0..3. Seeded to 1 on Insert.
	// RegisterEventPresence increments (cap 3). RegisterEventAbsence
	// decrements (floor 0). On hitting 0 the repo atomically soft-
	// deletes (sets Removed + RemovedReason + RemovedAt).
	DebounceCount int
	// DownstreamTriggered flips FALSE→TRUE exactly once, the moment
	// DebounceCount first reaches 3. Never flipped back — the workflows
	// it spawns run to their own completion regardless of subsequent
	// debounce oscillation.
	DownstreamTriggered bool

	// Legacy monitor_complete — kept during the O2 transition. New
	// callers use DownstreamTriggered.
	MonitorComplete  bool
	DownloadComplete bool // 10 download workflows registered
	Removed          bool
	RemovedReason    *RemovalReason
	RemovedAt        *time.Time

	// Telemetry is the JSONB column carrying per-event counters +
	// failure-class summaries. Kept as map[string]any to stay flexible
	// while the shape evolves.
	Telemetry map[string]any

	CreatedAt time.Time
	UpdatedAt time.Time
}

// ComposeNaturalKey builds the natural_key string. Format:
// "{team_id}_{player_id}_{type}_{seq}". Unknown player renders as
// "unknown" — differentiating pre-identification events from
// post-identification ones for the "player refinement" flow.
//
// seq is the per-(fixture, team, player, type) sequence — 1 for the
// first goal by this player, 2 for the second, etc. Assigned by the
// caller (usually orchestration counting existing events + 1).
func ComposeNaturalKey(teamID int, playerID *int, t Type, seq int) string {
	pid := "unknown"
	if playerID != nil {
		pid = strconv.Itoa(*playerID)
	}
	return fmt.Sprintf("%d_%s_%s_%d", teamID, pid, t, seq)
}

// New constructs a fresh Event with a new UUID + composed natural_key.
// seq is passed in because computing it requires knowing what other
// events exist in the fixture — that's a repo concern, not a domain
// concern. Callers do `count := repo.CountForNaturalKeyPrefix(...); e := New(..., count+1)`.
func New(
	fixtureID int64,
	team Team,
	player Player,
	eventType Type,
	detail apifootball.APIEventDetail,
	minute int,
	extra *int,
	seq int,
	at time.Time,
) *Event {
	utc := at.UTC()
	return &Event{
		ID:          uuid.New(),
		FixtureID:   fixtureID,
		NaturalKey:  ComposeNaturalKey(team.ID, player.ID, eventType, seq),
		Type:        eventType,
		Detail:      detail,
		Team:        team,
		Player:      player,
		Minute:      &minute,
		Extra:       extra,
		FirstSeenAt: utc,
		CreatedAt:   utc,
		UpdatedAt:   utc,
	}
}

// MutableFieldsChanged reports whether any provider-mutable, non-identity field
// differs between this stored event and a fresh observation of the SAME event
// (same natural_key): assist, minute, extra, detail. API-Football fills the
// assister in after the goal, and VAR shifts the minute/extra or reclassifies
// the detail — all AFTER first detection. The monitor re-persists these without
// touching identity: team/player/type live in the natural_key and are never
// refreshed here (a scorer change is a different event, handled as a new key).
// Guards the reconcile so it only writes + flags a fixture.update on a real
// delta, never per-cycle. See #199.
func (e *Event) MutableFieldsChanged(fresh *Event) bool {
	return !eqIntPtr(e.Assist.ID, fresh.Assist.ID) ||
		!eqStrPtr(e.Assist.Name, fresh.Assist.Name) ||
		!eqIntPtr(e.Minute, fresh.Minute) ||
		!eqIntPtr(e.Extra, fresh.Extra) ||
		e.Period != fresh.Period ||
		e.Detail != fresh.Detail
}

// eqIntPtr / eqStrPtr — nil-safe pointer equality (both nil = equal; one nil =
// not equal; else compare pointees).
func eqIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func eqStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
