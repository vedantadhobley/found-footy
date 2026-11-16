// Route regressions ensure old owners drain before claims or canonical writes while retaining cleanup work.
package footballfeed

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// feedManagementFake supplies current routing independently of the owner's pinned input.
type feedManagementFake struct {
	target *football.FeedTarget
	err    error
	calls  int
}

// CurrentFixtureFeed returns eligibility without changing authority or recovery state.
func (f *feedManagementFake) CurrentFixtureFeed(context.Context, football.SourceAuthority) (*football.FeedTarget, error) {
	f.calls++
	return f.target, f.err
}

// TestReaderStopsBeforeClaimWhenRouteRetires prevents a stale workflow opening another socket.
func TestReaderStopsBeforeClaimWhenRouteRetires(t *testing.T) {
	for _, scenario := range []string{"inactive", "rerouted", "obsolete authority", "database error"} {
		t.Run(scenario, func(t *testing.T) {
			a, in, store, _ := readerFixture()
			manager := &feedManagementFake{target: &football.FeedTarget{Authority: in.Authority, League: in.League}}
			switch scenario {
			case "inactive":
				manager.target = nil
			case "rerouted":
				manager.target.League = "eng.2"
			case "obsolete authority":
				manager.target.Authority.Epoch++
			case "database error":
				manager.err = errors.New("storage unavailable")
			}
			a.Management = manager
			out, err := executeReader(t, a, in, feedcontract.FeedWorkflowID(in.Authority), nil)
			if manager.err != nil {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.True(t, out.Stop)
			}
			require.Equal(t, 1, manager.calls)
			require.Zero(t, store.claims)
			require.Zero(t, store.releases)
			require.Zero(t, a.Reader.(*fakeFootballReader).calls)
		})
	}
}

// TestReaderRechecksRouteAfterClaim closes the precheck-to-claim race without opening an obsolete topic.
func TestReaderRechecksRouteAfterClaim(t *testing.T) {
	a, in, store, _ := readerFixture()
	manager := &feedManagementFake{target: &football.FeedTarget{Authority: in.Authority, League: in.League}}
	a.Management = manager
	store.onClaim = func() { manager.target.League = "eng.2" }
	out, err := executeReader(t, a, in, feedcontract.FeedWorkflowID(in.Authority), nil)
	require.NoError(t, err)
	require.True(t, out.Stop)
	require.Equal(t, 2, manager.calls)
	require.Equal(t, 1, store.claims)
	require.Equal(t, 1, store.releases, "stopped admission releases only its claimed fence")
	require.True(t, store.cleanupHealthy)
	require.Zero(t, a.Reader.(*fakeFootballReader).calls)
}

// TestReconcileStopsStaleRouteBeforeWrite retains teardown but never trusts an old route's ready snapshot.
func TestReconcileStopsStaleRouteBeforeWrite(t *testing.T) {
	for _, scenario := range []string{"inactive", "rerouted", "database error", "current"} {
		t.Run(scenario, func(t *testing.T) {
			a, sources, authority, session := nativeActivityFixture()
			authority.Match.ID = "401905188"
			sources.state.Fence.Authority = authority
			sources.cleanup = []uuid.UUID{uuid.New()}
			manager := &feedManagementFake{target: &football.FeedTarget{Authority: authority, League: "eng.1"}}
			switch scenario {
			case "inactive":
				manager.target = nil
			case "rerouted":
				manager.target.League = "eng.2"
			case "database error":
				manager.err = errors.New("storage unavailable")
			}
			a.Management = manager
			out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session, League: "eng.1"})
			switch scenario {
			case "database error":
				require.ErrorIs(t, err, manager.err)
				require.Zero(t, sources.reconcileCalls)
			case "current":
				require.NoError(t, err)
				require.Equal(t, 1, sources.reconcileCalls)
			default:
				require.NoError(t, err)
				require.True(t, out.Stop)
				require.Equal(t, sources.cleanup, out.CleanupEventIDs)
				require.Zero(t, sources.reconcileCalls)
			}
		})
	}
}
