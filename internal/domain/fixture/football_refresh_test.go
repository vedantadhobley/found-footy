// Native projection tests pin canonical identity, unknown preservation and trusted correction boundaries independently of storage.
package fixture

import (
	"errors"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// footballRefreshInt supplies owned nullable source values, including known zero.
func footballRefreshInt(value int) *int { return &value }

// activeFootballProjection supplies a known canonical fixture with source IDs
// that deliberately differ from every public numeric identity.
func activeFootballProjection(t *testing.T) (*Fixture, football.Match, time.Time) {
	t.Helper()
	m := nativeFixtureMatch()
	m.Phase = football.PhasePlaying
	m.Clock = football.Clock{Minute: footballRefreshInt(60), Period: football.PeriodSecondHalf}
	m.Score = football.Score{Home: footballRefreshInt(2), Away: footballRefreshInt(1)}
	at := m.Kickoff.Add(time.Hour)
	f, err := FromFootballMatch(1700000, m, 100, 101, 200, 45, at, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f.League.Country, f.League.Round = "World", "Known Round"
	return f, m, at
}

// TestRefreshFootballMatchPreservesUnknownFactsAndCanonicalIdentity does not
// turn absent fields into zero, erase display names, or replace canonical IDs.
func TestRefreshFootballMatchPreservesUnknownFactsAndCanonicalIdentity(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Home.Name, m.Away.Name, m.Competition.Name, m.Competition.Round = "", " ", "", ""
	m.Competition.Season, m.Score, m.Clock.Minute = nil, football.Score{}, nil
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != f.ID || next.Home != f.Home || next.Away != f.Away || next.League != f.League || next.OriginSource != f.OriginSource ||
		*next.HomeScore != 2 || *next.AwayScore != 1 || *next.APIElapsed != 60 || !next.ActivatedAt.Equal(*f.ActivatedAt) || next.State != StateActive {
		t.Fatalf("unknown source facts erased or remapped canonical data: %+v", next)
	}
	if !next.LastPolledAt.Equal(at.Add(time.Second)) || next.CompletedAt != nil || next.TerminalObservedAt != nil {
		t.Fatal("projection changed lifecycle rather than observation metadata")
	}
}

// TestRefreshFootballMatchSeparatesForwardFactsAndTrustedCorrections keeps
// source health permission distinct from successful transport or valid JSON.
func TestRefreshFootballMatchSeparatesForwardFactsAndTrustedCorrections(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Phase, m.Clock = football.PhasePlaying, football.Clock{Minute: footballRefreshInt(37), Period: football.PeriodFirstHalf}
	m.Score = football.Score{Home: footballRefreshInt(1), Away: footballRefreshInt(0)}
	for _, trusted := range []bool{false, true} {
		next, err := RefreshFootballMatch(f, m, at.Add(time.Second), trusted)
		if err != nil {
			t.Fatal(err)
		}
		if trusted {
			if next.APIStatus.Short != apifootball.StatusFirstHalf || *next.APIElapsed != 37 || *next.HomeScore != 1 || *next.AwayScore != 0 {
				t.Fatal("trusted correction was not applied")
			}
		} else if next.APIStatus.Short != f.APIStatus.Short || *next.APIElapsed != 60 || *next.HomeScore != 2 || *next.AwayScore != 1 {
			t.Fatal("untrusted observation regressed known fixture facts")
		}
	}
	m.Phase, m.Clock = football.PhasePlaying, football.Clock{Minute: footballRefreshInt(61), Period: football.PeriodSecondHalf}
	m.Score.Home, m.ReportedWinner = footballRefreshInt(3), m.Away.ID
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || *next.HomeScore != 3 || *next.AwayScore != 1 || *next.APIElapsed != 61 || next.HomeWinner == nil || !*next.HomeWinner || *next.AwayWinner {
		t.Fatalf("forward facts or score-derived leader were lost: %+v, %v", next, err)
	}
}

// TestRefreshFootballCountryPreservesOmissions updates known source metadata
// without letting country-empty live documents erase independent enrichment.
func TestRefreshFootballCountryPreservesOmissions(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Competition.Country = "France"
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || next.League.Country != "France" {
		t.Fatalf("explicit country was not projected: %+v, %v", next, err)
	}
	m.Competition.Country = ""
	retained, err := RefreshFootballMatch(next, m, at.Add(2*time.Second), false)
	if err != nil || retained.League.Country != "France" {
		t.Fatalf("missing live country erased independent enrichment: %+v, %v", retained, err)
	}
}

// TestRefreshFootballStagePreservesOmissions keeps explicit stage acquisition
// independent of clock/result changes and retains it through sparse live updates.
func TestRefreshFootballStagePreservesOmissions(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Competition.Round = "League Phase"
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || next.League.Round != "League Phase" {
		t.Fatalf("explicit stage was not projected: %+v, %v", next, err)
	}
	m.Competition.Round = ""
	retained, err := RefreshFootballMatch(next, m, at.Add(2*time.Second), false)
	if err != nil || retained.League.Round != "League Phase" {
		t.Fatalf("missing live stage erased known metadata: %+v, %v", retained, err)
	}
	if f.League.Round != "Known Round" || !retained.ActivatedAt.Equal(*f.ActivatedAt) || retained.TerminalObservedAt != nil {
		t.Fatal("stage projection mutated prior state or changed fixture recency")
	}
}

// TestRefreshFootballExceptionalResultPreservesOmittedWinner distinguishes
// unavailable native attribution from an explicit same-outcome correction.
func TestRefreshFootballExceptionalResultPreservesOmittedWinner(t *testing.T) {
	for _, phase := range []football.Phase{football.PhaseCancelled, football.PhaseAbandoned, football.PhaseAwarded} {
		for _, allowRegression := range []bool{false, true} {
			t.Run(string(phase)+"/"+map[bool]string{false: "guarded", true: "trusted"}[allowRegression], func(t *testing.T) {
				f, m, at := activeFootballProjection(t)
				m.Phase, m.Clock, m.ReportedWinner = phase, football.Clock{}, m.Away.ID
				known, err := RefreshFootballMatch(f, m, at.Add(time.Second), allowRegression)
				if err != nil || known.HomeWinner == nil || *known.HomeWinner || known.AwayWinner == nil || !*known.AwayWinner {
					t.Fatalf("explicit exceptional winner not accepted: %+v, %v", known, err)
				}
				m.ReportedWinner = ""
				omitted, err := RefreshFootballMatch(known, m, at.Add(2*time.Second), allowRegression)
				if err != nil || omitted.HomeWinner == nil || *omitted.HomeWinner || omitted.AwayWinner == nil || !*omitted.AwayWinner {
					t.Fatalf("omitted exceptional winner erased known result: %+v, %v", omitted, err)
				}
				*omitted.HomeWinner, *omitted.AwayWinner = true, false
				if *known.HomeWinner || !*known.AwayWinner {
					t.Fatal("preserved exceptional result aliases the stored fixture")
				}
				m.ReportedWinner = m.Home.ID
				corrected, err := RefreshFootballMatch(known, m, at.Add(3*time.Second), allowRegression)
				if err != nil || corrected.HomeWinner == nil || !*corrected.HomeWinner || corrected.AwayWinner == nil || *corrected.AwayWinner {
					t.Fatalf("explicit exceptional winner correction was lost: %+v, %v", corrected, err)
				}
			})
		}
	}
}

// TestRefreshFootballChangedOutcomeCannotBorrowWinner keeps prior ordinary or
// exceptional attribution out of a newly accepted, unattributed exceptional result.
func TestRefreshFootballChangedOutcomeCannotBorrowWinner(t *testing.T) {
	for _, previousExceptional := range []bool{false, true} {
		f, m, at := activeFootballProjection(t)
		if previousExceptional {
			m.Phase, m.ReportedWinner = football.PhaseAbandoned, m.Home.ID
			var err error
			f, err = RefreshFootballMatch(f, m, at.Add(time.Second), true)
			if err != nil {
				t.Fatal(err)
			}
		}
		m.Phase, m.ReportedWinner = football.PhaseAwarded, ""
		next, err := RefreshFootballMatch(f, m, at.Add(2*time.Second), true)
		if err != nil || next.APIStatus.Short != apifootball.StatusWalkover || next.HomeWinner != nil || next.AwayWinner != nil {
			t.Fatalf("changed exceptional outcome borrowed a previous winner: %+v, %v", next, err)
		}
	}
}

// TestRefreshFootballHeldStatusPreservesExceptionalWinner keeps the canonical
// result when rejected source statuses omit or contradict its attribution.
func TestRefreshFootballHeldStatusPreservesExceptionalWinner(t *testing.T) {
	for _, phase := range []football.Phase{football.PhasePlaying, football.PhaseCancelled} {
		for _, reported := range []bool{false, true} {
			f, m, at := activeFootballProjection(t)
			m.Phase, m.ReportedWinner = football.PhaseAwarded, m.Home.ID
			known, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
			if err != nil {
				t.Fatal(err)
			}
			m.Phase, m.ReportedWinner = phase, ""
			if reported {
				m.ReportedWinner = m.Away.ID
			}
			held, err := RefreshFootballMatch(known, m, at.Add(2*time.Second), false)
			if err != nil || held.APIStatus.Short != apifootball.StatusWalkover || held.HomeWinner == nil || !*held.HomeWinner || held.AwayWinner == nil || *held.AwayWinner {
				t.Fatalf("held status erased or changed the canonical exceptional winner: %+v, %v", held, err)
			}
			if !held.TerminalObservedAt.Equal(*known.TerminalObservedAt) || !*known.HomeWinner || *known.AwayWinner {
				t.Fatal("held status changed terminal grace or the stored input")
			}
		}
	}
}

// TestRefreshFootballOrdinaryTieClearsPreviousWinner preserves score-derived
// result clearing even when a provider flag still identifies the previous leader.
func TestRefreshFootballOrdinaryTieClearsPreviousWinner(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Score.Away, m.ReportedWinner = footballRefreshInt(2), m.Home.ID
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || next.HomeWinner != nil || next.AwayWinner != nil {
		t.Fatalf("ordinary equalizer retained an earlier winner: %+v, %v", next, err)
	}
}

// TestRefreshFootballClockDoesNotAddStoppageToBase allows ordinary half
// transitions and preserves unknown extra precision at the same base minute.
func TestRefreshFootballClockDoesNotAddStoppageToBase(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	f.APIStatus = APIStatus{Short: apifootball.StatusHalftime, Long: "Half Time"}
	f.APIElapsed, f.APIExtra = footballRefreshInt(45), footballRefreshInt(4)
	m.Clock = football.Clock{Minute: footballRefreshInt(46), Period: football.PeriodSecondHalf}
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || *next.APIElapsed != 46 || next.APIExtra != nil || next.APIStatus.Short != apifootball.StatusSecondHalf {
		t.Fatalf("valid 45+4 to second-half46 was rejected: %+v, %v", next, err)
	}
	m.Clock.Minute = footballRefreshInt(45)
	next, err = RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || next.APIExtra != nil {
		t.Fatal("explicit second-half45 inherited first-half added time")
	}
	f.APIStatus = APIStatus{Short: apifootball.StatusFirstHalf, Long: "First Half"}
	m.Clock.Period = football.PeriodFirstHalf
	next, err = RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || next.APIExtra == nil || *next.APIExtra != 4 {
		t.Fatal("missing extra precision erased an already known extension")
	}
	m.Clock.Extra = footballRefreshInt(2)
	next, err = RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || *next.APIExtra != 4 {
		t.Fatal("untrusted added-time regression was applied")
	}
}

// TestRefreshFootballTerminalEpisodeIsNotRebased keeps completion grace tied to
// the first accepted terminal observation, including held apparent reopenings.
func TestRefreshFootballTerminalEpisodeIsNotRebased(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Phase, m.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	m.Clock = football.Clock{}
	finished, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || finished.TerminalObservedAt == nil || !finished.TerminalObservedAt.Equal(at.Add(time.Second)) {
		t.Fatalf("first terminal observation not recorded: %+v, %v", finished, err)
	}
	again, err := RefreshFootballMatch(finished, m, at.Add(time.Minute), false)
	if err != nil || !again.TerminalObservedAt.Equal(*finished.TerminalObservedAt) {
		t.Fatal("same terminal observation restarted grace")
	}
	m.Phase, m.FinalStage = football.PhasePlaying, football.FinalStageUnknown
	m.Clock = football.Clock{Minute: footballRefreshInt(61), Period: football.PeriodSecondHalf}
	held, err := RefreshFootballMatch(finished, m, at.Add(2*time.Minute), false)
	if err != nil || held.APIStatus.Short != apifootball.StatusFullTime || !held.TerminalObservedAt.Equal(*finished.TerminalObservedAt) {
		t.Fatal("held source regression reset or bumped terminal grace")
	}
	reopened, err := RefreshFootballMatch(finished, m, at.Add(2*time.Minute), true)
	if err != nil || reopened.APIStatus.Short != apifootball.StatusSecondHalf || reopened.TerminalObservedAt != nil {
		t.Fatal("trusted actual reopening retained obsolete terminal observation")
	}
}

// TestFootballFinalProjectionUsesExplicitStage maps completed knockout meaning
// without a fabricated clock period and derives the penalty winner separately.
func TestFootballFinalProjectionUsesExplicitStage(t *testing.T) {
	for _, tc := range []struct {
		stage football.FinalStage
		code  apifootball.APIStatusCode
	}{
		{football.FinalStageRegulation, apifootball.StatusFullTime},
		{football.FinalStageExtraTime, apifootball.StatusAfterExtra},
		{football.FinalStagePenalties, apifootball.StatusPenaltyDone},
	} {
		f, m, at := activeFootballProjection(t)
		m.Phase, m.FinalStage, m.Clock = football.PhaseFinished, tc.stage, football.Clock{}
		m.Score = football.Score{Home: footballRefreshInt(1), Away: footballRefreshInt(1)}
		m.Shootout = football.Score{Home: footballRefreshInt(3), Away: footballRefreshInt(4)}
		m.ReportedWinner = m.Home.ID
		next, err := RefreshFootballMatch(f, m, at.Add(time.Second), true)
		if err != nil || next.APIStatus.Short != tc.code || next.State != StateActive || next.CompletedAt != nil {
			t.Fatalf("final projection incorrectly completed tracking or lost stage: %+v, %v", next, err)
		}
		if tc.stage == football.FinalStagePenalties && (next.AwayWinner == nil || !*next.AwayWinner || *next.HomeWinner) {
			t.Fatal("penalty result used the tied match score or reported winner instead of shootout totals")
		}
		if tc.stage != football.FinalStagePenalties && (next.HomeWinner != nil || next.AwayWinner != nil) {
			t.Fatal("tied ordinary result borrowed shootout totals or provider winner flags")
		}
		imported, err := FromFootballMatch(1700000, m, 100, 101, 200, 45, at.Add(time.Hour), time.Minute)
		if err != nil || imported.State != StateCompleted || imported.APIStatus.Short != tc.code {
			t.Fatalf("fresh historical final lost its direct-complete path: %+v, %v", imported, err)
		}
	}
}

// TestFootballStatusAvailabilityDoesNotHideOtherInvalidData allows only the
// dedicated missing-status sentinel to be bypassed by incident reconciliation.
func TestFootballStatusAvailabilityDoesNotHideOtherInvalidData(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	for _, phase := range []football.Phase{football.PhaseUnknown, football.PhaseFinished} {
		m.Phase, m.FinalStage = phase, football.FinalStageUnknown
		m.Clock.Period = football.PeriodShootout
		if _, err := RefreshFootballMatch(f, m, at.Add(time.Second), false); !errors.Is(err, ErrFootballStatusUnavailable) {
			t.Fatalf("unresolved status was guessed from clock: %v", err)
		}
	}
	m.ReportedWinner = "foreign-side"
	if _, err := RefreshFootballMatch(f, m, at.Add(time.Second), false); !errors.Is(err, football.ErrInvalidObservation) || errors.Is(err, ErrFootballStatusUnavailable) {
		t.Fatal("status fallback swallowed invalid source identity")
	}
}

// TestFootballIntervalProjectionDoesNotGuessHalves keeps unknown or extra-time
// intervals generic while explicit first-half intervals use the existing HT.
func TestFootballIntervalProjectionDoesNotGuessHalves(t *testing.T) {
	for _, tc := range []struct {
		period football.Period
		code   apifootball.APIStatusCode
	}{
		{football.PeriodFirstHalf, apifootball.StatusHalftime},
		{football.PeriodExtraFirst, apifootball.StatusBreakTime},
		{football.PeriodUnknown, apifootball.StatusBreakTime},
	} {
		f, m, at := activeFootballProjection(t)
		m.Phase, m.Clock = football.PhaseInterval, football.Clock{Period: tc.period}
		next, err := RefreshFootballMatch(f, m, at.Add(time.Second), true)
		if err != nil || next.APIStatus.Short != tc.code {
			t.Fatalf("interval meaning guessed or lost: %+v, %v", next, err)
		}
	}
}

// TestFootballGenericIntervalCanResumeWithoutRegressionPermission prevents the
// compatibility BT label from inventing an extra-time ordering requirement.
func TestFootballGenericIntervalCanResumeWithoutRegressionPermission(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Phase, m.Clock = football.PhaseInterval, football.Clock{}
	interval, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil || interval.APIStatus.Short != apifootball.StatusBreakTime {
		t.Fatalf("generic interval lost: %+v, %v", interval, err)
	}
	m.Phase = football.PhasePlaying
	m.Clock = football.Clock{Minute: footballRefreshInt(61), Period: football.PeriodSecondHalf}
	resumed, err := RefreshFootballMatch(interval, m, at.Add(2*time.Second), false)
	if err != nil || resumed.APIStatus.Short != apifootball.StatusSecondHalf || *resumed.APIElapsed != 61 {
		t.Fatalf("generic BT falsely blocked second-half resumption: %+v, %v", resumed, err)
	}
	m.Clock.Period = football.PeriodUnknown
	generic, err := RefreshFootballMatch(interval, m, at.Add(2*time.Second), false)
	if err != nil || generic.APIStatus.Short != apifootball.StatusLive {
		t.Fatal("generic resume invented a half from minute61")
	}
}

// TestFootballGenericPlayPreservesKnownStage keeps clock updates flowing when
// optional source period disappears, without erasing established display facts.
func TestFootballGenericPlayPreservesKnownStage(t *testing.T) {
	for _, code := range []apifootball.APIStatusCode{apifootball.StatusFirstHalf, apifootball.StatusSecondHalf,
		apifootball.StatusExtraTime, apifootball.StatusPenaltyPlay} {
		f, m, at := activeFootballProjection(t)
		f.APIStatus = APIStatus{Short: code, Long: "Known running stage"}
		m.Clock = football.Clock{Minute: footballRefreshInt(61), Period: football.PeriodUnknown}
		next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
		if err != nil || next.APIStatus != f.APIStatus || *next.APIElapsed != 61 {
			t.Fatalf("generic in-play erased known stage or froze a forward clock: %+v, %v", next, err)
		}
	}
}

// TestFootballRefreshOwnsMutableFields prevents rejected or later-mutated
// source/projection values from changing the caller's canonical fixture.
func TestFootballRefreshOwnsMutableFields(t *testing.T) {
	f, m, at := activeFootballProjection(t)
	m.Clock.Minute, m.Score.Home = footballRefreshInt(61), footballRefreshInt(3)
	next, err := RefreshFootballMatch(f, m, at.Add(time.Second), false)
	if err != nil {
		t.Fatal(err)
	}
	*next.APIElapsed, *next.HomeScore, *next.HomeWinner = 99, 99, false
	*next.ActivatedAt = at.Add(24 * time.Hour)
	if *f.APIElapsed != 60 || *f.HomeScore != 2 || !*f.HomeWinner || *m.Clock.Minute != 61 || *m.Score.Home != 3 || !f.ActivatedAt.Equal(at) {
		t.Fatal("projection aliases source or canonical nullable fields")
	}
	if _, err := RefreshFootballMatch(f, m, at.Add(-time.Second), false); !errors.Is(err, football.ErrSourceConflict) {
		t.Fatal("backward observation time was accepted")
	}
}
