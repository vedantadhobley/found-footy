// Fixture import commands keep source schedule observations separate from live reader authority.
package football

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// FixtureImport contains one native schedule observation and explicit product policy.
// It neither assigns authority nor imports incidents from a schedule response.
type FixtureImport struct {
	Match               Match
	CompetitionPriority int
	ObservedAt          time.Time
	ActivationWindow    time.Duration
}

// FixtureImportOutcome distinguishes canonical mutation from a retained protected binding.
type FixtureImportOutcome string

const (
	ImportCreated FixtureImportOutcome = "created"
	ImportUpdated FixtureImportOutcome = "updated"
	ImportNoop    FixtureImportOutcome = "noop"
)

// FixtureImportResult returns the canonical identity without implying source authority.
type FixtureImportResult struct {
	Binding FixtureBinding
	Outcome FixtureImportOutcome
}

// Validate rejects incomplete import metadata before an allocator can create parents.
func (in FixtureImport) Validate() error {
	if err := in.Match.Validate(); err != nil {
		return err
	}
	if in.Match.Ref.Source != SourceESPN || in.Match.Phase == PhaseUnknown ||
		(in.Match.Phase == PhasePlaying && in.Match.Clock.Period == PeriodShootout) ||
		in.Match.Competition.Season == nil || *in.Match.Competition.Season > math.MaxInt32 ||
		strings.TrimSpace(in.Match.Home.Name) == "" || strings.TrimSpace(in.Match.Away.Name) == "" ||
		strings.TrimSpace(in.Match.Competition.Name) == "" || in.CompetitionPriority < 1 ||
		in.CompetitionPriority > math.MaxInt32 || in.ObservedAt.IsZero() || in.ActivationWindow < 0 || in.ActivationWindow > 24*time.Hour {
		return fmt.Errorf("%w: incomplete native fixture import", ErrSourceConflict)
	}
	return nil
}
