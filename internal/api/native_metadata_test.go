// Native competition metadata has one public shape across snapshot, search and targeted fixture reads.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestNativeCompetitionMetadataAcrossReadEndpoints keeps country acquisition's
// canonical projection independent of the public endpoint used to retrieve it.
func TestNativeCompetitionMetadataAcrossReadEndpoints(t *testing.T) {
	h, id, _ := scaffold()
	current := h.Fixtures.(*fakeFixtures).byID[id]
	season := 2026
	match := football.Match{
		Ref: football.MatchRef{Source: football.SourceESPN, ID: "401876395"}, Kickoff: current.Kickoff,
		Home: football.Team{ID: "170", Name: current.Home.Name}, Away: football.Team{ID: "3236", Name: current.Away.Name},
		Competition: football.Competition{ID: "710", Slug: "fra.1", Name: "French Ligue 1", Season: &season, Country: "France"},
		Phase:       football.PhaseScheduled,
	}
	projected, err := fixture.FromFootballMatch(id, match, current.Home.ID, current.Away.ID, current.League.ID, 7, current.Kickoff.Add(-time.Hour), 5*time.Minute)
	require.NoError(t, err)
	*current = *projected
	for _, route := range []string{"/api/v1/fixtures", fmt.Sprintf("/api/v1/fixtures?ids=%d", id), "/api/v1/search?q=french"} {
		t.Run(route, func(t *testing.T) {
			response := get(h, route)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var rows []fixtureDTO
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &rows))
			require.Len(t, rows, 1)
			require.Equal(t, "France", rows[0].League.Country)
			require.Equal(t, "French Ligue 1", rows[0].League.Name)
			require.Equal(t, season, rows[0].League.Season)
			require.Equal(t, 7, rows[0].League.Priority)
			require.Empty(t, rows[0].League.RoundLabel, "country enrichment cannot invent a matchweek")
		})
	}
}

// TestNativeStageAcrossReadEndpoints preserves source stage wording through the
// canonical projection and every public fixture read without a new consumer contract.
func TestNativeStageAcrossReadEndpoints(t *testing.T) {
	for _, tc := range []struct {
		matchID, leagueID, slug, league, stage, query string
	}{
		{"401915300", "775", "uefa.champions", "UEFA Champions League", "League Phase", "champions"},
		{"401933731", "19", "usa.1", "MLS", "Eastern Conference Playoffs - Round One", "mls"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			h, id, _ := scaffold()
			current := h.Fixtures.(*fakeFixtures).byID[id]
			season := 2026
			match := football.Match{
				Ref: football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(tc.matchID)}, Kickoff: current.Kickoff,
				Home: football.Team{ID: "382", Name: current.Home.Name}, Away: football.Team{ID: "183", Name: current.Away.Name},
				Competition: football.Competition{ID: football.CompetitionID(tc.leagueID), Slug: tc.slug, Name: tc.league, Season: &season, Round: tc.stage},
				Phase:       football.PhaseScheduled,
			}
			projected, err := fixture.FromFootballMatch(id, match, current.Home.ID, current.Away.ID, current.League.ID, 7, current.Kickoff.Add(-time.Hour), 5*time.Minute)
			require.NoError(t, err)
			*current = *projected
			for _, route := range []string{"/api/v1/fixtures", fmt.Sprintf("/api/v1/fixtures?ids=%d", id), "/api/v1/search?q=" + tc.query} {
				t.Run(route, func(t *testing.T) {
					response := get(h, route)
					require.Equal(t, http.StatusOK, response.Code, response.Body.String())
					var rows []fixtureDTO
					require.NoError(t, json.Unmarshal(response.Body.Bytes(), &rows))
					require.Len(t, rows, 1)
					require.Equal(t, tc.stage, rows[0].League.Round)
					require.Equal(t, tc.stage, rows[0].League.RoundLabel)
					require.Equal(t, "other", string(rows[0].League.RoundKind))
				})
			}
		})
	}
}
