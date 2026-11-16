// Native fixture tests pin lifecycle/result compatibility without treating schedule data as event reconciliation.
package fixture

import (
	"strings"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// nativeFixtureMatch supplies explicit international sides and known season without a legacy payload.
func nativeFixtureMatch() football.Match {
	season := 2026
	return football.Match{
		Ref:     football.MatchRef{Source: football.SourceESPN, ID: "401905188"},
		Kickoff: time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC),
		Home:    football.Team{ID: "660", Name: "USA"}, Away: football.Team{ID: "206", Name: "Canada"},
		Competition: football.Competition{ID: "53", Slug: "fifa.friendly", Name: "International Friendly", Season: &season},
		Phase:       football.PhaseScheduled,
	}
}

// TestFromFootballMatchLifecycle preserves terminal direct-complete and emergency activation policy.
func TestFromFootballMatchLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name   string
		phase  football.Phase
		period football.Period
		offset time.Duration
		state  State
		status string
	}{
		{"future", football.PhaseScheduled, "", -time.Hour, StateStaging, "NS"},
		{"imminent", football.PhaseScheduled, "", -5 * time.Minute, StateActive, "NS"},
		{"live", football.PhasePlaying, football.PeriodSecondHalf, -time.Hour, StateActive, "2H"},
		{"halftime", football.PhaseInterval, football.PeriodFirstHalf, time.Hour, StateActive, "HT"},
		{"extra break", football.PhaseInterval, football.PeriodExtraFirst, time.Hour, StateActive, "BT"},
		{"postponed", football.PhasePostponed, "", time.Hour, StateActive, "PST"},
		{"future postponed", football.PhasePostponed, "", -48 * time.Hour, StateStaging, "PST"},
		{"final", football.PhaseFinished, football.PeriodSecondHalf, 3 * time.Hour, StateCompleted, "FT"},
		{"extra final", football.PhaseFinished, football.PeriodExtraSecond, 3 * time.Hour, StateCompleted, "AET"},
		{"penalty final", football.PhaseFinished, football.PeriodShootout, 3 * time.Hour, StateCompleted, "PEN"},
		{"cancelled", football.PhaseCancelled, "", time.Hour, StateCompleted, "CANC"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := nativeFixtureMatch()
			m.Phase, m.Clock.Period = tc.phase, tc.period
			m.FinalStage = map[string]football.FinalStage{"FT": football.FinalStageRegulation,
				"AET": football.FinalStageExtraTime, "PEN": football.FinalStagePenalties}[tc.status]
			at := m.Kickoff.Add(tc.offset)
			f, err := FromFootballMatch(1700000, m, 100, 101, 200, 45, at, 5*time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			if f.State != tc.state || strings.ToUpper(string(f.APIStatus.Short)) != tc.status || f.OriginSource != football.SourceESPN || f.League.Priority != 45 {
				t.Fatalf("unexpected fixture: %+v", f)
			}
			if f.Home.ID != 100 || f.Away.ID != 101 || f.APIElapsed != nil || f.APIExtra != nil || f.HomeScore != nil || f.HomeWinner != nil {
				t.Fatal("source identity or absent facts were invented")
			}
			if f.State == StateCompleted && (!f.CompletedAt.Equal(at) || !f.ActivatedAt.Equal(m.Kickoff)) {
				t.Fatal("terminal timestamps changed")
			}
		})
	}
}

// TestFromFootballMatchResult uses shootout totals, not a tied match score or untrusted leader flag.
func TestFromFootballMatchResult(t *testing.T) {
	m := nativeFixtureMatch()
	m.Phase, m.Clock.Period = football.PhaseFinished, football.PeriodShootout
	m.FinalStage = football.FinalStagePenalties
	home, away, hp, ap := 1, 1, 3, 4
	m.Score = football.Score{Home: &home, Away: &away}
	m.Shootout = football.Score{Home: &hp, Away: &ap}
	m.ReportedWinner = m.Home.ID
	f, err := FromFootballMatch(1700000, m, 100, 101, 200, 45, m.Kickoff.Add(3*time.Hour), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if f.HomeWinner == nil || *f.HomeWinner || f.AwayWinner == nil || !*f.AwayWinner {
		t.Fatal("shootout result not derived from totals")
	}
	hp = 9
	if *f.HomePenalty != 3 {
		t.Fatal("fixture aliases input score")
	}
}

// TestFromFootballMatchRejectsIncomplete never turns unknown status or season into scheduled/zero.
func TestFromFootballMatchRejectsIncomplete(t *testing.T) {
	for _, mutate := range []func(*football.Match){
		func(m *football.Match) { m.Competition.Season = nil },
		func(m *football.Match) { m.Phase = football.PhaseUnknown },
		func(m *football.Match) { m.Home.Name = " " },
		func(m *football.Match) { m.Away.ID = m.Home.ID },
		func(m *football.Match) { m.Ref.Source = football.SourceAPIFootball },
		func(m *football.Match) { m.Phase, m.Clock.Period = football.PhasePlaying, football.PeriodShootout },
	} {
		m := nativeFixtureMatch()
		mutate(&m)
		if _, err := FromFootballMatch(1700000, m, 100, 101, 200, 45, m.Kickoff, time.Minute); err == nil {
			t.Fatal("incomplete native input accepted")
		}
	}
}
