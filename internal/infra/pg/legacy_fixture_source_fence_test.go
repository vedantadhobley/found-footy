// Direct legacy fixture writer regressions prove provider ownership precedes stale no-ops, lifecycle transitions and selector admission.
package pg_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// legacyFixtureWrite exercises each existing direct mutation boundary with a
// forged legacy origin, proving stored ownership is the deciding evidence.
func legacyFixtureWrite(t *testing.T, ctx context.Context, repo *pg.FixtureRepo, operation string, stored *fixture.Fixture) error {
	t.Helper()
	incoming := *stored
	incoming.OriginSource = football.SourceAPIFootball
	incoming.Home.Name = "Old provider overwrite"
	at := time.Now().UTC().Add(time.Minute)
	incoming.LastPolledAt = &at
	switch operation {
	case "ingest":
		_, err := repo.StoreFromIngest(ctx, &incoming)
		return err
	case "active":
		_, err := repo.RefreshActivePoll(ctx, &incoming)
		return err
	case "staging":
		_, err := repo.RefreshStagingPoll(ctx, &incoming)
		return err
	case "activate", "complete":
		kind := auditlog.KindFixtureActivated
		if operation == "activate" {
			require.NoError(t, incoming.Activate(at))
		} else {
			kind = auditlog.KindFixtureCompleted
			require.NoError(t, incoming.Complete(at))
		}
		record, err := auditlog.New(kind, uuid.Nil, incoming.ID, map[string]any{"fixture_id": incoming.ID})
		require.NoError(t, err)
		_, err = repo.TransitionWithAudit(ctx, &incoming, record)
		return err
	default:
		t.Fatalf("unknown fixture mutation %q", operation)
		return nil
	}
}

// TestLegacyFixtureDirectWritersRespectStoredSource retains reviewed mappings
// as legacy-owned but rejects native provenance and authority without a lease.
func TestLegacyFixtureDirectWritersRespectStoredSource(t *testing.T) {
	ctx, pool, repo := setupRepo(t)
	sources := pg.NewFootballSourceRepo(pool)
	base := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for sourceIndex, ownership := range []string{"legacy", "reviewed", "owned", "expired", "native"} {
		for operationIndex, operation := range []string{"ingest", "active", "staging", "activate", "complete"} {
			t.Run(ownership+"/"+operation, func(t *testing.T) {
				f := makeStaging(int64(997100+sourceIndex*10+operationIndex), base)
				f.LastPolledAt = &base
				if operation == "active" || operation == "complete" {
					require.NoError(t, f.Activate(base))
				}
				if ownership == "native" {
					f.OriginSource = football.SourceESPN
				}
				require.NoError(t, repo.Insert(ctx, f), "generic strict insert remains available for native fixtures")
				if ownership == "reviewed" || ownership == "owned" || ownership == "expired" {
					binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
					if ownership != "reviewed" {
						authority, err := sources.AssignAuthority(ctx, binding, 0)
						require.NoError(t, err)
						if ownership == "expired" {
							_, err = sources.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
							require.NoError(t, err)
							_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, f.ID)
							require.NoError(t, err)
						}
					}
				}
				before, err := repo.Get(ctx, f.ID)
				require.NoError(t, err)
				err = legacyFixtureWrite(t, ctx, repo, operation, before)
				if ownership == "legacy" || ownership == "reviewed" {
					require.NoError(t, err)
					return
				}
				require.ErrorIs(t, err, football.ErrSourceFence)
				after, err := repo.Get(ctx, f.ID)
				require.NoError(t, err)
				require.Equal(t, before, after, "obsolete provider must not change any fixture field")
				var audits int
				require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE fixture_id=$1`, f.ID).Scan(&audits))
				require.Zero(t, audits)
			})
		}
	}
}

// TestLegacyFixtureSelectorsDoNotAdmitNativeOwnership protects API-Football
// batches/activation without hiding native fixtures from generic history reads.
func TestLegacyFixtureSelectorsDoNotAdmitNativeOwnership(t *testing.T) {
	ctx, pool, repo := setupRepo(t)
	base := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	want := map[fixture.State][]int64{}
	for stateIndex, state := range []fixture.State{fixture.StateStaging, fixture.StateActive} {
		for sourceIndex, ownership := range []string{"legacy", "reviewed", "owned", "native"} {
			f := makeStaging(int64(997200+stateIndex*10+sourceIndex), base)
			if state == fixture.StateActive {
				require.NoError(t, f.Activate(base))
			}
			if ownership == "native" {
				f.OriginSource = football.SourceESPN
			}
			require.NoError(t, repo.Insert(ctx, f))
			if ownership == "reviewed" || ownership == "owned" {
				binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
				if ownership == "owned" {
					_, err := pg.NewFootballSourceRepo(pool).AssignAuthority(ctx, binding, 0)
					require.NoError(t, err)
				}
			}
			if ownership == "legacy" || ownership == "reviewed" {
				want[state] = append(want[state], f.ID)
			}
		}
		all, err := repo.ListByState(ctx, state)
		require.NoError(t, err)
		require.Len(t, all, 4, "generic canonical reads retain every provider")
	}
	active, err := repo.ListActiveIDs(ctx)
	require.NoError(t, err)
	require.Equal(t, want[fixture.StateActive], active)
	staging, err := repo.ListStagingBeforeKickoff(ctx, base.Add(time.Hour))
	require.NoError(t, err)
	var stagingIDs []int64
	for _, f := range staging {
		stagingIDs = append(stagingIDs, f.ID)
	}
	require.ElementsMatch(t, want[fixture.StateStaging], stagingIDs)
	staging, err = repo.ListLegacyStaging(ctx)
	require.NoError(t, err)
	stagingIDs = nil
	for _, f := range staging {
		stagingIDs = append(stagingIDs, f.ID)
	}
	require.ElementsMatch(t, want[fixture.StateStaging], stagingIDs)
}

// TestLegacyFixtureTransitionRetryChecksAuthorityBeforeNoop rejects an old
// committed transition even when its target state already matches the row.
func TestLegacyFixtureTransitionRetryChecksAuthorityBeforeNoop(t *testing.T) {
	ctx, pool, repo := setupRepo(t)
	f := makeStaging(997300, time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC))
	require.NoError(t, repo.Insert(ctx, f))
	require.NoError(t, f.Activate(f.Kickoff))
	record, err := auditlog.New(auditlog.KindFixtureActivated, uuid.Nil, f.ID, map[string]any{"fixture_id": f.ID})
	require.NoError(t, err)
	applied, err := repo.TransitionWithAudit(ctx, f, record)
	require.NoError(t, err)
	require.True(t, applied)
	binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
	_, err = pg.NewFootballSourceRepo(pool).AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	applied, err = repo.TransitionWithAudit(ctx, f, record)
	require.ErrorIs(t, err, football.ErrSourceFence)
	require.False(t, applied)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE fixture_id=$1`, f.ID).Scan(&count))
	require.Equal(t, 1, count)
}

// TestLegacyFixtureWriterWaitsForAuthorityCommit proves the shared advisory lock
// closes the check/write race rather than merely filtering a pre-lock snapshot.
func TestLegacyFixtureWriterWaitsForAuthorityCommit(t *testing.T) {
	ctx, pool, repo := setupRepo(t)
	f := makeStaging(997400, time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC))
	require.NoError(t, repo.Insert(ctx, f))
	binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
	barrier, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = barrier.Rollback(ctx) }()
	_, err = barrier.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, f.ID)
	require.NoError(t, err)
	_, err = barrier.Exec(ctx, `INSERT INTO fixture_source_authorities(fixture_id,authority_epoch,source,external_id) VALUES($1,1,$2,$3)`, f.ID, binding.Match.Source, binding.Match.ID)
	require.NoError(t, err)
	_, err = barrier.Exec(ctx, `INSERT INTO fixture_source_state(fixture_id,authority_epoch) VALUES($1,1)`, f.ID)
	require.NoError(t, err)
	result := make(chan error, 1)
	go func() {
		_, err := repo.StoreFromIngest(ctx, f)
		result <- err
	}()
	require.Eventually(t, func() bool {
		var waiting bool
		err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory' AND query LIKE '%pg_advisory_xact_lock%')`).Scan(&waiting)
		return err == nil && waiting
	}, 5*time.Second, 10*time.Millisecond, "writer must wait for the source authority transaction")
	require.NoError(t, barrier.Commit(ctx))
	select {
	case err := <-result:
		require.ErrorIs(t, err, football.ErrSourceFence)
	case <-ctx.Done():
		t.Fatal(fmt.Errorf("legacy writer did not observe authority commit: %w", ctx.Err()))
	}
}
