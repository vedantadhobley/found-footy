// Decimal numeric header regressions model the retained Seattle/RSL shootout without redistributing its raw summary.
package espn

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// decimalShootoutDocument minimizes the verified 401933555 final-header shape;
// json.RawMessage keeps 2.0/4.0 lexical forms that marshaled float64 would erase.
func decimalShootoutDocument() map[string]any {
	document := nativeDocument("401933555", "9726", "4771")
	header := document["header"].(map[string]any)
	header["league"] = map[string]any{"id": "770", "slug": "usa.1", "name": "MLS"}
	competition := nativeCompetition(document)
	competition["date"] = "2026-11-20T03:00Z"
	competition["status"] = map[string]any{"type": map[string]any{"name": "STATUS_FINAL_PEN", "state": "post", "completed": true}}
	sides := competition["competitors"].([]any)
	home, away := sides[0].(map[string]any), sides[1].(map[string]any)
	home["score"], away["score"] = "1", "1"
	home["shootoutScore"], away["shootoutScore"] = json.RawMessage("2.0"), json.RawMessage("4.0")
	home["winner"], away["winner"] = false, true
	return document
}

// requireDecimalShootout preserves ordinary and shootout score meanings while
// a missing clock stays unknown rather than inventing the ending match minute.
func requireDecimalShootout(t *testing.T, match football.Match) {
	t.Helper()
	if match.Ref.ID != "401933555" || match.Phase != football.PhaseFinished || match.FinalStage != football.FinalStagePenalties ||
		match.Score.Home == nil || *match.Score.Home != 1 || match.Score.Away == nil || *match.Score.Away != 1 ||
		match.Shootout.Home == nil || *match.Shootout.Home != 2 || match.Shootout.Away == nil || *match.Shootout.Away != 4 ||
		match.ReportedWinner != "4771" || match.Clock.Minute != nil || match.Clock.Period != football.PeriodUnknown {
		t.Fatalf("decimal shootout header changed football meaning: %+v", match)
	}
}

// TestHeaderAcceptsIntegralDecimalShootoutScores covers the actual retained
// numeric spellings through the materialized rich-document decoder.
func TestHeaderAcceptsIntegralDecimalShootoutScores(t *testing.T) {
	requireDecimalShootout(t, nativeDecode(t, decimalShootoutDocument()).Observation.Match)
}

// TestScheduleRefreshAcceptsIntegralDecimalShootoutScores covers the same
// rejected production-preparation boundary through the real HTTP adapter.
func TestScheduleRefreshAcceptsIntegralDecimalShootoutScores(t *testing.T) {
	client := newScheduleMock(t, func(w http.ResponseWriter, _ *http.Request) {
		scheduleJSON(t, w, decimalShootoutDocument())
	})
	match, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401933555"})
	if err != nil {
		t.Fatalf("Refresh rejected integral decimal shootout scores: %v", err)
	}
	requireDecimalShootout(t, match)
}

// TestHeaderExactNumericNormalizationAlsoCoversYearPeriodAndOrdinaryScores
// prevents the common number helper's fix from being limited to one score field.
func TestHeaderExactNumericNormalizationAlsoCoversYearPeriodAndOrdinaryScores(t *testing.T) {
	document := nativeDocument("401933535", "12011", "18267")
	document["header"].(map[string]any)["season"] = map[string]any{"year": json.RawMessage("2026.0")}
	competition := nativeCompetition(document)
	competition["status"].(map[string]any)["period"] = json.RawMessage("1.0")
	competition["competitors"].([]any)[0].(map[string]any)["score"] = json.RawMessage("2e0")
	match := nativeDecode(t, document).Observation.Match
	if match.Competition.Season == nil || *match.Competition.Season != 2026 || match.Clock.Period != football.PeriodFirstHalf || match.Score.Home == nil || *match.Score.Home != 2 {
		t.Fatalf("exact numeric normalization failed for other header facts: %+v", match)
	}
}
