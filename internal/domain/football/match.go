// Match observations retain source identity, football phase and nullable facts without vendor enums.
package football

import "time"

// Source identifies the two concrete migration inputs, not a provider registry.
type Source string

const (
	SourceESPN        Source = "espn"
	SourceAPIFootball Source = "api-football" // Transitional input; has no source play ID.
)

// Distinct opaque ID types prevent accidental match/team/player/play substitution.
type (
	MatchID       string
	TeamID        string
	PlayerID      string
	PlayID        string
	CompetitionID string
)

// MatchRef identifies one source match, never our public fixture number.
type MatchRef struct {
	Source Source  `json:"source"`
	ID     MatchID `json:"id"`
}

// Phase describes football progress, independently of our fixture processing state.
type Phase string

const (
	PhaseUnknown     Phase = "unknown"
	PhaseScheduled   Phase = "scheduled"
	PhasePlaying     Phase = "playing"
	PhaseInterval    Phase = "interval"
	PhaseShootout    Phase = "shootout"
	PhaseFinished    Phase = "finished"
	PhasePostponed   Phase = "postponed"
	PhaseSuspended   Phase = "suspended"
	PhaseInterrupted Phase = "interrupted"
	PhaseCancelled   Phase = "cancelled"
	PhaseAbandoned   Phase = "abandoned"
	PhaseAwarded     Phase = "awarded"
)

// FinalStage records explicit final-result meaning independently of an optional
// clock period. A missing period cannot turn a penalty or extra-time final into FT.
type FinalStage string

const (
	FinalStageUnknown    FinalStage = ""
	FinalStageRegulation FinalStage = "regulation"
	FinalStageExtraTime  FinalStage = "extra_time"
	FinalStagePenalties  FinalStage = "penalties"
)

// Period names the source-supported period; an empty value means unknown, not first half.
type Period string

const (
	PeriodUnknown     Period = ""
	PeriodFirstHalf   Period = "first_half"
	PeriodSecondHalf  Period = "second_half"
	PeriodExtraFirst  Period = "extra_first"
	PeriodExtraSecond Period = "extra_second"
	PeriodShootout    Period = "shootout"
)

// Clock carries a base match minute and added minutes separately. Incident
// minutes are ordinal event minutes; Match minutes are the current source
// display minute. Neither field invents unavailable source precision.
// Nil minute means unavailable, whereas a pointer to zero is known zero. The
// adapter normalizes literal source clocks; this type never derives a period
// from the minute or performs the OCR evaluator's one-minute subtraction.
type Clock struct {
	Minute *int   `json:"minute"`
	Extra  *int   `json:"extra"`
	Period Period `json:"period"`
}

// Score keeps absent side values distinct from an explicitly reported 0–0.
type Score struct {
	Home *int `json:"home"`
	Away *int `json:"away"`
}

// Team is a source participant. An empty display name is unknown, not an instruction to erase a name.
type Team struct {
	ID   TeamID `json:"id"`
	Name string `json:"name"`
}

// Competition is source metadata, not a product sorting priority or tracking decision.
type Competition struct {
	ID     CompetitionID `json:"id"`
	Slug   string        `json:"slug"`
	Name   string        `json:"name"`
	Season *int          `json:"season"`
	Round  string        `json:"round"` // Source metadata; presentation normalization remains separate.
	// Empty enrichment is omitted so existing delivery hashes keep their shape.
	Country string `json:"country,omitempty"`
}

// Match contains current source facts without canonical timestamps, debounce or winner inference.
type Match struct {
	Ref         MatchRef    `json:"ref"`
	Kickoff     time.Time   `json:"kickoff"`
	Home        Team        `json:"home"`
	Away        Team        `json:"away"`
	Competition Competition `json:"competition"`
	Phase       Phase       `json:"phase"`
	// Omission preserves previously persisted delivery hashes when final-stage
	// evidence was unavailable; clock periods never fill this field implicitly.
	FinalStage FinalStage `json:"final_stage,omitempty"`
	Clock      Clock      `json:"clock"`
	Score      Score      `json:"score"`
	Shootout   Score      `json:"shootout"`
	// ReportedWinner is optional source evidence, not a derived live leader or
	// authorization to finalize a fixture. Consumers must apply result policy.
	ReportedWinner TeamID `json:"reported_winner"`
}

// InventoryState distinguishes explicit complete empty data from unavailable or partial data.
type InventoryState string

const (
	InventoryComplete    InventoryState = "complete"
	InventoryPartial     InventoryState = "partial"
	InventoryUnavailable InventoryState = "unavailable"
)

// IncidentInventory describes the decoded collection, not transport freshness.
// A complete collection requires a non-nil slice, including an explicit empty
// slice for no incidents. Unavailable collections cannot contain cached rows.
type IncidentInventory struct {
	State     InventoryState `json:"state"`
	Incidents []Incident     `json:"incidents"`
}

// Observation is one normalized source document. The integration layer must
// add logical-sample, continuity, receipt and authority evidence before writes.
type Observation struct {
	Match     Match             `json:"match"`
	Inventory IncidentInventory `json:"inventory"`
}
