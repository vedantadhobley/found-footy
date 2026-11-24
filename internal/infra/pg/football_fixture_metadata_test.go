// Country enrichment regressions keep display-only fills separate from ownership, lifecycle and source delivery state.
package pg_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballCountryFillRequiresCreationOrCurrentAuthority exercises public
// import/refresh transactions rather than exposing a transaction-local helper.
func TestFootballCountryFillRequiresCreationOrCurrentAuthority(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	initial := nativeFixtureImport()
	initial.Match.Competition.Country = "England"
	created, err := sources.ImportFixture(ctx, initial)
	require.NoError(t, err)
	newFixture, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, "England", newFixture.League.Country, "new fixtures retain acquired country")
	for index, tc := range []struct {
		name                                          string
		legacy, owned, replaced, completed            bool
		inactive, differentRef, wrongParents, refresh bool
		invalidCountry                                bool
		storedCountry, incomingCountry, expected      string
	}{
		{name: "native_unowned", incomingCountry: "England", expected: "England"},
		{name: "native_current_reader", owned: true, incomingCountry: "England", expected: "England"},
		{name: "reviewed_legacy_mapping_only", legacy: true, incomingCountry: "England"},
		{name: "transferred_legacy_reader", legacy: true, owned: true, incomingCountry: "England", expected: "England"},
		{name: "old_authority_is_not_current", owned: true, replaced: true, incomingCountry: "England"},
		{name: "different_owned_match", owned: true, differentRef: true, incomingCountry: "England"},
		{name: "completed_history", owned: true, completed: true, incomingCountry: "England", expected: "England"},
		{name: "existing_country", owned: true, storedCountry: "England", incomingCountry: "France", expected: "England"},
		{name: "missing_country", owned: true},
		{name: "blank_country", owned: true, incomingCountry: "  "},
		{name: "oversized_country", owned: true, invalidCountry: true, incomingCountry: strings.Repeat("x", 257)},
		{name: "control_in_country", owned: true, invalidCountry: true, incomingCountry: "Eng\nland"},
		{name: "historical_reference", owned: true, inactive: true, incomingCountry: "England"},
		{name: "wrong_canonical_parent", owned: true, wrongParents: true, incomingCountry: "England"},
		{name: "slow_refresh_current_reader", owned: true, refresh: true, incomingCountry: "England", expected: "England"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, binding := countryMetadataFixture(t, ctx, pool, sources, index, tc.legacy)
			if tc.owned {
				authority, err := sources.AssignAuthority(ctx, binding, 0)
				require.NoError(t, err)
				_, err = sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
				require.NoError(t, err)
			}
			if tc.replaced {
				other := binding
				other.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: football.MatchID(fmt.Sprintf("country-other-%d", index))}
				require.NoError(t, sources.BindFixture(ctx, other))
				_, err := sources.AssignAuthority(ctx, other, 1)
				require.NoError(t, err)
			}
			if tc.differentRef {
				_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET is_current=false WHERE fixture_id=$1 AND source='espn'`, binding.FixtureID)
				require.NoError(t, err)
				binding.Match.ID = "401940001"
				in.Match.Ref = binding.Match
				require.NoError(t, sources.BindFixture(ctx, binding))
			}
			if tc.completed {
				_, err := pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=$2 WHERE id=$1`, binding.FixtureID, in.ObservedAt.Add(time.Hour))
				require.NoError(t, err)
			}
			if tc.storedCountry != "" {
				_, err := pool.Exec(ctx, `UPDATE fixtures SET league_country=$2 WHERE id=$1`, binding.FixtureID, tc.storedCountry)
				require.NoError(t, err)
			}
			if tc.inactive {
				_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET is_current=false WHERE fixture_id=$1 AND source='espn'`, binding.FixtureID)
				require.NoError(t, err)
			}
			beforeFixture, beforeSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
			in.Match.Competition.Country = tc.incomingCountry
			in.Match.Competition.Round = "" // This legacy matrix isolates country from the round-fill cases.
			if tc.wrongParents {
				in.Match.Home, in.Match.Away = in.Match.Away, in.Match.Home
			}
			var err error
			if tc.refresh {
				_, err = sources.RefreshFixtureSchedule(ctx, in.Match, in.ObservedAt.Add(time.Minute), nativeFeedPolicy(in.ObservedAt.Add(time.Minute)))
			} else {
				_, err = sources.ImportFixture(ctx, in)
			}
			if tc.invalidCountry {
				require.ErrorIs(t, err, football.ErrInvalidObservation)
			} else if tc.inactive || tc.wrongParents {
				require.ErrorIs(t, err, football.ErrSourceConflict)
			} else {
				require.NoError(t, err)
			}
			afterFixture, afterSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
			var expected map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(beforeFixture, &expected))
			expected["league_country"], err = json.Marshal(tc.expected)
			require.NoError(t, err)
			encoded, err := json.Marshal(expected)
			require.NoError(t, err)
			require.JSONEq(t, string(encoded), string(afterFixture), "only country and the database updated_at trigger may change")
			require.JSONEq(t, string(beforeSource), string(afterSource), "country enrichment must not renew or rewrite the reader")
			stored, err := fixtures.Get(ctx, binding.FixtureID)
			require.NoError(t, err)
			require.Equal(t, tc.expected, stored.League.Country)
		})
	}
}

// countryMetadataFixture reuses canonical/import fixtures while retaining a
// nontrivial played projection that a country-only patch must never replace.
func countryMetadataFixture(t *testing.T, ctx context.Context, pool *pg.Pool, sources *pg.FootballSourceRepo, index int, legacy bool) (football.FixtureImport, football.FixtureBinding) {
	t.Helper()
	in := nativeFixtureImport()
	in.Match.Ref.ID = football.MatchID(fmt.Sprintf("401930%03d", index))
	in.Match.Home.ID = football.TeamID(fmt.Sprintf("country-home-%d", index))
	in.Match.Away.ID = football.TeamID(fmt.Sprintf("country-away-%d", index))
	in.Match.Competition.ID = football.CompetitionID(fmt.Sprintf("country-league-%d", index))
	var binding football.FixtureBinding
	if legacy {
		// Both legacy fixtures share canonical clubs/competition, so their
		// reviewed source identities must also be the same, not new aliases.
		in.Match.Home.ID, in.Match.Away.ID, in.Match.Competition.ID = "country-legacy-home", "country-legacy-away", "country-legacy-league"
		f := makeStaging(979000+int64(index), in.Match.Kickoff)
		require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, f))
		identities := pg.NewFootballIdentityRepo(pool)
		require.NoError(t, identities.BackfillLegacy(ctx))
		require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Home.ID, f.Home.ID))
		require.NoError(t, identities.BindTeam(ctx, football.SourceESPN, in.Match.Away.ID, f.Away.ID))
		require.NoError(t, identities.BindCompetition(ctx, football.SourceESPN, in.Match.Competition.ID, f.League.ID))
		binding = football.FixtureBinding{FixtureID: f.ID, Match: in.Match.Ref}
		require.NoError(t, sources.BindFixture(ctx, binding))
	} else {
		created, err := sources.ImportFixture(ctx, in)
		require.NoError(t, err)
		binding = created.Binding
	}
	_, err := pool.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=$2,
		api_status_short='2h',api_status_long='Second Half',api_elapsed=67,api_extra=2,
		home_score=2,away_score=1,home_winner=true,away_winner=false,home_penalty=4,away_penalty=3,
		last_polled_at=$3,last_activity_at=$2 WHERE id=$1`,
		binding.FixtureID, in.ObservedAt.Add(-time.Hour), in.ObservedAt.Add(2*time.Minute))
	require.NoError(t, err)
	return in, binding
}

// countryMetadataSnapshot compares every durable fixture and reader field,
// excluding only the database-owned updated_at touched by any fixture update.
func countryMetadataSnapshot(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) ([]byte, []byte) {
	t.Helper()
	var fixtureRow, sourceRow []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(f)-'updated_at',
		COALESCE((SELECT to_jsonb(s) FROM fixture_source_state s WHERE s.fixture_id=f.id),'null'::jsonb)
		FROM fixtures f WHERE f.id=$1`, fixtureID).Scan(&fixtureRow, &sourceRow))
	return fixtureRow, sourceRow
}
