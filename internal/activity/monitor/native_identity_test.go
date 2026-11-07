// Native identity regressions keep source-bound and unclocked rows out of legacy player/clock matching.
package monitor

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
)

// TestLegacyMatcherRejectsNativeAndUnclockedHistory fails before parsing a native row as a legacy sequence.
func TestLegacyMatcherRejectsNativeAndUnclockedHistory(t *testing.T) {
	for _, stored := range []*event.Event{
		{Native: &event.SourceBinding{OccurrenceID: uuid.New(), Generation: 1}, Minute: pi(30)},
		{NaturalKey: "40_111_goal_1", Minute: nil},
	} {
		_, err := assignEventSequences(nil, []*event.Event{stored}, nil)
		require.Error(t, err)
		require.Contains(t, err.Error(), "cannot enter the legacy matcher")
	}
}
