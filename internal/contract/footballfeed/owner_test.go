// Owner identity tests keep queue and source-epoch routing deterministic across workers.
package footballfeed

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestOwnerRouting excludes mutable source routes from the durable workflow ID.
func TestOwnerRouting(t *testing.T) {
	authority := football.SourceAuthority{FixtureBinding: football.FixtureBinding{FixtureID: 123}, Epoch: 4}
	require.Equal(t, "football-feed-123-4", FeedWorkflowID(authority))
	require.Equal(t, "base-espn-reader", ReaderTaskQueue("base"))
	authority.Epoch++
	require.NotEqual(t, "football-feed-123-4", FeedWorkflowID(authority))
}
