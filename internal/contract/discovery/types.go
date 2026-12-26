// Package discovery owns the stable data contracts shared across discovery
// orchestration, activities, persistence, and workflow-spawning call sites.
package discovery

import (
	"time"

	"github.com/google/uuid"
)

// CandidateOutcome is the terminal class for one discovered video candidate.
// It lives in the shared contract package because workflows, activities, and
// atomic placement persistence all write the same durable vocabulary.
type CandidateOutcome string

const (
	OutcomePromoted   CandidateOutcome = "promoted"
	OutcomeDuplicate  CandidateOutcome = "duplicate"
	OutcomeSuperseded CandidateOutcome = "superseded"
	OutcomeRejected   CandidateOutcome = "rejected"
	OutcomeFailed     CandidateOutcome = "failed"

	// RejectReasonEventRemoved closes uncredited candidate work when the
	// provider retracts its owning event. It is shared by observation,
	// terminal-outcome, placement, replay, and removal transactions.
	RejectReasonEventRemoved = "event_removed"
)

// Terminal reports whether o is a schema-valid terminal candidate outcome.
func (o CandidateOutcome) Terminal() bool {
	switch o {
	case OutcomePromoted, OutcomeDuplicate, OutcomeSuperseded, OutcomeRejected, OutcomeFailed:
		return true
	default:
		return false
	}
}

// Credited reports whether o represents a candidate sighting assigned to a
// durable video asset. Superseded candidates retain their vote on the winner.
func (o CandidateOutcome) Credited() bool {
	switch o {
	case OutcomePromoted, OutcomeDuplicate, OutcomeSuperseded:
		return true
	default:
		return false
	}
}

// EventWorkflowInput carries the immutable event context supplied by the
// spawning monitor or prepared operator replay to EventWorkflow.
type EventWorkflowInput struct {
	EventID     uuid.UUID `json:"event_id"`
	FixtureID   int64     `json:"fixture_id"`
	PlayerName  string    `json:"player_name"`
	TeamName    string    `json:"team_name"`
	TeamID      int64     `json:"team_id"`
	Minute      int       `json:"minute"`        // API elapsed at the event.
	Extra       *int      `json:"extra"`         // Stoppage extra; nil outside stoppage.
	FirstSeenAt time.Time `json:"first_seen_at"` // Vendor observation time; zero in pre-FF-050 histories.
	// Nonempty only for operator preparation; execution must verify the exact
	// durable checklist before selecting an override. Old inputs omit this field.
	ReplaySearchSource ReplaySearchSource `json:"replay_search_source,omitempty"`
}

// CandidateEvidence preserves the first observation. An owned browser may
// resolve its pending permalink once, pairing the file with its own duration.
type CandidateEvidence struct {
	EventID               uuid.UUID
	FixtureID             int64
	SearchAttempt         int
	Query                 string
	TweetURL              string
	TweetText             string
	VideoPageURL          string
	DurationSeconds       float64
	Username              string
	AgeMinutesAtDiscovery float64
	// Reference chooses the source resolver. Nil retains historical Twitter
	// payloads. TweetURL remains the stable public URL in the compatibility
	// wire/storage shape; it is never an ESPN download locator.
	Reference *CandidateReference `json:"Reference,omitempty"`
	// BrowserWorkflowID fences StoreCandidate's deferred insert or resolution.
	// It is never a download or placement input.
	BrowserWorkflowID string `json:"browser_workflow_id,omitempty"`
	// BrowserMedia records attribution without changing the source resolver.
	BrowserMedia *BrowserMedia `json:"browser_media,omitempty"`
}
