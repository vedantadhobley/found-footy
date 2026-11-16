// Header result tests retain explicit final names while missing or contradictory clocks stay unknown.
package espn

import (
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestHeaderFinalStageDoesNotRequireClockPeriod covers actual period-less rich
// terminal shapes and synthetic extra-time/penalty variants without guessing.
func TestHeaderFinalStageDoesNotRequireClockPeriod(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stage football.FinalStage
	}{
		{"STATUS_FULL_TIME", football.FinalStageRegulation},
		{"STATUS_FINAL_AET", football.FinalStageExtraTime},
		{"STATUS_FINAL_PEN", football.FinalStagePenalties},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, period := range []any{nil, 0} {
				document := nativeDocument("match", "home", "away")
				status := map[string]any{"type": map[string]any{"name": tc.name}}
				if period != nil {
					status["period"] = period
				}
				nativeCompetition(document)["status"] = status
				m := nativeDecode(t, document).Observation.Match
				if m.Phase != football.PhaseFinished || m.FinalStage != tc.stage || m.Clock.Period != football.PeriodUnknown || m.Clock.Minute != nil {
					t.Fatalf("final stage borrowed clock metadata: %+v", m)
				}
			}
		})
	}
}

// TestHeaderContradictedFinalPeriodCannotOverrideResult keeps strong explicit
// result names while degrading conflicting optional clock-period evidence.
func TestHeaderContradictedFinalPeriodCannotOverrideResult(t *testing.T) {
	for _, tc := range []struct {
		name   string
		period int
		stage  football.FinalStage
	}{
		{"STATUS_FULL_TIME", 5, football.FinalStageRegulation},
		{"STATUS_FINAL_AET", 2, football.FinalStageExtraTime},
		{"STATUS_FINAL_PEN", 4, football.FinalStagePenalties},
	} {
		document := nativeDocument("match", "home", "away")
		nativeCompetition(document)["status"] = map[string]any{"period": tc.period, "type": map[string]any{"name": tc.name}}
		result := nativeDecode(t, document)
		if result.Observation.Match.FinalStage != tc.stage || result.Observation.Match.Clock.Period != football.PeriodUnknown || !nativeHasIssue(result, ReasonClock, "") {
			t.Fatalf("contradictory final period escaped: %+v", result)
		}
	}
}

// TestHeaderFlagsDoNotInventFinalStage rejects generic completed/state hints
// and shootout totals as substitutes for a supported explicit status name.
func TestHeaderFlagsDoNotInventFinalStage(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	competition := nativeCompetition(document)
	competition["status"] = map[string]any{"period": 5, "type": map[string]any{"name": "STATUS_FUTURE_FINAL", "state": "post", "completed": true}}
	for _, raw := range competition["competitors"].([]any) {
		raw.(map[string]any)["shootoutScore"] = 4
	}
	result := nativeDecode(t, document)
	if result.Observation.Match.Phase != football.PhaseUnknown || result.Observation.Match.FinalStage != football.FinalStageUnknown || !nativeHasIssue(result, ReasonPhase, "") {
		t.Fatal("generic final flags invented supported result meaning")
	}
}
