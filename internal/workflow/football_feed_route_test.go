// Owner route tests preserve pinned routing across reader and reconciliation activities.
package workflow

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
)

// TestFootballOwnerPassesPinnedRouteToReconciliation lets a retired route drain without changing its epoch.
func TestFootballOwnerPassesPinnedRouteToReconciliation(t *testing.T) {
	env, in := footballOwnerTestEnv(t)
	env.OnActivity("ReadFootballFeed", mock.Anything, mock.Anything).
		Return(feedactivity.ReadFootballFeedOutput{}, nil).After(time.Hour)
	env.OnActivity("ReconcileFootballFeed", mock.Anything, mock.Anything).
		Return(func(_ context.Context, input feedactivity.ReconcileFootballFeedInput) (feedactivity.ReconcileFootballFeedOutput, error) {
			require.Equal(t, in.League, input.League)
			require.Equal(t, in.Authority, input.Authority)
			return feedactivity.ReconcileFootballFeedOutput{Stop: true}, nil
		}).Once()
	env.ExecuteWorkflow(FootballFeedWorkflow, in)
	require.NoError(t, env.GetWorkflowError())
	var output FootballFeedWorkflowOutput
	require.NoError(t, env.GetWorkflowResult(&output))
	require.True(t, output.Stopped)
	require.False(t, output.AccessRefused)
}
