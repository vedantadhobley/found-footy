// Metadata authority regressions preserve reviewed identity and current-source fences on both schedule entry points.
package pg_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballMetadataRequiresExactCurrentAuthority permits transferred legacy
// descriptions without making a retained reference an ownership transfer.
func TestFootballMetadataRequiresExactCurrentAuthority(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	index := 200
	for _, refresh := range []bool{false, true} {
		writer := map[bool]string{false: "import", true: "refresh"}[refresh]
		for _, tc := range []struct {
			name                                                       string
			legacy, owned, completed, replaced, differentRef, inactive bool
			wrongParents, wrongCompetition, wantFill                   bool
		}{
			{name: "legacy_mapping_only", legacy: true},
			{name: "completed_legacy_mapping_only", legacy: true, completed: true},
			{name: "transferred_legacy", legacy: true, owned: true, wantFill: true},
			{name: "completed_transferred_legacy", legacy: true, owned: true, completed: true, wantFill: true},
			{name: "old_authority_is_not_current", owned: true, replaced: true},
			{name: "different_current_espn_match", owned: true, differentRef: true},
			{name: "historical_reference", owned: true, inactive: true},
			{name: "oriented_parents_conflict", owned: true, wrongParents: true},
			{name: "competition_parent_conflict", owned: true, wrongCompetition: true},
		} {
			t.Run(writer+"/"+tc.name, func(t *testing.T) {
				in, binding := countryMetadataFixture(t, ctx, pool, sources, index, tc.legacy)
				index++
				_, err := pool.Exec(ctx, `UPDATE fixtures SET league_country='',league_round='' WHERE id=$1`, binding.FixtureID)
				require.NoError(t, err)
				if tc.owned {
					_, err := sources.AssignAuthority(ctx, binding, 0)
					require.NoError(t, err)
				}
				if tc.completed {
					_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=$2 WHERE id=$1`, binding.FixtureID, in.ObservedAt.Add(time.Hour))
					require.NoError(t, err)
				}
				if tc.replaced {
					other := binding
					other.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: football.MatchID(fmt.Sprintf("metadata-other-%d", index))}
					require.NoError(t, sources.BindFixture(ctx, other))
					_, err := sources.AssignAuthority(ctx, other, 1)
					require.NoError(t, err)
				}
				if tc.differentRef {
					_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET is_current=false WHERE fixture_id=$1 AND source='espn'`, binding.FixtureID)
					require.NoError(t, err)
					binding.Match.ID = football.MatchID(fmt.Sprintf("401940%03d", index))
					in.Match.Ref = binding.Match
					require.NoError(t, sources.BindFixture(ctx, binding))
				}
				// Reviewed legacy mappings have no route until the first header;
				// prime the same existing route before testing metadata authority.
				_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league=$4,route_observed_at=$5
					WHERE fixture_id=$1 AND source=$2 AND external_id=$3`, binding.FixtureID, binding.Match.Source, binding.Match.ID, in.Match.Competition.Slug, in.ObservedAt)
				require.NoError(t, err)
				if tc.inactive {
					_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET is_current=false WHERE fixture_id=$1 AND source='espn'`, binding.FixtureID)
					require.NoError(t, err)
				}
				if tc.wrongCompetition {
					other, _ := countryMetadataFixture(t, ctx, pool, sources, index, false)
					index++
					in.Match.Competition.ID = other.Match.Competition.ID
				}
				beforeFixture, beforeSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
				beforeRelated := footballMetadataRelatedSnapshot(t, ctx, pool, binding.FixtureID)
				in.Match.Competition.Country, in.Match.Competition.Round = "England", "League Phase"
				if tc.wrongParents {
					in.Match.Home, in.Match.Away = in.Match.Away, in.Match.Home
				}
				result, err := footballMetadataWrite(ctx, sources, in, refresh)
				if tc.inactive && refresh {
					require.ErrorIs(t, err, football.ErrSourceNotFound)
				} else if tc.inactive || tc.wrongParents || tc.wrongCompetition {
					require.ErrorIs(t, err, football.ErrSourceConflict)
				} else {
					require.NoError(t, err)
					require.Equal(t, binding, result.Binding)
					wantOutcome := football.ImportNoop
					if tc.wantFill {
						wantOutcome = football.ImportUpdated
					}
					require.Equal(t, wantOutcome, result.Outcome)
				}
				country, round := "", ""
				if tc.wantFill {
					country, round = "England", "League Phase"
				}
				requireFootballMetadataOnly(t, ctx, pool, binding.FixtureID, beforeFixture, beforeSource, beforeRelated, country, round)
			})
		}
	}
}

// TestFootballMetadataPreservesExistingRouteTimestampRefresh distinguishes the
// existing same-route freshness write from the narrow descriptive-field fill.
func TestFootballMetadataPreservesExistingRouteTimestampRefresh(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	for index, refresh := range []bool{false, true} {
		t.Run(map[bool]string{false: "import", true: "refresh"}[refresh], func(t *testing.T) {
			in, binding := countryMetadataFixture(t, ctx, pool, sources, 300+index, false)
			_, err := sources.AssignAuthority(ctx, binding, 0)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `UPDATE fixtures SET league_round='' WHERE id=$1`, binding.FixtureID)
			require.NoError(t, err)
			beforeFixture, beforeSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
			beforeRelated := footballMetadataRelatedSnapshot(t, ctx, pool, binding.FixtureID)
			in.ObservedAt = in.ObservedAt.Add(time.Minute)
			in.Match.Competition.Country, in.Match.Competition.Round = "England", "League Phase"
			result, err := footballMetadataWrite(ctx, sources, in, refresh)
			require.NoError(t, err)
			require.Equal(t, binding, result.Binding)
			require.Equal(t, football.ImportUpdated, result.Outcome)
			var related map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(beforeRelated, &related))
			var refs []map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(related["references"], &refs))
			require.Len(t, refs, 1)
			var routeAt time.Time
			var routeJSON []byte
			require.NoError(t, pool.QueryRow(ctx, `SELECT route_observed_at,to_jsonb(route_observed_at)
				FROM fixture_source_refs WHERE fixture_id=$1 AND is_current`, binding.FixtureID).Scan(&routeAt, &routeJSON))
			refs[0]["route_observed_at"] = routeJSON
			require.True(t, in.ObservedAt.Equal(routeAt), "the existing route freshness policy remains enabled")
			related["references"], err = json.Marshal(refs)
			require.NoError(t, err)
			expectedRelated, err := json.Marshal(related)
			require.NoError(t, err)
			requireFootballMetadataOnly(t, ctx, pool, binding.FixtureID, beforeFixture, beforeSource, expectedRelated, "England", "League Phase")
		})
	}
}
