// Durable vendor-binding tests protect retained paid results from configuration and owner changes.
package pg_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestTwitterLiveProviderBindingSurvivesReceiptsAndOwnership keeps old and new paid work on its exact vendor.
func TestTwitterLiveProviderBindingSurvivesReceiptsAndOwnership(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	for _, provider := range []discoverycontract.TwitterProvider{"", discoverycontract.TwitterProviderSocialData} {
		name := string(provider.Effective())
		t.Run(name, func(t *testing.T) {
			checklist := workflowID + "-" + name
			_, err := pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
				SELECT event_id,workflow_type,$3,metadata FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`,
				eventID, workflowID, checklist)
			require.NoError(t, err)
			initial := initial.Clone()
			initial.Policy.Provider = provider
			pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, checklist, &initial.Policy)
			require.NoError(t, err)
			require.Equal(t, initial.Policy, *pinned)
			other := discoverycontract.TwitterProviderSocialData
			if provider == other {
				other = discoverycontract.TwitterProviderIO
			}
			changed := initial.Clone()
			changed.Policy.Provider = other
			pinned, err = pool.ResolveTwitterLivePolicy(ctx, eventID, checklist, &changed.Policy)
			require.NoError(t, err)
			require.Equal(t, provider, pinned.Provider, "future configuration cannot replace a pinned vendor")
			_, err = pool.StartTwitterLiveSearch(ctx, eventID, checklist, "run-1", changed)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
			state, err := pool.StartTwitterLiveSearch(ctx, eventID, checklist, "run-1", initial)
			require.NoError(t, err)
			_, err = pool.StartTwitterLiveSearch(ctx, eventID, checklist, "run-1", changed)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "same-owner retries cannot bypass the vendor binding")

			mutation := state.Clone()
			mutation.Policy.Provider = other
			mutation.Revision++
			_, err = pool.SaveTwitterLiveSearch(ctx, eventID, checklist, "run-1", state.Revision, mutation)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
			mutation = state.Clone()
			mutation.Policy.Provider = other
			_, err = mutation.Prepare(state.StartedAt)
			require.NoError(t, err)
			require.NoError(t, mutation.Reserve(state.StartedAt))
			mutation.Revision++
			_, err = pool.ReserveTwitterLivePage(ctx, eventID, checklist, "run-1", state.Revision, mutation)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "the same account fingerprint does not permit another vendor")

			reserved := state.Clone()
			_, err = reserved.Prepare(state.StartedAt)
			require.NoError(t, err)
			require.NoError(t, reserved.Reserve(state.StartedAt))
			reserved.Revision++
			reserved, err = pool.ReserveTwitterLivePage(ctx, eventID, checklist, "run-1", state.Revision, reserved)
			require.NoError(t, err)
			page := reserved.Clone()
			page.RequestInFlight = false
			page.Revision++
			page.Receipt = &discoverycontract.TwitterLivePageReceipt{
				WindowOrdinal: page.ActiveOrdinal, RawReturnedCount: 1, BoundsValid: true,
				Witnesses: []discoverycontract.TwitterLiveTweetWitness{{ID: "1234567890123456789", CreatedAt: page.ActiveWindow().Upper.Add(-time.Second)}},
				Page: discoverycontract.TwitterAPIPageReceipt{TweetsParsed: 1, HasNextPage: true,
					NextCursor: "vendor-owned-next-page", ReceivedAt: time.Now().UTC()},
			}
			page, err = pool.SaveTwitterLiveSearch(ctx, eventID, checklist, "run-1", reserved.Revision, page)
			require.NoError(t, err)
			claim := initial.Clone()
			claim.OwnerRunID, claim.Revision = page.OwnerRunID, page.Revision
			claim.Policy.Provider = other
			_, err = pool.StartTwitterLiveSearch(ctx, eventID, checklist, "run-2", claim)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "a takeover cannot move a paid receipt to another vendor")
			claim.Policy.Provider = provider
			if provider == "" {
				claim.Policy.Provider = discoverycontract.TwitterProviderIO
			}
			recovered, err := pool.StartTwitterLiveSearch(ctx, eventID, checklist, "run-2", claim)
			require.NoError(t, err)
			require.Equal(t, provider, recovered.Policy.Provider, "explicit IO input must not rewrite the omitted legacy binding")
			require.Equal(t, page.Receipt, recovered.Receipt)
			require.Equal(t, 1, recovered.RequestsMade)
			require.Zero(t, recovered.UnavailableAttempts)
			ack := recovered.Clone()
			require.NoError(t, ack.Acknowledge(time.Now().UTC()))
			ack.Revision++
			ack, err = pool.SaveTwitterLiveSearch(ctx, eventID, checklist, "run-2", recovered.Revision, ack)
			require.NoError(t, err)
			require.Equal(t, "vendor-owned-next-page", ack.ActiveWindow().Cursor)
			loaded, err := pool.LoadTwitterLiveSearch(ctx, eventID, checklist)
			require.NoError(t, err)
			require.Equal(t, ack, *loaded)
			raw, err := json.Marshal(loaded)
			require.NoError(t, err)
			if provider == "" {
				require.NotContains(t, string(raw), `"provider"`)
			} else {
				require.Contains(t, string(raw), `"provider":"socialdata"`)
			}
		})
	}
}

// TestTwitterLiveProviderPolicyCopiesMustAgree rejects inconsistent durable binding before reads, claims or writes.
func TestTwitterLiveProviderPolicyCopiesMustAgree(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	_, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	for _, path := range [][]string{{"twitter_live_policy"}, {"sources", "twitterapi", "policy"}} {
		changed := initial.Policy.Clone()
		changed.Provider = discoverycontract.TwitterProviderSocialData
		encoded, err := json.Marshal(changed)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(metadata,$3::text[],$4::jsonb)
			WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID, path, encoded)
		require.NoError(t, err)
		_, err = pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		_, err = pool.LoadTwitterLiveSearch(ctx, eventID, workflowID)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		_, err = pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		next := state.Clone()
		next.Revision++
		_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		next = state.Clone()
		_, err = next.Prepare(state.StartedAt)
		require.NoError(t, err)
		require.NoError(t, next.Reserve(state.StartedAt))
		next.Revision++
		_, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", state.Revision, next)
		require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		encoded, err = json.Marshal(initial.Policy)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(metadata,$3::text[],$4::jsonb)
			WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID, path, encoded)
		require.NoError(t, err)
		loaded, err := pool.LoadTwitterLiveSearch(ctx, eventID, workflowID)
		require.NoError(t, err)
		require.Equal(t, state, *loaded)
	}
}
