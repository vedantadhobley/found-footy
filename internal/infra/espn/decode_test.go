// Native decoder regressions use minimized hand-authored sporting examples, never private provider dumps.
package espn

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// nativeDocument supplies synthetic surrounding metadata and explicit source identities.
func nativeDocument(match, home, away string) map[string]any {
	return map[string]any{
		"header": map[string]any{
			"id": match, "league": map[string]any{"id": "775", "slug": "uefa.champions", "name": "UEFA Champions League"},
			"season": map[string]any{"year": 2026},
			"competitions": []any{map[string]any{
				"id": match, "date": "2026-11-04T20:00Z",
				"status": map[string]any{"displayClock": "37'", "period": 1, "displayPeriod": "1st", "type": map[string]any{"name": "STATUS_FIRST_HALF", "state": "in", "completed": false}},
				"competitors": []any{
					map[string]any{"id": home, "homeAway": "home", "score": "0", "winner": false, "team": map[string]any{"id": home, "displayName": "Home"}},
					map[string]any{"id": away, "homeAway": "away", "score": "0", "winner": false, "team": map[string]any{"id": away, "displayName": "Away"}},
				},
			}},
		},
		"keyEvents": []any{},
		"entities": map[string]any{
			"teams":    map[string]any{home: map[string]any{"id": home, "displayName": "Home"}, away: map[string]any{"id": away, "displayName": "Away"}},
			"athletes": map[string]any{}, "plays": map[string]any{},
		},
	}
}

// nativeCompetition exposes the one selected test competition without production graph walking.
func nativeCompetition(document map[string]any) map[string]any {
	return document["header"].(map[string]any)["competitions"].([]any)[0].(map[string]any)
}

// nativePlay preserves explicit source period, type and scoring evidence for one occurrence.
func nativePlay(id, typeID, slug, team, display string, period int, scoring bool) map[string]any {
	return map[string]any{
		"id": id, "type": map[string]any{"id": typeID, "slug": slug},
		"team": map[string]any{"$key": team}, "clock": map[string]any{"displayValue": display},
		"period": map[string]any{"number": period}, "scoringPlay": scoring,
	}
}

// nativeActor adds a typed local athlete reference and its independently reported team association.
func nativeActor(document map[string]any, id, name, team, role string) map[string]any {
	athletes := document["entities"].(map[string]any)["athletes"].(map[string]any)
	athletes[id] = map[string]any{"id": id, "displayName": name, "team": map[string]any{"$key": team}}
	participant := map[string]any{"athlete": map[string]any{"$key": id}}
	if role != "" {
		participant["type"] = role
	}
	return participant
}

// nativeStorePlay separates entity existence from published key-event membership.
func nativeStorePlay(document map[string]any, play map[string]any, listed bool) {
	id := play["id"].(string)
	document["entities"].(map[string]any)["plays"].(map[string]any)[id] = play
	if listed {
		document["keyEvents"] = append(document["keyEvents"].([]any), map[string]any{"$key": id})
	}
}

// nativeBytes serializes a fresh minimized document without reading retained vendor exports.
func nativeBytes(t *testing.T, document map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// nativeDecode requires every successful extraction to satisfy the normalized aggregate contract.
func nativeDecode(t *testing.T, document map[string]any) Result {
	t.Helper()
	result, err := Decode(nativeBytes(t, document))
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if err := result.Observation.Validate(); err != nil {
		t.Fatalf("Decode returned an invalid observation: %v", err)
	}
	return result
}

// nativeOnlyIncident keeps failures focused on unexpected extraction or duplication.
func nativeOnlyIncident(t *testing.T, result Result) football.Incident {
	t.Helper()
	if len(result.Observation.Inventory.Incidents) != 1 {
		t.Fatalf("want one incident, got %+v", result)
	}
	return result.Observation.Inventory.Incidents[0]
}

// nativeHasIssue checks bounded diagnostics without matching arbitrary provider prose.
func nativeHasIssue(result Result, reason Reason, id football.PlayID) bool {
	for _, issue := range result.Issues {
		if issue.Reason == reason && issue.PlayID == id {
			return true
		}
	}
	return false
}

// TestDecodeRetainedOwnGoalSeparatesBeneficiaryAndActor pins Lukeba's two different team associations.
func TestDecodeRetainedOwnGoalSeparatesBeneficiaryAndActor(t *testing.T) {
	document := nativeDocument("401915306", "11420", "382")
	play := nativePlay("54809249", "97", "own-goal", "382", "37'", 1, true)
	play["participants"] = []any{nativeActor(document, "319100", "Castello Lukeba", "11420", "own-goal")}
	nativeStorePlay(document, play, true)
	result := nativeDecode(t, document)
	i := nativeOnlyIncident(t, result)
	if i.Kind != football.KindGoal || i.GoalType != football.GoalOwn || i.TeamID != "382" || i.Actor == nil || i.Actor.ID != "319100" || i.Actor.TeamID != "11420" || !i.HasSearchInputs() {
		t.Fatalf("own-goal attribution collapsed: %+v", i)
	}
	if i.Ref.Match != result.Observation.Match.Ref || i.Ref.PlayID != "54809249" || i.SourceOrder == nil || *i.SourceOrder != 0 {
		t.Fatalf("lost source ownership/order: %+v", i)
	}
}

// TestDecodeRetainedPenaltyMissesDoNotRequireScoringFlag keeps missed and saved attempts searchable.
func TestDecodeRetainedPenaltyMissesDoNotRequireScoringFlag(t *testing.T) {
	for _, tc := range []struct{ name, match, home, away, play, typeID, slug, team, actor, actorName, display string }{
		{"McGinn missed", "401879250", "362", "370", "54591776", "113", "penalty---missed", "362", "162843", "John McGinn", "16'"},
		{"Musa saved", "761928", "186", "185", "54599261", "114", "penalty---saved", "185", "277128", "Petar Musa", "90'+7'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument(tc.match, tc.home, tc.away)
			period := 1
			if tc.name == "Musa saved" {
				period = 2
			}
			play := nativePlay(tc.play, tc.typeID, tc.slug, tc.team, tc.display, period, false)
			play["scoreValue"] = 0
			play["participants"] = []any{nativeActor(document, tc.actor, tc.actorName, tc.team, "shooter")}
			nativeStorePlay(document, play, true)
			i := nativeOnlyIncident(t, nativeDecode(t, document))
			if i.Kind != football.KindMissedPenalty || i.GoalType != football.GoalUnspecified || i.State != football.IncidentConfirmed || i.Scope != football.ScopeMatch || i.Actor == nil || i.Actor.ID != football.PlayerID(tc.actor) || !i.HasSearchInputs() {
				t.Fatalf("false scoring flag erased penalty miss: %+v", i)
			}
		})
	}
}

// TestDecodeRetainedAddedTimeUsesDisplayAndPeriod preserves ordinal minutes while numeric clocks stay capped.
func TestDecodeRetainedAddedTimeUsesDisplayAndPeriod(t *testing.T) {
	for _, tc := range []struct {
		name, id, display              string
		period, seconds, minute, extra int
		wantPeriod                     football.Period
	}{
		{"Miller first half", "54589059", "45'+2'", 1, 2700, 45, 2, football.PeriodFirstHalf},
		{"Musa second half", "54599261", "90'+7'", 2, 5400, 90, 7, football.PeriodSecondHalf},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("761928", "186", "185")
			typeID, slug, team, actor, name, role, scoring := "137", "goal---header", "186", "286804", "Jansen Miller", "scorer", true
			if tc.period == 2 {
				typeID, slug, team, actor, name, role, scoring = "114", "penalty---saved", "185", "277128", "Petar Musa", "shooter", false
			}
			play := nativePlay(tc.id, typeID, slug, team, tc.display, tc.period, scoring)
			play["clock"].(map[string]any)["value"] = tc.seconds
			play["participants"] = []any{nativeActor(document, actor, name, team, role)}
			nativeStorePlay(document, play, true)
			i := nativeOnlyIncident(t, nativeDecode(t, document))
			if i.Clock.Minute == nil || *i.Clock.Minute != tc.minute || i.Clock.Extra == nil || *i.Clock.Extra != tc.extra || i.Clock.Period != tc.wantPeriod || !i.HasClockTarget() {
				t.Fatalf("display clock lost added time/period: %+v", i.Clock)
			}
		})
	}
}

// TestDecodeSyntheticShootoutAttemptsAreExcludedButDismissalsRemainSearchable does not claim native shootout coverage.
func TestDecodeSyntheticShootoutAttemptsAreExcludedButDismissalsRemainSearchable(t *testing.T) {
	for _, tc := range []struct {
		name, typeID, slug, role string
		scoring, searchable      bool
		kind                     football.Kind
	}{
		{"goal", "98", "penalty---scored", "scorer", true, false, football.KindGoal},
		{"miss", "114", "penalty---saved", "shooter", false, false, football.KindMissedPenalty},
		{"dismissal", "93", "red-card", "red-carded", false, true, football.KindDismissal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			competition := nativeCompetition(document)
			competition["status"] = map[string]any{"period": 5, "type": map[string]any{"name": "STATUS_SHOOTOUT", "state": "in", "completed": false}}
			sides := competition["competitors"].([]any)
			sides[0].(map[string]any)["shootoutScore"], sides[1].(map[string]any)["shootoutScore"] = "4", "3"
			play := nativePlay("play", tc.typeID, tc.slug, "home", "", 5, tc.scoring)
			play["shootout"] = true
			play["participants"] = []any{nativeActor(document, "actor", "Named Actor", "home", tc.role)}
			nativeStorePlay(document, play, true)
			result := nativeDecode(t, document)
			i := nativeOnlyIncident(t, result)
			m := result.Observation.Match
			if i.Kind != tc.kind || i.Scope != football.ScopeShootout || i.Clock.Period != football.PeriodShootout || i.HasSearchInputs() != tc.searchable || i.HasClockTarget() {
				t.Fatalf("shootout semantics collapsed: %+v", i)
			}
			if m.Phase != football.PhaseShootout || m.Shootout.Home == nil || *m.Shootout.Home != 4 || m.Shootout.Away == nil || *m.Shootout.Away != 3 || m.Score.Home == nil || *m.Score.Home != 0 {
				t.Fatalf("shootout totals replaced ordinary score: %+v", m)
			}
		})
	}
}

// TestDecodeSyntheticScopeContradictionAndScoringEvidenceStayExplicit prevents unsafe confirmation or completeness.
func TestDecodeSyntheticScopeContradictionAndScoringEvidenceStayExplicit(t *testing.T) {
	for _, tc := range []struct {
		name, typeID, slug, role             string
		period                               int
		flag                                 any
		missingScoring, scoring, provisional bool
		reason                               Reason
	}{
		{"ordinary period with shootout flag", "70", "goal", "scorer", 2, true, false, true, false, ReasonScope},
		{"shootout period with match flag", "70", "goal", "scorer", 5, false, false, true, false, ReasonScope},
		{"goal has no scoring flag", "70", "goal", "scorer", 2, nil, true, false, true, ReasonScoringEvidence},
		{"dismissal has no scoring flag", "93", "red-card", "red-carded", 2, nil, true, false, false, ""},
		{"dismissal conflicts with scoring flag", "93", "red-card", "red-carded", 2, nil, false, true, true, ReasonScoringEvidence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			play := nativePlay("play", tc.typeID, tc.slug, "home", "", tc.period, tc.scoring)
			if tc.flag != nil {
				play["shootout"] = tc.flag
			}
			if tc.missingScoring {
				delete(play, "scoringPlay")
			}
			play["participants"] = []any{nativeActor(document, "actor", "Named Actor", "home", tc.role)}
			nativeStorePlay(document, play, true)
			result := nativeDecode(t, document)
			i := nativeOnlyIncident(t, result)
			if tc.reason != "" && (result.Observation.Inventory.State != football.InventoryPartial || !nativeHasIssue(result, tc.reason, "play") || i.HasSearchInputs()) {
				t.Fatalf("contradictory evidence became absence-safe/searchable: %+v", result)
			}
			if tc.provisional != (i.State == football.IncidentProvisional) {
				t.Fatalf("scoring evidence changed the wrong lifecycle: %+v", i)
			}
			if tc.reason == "" && (i.State != football.IncidentConfirmed || !i.HasSearchInputs()) {
				t.Fatalf("missing non-goal scoring flag blocked search: %+v", i)
			}
		})
	}
}

// TestDecodeMissingIncidentClockKeepsKnownPeriodAndSearchEligibility preserves the unverified-video path.
func TestDecodeMissingIncidentClockKeepsKnownPeriodAndSearchEligibility(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	play := nativePlay("play", "70", "goal", "home", "", 2, true)
	delete(play, "clock")
	play["participants"] = []any{nativeActor(document, "actor", "Named Actor", "home", "scorer")}
	nativeStorePlay(document, play, true)
	i := nativeOnlyIncident(t, nativeDecode(t, document))
	if i.Clock.Minute != nil || i.Clock.Period != football.PeriodSecondHalf || !i.HasSearchInputs() || i.HasClockTarget() {
		t.Fatalf("optional clock tightened discovery eligibility: %+v", i)
	}
}

// TestDecodeInventoryPresenceDistinguishesUnknownFromExplicitEmpty prevents false absence evidence.
func TestDecodeInventoryPresenceDistinguishesUnknownFromExplicitEmpty(t *testing.T) {
	for _, tc := range []struct {
		name   string
		value  any
		want   football.InventoryState
		reason Reason
	}{
		{"missing", nil, football.InventoryUnavailable, ReasonMissingInventory},
		{"null", nil, football.InventoryUnavailable, ReasonNullInventory},
		{"empty", []any{}, football.InventoryComplete, ""},
		{"object", map[string]any{}, football.InventoryPartial, ReasonMalformedInventory},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			document["keyEvents"] = tc.value
			if tc.name == "missing" {
				delete(document, "keyEvents")
			}
			result := nativeDecode(t, document)
			inventory := result.Observation.Inventory
			if inventory.State != tc.want || len(inventory.Incidents) != 0 || (tc.want == football.InventoryComplete && inventory.Incidents == nil) || (tc.want == football.InventoryUnavailable && inventory.Incidents != nil) {
				t.Fatalf("collection availability collapsed: %+v", result)
			}
			if tc.reason != "" && !nativeHasIssue(result, tc.reason, "") {
				t.Fatalf("missing inventory diagnostic %s: %+v", tc.reason, result.Issues)
			}
		})
	}
}

// TestDecodeUnknownPublishedTypeIsPartialButUnpublishedGenericStubIsIgnored limits the interpreted inventory.
func TestDecodeUnknownPublishedTypeIsPartialButUnpublishedGenericStubIsIgnored(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	unknown := nativePlay("unknown", "9999", "future-possibly-tracked-type", "home", "12'", 1, false)
	nativeStorePlay(document, unknown, true)
	result := nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryPartial || !nativeHasIssue(result, ReasonUnsupportedType, "unknown") {
		t.Fatalf("unsupported published event claimed complete coverage: %+v", result)
	}
	document = nativeDocument("match", "home", "away")
	nativeStorePlay(document, map[string]any{"id": "stub", "type": map[string]any{"id": "70", "slug": "goal"}}, false)
	result = nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryComplete || len(result.Observation.Inventory.Incidents) != 0 || len(result.Issues) != 0 {
		t.Fatalf("unpublished generic entity became an incident: %+v", result)
	}
}

// TestDecodeUnresolvedAndMismatchedPlayReferencesKeepCoveragePartial refuses graph guesses and overrides.
func TestDecodeUnresolvedAndMismatchedPlayReferencesKeepCoveragePartial(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reference map[string]any
		target    any
	}{
		{"missing", map[string]any{"$key": "play"}, nil},
		{"different target ID", map[string]any{"$key": "play"}, map[string]any{"id": "other"}},
		{"recursive target", map[string]any{"$key": "play"}, map[string]any{"$key": "play"}},
		{"reference overrides", map[string]any{"$key": "play", "id": "override"}, map[string]any{"id": "play"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			document["keyEvents"] = []any{tc.reference}
			if tc.target != nil {
				document["entities"].(map[string]any)["plays"].(map[string]any)["play"] = tc.target
			}
			result := nativeDecode(t, document)
			if result.Observation.Inventory.State != football.InventoryPartial || len(result.Observation.Inventory.Incidents) != 0 || !nativeHasIssue(result, ReasonReference, "play") {
				t.Fatalf("unsafe reference became complete/usable: %+v", result)
			}
		})
	}
}

// TestDecodeSourceLifecycleKeepsOnePlayAcrossOutsideListMarkers pins retained type IDs 206, 137 and 175.
func TestDecodeSourceLifecycleKeepsOnePlayAcrossOutsideListMarkers(t *testing.T) {
	document := nativeDocument("401884761", "134", "268")
	play := nativePlay("54102429", "206", "temp-goal", "134", "83'", 2, false)
	nativeStorePlay(document, play, false)
	provisional := nativeOnlyIncident(t, nativeDecode(t, document))
	if provisional.State != football.IncidentProvisional || provisional.SourceOrder != nil || provisional.HasSearchInputs() {
		t.Fatalf("outside-list temp goal became confirmed: %+v", provisional)
	}
	play["type"] = map[string]any{"id": "137", "slug": "goal---header"}
	play["scoringPlay"] = true
	play["participants"] = []any{nativeActor(document, "269136", "Ermedin Demirovic", "134", "scorer")}
	document["keyEvents"] = []any{map[string]any{"$key": "54102429"}}
	confirmed := nativeOnlyIncident(t, nativeDecode(t, document))
	change, err := football.CompareIncident(provisional, confirmed)
	if err != nil || !change.LifecycleChanged || change.SemanticChanged || confirmed.Ref != provisional.Ref || confirmed.State != football.IncidentConfirmed || !confirmed.HasSearchInputs() {
		t.Fatalf("confirmation changed occurrence: %+v, %+v, %v", confirmed, change, err)
	}
	// The following withdrawal is synthetic for this occurrence. Todibo's
	// verified deletion is covered independently; Demirovic was confirmed.
	document["keyEvents"] = []any{}
	document["entities"].(map[string]any)["plays"].(map[string]any)["54102429"] = map[string]any{"id": "54102429", "type": map[string]any{"id": "175", "slug": "deleted-after-review"}}
	withdrawn := nativeOnlyIncident(t, nativeDecode(t, document))
	if withdrawn.Ref != provisional.Ref || withdrawn.State != football.IncidentWithdrawn || withdrawn.SourceOrder != nil || withdrawn.HasSearchInputs() {
		t.Fatalf("outside-list withdrawal lost identity or became searchable: %+v", withdrawn)
	}
}

// TestDecodeParticipantRolesNeverComeFromArrayOrder distinguishes explicit roles from untyped names.
func TestDecodeParticipantRolesNeverComeFromArrayOrder(t *testing.T) {
	for _, typed := range []bool{true, false} {
		t.Run(map[bool]string{true: "explicit roles reversed", false: "untyped names"}[typed], func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			play := nativePlay("play", "70", "goal", "home", "12'", 1, true)
			assistRole, scorerRole := "", ""
			if typed {
				assistRole, scorerRole = "assister", "scorer"
			}
			play["participants"] = []any{nativeActor(document, "assist", "Assisting Player", "home", assistRole), nativeActor(document, "scorer", "Scoring Player", "home", scorerRole)}
			nativeStorePlay(document, play, true)
			i := nativeOnlyIncident(t, nativeDecode(t, document))
			if typed {
				if i.Actor == nil || i.Actor.ID != "scorer" || i.Assist == nil || i.Assist.ID != "assist" || !i.HasSearchInputs() {
					t.Fatalf("array order beat explicit roles: %+v", i)
				}
			} else if i.Actor != nil || i.Assist != nil || i.HasSearchInputs() {
				t.Fatalf("untyped array order invented attribution: %+v", i)
			}
		})
	}
}

// TestDecodeHeaderUsesExplicitSidesAndMinutePrecisionKickoff keeps source IDs distinct from display order.
func TestDecodeHeaderUsesExplicitSidesAndMinutePrecisionKickoff(t *testing.T) {
	document := nativeDocument("401915306", "11420", "382")
	competition := nativeCompetition(document)
	sides := competition["competitors"].([]any)
	sides[1].(map[string]any)["score"], sides[1].(map[string]any)["winner"] = "2", true
	competition["competitors"] = []any{sides[1], sides[0]}
	competition["status"] = map[string]any{"type": map[string]any{"name": "STATUS_FULL_TIME", "state": "post", "completed": true}}
	m := nativeDecode(t, document).Observation.Match
	if m.Ref != (football.MatchRef{Source: football.SourceESPN, ID: "401915306"}) || m.Home.ID != "11420" || m.Away.ID != "382" || m.Score.Home == nil || *m.Score.Home != 0 || m.Score.Away == nil || *m.Score.Away != 2 || m.ReportedWinner != "382" {
		t.Fatalf("header identity depended on source order: %+v", m)
	}
	if !m.Kickoff.Equal(time.Date(2026, time.November, 4, 20, 0, 0, 0, time.UTC)) || m.Competition.ID != "775" || m.Competition.Slug != "uefa.champions" || m.Competition.Season == nil || *m.Competition.Season != 2026 {
		t.Fatalf("lost source competition/kickoff facts: %+v", m)
	}
	if m.Phase != football.PhaseFinished || m.Clock.Minute != nil || m.Clock.Period != football.PeriodUnknown || m.Shootout.Home != nil || m.Shootout.Away != nil {
		t.Fatalf("optional header facts were invented: %+v", m)
	}
}

// TestDecodeHeaderScoreUnknownIsNotZero keeps missing/null scores and an unreported live winner distinct.
func TestDecodeHeaderScoreUnknownIsNotZero(t *testing.T) {
	for _, mode := range []string{"missing", "null", "zero"} {
		t.Run(mode, func(t *testing.T) {
			document := nativeDocument("match", "home", "away")
			sides := nativeCompetition(document)["competitors"].([]any)
			home := sides[0].(map[string]any)
			switch mode {
			case "missing":
				delete(home, "score")
			case "null":
				home["score"] = nil
			}
			sides[1].(map[string]any)["score"] = "1"
			m := nativeDecode(t, document).Observation.Match
			if (mode == "zero" && (m.Score.Home == nil || *m.Score.Home != 0)) || (mode != "zero" && m.Score.Home != nil) || m.Score.Away == nil || *m.Score.Away != 1 || m.ReportedWinner != "" {
				t.Fatalf("unknown score or false live winner collapsed: %+v", m)
			}
		})
	}
}

// TestDecodeRejectsDuplicateJSONAndTrailingDocuments refuses ambiguous objects before semantic extraction.
func TestDecodeRejectsDuplicateJSONAndTrailingDocuments(t *testing.T) {
	data := nativeBytes(t, nativeDocument("match", "home", "away"))
	for _, candidate := range [][]byte{
		bytes.Replace(data, []byte(`"header":`), []byte(`"header":null,"header":`), 1),
		bytes.Replace(data, []byte(`"score":"0"`), []byte(`"score":"0","score":"1"`), 1),
		append(append([]byte{}, data...), []byte(` {}`)...),
	} {
		if _, err := Decode(candidate); !errors.Is(err, ErrInvalidDocument) {
			t.Fatalf("ambiguous JSON accepted: %v", err)
		}
	}
}

// TestDecodeForeignReferencesNeverBecomeFetchesOrRawDiagnostics rejects URLs at typed local edges.
func TestDecodeForeignReferencesNeverBecomeFetchesOrRawDiagnostics(t *testing.T) {
	const foreignURL = "https://foreign.invalid/private-source-value"
	document := nativeDocument("match", "home", "away")
	document["keyEvents"] = []any{map[string]any{"$ref": foreignURL}}
	result := nativeDecode(t, document)
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if result.Observation.Inventory.State != football.InventoryPartial || len(result.Observation.Inventory.Incidents) != 0 || !nativeHasIssue(result, ReasonReference, "") || strings.Contains(string(encoded), foreignURL) {
		t.Fatalf("remote reference became usable or leaked: %+v", result)
	}
	document = nativeDocument("match", "home", "away")
	nativeCompetition(document)["competitors"].([]any)[0].(map[string]any)["team"] = map[string]any{"$ref": foreignURL}
	if _, err := Decode(nativeBytes(t, document)); !errors.Is(err, ErrInvalidDocument) || strings.Contains(err.Error(), foreignURL) {
		t.Fatalf("remote header reference accepted or leaked: %v", err)
	}
	document = nativeDocument("match", "home", "away")
	document["keyEvents"] = []any{map[string]any{"$key": foreignURL}}
	result = nativeDecode(t, document)
	encoded, err = json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if result.Observation.Inventory.State != football.InventoryPartial || strings.Contains(string(encoded), foreignURL) || !nativeHasIssue(result, ReasonReference, "") {
		t.Fatal("URL-shaped local reference leaked into diagnostics")
	}
}

// TestDecodeIsRepeatableAndDoesNotMutateInput protects the pure decoder's immutable boundary.
func TestDecodeIsRepeatableAndDoesNotMutateInput(t *testing.T) {
	input := nativeBytes(t, nativeDocument("match", "home", "away"))
	original := append([]byte{}, input...)
	first, err := Decode(input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Decode(input)
	if err != nil || !reflect.DeepEqual(first, second) || !bytes.Equal(input, original) {
		t.Fatalf("pure decode changed facts/input: %v", err)
	}
}
