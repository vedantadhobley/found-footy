// Source-wide health tests require distinct authority onsets and actual peer evidence rather than one stream's message rate.
package footballhealth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// coverageState supplies a current ready fixture without using network or scheduler state.
func coverageState(t *testing.T, at time.Time, conflict bool) State {
	t.Helper()
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	if conflict {
		s.Causes = []Cause{{Kind: CauseMissing, Since: at, Baseline: cloneMatch(&o.Match), Missing: stableGoal()}}
	}
	return s
}

// sourceRound makes the advanced/error contract explicit in deterministic tests.
func sourceRound(t *testing.T, previous SourceState, at time.Time, coverage []Coverage) SourceState {
	t.Helper()
	for i := range coverage {
		if coverage[i].Ready && coverage[i].AcceptedAt.IsZero() {
			coverage[i].AcceptedAt = coverage[i].State.LastAt
		}
	}
	next, advanced, err := AssessSource(previous, at, coverage)
	require.NoError(t, err)
	require.True(t, advanced)
	require.NoError(t, next.Validate())
	return next
}

// TestSourceCorrelationRequiresDistinctFixturesAndSpacedRounds ignores packet
// floods, preserves generation during repeated restrictions and separates peers.
func TestSourceCorrelationRequiresDistinctFixturesAndSpacedRounds(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	for i := 1; i < 30; i++ {
		next, advanced, err := AssessSource(s, at.Add(time.Duration(i)*time.Second), coverage)
		require.NoError(t, err)
		require.False(t, advanced)
		require.Equal(t, s, next)
	}
	coverage = append(coverage, Coverage{FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at.Add(30*time.Second), true)})
	s = sourceRound(t, s, at.Add(30*time.Second), coverage)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	require.EqualValues(t, 1, s.Generation)
	require.Equal(t, 2, s.Requested)
	require.Equal(t, 2, s.Ready)
	_, _, err := AssessSource(s, at.Add(time.Minute), []Coverage{{FixtureID: 1, Epoch: 1}, {FixtureID: 1, Epoch: 2}})
	require.Error(t, err)
}

// TestSourceRecoveryRequiresFreshWholeCoverage cannot be satisfied by a busy
// healthy fixture while another reader supplies no new accepted evidence.
func TestSourceRecoveryRequiresFreshWholeCoverage(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}, {FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	for i := 1; i <= 3; i++ {
		now := at.Add(time.Duration(i) * 30 * time.Second)
		coverage[0].State = coverageState(t, now, false)
		coverage[0].AcceptedAt = now
		coverage[1].State.LastAt = now
		s = sourceRound(t, s, now, coverage)
		require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	}
	for i := 4; i <= 6; i++ {
		now := at.Add(time.Duration(i) * 30 * time.Second)
		for j := range coverage {
			coverage[j].State = coverageState(t, now, j == 1)
			coverage[j].AcceptedAt = now
			if j == 1 {
				coverage[j].State.Causes[0].Since = at
			}
		}
		s = sourceRound(t, s, now, coverage)
	}
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.EqualValues(t, 2, s.Generation)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, coverage[1].State.Policy(), "old fixture-local causes stay independent of provider recovery")
}

// TestSourceMissingCoverageAndStallsDoNotFabricateRecovery keeps empty/initial
// readers explicit and clock-stall scope local rather than global integrity.
func TestSourceMissingCoverageAndStallsDoNotFabricateRecovery(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}, {FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	for i := 1; i <= 3; i++ {
		s = sourceRound(t, s, at.Add(time.Duration(i)*30*time.Second), []Coverage{{FixtureID: 1, Epoch: 1}})
	}
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	require.Zero(t, s.Ready)
	for i := range coverage {
		coverage[i].State = coverageState(t, at, false)
		coverage[i].State.Causes = []Cause{{Kind: CauseStalled, Since: at, Baseline: cloneMatch(coverage[i].State.Match)}}
	}
	s = sourceRound(t, SourceState{}, at, coverage)
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.Empty(t, s.Recent)
	_, _, err := AssessSource(SourceState{Version: 99}, at, coverage)
	require.Error(t, err)
	require.NoError(t, (SourceState{}).Validate())
}

// TestOldAuthorityCannotCorrelateWithItsSuccessor removes obsolete scope before
// evaluating current coverage, rather than counting one fixture twice.
func TestOldAuthorityCannotCorrelateWithItsSuccessor(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	s := sourceRound(t, SourceState{}, at, []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}})
	s = sourceRound(t, s, at.Add(30*time.Second), []Coverage{{FixtureID: 1, Epoch: 2, Ready: true, State: coverageState(t, at.Add(30*time.Second), true)}})
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.Len(t, s.Recent, 1)
	require.EqualValues(t, 2, s.Recent[0].Epoch)
}
