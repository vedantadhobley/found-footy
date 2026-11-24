// Descriptive-metadata regressions separate acquired country and round from football, reader and recency ownership.
package pg_test

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestFootballMetadataReingestFillsOwnedFutureStaging reproduces the gap between
// early authority assignment and descriptive metadata write eligibility.
func TestFootballMetadataReingestFillsOwnedFutureStaging(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources, in := pg.NewFootballSourceRepo(pool), nativeFeedImport()
	in.Match.Kickoff = in.ObservedAt.Add(48 * time.Hour)
	in.Match.Competition.Round = ""
	created, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, football.ImportCreated, created.Outcome)
	target, err := sources.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
	require.NoError(t, err)
	require.Nil(t, target, "future metadata does not require an early reader")
	owner, err := sources.CurrentSourceState(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, created.Binding, owner.Fence.Authority.FixtureBinding)
	stored, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, fixture.StateStaging, stored.State)
	refreshes, err := sources.ListFixtureScheduleRefresh(ctx, in.ObservedAt)
	require.NoError(t, err)
	require.Contains(t, refreshes, created.Binding, "published schedules must no longer have a hidden 24-hour horizon")
	beforeFixture, beforeSource := countryMetadataSnapshot(t, ctx, pool, created.Binding.FixtureID)
	beforeRelated := footballMetadataRelatedSnapshot(t, ctx, pool, created.Binding.FixtureID)
	// Reuse the same header timestamp to isolate acquired descriptions from the
	// existing, independent route freshness writer and schedule admission.
	in.Match.Competition.Country, in.Match.Competition.Round = "England", "League Phase"
	in.Match.Kickoff = in.Match.Kickoff.Add(24 * time.Hour)
	in.Match.Home.Name, in.Match.Competition.Name = "Ignored Home", "Ignored Competition"
	updated, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, created.Binding, updated.Binding)
	require.Equal(t, football.ImportUpdated, updated.Outcome)
	requireFootballMetadataOnly(t, ctx, pool, created.Binding.FixtureID, beforeFixture, beforeSource, beforeRelated, "England", "League Phase")
	filled, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	retry, err := sources.ImportFixture(ctx, in)
	require.NoError(t, err)
	require.Equal(t, created.Binding, retry.Binding, "lost-commit-response recovery retains the affected identity")
	require.Equal(t, football.ImportNoop, retry.Outcome)
	afterRetry, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, filled, afterRetry, "a retry must not even advance fixture updated_at")
	requireFootballMetadataOnly(t, ctx, pool, created.Binding.FixtureID, beforeFixture, beforeSource, beforeRelated, "England", "League Phase")
}

// TestFootballMetadataProtectedRowsFillOnlyVerifiedBlanks exercises both public
// writers with stale schedule timestamps, leased live projections and history.
func TestFootballMetadataProtectedRowsFillOnlyVerifiedBlanks(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	index := 100
	for _, refresh := range []bool{false, true} {
		writer := map[bool]string{false: "import", true: "refresh"}[refresh]
		for _, tc := range []struct {
			name                                                                        string
			completed, unowned, missingSeason, mismatchSeason, oversizedSeason, invalid bool
			storedCountry, storedRound, country, round                                  string
			wantCountry, wantRound                                                      string
		}{
			{name: "leased_active", country: "England", round: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "completed_current_authority", completed: true, country: "England", round: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "native_without_owner", unowned: true, country: "England", round: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "completed_native_without_owner", unowned: true, completed: true, country: "England", round: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "fill_round_preserve_country", storedCountry: "England", country: "France", round: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "fill_country_preserve_round", storedRound: "League Phase", country: "England", round: "Round of 16", wantCountry: "England", wantRound: "League Phase"},
			{name: "preserve_conflicting_known_fields", storedCountry: "England", storedRound: "League Phase", country: "France", round: "Round of 16", wantCountry: "England", wantRound: "League Phase"},
			{name: "omit_known_fields", storedCountry: "England", storedRound: "League Phase", wantCountry: "England", wantRound: "League Phase"},
			{name: "blank_is_not_a_fact", country: "  ", round: "  "},
			{name: "different_season_cannot_fill_round", mismatchSeason: true, country: "England", round: "League Phase", wantCountry: "England"},
			{name: "unknown_season_cannot_fill_round", missingSeason: true, country: "England", round: "League Phase", wantCountry: "England"},
			{name: "oversized_season_does_not_block_country", oversizedSeason: true, country: "England", round: "League Phase", wantCountry: "England"},
			{name: "invalid_round_cannot_erase", invalid: true, storedCountry: "England", storedRound: "League Phase", country: "France", round: "League\nPhase", wantCountry: "England", wantRound: "League Phase"},
			{name: "oversized_round_cannot_erase", invalid: true, storedCountry: "England", storedRound: "League Phase", round: strings.Repeat("x", 257), wantCountry: "England", wantRound: "League Phase"},
		} {
			if (tc.missingSeason || tc.oversizedSeason) && !refresh {
				continue // Import requires a known database-sized season, unlike the sparse refresh contract.
			}
			t.Run(writer+"/"+tc.name, func(t *testing.T) {
				in, binding := countryMetadataFixture(t, ctx, pool, sources, index, false)
				index++
				_, err := pool.Exec(ctx, `UPDATE fixtures SET league_country=$2,league_round=$3 WHERE id=$1`, binding.FixtureID, tc.storedCountry, tc.storedRound)
				require.NoError(t, err)
				if !tc.unowned {
					authority, err := sources.AssignAuthority(ctx, binding, 0)
					require.NoError(t, err)
					_, err = sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
					require.NoError(t, err)
					_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET retry_not_before=clock_timestamp()+interval '10 minutes',last_failure='rate_limited' WHERE fixture_id=$1`, binding.FixtureID)
					require.NoError(t, err)
				}
				if tc.completed {
					_, err = pool.Exec(ctx, `UPDATE fixtures SET state='completed',completed_at=$2,terminal_observed_at=$2 WHERE id=$1`, binding.FixtureID, in.ObservedAt.Add(time.Hour))
					require.NoError(t, err)
				}
				beforeFixture, beforeSource := countryMetadataSnapshot(t, ctx, pool, binding.FixtureID)
				beforeRelated := footballMetadataRelatedSnapshot(t, ctx, pool, binding.FixtureID)
				in.Match.Competition.Country, in.Match.Competition.Round = tc.country, tc.round
				if tc.mismatchSeason {
					otherSeason := *in.Match.Competition.Season + 1
					in.Match.Competition.Season = &otherSeason
				}
				if tc.missingSeason {
					in.Match.Competition.Season = nil
				}
				if tc.oversizedSeason {
					oversized := int(math.MaxInt32) + 1
					in.Match.Competition.Season = &oversized
				}
				// Deliberately disagree with protected football and schedule facts.
				in.Match.Kickoff = in.Match.Kickoff.Add(72 * time.Hour)
				in.Match.Home.Name = "Ignored Schedule Home"
				result, err := footballMetadataWrite(ctx, sources, in, refresh)
				if tc.invalid {
					if refresh {
						require.ErrorIs(t, err, football.ErrSourceConflict)
					} else {
						require.ErrorIs(t, err, football.ErrInvalidObservation)
					}
				} else {
					require.NoError(t, err)
					require.Equal(t, binding, result.Binding)
					wantOutcome := football.ImportNoop
					if tc.storedCountry != tc.wantCountry || tc.storedRound != tc.wantRound {
						wantOutcome = football.ImportUpdated
					}
					require.Equal(t, wantOutcome, result.Outcome)
				}
				requireFootballMetadataOnly(t, ctx, pool, binding.FixtureID, beforeFixture, beforeSource, beforeRelated, tc.wantCountry, tc.wantRound)
				if !tc.invalid {
					beforeRetry, err := fixtures.Get(ctx, binding.FixtureID)
					require.NoError(t, err)
					retry, err := footballMetadataWrite(ctx, sources, in, refresh)
					require.NoError(t, err)
					require.Equal(t, binding, retry.Binding)
					require.Equal(t, football.ImportNoop, retry.Outcome)
					afterRetry, err := fixtures.Get(ctx, binding.FixtureID)
					require.NoError(t, err)
					require.Equal(t, beforeRetry, afterRetry)
					requireFootballMetadataOnly(t, ctx, pool, binding.FixtureID, beforeFixture, beforeSource, beforeRelated, tc.wantCountry, tc.wantRound)
				}
			})
		}
	}
}

// footballMetadataWrite runs equivalent acquired facts through either existing
// transaction without introducing a new public metadata-repair entry point.
func footballMetadataWrite(ctx context.Context, sources *pg.FootballSourceRepo, in football.FixtureImport, refresh bool) (football.FixtureImportResult, error) {
	if refresh {
		return sources.RefreshFixtureSchedule(ctx, in.Match, in.ObservedAt, nativeFeedPolicy(in.ObservedAt))
	}
	return sources.ImportFixture(ctx, in)
}

// footballMetadataRelatedSnapshot catches accidental route, authority, event or
// source-occurrence changes that the existing complete source-state helper omits.
func footballMetadataRelatedSnapshot(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) []byte {
	t.Helper()
	var row []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_object(
		'references',COALESCE((SELECT jsonb_agg(to_jsonb(r) ORDER BY r.source,r.external_id) FROM fixture_source_refs r WHERE r.fixture_id=$1),'[]'::jsonb),
		'authorities',COALESCE((SELECT jsonb_agg(to_jsonb(a) ORDER BY a.authority_epoch) FROM fixture_source_authorities a WHERE a.fixture_id=$1),'[]'::jsonb),
		'occurrences',COALESCE((SELECT jsonb_agg(to_jsonb(o) ORDER BY o.id) FROM source_occurrences o WHERE o.fixture_id=$1),'[]'::jsonb),
		'events',COALESCE((SELECT jsonb_agg(to_jsonb(e) ORDER BY e.id) FROM events e WHERE e.fixture_id=$1),'[]'::jsonb),
		'audit',COALESCE((SELECT jsonb_agg(to_jsonb(l) ORDER BY l.id) FROM event_log l WHERE l.fixture_id=$1),'[]'::jsonb))`, fixtureID).Scan(&row))
	return row
}

// requireFootballMetadataOnly compares every fixture field except its normal
// updated_at trigger and permits exactly the two verified descriptive fills.
func requireFootballMetadataOnly(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64, beforeFixture, beforeSource, beforeRelated []byte, country, round string) {
	t.Helper()
	var expected map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(beforeFixture, &expected))
	var err error
	expected["league_country"], err = json.Marshal(country)
	require.NoError(t, err)
	expected["league_round"], err = json.Marshal(round)
	require.NoError(t, err)
	encoded, err := json.Marshal(expected)
	require.NoError(t, err)
	afterFixture, afterSource := countryMetadataSnapshot(t, ctx, pool, fixtureID)
	require.JSONEq(t, string(encoded), string(afterFixture), "metadata must not replace football, schedule, lifecycle or recency fields")
	require.JSONEq(t, string(beforeSource), string(afterSource), "metadata must not renew leases or change delivery, health and recovery evidence")
	require.JSONEq(t, string(beforeRelated), string(footballMetadataRelatedSnapshot(t, ctx, pool, fixtureID)), "metadata must not change references, authority, occurrences or downstream history")
}
