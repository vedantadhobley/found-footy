// Native construction bounds overdue never-started fixtures without delaying genuine live matches.
package fixture

import (
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestNativeFactoryBoundsOverdueKickoff does not inherit the legacy unbounded past-kickoff predicate.
func TestNativeFactoryBoundsOverdueKickoff(t *testing.T) {
	for _, phase := range []football.Phase{football.PhaseScheduled, football.PhasePostponed, football.PhasePlaying} {
		match := nativeFixtureMatch()
		match.Phase = phase
		at := match.Kickoff.Add(7 * time.Hour)
		f, err := FromFootballMatch(1700000, match, 100, 101, 200, 45, at, 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		want := StateStaging
		if phase == football.PhasePlaying {
			want = StateActive
		}
		if f.State != want {
			t.Fatalf("phase %s: got %s, want %s", phase, f.State, want)
		}
	}
}
