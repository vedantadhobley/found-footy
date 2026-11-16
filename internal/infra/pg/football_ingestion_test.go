// Native ingestion acceptance composes real durable membership, canonical import and owner eligibility without provider or Temporal I/O.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// ingestionSource returns explicit minimized native facts at the application boundary.
type ingestionSource struct{ match football.Match }

// Membership returns source participants rather than canonical team numbers.
func (s ingestionSource) Membership(context.Context, string, int) ([]football.Team, error) {
	return []football.Team{s.match.Home, s.match.Away}, nil
}

// Discover keeps acquisition fake while the complete storage/effect path stays real.
func (s ingestionSource) Discover(context.Context, time.Time, time.Time, []football.TeamID) ([]football.Match, error) {
	return []football.Match{s.match}, nil
}

// Refresh supplies the same verified match header without any live call.
func (s ingestionSource) Refresh(context.Context, football.MatchRef) (football.Match, error) {
	return s.match, nil
}

// ingestionOwners captures startup effects after the real repository commits authority.
type ingestionOwners struct{ targets []football.FeedTarget }

// EnsureFootballFeed records the explicit typed owner input in place of Temporal RPC.
func (s *ingestionOwners) EnsureFootballFeed(_ context.Context, target football.FeedTarget) error {
	s.targets = append(s.targets, target)
	return nil
}

// TestFootballIngestionConnectsRosterImportAndOwner proves cross-competition routing and retry recovery through real SQL.
func TestFootballIngestionConnectsRosterImportAndOwner(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	in := nativeFixtureImport()
	in.ObservedAt = time.Now().UTC().Truncate(time.Microsecond)
	in.Match.Kickoff = in.ObservedAt.Add(time.Minute)
	in.Match.Competition.Slug = "eng.fa"
	owners := &ingestionOwners{}
	a := &footballingest.Activities{Schedule: ingestionSource{in.Match}, Memberships: sources, Fixtures: sources, Owners: owners}
	seed := football.MembershipSeed{Slug: "eng.1", Season: 2026}
	roster, err := a.RefreshFootballMembership(ctx, footballingest.MembershipInput{Seed: seed, At: in.ObservedAt, TTL: 24 * time.Hour})
	require.NoError(t, err)
	require.True(t, roster.Refreshed)
	matches, err := a.FetchFootballFixtures(ctx, footballingest.FetchFixturesInput{
		From: in.ObservedAt, Until: in.ObservedAt.Add(24 * time.Hour), Tracked: []football.TeamID{in.Match.Home.ID},
	})
	require.NoError(t, err)
	command := footballingest.ImportFixturesInput{Matches: matches, ObservedAt: in.ObservedAt,
		ActivationWindow: in.ActivationWindow, OtherCompetitionPriority: 42, CompetitionPriorities: map[string]int{"eng.1": 1}}
	imported, err := a.ImportFootballFixtures(ctx, command)
	require.NoError(t, err)
	require.Len(t, imported, 1)
	// Lost commit acknowledgements recover the same IDs, not an empty changed set.
	retried, err := a.ImportFootballFixtures(ctx, command)
	require.NoError(t, err)
	require.Equal(t, football.ImportNoop, retried[0].Outcome)
	require.Equal(t, imported[0].Binding, retried[0].Binding)
	assured, err := a.EnsureFootballFixtureFeeds(ctx, footballingest.EnsureFeedsInput{
		Bindings: []football.FixtureBinding{retried[0].Binding},
		Policy:   footballingest.FeedPolicyInput{At: in.ObservedAt, ActivationWindow: in.ActivationWindow, UnstartedGrace: 6 * time.Hour},
	})
	require.NoError(t, err)
	require.Equal(t, 1, assured.Ensured)
	require.Len(t, owners.targets, 1)
	require.Equal(t, "eng.fa", owners.targets[0].League, "cup route must not be reconstructed from league membership")
	require.Equal(t, int64(1), owners.targets[0].Authority.Epoch)
	current, err := sources.CurrentFixtureFeed(ctx, owners.targets[0].Authority)
	require.NoError(t, err)
	require.Equal(t, owners.targets[0], *current)
	f, err := fixtures.Get(ctx, imported[0].Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, 42, f.League.Priority, "cup uses explicit fallback, not seeded competition priority")
	var events int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&events))
	require.Zero(t, events, "schedule import never invents incidents or bypasses confirmation")
}
