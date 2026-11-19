// Cutover input regressions reject ambiguous mappings and unreviewed writes before PostgreSQL is opened.
package pg_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballCutoverRequestRequiresReviewedExactPlan makes operator intent and
// a full dry-run token prerequisites, rather than optional database annotations.
func TestFootballCutoverRequestRequiresReviewedExactPlan(t *testing.T) {
	repo := pg.NewFootballSourceRepo(nil)
	for _, tc := range []struct {
		name   string
		mutate func(*pg.FootballCutoverRequest)
	}{
		{"operation required", func(r *pg.FootballCutoverRequest) { r.OperationID = uuid.Nil }},
		{"mappings reviewed", func(r *pg.FootballCutoverRequest) { r.MappingsReviewed = false }},
		{"writers drained", func(r *pg.FootballCutoverRequest) { r.WritersDrained = false }},
		{"exact token", func(r *pg.FootballCutoverRequest) { r.ExpectedToken = "short" }},
		{"canonical token", func(r *pg.FootballCutoverRequest) { r.ExpectedToken = strings.Repeat("A", 64) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := footballCutoverRequest(footballCutoverManifest(time.Now().UTC()), pg.FootballCutoverPlan{ExpectedToken: strings.Repeat("a", 64)})
			tc.mutate(&r)
			_, err := repo.ApplyFootballCutover(context.Background(), r)
			require.ErrorIs(t, err, football.ErrSourceConflict)
		})
	}
}

// TestFootballCutoverManifestRejectsAmbiguousOrPlayedInput prevents a reviewed
// manifest from introducing contradictory immutable crosswalks or erasing play.
func TestFootballCutoverManifestRejectsAmbiguousOrPlayedInput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*pg.FootballCutoverManifest)
	}{
		{"old fixture-only version", func(m *pg.FootballCutoverManifest) { m.Version = 1 }},
		{"unknown version", func(m *pg.FootballCutoverManifest) { m.Version = pg.FootballCutoverVersion + 1 }},
		{"window bound", func(m *pg.FootballCutoverManifest) { m.Until = m.From.Add(15 * 24 * time.Hour) }},
		{"policy required", func(m *pg.FootballCutoverManifest) { m.UnstartedGraceSeconds = 0 }},
		{"fixture bound", func(m *pg.FootballCutoverManifest) {
			m.Fixtures = make([]pg.FootballCutoverFixture, pg.MaximumFootballCutoverFixtures+1)
		}},
		{"duplicate fixture", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].FixtureID = m.Fixtures[0].FixtureID }},
		{"duplicate match", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Ref = m.Fixtures[0].Match.Ref }},
		{"contradictory team", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Home.ID = m.Fixtures[0].Match.Home.ID }},
		{"contradictory competition", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Competition.ID = "701" }},
		{"missing team declaration", func(m *pg.FootballCutoverManifest) { m.Teams = m.Teams[1:] }},
		{"missing competition declaration", func(m *pg.FootballCutoverManifest) { m.Competitions = nil }},
		{"no parents", func(m *pg.FootballCutoverManifest) { m.Teams, m.Competitions, m.Fixtures = nil, nil, nil }},
		{"team bound", func(m *pg.FootballCutoverManifest) {
			m.Teams = make([]pg.FootballCutoverTeam, pg.MaximumFootballCutoverTeams+1)
		}},
		{"competition bound", func(m *pg.FootballCutoverManifest) {
			m.Competitions = make([]pg.FootballCutoverCompetition, pg.MaximumFootballCutoverCompetitions+1)
		}},
		{"repeated team", func(m *pg.FootballCutoverManifest) { m.Teams = append(m.Teams, m.Teams[0]) }},
		{"repeated competition", func(m *pg.FootballCutoverManifest) { m.Competitions = append(m.Competitions, m.Competitions[0]) }},
		{"team external collision", func(m *pg.FootballCutoverManifest) { m.Teams[1].SourceTeamID = m.Teams[0].SourceTeamID }},
		{"team canonical collision", func(m *pg.FootballCutoverManifest) { m.Teams[1].TeamID = m.Teams[0].TeamID }},
		{"competition external collision", func(m *pg.FootballCutoverManifest) {
			parent := m.Competitions[0]
			parent.CompetitionID++
			m.Competitions = append(m.Competitions, parent)
		}},
		{"competition canonical collision", func(m *pg.FootballCutoverManifest) {
			parent := m.Competitions[0]
			parent.SourceCompetitionID = "701"
			m.Competitions = append(m.Competitions, parent)
		}},
		{"zero team", func(m *pg.FootballCutoverManifest) { m.Teams[0].TeamID = 0 }},
		{"zero competition", func(m *pg.FootballCutoverManifest) { m.Competitions[0].CompetitionID = 0 }},
		{"out-of-range team", func(m *pg.FootballCutoverManifest) { m.Teams[0].TeamID = 1 << 31 }},
		{"out-of-range competition", func(m *pg.FootballCutoverManifest) { m.Competitions[0].CompetitionID = 1 << 31 }},
		{"empty team source", func(m *pg.FootballCutoverManifest) { m.Teams[0].SourceTeamID = "" }},
		{"invalid competition source", func(m *pg.FootballCutoverManifest) { m.Competitions[0].SourceCompetitionID = "bad id" }},
		{"missing team evidence", func(m *pg.FootballCutoverManifest) { m.Teams[0].EvidenceSHA256 = "short" }},
		{"missing competition observation", func(m *pg.FootballCutoverManifest) { m.Competitions[0].ObservedAt = time.Time{} }},
		{"wrong source", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Ref.Source = football.SourceAPIFootball }},
		{"unreviewed evidence", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].EvidenceSHA256 = "short" }},
		{"playing source", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Phase = football.PhasePlaying }},
		{"positive source clock", func(m *pg.FootballCutoverManifest) { minute := 1; m.Fixtures[1].Match.Clock.Minute = &minute }},
		{"positive source score", func(m *pg.FootballCutoverManifest) { score := 1; m.Fixtures[1].Match.Score.Home = &score }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := footballCutoverManifest(time.Now().UTC())
			tc.mutate(&manifest)
			_, err := manifest.Normalize()
			require.ErrorIs(t, err, football.ErrSourceConflict)
		})
	}
}

// TestFootballCutoverNormalizeOwnsItsOrder keeps semantic review hashes stable
// without mutating the operator's original array or timezone representation.
func TestFootballCutoverNormalizeOwnsItsOrder(t *testing.T) {
	at := time.Now().In(time.FixedZone("operator", -4*60*60))
	manifest := footballCutoverManifest(at)
	manifest.Fixtures[0], manifest.Fixtures[1] = manifest.Fixtures[1], manifest.Fixtures[0]
	manifest.Teams[0], manifest.Teams[3] = manifest.Teams[3], manifest.Teams[0]
	manifest.Competitions = append(manifest.Competitions, pg.FootballCutoverCompetition{CompetitionID: 2,
		SourceCompetitionID: "775", ObservedAt: at, EvidenceSHA256: strings.Repeat("c", 64)})
	first := manifest.Fixtures[0]
	firstTeam, firstCompetition := manifest.Teams[0], manifest.Competitions[0]
	normalized, err := manifest.Normalize()
	require.NoError(t, err)
	require.Less(t, normalized.Fixtures[0].FixtureID, normalized.Fixtures[1].FixtureID)
	require.Equal(t, first, manifest.Fixtures[0])
	require.Equal(t, firstTeam, manifest.Teams[0])
	require.Equal(t, firstCompetition, manifest.Competitions[0])
	require.Less(t, normalized.Teams[0].TeamID, normalized.Teams[1].TeamID)
	require.Equal(t, 2, normalized.Competitions[0].CompetitionID)
	require.Equal(t, time.UTC, normalized.From.Location())
	require.Equal(t, time.UTC, normalized.Fixtures[0].Match.Kickoff.Location())
	require.Equal(t, time.UTC, normalized.Teams[0].ObservedAt.Location())
	require.Equal(t, time.UTC, normalized.Competitions[0].ObservedAt.Location())
}

// TestFootballCutoverVersionOneFailsBeforeDatabase rejects the never-deployed old
// format instead of silently inferring an incomplete catalog from its fixtures.
func TestFootballCutoverVersionOneFailsBeforeDatabase(t *testing.T) {
	manifest := footballCutoverManifest(time.Now().UTC())
	manifest.Version = 1
	_, err := pg.NewFootballSourceRepo(nil).PlanFootballCutover(context.Background(), manifest)
	require.ErrorIs(t, err, football.ErrSourceConflict)
}

// TestFootballCutoverAllowsExplicitParentsWithoutSyntheticFixtures permits a
// parent-only review while leaving database inventory coverage to the planner.
func TestFootballCutoverAllowsExplicitParentsWithoutSyntheticFixtures(t *testing.T) {
	manifest := footballCutoverManifest(time.Now().UTC())
	manifest.Fixtures = nil
	normalized, err := manifest.Normalize()
	require.NoError(t, err)
	require.Empty(t, normalized.Fixtures)
	require.Len(t, normalized.Teams, 4)
}

// TestFootballCutoverAcceptsExactParentCatalogBounds proves the limits admit
// fully populated valid inputs rather than only rejecting malformed oversized arrays.
func TestFootballCutoverAcceptsExactParentCatalogBounds(t *testing.T) {
	at := time.Now().UTC()
	manifest := footballCutoverManifest(at)
	manifest.Fixtures = nil
	manifest.Teams = make([]pg.FootballCutoverTeam, pg.MaximumFootballCutoverTeams)
	manifest.Competitions = make([]pg.FootballCutoverCompetition, pg.MaximumFootballCutoverCompetitions)
	for i := range manifest.Teams {
		manifest.Teams[i] = pg.FootballCutoverTeam{TeamID: i + 1, SourceTeamID: football.TeamID(strconv.Itoa(i + 1)),
			ObservedAt: at, EvidenceSHA256: strings.Repeat("a", 64)}
	}
	for i := range manifest.Competitions {
		manifest.Competitions[i] = pg.FootballCutoverCompetition{CompetitionID: i + 1, SourceCompetitionID: football.CompetitionID(strconv.Itoa(i + 1)),
			ObservedAt: at, EvidenceSHA256: strings.Repeat("b", 64)}
	}
	normalized, err := manifest.Normalize()
	require.NoError(t, err)
	require.Len(t, normalized.Teams, pg.MaximumFootballCutoverTeams)
	require.Len(t, normalized.Competitions, pg.MaximumFootballCutoverCompetitions)
	tooManyTeams := manifest
	tooManyTeams.Teams = append(tooManyTeams.Teams, pg.FootballCutoverTeam{TeamID: pg.MaximumFootballCutoverTeams + 1,
		SourceTeamID: "extra-team", ObservedAt: at, EvidenceSHA256: strings.Repeat("a", 64)})
	_, err = tooManyTeams.Normalize()
	require.ErrorContains(t, err, "bounds")
	tooManyCompetitions := manifest
	tooManyCompetitions.Competitions = append(tooManyCompetitions.Competitions,
		pg.FootballCutoverCompetition{CompetitionID: pg.MaximumFootballCutoverCompetitions + 1, SourceCompetitionID: "extra-competition",
			ObservedAt: at, EvidenceSHA256: strings.Repeat("b", 64)})
	_, err = tooManyCompetitions.Normalize()
	require.ErrorContains(t, err, "bounds")
}
