// Cutover command tests protect manifest review and exact-token approval without opening external connections.
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// footballCutoverStoreFake exposes accidental writes and implicit replanning in command tests.
type footballCutoverStoreFake struct {
	plans, applies int
	manifest       pg.FootballCutoverManifest
	request        pg.FootballCutoverRequest
	err            error
}

// PlanFootballCutover records only the normalized manifest, preserving read-only inspection.
func (f *footballCutoverStoreFake) PlanFootballCutover(_ context.Context, manifest pg.FootballCutoverManifest) (pg.FootballCutoverPlan, error) {
	f.plans++
	f.manifest = manifest
	return pg.FootballCutoverPlan{}, f.err
}

// ApplyFootballCutover records approval unchanged so a stale review cannot be silently refreshed.
func (f *footballCutoverStoreFake) ApplyFootballCutover(_ context.Context, request pg.FootballCutoverRequest) (pg.FootballCutoverResult, error) {
	f.applies++
	f.request = request
	return pg.FootballCutoverResult{}, f.err
}

// footballCutoverTestManifest supplies valid reviewed source identity without requiring provider access.
func footballCutoverTestManifest() pg.FootballCutoverManifest {
	from := time.Date(2026, time.November, 17, 0, 0, 0, 0, time.UTC)
	return pg.FootballCutoverManifest{
		Version: pg.FootballCutoverVersion, From: from, Until: from.Add(14 * 24 * time.Hour),
		ActivationWindowSeconds: 900, UnstartedGraceSeconds: 6 * 60 * 60,
		Teams: []pg.FootballCutoverTeam{
			{TeamID: 10, SourceTeamID: "1", ObservedAt: from, EvidenceSHA256: strings.Repeat("a", 64)},
			{TeamID: 20, SourceTeamID: "2", ObservedAt: from, EvidenceSHA256: strings.Repeat("a", 64)},
		},
		Competitions: []pg.FootballCutoverCompetition{
			{CompetitionID: 30, SourceCompetitionID: "23", ObservedAt: from, EvidenceSHA256: strings.Repeat("a", 64)},
		},
		Fixtures: []pg.FootballCutoverFixture{{
			FixtureID: 123, HomeTeamID: 10, AwayTeamID: 20, CompetitionID: 30,
			ExpectedEpoch: 0, Action: pg.CutoverTransferUnplayed,
			ObservedAt: from, EvidenceSHA256: strings.Repeat("a", 64),
			Match: football.Match{
				Ref:         football.MatchRef{Source: football.SourceESPN, ID: "401999999"},
				Kickoff:     from.Add(12 * time.Hour),
				Home:        football.Team{ID: "1", Name: "Home"},
				Away:        football.Team{ID: "2", Name: "Away"},
				Competition: football.Competition{ID: "23", Slug: "eng.1", Name: "League"},
				Phase:       football.PhaseScheduled,
			},
		}},
	}
}

// writeFootballCutoverTestFile confines malformed operator inputs to a disposable local directory.
func writeFootballCutoverTestFile(t *testing.T, raw []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "manifest.json")
	require.NoError(t, os.WriteFile(path, raw, 0600))
	return path
}

// footballCutoverTestFile avoids hand-written valid JSON drifting from the shared manifest contract.
func footballCutoverTestFile(t *testing.T, manifest pg.FootballCutoverManifest) string {
	t.Helper()
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	return writeFootballCutoverTestFile(t, raw)
}

// TestFootballCutoverDefaultIsReadOnly keeps approval-looking flags from enabling mutation by accident.
func TestFootballCutoverDefaultIsReadOnly(t *testing.T) {
	manifest := footballCutoverTestManifest()
	path := footballCutoverTestFile(t, manifest)
	for _, args := range [][]string{
		{"--manifest", path},
		{"--manifest", path, "--expected-token", strings.Repeat("b", 64), "--operation", uuid.NewString(),
			"--mappings-reviewed", "--writers-drained"},
	} {
		options, err := parseFootballCutoverOptions(args)
		require.NoError(t, err)
		require.False(t, options.apply)
		store := &footballCutoverStoreFake{}
		require.NoError(t, executeFootballCutover(context.Background(), options, store))
		require.Equal(t, 1, store.plans)
		require.Zero(t, store.applies)
		require.Equal(t, manifest, store.manifest)
	}
}

// TestFootballCutoverApplyUsesExactReview rejects stale state without refreshing its token or partially planning new work.
func TestFootballCutoverApplyUsesExactReview(t *testing.T) {
	path := footballCutoverTestFile(t, footballCutoverTestManifest())
	id := uuid.New()
	options, err := parseFootballCutoverOptions([]string{"--manifest", path, "--apply",
		"--expected-token", strings.Repeat("b", 64), "--operation", id.String(),
		"--mappings-reviewed", "--writers-drained"})
	require.NoError(t, err)
	for _, expectedErr := range []error{nil, football.ErrSourceFence} {
		store := &footballCutoverStoreFake{err: expectedErr}
		err := executeFootballCutover(context.Background(), options, store)
		if expectedErr != nil {
			require.ErrorIs(t, err, expectedErr)
		} else {
			require.NoError(t, err)
		}
		require.Zero(t, store.plans)
		require.Equal(t, 1, store.applies)
		require.Equal(t, options.request, store.request)
		require.Equal(t, id, store.request.OperationID)
	}
}

// TestFootballCutoverApplyRequiresEveryApproval prevents a missing individual attestation from reaching the database.
func TestFootballCutoverApplyRequiresEveryApproval(t *testing.T) {
	path := footballCutoverTestFile(t, footballCutoverTestManifest())
	for _, missing := range []string{"token", "operation", "mappings", "writers"} {
		t.Run(missing, func(t *testing.T) {
			args := []string{"--manifest", path, "--apply"}
			if missing != "token" {
				args = append(args, "--expected-token", strings.Repeat("b", 64))
			}
			if missing != "operation" {
				args = append(args, "--operation", uuid.NewString())
			}
			if missing != "mappings" {
				args = append(args, "--mappings-reviewed")
			}
			if missing != "writers" {
				args = append(args, "--writers-drained")
			}
			_, err := parseFootballCutoverOptions(args)
			require.ErrorContains(t, err, "--apply requires")
		})
	}
}

// TestFootballCutoverInvalidFlagsFailBeforeConfiguration catches malformed approvals even for dry runs.
func TestFootballCutoverInvalidFlagsFailBeforeConfiguration(t *testing.T) {
	path := footballCutoverTestFile(t, footballCutoverTestManifest())
	for _, args := range [][]string{
		nil,
		{"--manifest", path, "extra"},
		{"--manifest", path, "--operation", "bad"},
		{"--manifest", path, "--operation", uuid.Nil.String()},
		{"--manifest", path, "--expected-token", "bad"},
		{"--manifest", path, "--expected-token", strings.Repeat("A", 64)},
		{"--manifest", path, "--expected-token", strings.Repeat("g", 64)},
		{"--manifest", path, "--unknown"},
	} {
		_, err := parseFootballCutoverOptions(args)
		require.Error(t, err, "%v", args)
	}
}

// TestFootballCutoverManifestFailsBeforeConfiguration calls the actual entry point with unusable PG config to prove the boundary.
func TestFootballCutoverManifestFailsBeforeConfiguration(t *testing.T) {
	t.Setenv("PG_MAX_CONNS", "not-an-integer")
	manifest := footballCutoverTestManifest()
	raw, err := json.Marshal(manifest)
	require.NoError(t, err)
	for _, tc := range []struct {
		name, want string
		body       []byte
	}{
		{name: "empty", body: nil, want: "decode cutover manifest"},
		{name: "malformed", body: []byte(`{"version":`), want: "decode cutover manifest"},
		{name: "unknown", body: []byte(strings.Replace(string(raw), `"version":2`, `"version":2,"typo":true`, 1)), want: `unknown field "typo"`},
		{name: "nested_unknown", body: []byte(strings.Replace(string(raw), `"fixture_id":123`, `"fixture_id":123,"typo":true`, 1)), want: `unknown field "typo"`},
		{name: "team_unknown", body: []byte(strings.Replace(string(raw), `"team_id":10`, `"team_id":10,"typo":true`, 1)), want: `unknown field "typo"`},
		{name: "competition_unknown", body: []byte(strings.Replace(string(raw), `"source_competition_id":"23"`, `"source_competition_id":"23","typo":true`, 1)), want: `unknown field "typo"`},
		{name: "legacy_fixture_only_version", body: []byte(strings.Replace(string(raw), `"version":2`, `"version":1`, 1)), want: "validate cutover manifest"},
		{name: "trailing_document", body: append(append([]byte{}, raw...), []byte(` {}`)...), want: "exactly one JSON document"},
		{name: "trailing_junk", body: append(append([]byte{}, raw...), []byte(` invalid`)...), want: "exactly one JSON document"},
		{name: "oversize", body: []byte(strings.Repeat(" ", pg.MaximumFootballCutoverBytes+1)), want: "exceeds"},
		{name: "invalid_contract", body: []byte(`{"version":2}`), want: "validate cutover manifest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeFootballCutoverTestFile(t, tc.body)
			err := prepareFootballCutover([]string{"--manifest", path})
			require.ErrorContains(t, err, tc.want)
		})
	}
	require.ErrorContains(t, prepareFootballCutover([]string{"--manifest", t.TempDir()}), "regular file")
	require.ErrorContains(t, prepareFootballCutover([]string{"--manifest", filepath.Join(t.TempDir(), "missing.json")}), "stat cutover manifest")
}

// TestFootballCutoverParentCatalogFailsBeforeConfiguration prevents fixture-derived or oversized implicit catalog changes.
func TestFootballCutoverParentCatalogFailsBeforeConfiguration(t *testing.T) {
	t.Setenv("PG_MAX_CONNS", "not-an-integer")
	for _, tc := range []struct {
		name   string
		change func(*pg.FootballCutoverManifest)
	}{
		{name: "missing_teams", change: func(m *pg.FootballCutoverManifest) { m.Teams = nil }},
		{name: "missing_competitions", change: func(m *pg.FootballCutoverManifest) { m.Competitions = nil }},
		{name: "unlisted_team", change: func(m *pg.FootballCutoverManifest) { m.Teams = m.Teams[:1] }},
		{name: "conflicting_competition", change: func(m *pg.FootballCutoverManifest) { m.Competitions[0].SourceCompetitionID = "99" }},
		{name: "duplicate_team", change: func(m *pg.FootballCutoverManifest) { m.Teams = append(m.Teams, m.Teams[0]) }},
		{name: "duplicate_competition", change: func(m *pg.FootballCutoverManifest) {
			m.Competitions = append(m.Competitions, m.Competitions[0])
		}},
		{name: "too_many_teams", change: func(m *pg.FootballCutoverManifest) {
			m.Teams = make([]pg.FootballCutoverTeam, pg.MaximumFootballCutoverTeams+1)
		}},
		{name: "too_many_competitions", change: func(m *pg.FootballCutoverManifest) {
			m.Competitions = make([]pg.FootballCutoverCompetition, pg.MaximumFootballCutoverCompetitions+1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := footballCutoverTestManifest()
			tc.change(&manifest)
			err := prepareFootballCutover([]string{"--manifest", footballCutoverTestFile(t, manifest)})
			require.ErrorContains(t, err, "validate cutover manifest")
		})
	}
}

// TestFootballCutoverManifestNormalizesBeforePlanning makes review order and timezone independent of operator serialization.
func TestFootballCutoverManifestNormalizesBeforePlanning(t *testing.T) {
	manifest := footballCutoverTestManifest()
	second := manifest.Fixtures[0]
	second.FixtureID, second.Match.Ref.ID = 124, "401999998"
	manifest.Fixtures = append([]pg.FootballCutoverFixture{second}, manifest.Fixtures...)
	zone := time.FixedZone("operator", -5*60*60)
	manifest.From, manifest.Until = manifest.From.In(zone), manifest.Until.In(zone)
	manifest.Fixtures[0].ObservedAt = manifest.Fixtures[0].ObservedAt.In(zone)
	manifest.Fixtures[0].Match.Kickoff = manifest.Fixtures[0].Match.Kickoff.In(zone)
	manifest.Teams[0], manifest.Teams[1] = manifest.Teams[1], manifest.Teams[0]
	manifest.Teams[0].ObservedAt = manifest.Teams[0].ObservedAt.In(zone)
	manifest.Competitions = append([]pg.FootballCutoverCompetition{{
		CompetitionID: 40, SourceCompetitionID: "24", ObservedAt: manifest.From, EvidenceSHA256: strings.Repeat("b", 64),
	}}, manifest.Competitions...)
	manifest.Competitions[1].ObservedAt = manifest.Competitions[1].ObservedAt.In(zone)
	options, err := parseFootballCutoverOptions([]string{"--manifest", footballCutoverTestFile(t, manifest)})
	require.NoError(t, err)
	require.EqualValues(t, 123, options.request.Manifest.Fixtures[0].FixtureID)
	require.EqualValues(t, 124, options.request.Manifest.Fixtures[1].FixtureID)
	require.Equal(t, time.UTC, options.request.Manifest.From.Location())
	require.Equal(t, time.UTC, options.request.Manifest.Until.Location())
	require.Equal(t, time.UTC, options.request.Manifest.Fixtures[1].ObservedAt.Location())
	require.Equal(t, time.UTC, options.request.Manifest.Fixtures[1].Match.Kickoff.Location())
	require.Equal(t, 10, options.request.Manifest.Teams[0].TeamID)
	require.Equal(t, 20, options.request.Manifest.Teams[1].TeamID)
	require.Equal(t, time.UTC, options.request.Manifest.Teams[1].ObservedAt.Location())
	require.Equal(t, 30, options.request.Manifest.Competitions[0].CompetitionID)
	require.Equal(t, 40, options.request.Manifest.Competitions[1].CompetitionID)
	require.Equal(t, time.UTC, options.request.Manifest.Competitions[0].ObservedAt.Location())
	require.Equal(t, time.UTC, options.request.Manifest.Competitions[1].ObservedAt.Location())
}

// TestFootballCutoverManifestByteBoundary accepts the documented maximum but never truncates a larger input into success.
func TestFootballCutoverManifestByteBoundary(t *testing.T) {
	raw, err := json.Marshal(footballCutoverTestManifest())
	require.NoError(t, err)
	raw = append(raw, []byte(strings.Repeat(" ", pg.MaximumFootballCutoverBytes-len(raw)))...)
	_, err = parseFootballCutoverOptions([]string{"--manifest", writeFootballCutoverTestFile(t, raw)})
	require.NoError(t, err)
	raw = append(raw, ' ')
	_, err = parseFootballCutoverOptions([]string{"--manifest", writeFootballCutoverTestFile(t, raw)})
	require.ErrorContains(t, err, "exceeds")
}

// TestFootballCutoverDocumentedManifestIsValid keeps the fictional runbook input on the actual strict parser.
func TestFootballCutoverDocumentedManifestIsValid(t *testing.T) {
	manifest, err := readFootballCutoverManifest("../../docs/operations/football-cutover-manifest.example.json")
	require.NoError(t, err)
	require.Equal(t, pg.FootballCutoverVersion, manifest.Version)
	require.Len(t, manifest.Teams, 3)
	require.Len(t, manifest.Competitions, 2)
	require.Len(t, manifest.Fixtures, 2)
	require.Equal(t, 43, manifest.Teams[2].TeamID)
	require.Equal(t, 61, manifest.Competitions[1].CompetitionID)
	require.Equal(t, pg.CutoverBindCompleted, manifest.Fixtures[0].Action)
	require.Equal(t, pg.CutoverTransferUnplayed, manifest.Fixtures[1].Action)
}
