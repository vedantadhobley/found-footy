// Decoder boundary tests keep malformed documents and resource limits from becoming false empty inventories.
package espn

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestDecodeRejectsInvalidDocumentBoundaries exercises limits before semantic extraction.
func TestDecodeRejectsInvalidDocumentBoundaries(t *testing.T) {
	for _, raw := range [][]byte{
		nil, []byte(`null`), []byte(`[]`), []byte(`1`), []byte(`{"header":`),
		bytes.Repeat([]byte(" "), maxDocumentBytes+1),
		[]byte(strings.Repeat("[", 66) + "0" + strings.Repeat("]", 66)),
		{'"', 0xff, '"'},
	} {
		if _, err := Decode(raw); !errors.Is(err, ErrInvalidDocument) {
			t.Fatalf("invalid document accepted: %v", err)
		}
	}
}

// TestDecodeInventoryAndIssueLimits cannot turn truncated coverage into complete empty evidence.
func TestDecodeInventoryAndIssueLimits(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	rows := make([]any, maxInventoryItems+1)
	for index := range rows {
		rows[index] = map[string]any{"$key": "missing"}
	}
	document["keyEvents"] = rows
	result := nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryPartial || len(result.Observation.Inventory.Incidents) != 0 || !nativeHasIssue(result, ReasonInventoryLimit, "") {
		t.Fatal("oversized inventory claimed complete coverage")
	}
	document["keyEvents"] = rows[:maxIssues+1]
	result = nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryPartial || len(result.Issues) != maxIssues || !result.IssuesTruncated {
		t.Fatal("issue bound lost incomplete coverage or overflow indication")
	}
}

// TestDecodeDuplicatePlayCannotCreateDuplicateOccurrence retains ambiguity without double counting.
func TestDecodeDuplicatePlayCannotCreateDuplicateOccurrence(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	play := nativePlay("play", "70", "goal", "home", "12'", 1, true)
	nativeStorePlay(document, play, true)
	document["keyEvents"] = append(document["keyEvents"].([]any), map[string]any{"$key": "play"})
	result := nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryPartial || len(result.Observation.Inventory.Incidents) != 1 || !nativeHasIssue(result, ReasonDuplicatePlay, "play") {
		t.Fatal("duplicate play counted twice or claimed complete coverage")
	}
}

// TestDecodeMissingInventoryWithExplicitWithdrawalIsPartial preserves a lifecycle fact without inventing collection readiness.
func TestDecodeMissingInventoryWithExplicitWithdrawalIsPartial(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	delete(document, "keyEvents")
	nativeStorePlay(document, map[string]any{"id": "play", "type": map[string]any{"id": "175", "slug": "deleted-after-review"}}, false)
	result := nativeDecode(t, document)
	if result.Observation.Inventory.State != football.InventoryPartial || nativeOnlyIncident(t, result).State != football.IncidentWithdrawn {
		t.Fatal("explicit withdrawal erased inventory uncertainty")
	}
}

// TestDecodeRejectsAmbiguousRequiredHeaderFacts forbids guessed sides, winners and match identity.
func TestDecodeRejectsAmbiguousRequiredHeaderFacts(t *testing.T) {
	for _, mutate := range []func(map[string]any){
		func(d map[string]any) { nativeCompetition(d)["id"] = "different" },
		func(d map[string]any) {
			h := d["header"].(map[string]any)
			h["competitions"] = []any{nativeCompetition(d), nativeCompetition(d)}
		},
		func(d map[string]any) {
			nativeCompetition(d)["competitors"].([]any)[1].(map[string]any)["homeAway"] = "home"
		},
		func(d map[string]any) {
			nativeCompetition(d)["competitors"].([]any)[0].(map[string]any)["score"] = "invalid"
		},
		func(d map[string]any) {
			for _, c := range nativeCompetition(d)["competitors"].([]any) {
				c.(map[string]any)["winner"] = true
			}
		},
	} {
		document := nativeDocument("match", "home", "away")
		mutate(document)
		if _, err := Decode(nativeBytes(t, document)); !errors.Is(err, ErrInvalidDocument) {
			t.Fatalf("ambiguous header accepted: %v", err)
		}
	}
}

// TestDecodeUnknownPhaseDoesNotBorrowCompletionOrClockEvidence keeps unknown source statuses explicit.
func TestDecodeUnknownPhaseDoesNotBorrowCompletionOrClockEvidence(t *testing.T) {
	document := nativeDocument("match", "home", "away")
	nativeCompetition(document)["status"] = map[string]any{"displayClock": "90'", "type": map[string]any{"name": "STATUS_FUTURE", "completed": true, "state": "post"}}
	m := nativeDecode(t, document)
	if m.Observation.Match.Phase != football.PhaseUnknown || m.Observation.Match.Clock.Period != football.PeriodUnknown || !nativeHasIssue(m, ReasonPhase, "") {
		t.Fatal("unknown phase inferred from completion or minute")
	}
}

// TestDecodeRetainedDismissalAndReviewEvidence pins verified Elliott and Todibo source facts independently.
func TestDecodeRetainedDismissalAndReviewEvidence(t *testing.T) {
	elliott := nativeDocument("401882827", "94", "102")
	card := nativePlay("54196979", "93", "red-card", "94", "89'", 2, false)
	card["text"] = "Second yellow card to Harvey Elliott (Valencia)."
	card["participants"] = []any{nativeActor(elliott, "280806", "Harvey Elliott", "94", "red-carded")}
	nativeStorePlay(elliott, card, true)
	i := nativeOnlyIncident(t, nativeDecode(t, elliott))
	if i.Kind != football.KindDismissal || i.DismissalType != football.DismissalSecondYellow || !i.HasSearchInputs() {
		t.Fatal("explicit second yellow lost in native extraction")
	}
	todibo := nativeDocument("401876427", "175", "6851")
	nativeStorePlay(todibo, map[string]any{"id": "54205828", "type": map[string]any{"id": "175", "slug": "deleted-after-review"}}, false)
	i = nativeOnlyIncident(t, nativeDecode(t, todibo))
	if i.Ref.PlayID != "54205828" || i.State != football.IncidentWithdrawn || i.Actor != nil || i.HasSearchInputs() {
		t.Fatal("sparse review deletion lost occurrence or invented actor")
	}
}
