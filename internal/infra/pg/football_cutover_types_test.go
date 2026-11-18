// Cutover input regressions reject ambiguous mappings and unreviewed writes before PostgreSQL is opened.
package pg_test

import (
	"context"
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
		{"unknown version", func(m *pg.FootballCutoverManifest) { m.Version = 2 }},
		{"window bound", func(m *pg.FootballCutoverManifest) { m.Until = m.From.Add(15 * 24 * time.Hour) }},
		{"policy required", func(m *pg.FootballCutoverManifest) { m.UnstartedGraceSeconds = 0 }},
		{"fixture bound", func(m *pg.FootballCutoverManifest) {
			m.Fixtures = make([]pg.FootballCutoverFixture, pg.MaximumFootballCutoverFixtures+1)
		}},
		{"duplicate fixture", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].FixtureID = m.Fixtures[0].FixtureID }},
		{"duplicate match", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Ref = m.Fixtures[0].Match.Ref }},
		{"contradictory team", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Home.ID = m.Fixtures[0].Match.Home.ID }},
		{"contradictory competition", func(m *pg.FootballCutoverManifest) { m.Fixtures[1].Match.Competition.ID = "701" }},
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
	first := manifest.Fixtures[0]
	normalized, err := manifest.Normalize()
	require.NoError(t, err)
	require.Less(t, normalized.Fixtures[0].FixtureID, normalized.Fixtures[1].FixtureID)
	require.Equal(t, first, manifest.Fixtures[0])
	require.Equal(t, time.UTC, normalized.From.Location())
	require.Equal(t, time.UTC, normalized.Fixtures[0].Match.Kickoff.Location())
}
