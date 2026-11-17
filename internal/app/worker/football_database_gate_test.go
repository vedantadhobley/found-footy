// Source cutover database tests reuse the existing disposable scenario database and never repair production data.
package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/test/harness"
)

// cutoverDatabaseError models an unavailable prerequisite without exposing any mutation surface.
type cutoverDatabaseError struct{}

// QueryRow provides a failing bounded read for startup error propagation.
func (cutoverDatabaseError) QueryRow(context.Context, string, ...any) pgx.Row {
	return cutoverDatabaseError{}
}

// Scan proves database failures never become an empty/safe lifecycle inventory.
func (cutoverDatabaseError) Scan(...any) error { return errors.New("database unavailable") }

// TestFootballDatabaseGateFailsClosed rejects unavailable prerequisites before starting any source runtime.
func TestFootballDatabaseGateFailsClosed(t *testing.T) {
	for _, provider := range []config.FootballProvider{config.FootballProviderESPN, config.FootballProviderAPIFootball} {
		require.ErrorContains(t, verifyFootballDatabaseCutover(context.Background(), cutoverDatabaseError{}, provider), "database unavailable")
	}
	require.Error(t, verifyFootballDatabaseCutover(context.Background(), nil, config.FootballProviderESPN))
}

// TestFootballDatabaseGatePreservesOwnership verifies both source transitions against the authoritative schema.
func TestFootballDatabaseGatePreservesOwnership(t *testing.T) {
	if testing.Short() {
		t.Skip("disposable PostgreSQL requires Docker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	pool, _ := harness.SetupPG(ctx, t)
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN))
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball))
	f := fixture.New(99001, fixture.APIStatus{Short: "NS", Long: "Not Started"}, time.Now().UTC().Add(time.Hour),
		fixture.Team{ID: 1, Name: "Home"}, fixture.Team{ID: 2, Name: "Away"}, fixture.League{ID: 39, Name: "League", Season: 2026})
	fixtures := pg.NewFixtureRepo(pool)
	require.NoError(t, fixtures.Insert(ctx, f))
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN), "future mapping review is not an automatic transfer")
	_, err := pool.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=now() WHERE id=$1`, f.ID)
	require.NoError(t, err)
	require.ErrorContains(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN), "legacy active fixtures")
	sources := pg.NewFootballSourceRepo(pool)
	binding := football.FixtureBinding{FixtureID: f.ID, Match: football.MatchRef{Source: football.SourceESPN, ID: "401990001"}}
	require.NoError(t, sources.BindFixture(ctx, binding))
	require.Error(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN), "binding alone is not ownership")
	_, err = sources.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN), "reviewed current ownership retains canonical identity")
	require.ErrorContains(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "reviewed recovery")
	_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=now() WHERE id=$1`, f.ID)
	require.NoError(t, err)
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderESPN))
	require.Error(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "closed history does not make raw-ID reuse safe")
	_, err = pool.Exec(ctx, `DELETE FROM fixtures WHERE id=$1`, f.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO football_teams(id) VALUES(123);
		INSERT INTO team_source_refs(source,external_id,team_id) VALUES('api-football','123',123),('espn','456',123)`)
	require.NoError(t, err)
	require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "reviewed aliases of raw legacy IDs are not new allocations")
	season := 2026
	_, err = sources.ImportFixture(ctx, football.FixtureImport{ObservedAt: time.Now().UTC(), CompetitionPriority: 1,
		Match: football.Match{Ref: football.MatchRef{Source: football.SourceESPN, ID: "401990002"}, Kickoff: time.Now().UTC().Add(time.Hour),
			Home: football.Team{ID: "home", Name: "Native Home"}, Away: football.Team{ID: "away", Name: "Native Away"},
			Competition: football.Competition{ID: "league", Slug: "eng.1", Name: "Native League", Season: &season}, Phase: football.PhaseScheduled}})
	require.NoError(t, err)
	require.Error(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "allocation alone blocks legacy restart before owner startup")
	_, err = pool.Exec(ctx, `DELETE FROM fixtures WHERE origin_source='espn'`)
	require.NoError(t, err)
	require.Error(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "native parent identities survive fixture reclamation and still block raw-ID restart")
	identities := pg.NewFootballIdentityRepo(pool)
	for _, create := range []struct {
		name string
		run  func() (int, error)
	}{
		{"team", func() (int, error) {
			return identities.ResolveOrCreateTeam(ctx, football.SourceESPN, "standalone-team")
		}},
		{"player", func() (int, error) {
			return identities.ResolveOrCreatePlayer(ctx, football.SourceESPN, "standalone-player")
		}},
		{"competition", func() (int, error) {
			return identities.ResolveOrCreateCompetition(ctx, football.SourceESPN, "standalone-competition", 1)
		}},
	} {
		t.Run(create.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `TRUNCATE football_teams,football_players,football_competitions CASCADE`)
			require.NoError(t, err)
			require.NoError(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball))
			_, err = create.run()
			require.NoError(t, err)
			require.Error(t, verifyFootballDatabaseCutover(ctx, pool, config.FootballProviderAPIFootball), "each independently allocated identity namespace blocks raw-ID reuse")
		})
	}
}
