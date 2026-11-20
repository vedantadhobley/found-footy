// Existing-schedule regressions distinguish absent facts from explicit corrections without weakening fresh imports.
package fixture

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// scheduleRefreshFixture supplies known pre-start zeros that do not prove play.
func scheduleRefreshFixture(t *testing.T) (*Fixture, football.Match, time.Time) {
	t.Helper()
	match := nativeFixtureMatch()
	match.Competition.Round = "Regular Season - 12"
	match.Clock = football.Clock{Minute: footballRefreshInt(0), Extra: footballRefreshInt(0)}
	match.Score = football.Score{Home: footballRefreshInt(0), Away: footballRefreshInt(0)}
	match.Shootout = football.Score{Home: footballRefreshInt(0), Away: footballRefreshInt(0)}
	at := match.Kickoff.Add(-time.Hour)
	current, err := FromFootballMatch(1700000, match, 100, 101, 200, 45, at, 5*time.Minute)
	require.NoError(t, err)
	current.League.Country = "World"
	return current, match, at
}

// TestRefreshFootballSchedulePreservesAbsentFacts retains optional metadata and
// known zeros without fabricating identity or sharing caller-owned pointers.
func TestRefreshFootballSchedulePreservesAbsentFacts(t *testing.T) {
	current, match, at := scheduleRefreshFixture(t)
	current.OriginSource = football.SourceAPIFootball
	current.LastActivityAt = &at
	match.Home.Name, match.Away.Name, match.Competition.Name = "", " ", ""
	match.Competition.Round, match.Competition.Season = " ", nil
	match.Clock, match.Score, match.Shootout = football.Clock{}, football.Score{}, football.Score{}
	match.Kickoff = match.Kickoff.Add(time.Hour)
	next, err := RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.NoError(t, err)
	require.Equal(t, current.Home, next.Home)
	require.Equal(t, current.Away, next.Away)
	require.Equal(t, current.League, next.League)
	require.Equal(t, current.ID, next.ID)
	require.Equal(t, current.OriginSource, next.OriginSource)
	require.Equal(t, current.CreatedAt, next.CreatedAt)
	require.Equal(t, current.LastActivityAt, next.LastActivityAt)
	require.True(t, next.Kickoff.Equal(match.Kickoff))
	require.Equal(t, StateStaging, next.State)
	require.True(t, next.LastPolledAt.Equal(at.Add(time.Minute)))
	for _, value := range []*int{next.APIElapsed, next.APIExtra, next.HomeScore, next.AwayScore, next.HomePenalty, next.AwayPenalty} {
		require.NotNil(t, value)
		require.Zero(t, *value)
	}
	require.Nil(t, match.Score.Home, "merging must not mutate the source observation")
	require.Nil(t, match.Competition.Season)
	*next.APIElapsed, *next.HomeScore, *next.HomePenalty = 1, 1, 1
	*next.LastActivityAt = at.Add(time.Hour)
	require.Zero(t, *current.APIElapsed)
	require.Zero(t, *current.HomeScore)
	require.Zero(t, *current.HomePenalty)
	require.True(t, current.LastActivityAt.Equal(at))
}

// TestRefreshFootballScheduleAppliesExplicitCorrections permits source
// corrections, including explicit zero, instead of making optional facts monotonic.
func TestRefreshFootballScheduleAppliesExplicitCorrections(t *testing.T) {
	current, match, at := scheduleRefreshFixture(t)
	current.HomeScore, current.HomePenalty = footballRefreshInt(1), footballRefreshInt(1)
	season := 2027
	match.Home.Name, match.Away.Name, match.Competition.Name = "New Home", "New Away", "New Competition"
	match.Competition.Round, match.Competition.Season = "Quarterfinals", &season
	match.Competition.Country = "USA"
	match.Kickoff = match.Kickoff.Add(24 * time.Hour)
	next, err := RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.NoError(t, err)
	require.Equal(t, match.Home.Name, next.Home.Name)
	require.Equal(t, match.Away.Name, next.Away.Name)
	require.Equal(t, match.Competition.Name, next.League.Name)
	require.Equal(t, season, next.League.Season)
	require.Equal(t, "Quarterfinals", next.League.Round)
	require.Equal(t, "USA", next.League.Country)
	require.Zero(t, *next.HomeScore)
	require.Zero(t, *next.HomePenalty)
	require.True(t, next.Kickoff.Equal(match.Kickoff))
}

// TestRefreshFootballScheduleDoesNotInventNullableFacts leaves missing source
// facts unknown when neither the current row nor its new header knows them.
func TestRefreshFootballScheduleDoesNotInventNullableFacts(t *testing.T) {
	match := nativeFixtureMatch()
	at := match.Kickoff.Add(-time.Hour)
	current, err := FromFootballMatch(1700000, match, 100, 101, 200, 45, at, 5*time.Minute)
	require.NoError(t, err)
	next, err := RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.NoError(t, err)
	for _, value := range []*int{next.APIElapsed, next.APIExtra, next.HomeScore, next.AwayScore, next.HomePenalty, next.AwayPenalty} {
		require.Nil(t, value)
	}
	require.Nil(t, next.HomeWinner)
	require.Nil(t, next.AwayWinner)
	require.Empty(t, next.League.Round)
	require.Empty(t, next.League.Country)
}

// TestRefreshFootballScheduleClockSlots avoids carrying a prior half's extension
// through a newer minute or an explicit half change at the same base minute.
func TestRefreshFootballScheduleClockSlots(t *testing.T) {
	for _, tc := range []struct {
		name   string
		minute int
		period football.Period
		extra  *int
	}{
		{"same slot preserves", 45, football.PeriodFirstHalf, footballRefreshInt(4)},
		{"new minute clears", 46, football.PeriodSecondHalf, nil},
		{"new half clears", 45, football.PeriodSecondHalf, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current, match, at := scheduleRefreshFixture(t)
			current.APIElapsed, current.APIExtra = footballRefreshInt(45), footballRefreshInt(4)
			match.Phase = football.PhasePlaying
			match.Clock = football.Clock{Minute: footballRefreshInt(tc.minute), Period: tc.period}
			next, err := RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
			require.NoError(t, err)
			require.Equal(t, tc.minute, *next.APIElapsed)
			require.Equal(t, tc.extra, next.APIExtra)
		})
	}
}

// TestRefreshFootballScheduleRejectsUnknownRequiredFacts does not use the merge
// to bypass invalid source facts or invent missing names, season or status.
func TestRefreshFootballScheduleRejectsUnknownRequiredFacts(t *testing.T) {
	current, match, at := scheduleRefreshFixture(t)
	_, err := RefreshFootballSchedule(nil, match, at.Add(time.Minute), 5*time.Minute)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	match.Score.Home = footballRefreshInt(-1)
	_, err = RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.ErrorIs(t, err, football.ErrInvalidObservation)
	match.Score.Home, match.Phase = nil, football.PhaseUnknown
	_, err = RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.Error(t, err)
	match.Phase, match.Home.Name, match.Competition.Season = football.PhaseScheduled, "", nil
	current.Home.Name, current.League.Season = "", 0
	_, err = RefreshFootballSchedule(current, match, at.Add(time.Minute), 5*time.Minute)
	require.Error(t, err)
}
