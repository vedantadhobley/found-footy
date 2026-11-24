// Tests for normalized competition round and priority presentation.
package fixturepresentation

import (
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
)

func TestPresentRound(t *testing.T) {
	cases := []struct {
		raw       string
		wantLabel string
		wantKind  RoundKind
	}{
		{"Regular Season - 5", "Matchweek 5", RoundKindRegularSeason},
		{"regular season-12", "Matchweek 12", RoundKindRegularSeason},
		{" Final ", "Final", RoundKindFinal},
		{"Round of 16", "Round of 16", RoundKindOther},
		{"League Phase", "League Phase", RoundKindOther},
		{"Eastern Conference Playoffs - Round One", "Eastern Conference Playoffs - Round One", RoundKindOther},
		{"", "", RoundKindUnknown},
	}
	for _, tc := range cases {
		got := PresentRound(tc.raw)
		if got.Label != tc.wantLabel || got.Kind != tc.wantKind {
			t.Errorf("PresentRound(%q) = %+v, want label=%q kind=%q", tc.raw, got, tc.wantLabel, tc.wantKind)
		}
	}
}

func TestCompetitionPriorityPreservesCurrentOrder(t *testing.T) {
	if CompetitionPriority(fixture.League{ID: 39}) != 39 || CompetitionPriority(fixture.League{ID: 140}) != 140 {
		t.Fatal("competition priority no longer preserves the current league-id order")
	}
	if CompetitionPriority(fixture.League{ID: 999999, Priority: 40}) != 40 {
		t.Fatal("native competition priority must not depend on its allocated ID")
	}
}
