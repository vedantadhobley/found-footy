// Actor regressions use synthetic local entities to preserve attribution uncertainty and verified notice forms.
package espn

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// actorTestDecoder provides explicit identities without match-side assumptions.
func actorTestDecoder() *decoder {
	return &decoder{entities: map[string]map[string]json.RawMessage{
		"athletes": {
			"actor":  json.RawMessage(`{"id":"actor","displayName":"First Player","team":{"$key":"foreign"}}`),
			"other":  json.RawMessage(`{"id":"other","displayName":"Other Player"}`),
			"assist": json.RawMessage(`{"id":"assist","displayName":"Assist Player"}`),
		},
		"teams": {"foreign": json.RawMessage(`{"id":"foreign","displayName":"Another Club"}`)},
	}}
}

// actorTestPlay requires a valid test object without invoking header decoding.
func actorTestPlay(t *testing.T, raw string) object {
	t.Helper()
	play, err := asObject(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return play
}

// TestDecodeActorsUsesOnlyExplicitNativeRoles checks every supported actor role
// and confines optional assists to goals, independently of participant order.
func TestDecodeActorsUsesOnlyExplicitNativeRoles(t *testing.T) {
	for _, role := range []string{"scorer", "own-goal", "shooter", "red-carded"} {
		t.Run(role, func(t *testing.T) {
			d := actorTestDecoder()
			raw, _ := json.Marshal(map[string]any{"participants": []any{
				map[string]any{"type": "assister", "athlete": map[string]string{"$key": "assist"}},
				map[string]any{"type": role, "athlete": map[string]string{"$key": "actor"}},
			}})
			actor, assist := d.decodeActors(actorTestPlay(t, string(raw)), role, "play")
			wantActor := &football.Actor{ID: "actor", Name: "First Player", TeamID: "foreign"}
			if !reflect.DeepEqual(actor, wantActor) || d.partial || len(d.result.Issues) != 0 {
				t.Fatalf("explicit actor lost or affiliation replaced: %+v %+v", actor, d.result)
			}
			if role == "scorer" || role == "own-goal" {
				if !reflect.DeepEqual(assist, &football.Actor{ID: "assist", Name: "Assist Player"}) {
					t.Fatalf("explicit assist lost: %+v", assist)
				}
			} else if assist != nil {
				t.Fatalf("assist leaked into non-goal event: %+v", assist)
			}
		})
	}
}

// TestDecodeActorsPreservesAbsentAndSparseEvidence separates missing actor
// identity from malformed fields and retains usable inline name-only data.
func TestDecodeActorsPreservesAbsentAndSparseEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      *football.Actor
	}{
		{"missing collection", `{"text":"First Player scored"}`, nil},
		{"empty collection", `{"participants":[]}`, nil},
		{"name only", `{"participants":[{"type":"scorer","athlete":{"displayName":" Name Only "}}]}`, &football.Actor{Name: "Name Only"}},
		{"ID only", `{"participants":[{"type":"scorer","athlete":{"id":"known"}}]}`, &football.Actor{ID: "known"}},
		{"null name", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":null}}]}`, &football.Actor{ID: "known"}},
		{"unknown affiliation", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Known","team":null}}]}`, &football.Actor{ID: "known", Name: "Known"}},
		{"inline affiliation", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Known","team":{"id":"unrelated"}}}]}`, &football.Actor{ID: "known", Name: "Known", TeamID: "unrelated"}},
		{"identical duplicate", `{"participants":[{"type":"scorer","athlete":{"$key":"actor"}},{"type":"scorer","athlete":{"$key":"actor"}}]}`, &football.Actor{ID: "actor", Name: "First Player", TeamID: "foreign"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := actorTestDecoder()
			actor, assist := d.decodeActors(actorTestPlay(t, tc.raw), "scorer", "play")
			if !reflect.DeepEqual(actor, tc.want) || assist != nil || d.partial || len(d.result.Issues) != 0 {
				t.Fatalf("sparse attribution changed: actor=%+v assist=%+v partial=%v issues=%+v", actor, assist, d.partial, d.result.Issues)
			}
		})
	}
}

// TestDecodeActorsRejectsMalformedOrAmbiguousEvidence never chooses an actor
// from prose, ordering, a broken reference or competing explicit identities.
func TestDecodeActorsRejectsMalformedOrAmbiguousEvidence(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"null collection", `{"participants":null}`},
		{"object collection", `{"participants":{}}`},
		{"scalar collection", `{"participants":"actor"}`},
		{"null participant", `{"participants":[null]}`},
		{"scalar participant", `{"participants":["actor"]}`},
		{"untyped participant", `{"participants":[{"description":"Goal","athlete":{"$key":"actor"}}]}`},
		{"role-only participant", `{"participants":[{"role":"scorer","athlete":{"$key":"actor"}}]}`},
		{"numeric role", `{"participants":[{"type":123,"athlete":{"$key":"actor"}}]}`},
		{"wrong explicit role", `{"participants":[{"type":"red-carded","athlete":{"$key":"actor"}}]}`},
		{"conflicting role", `{"participants":[{"type":"scorer","role":"assister","athlete":{"$key":"actor"}}]}`},
		{"missing athlete", `{"participants":[{"type":"scorer"}]}`},
		{"null athlete", `{"participants":[{"type":"scorer","athlete":null}]}`},
		{"unresolved athlete", `{"participants":[{"type":"scorer","athlete":{"$key":"missing"}}]}`},
		{"reference name fallback", `{"participants":[{"type":"scorer","athlete":{"$key":"missing","displayName":"Fallback"}}]}`},
		{"network reference", `{"participants":[{"type":"scorer","athlete":{"$ref":"https://private.invalid/secret","displayName":"Fallback"}}]}`},
		{"empty identity", `{"participants":[{"type":"scorer","athlete":{}}]}`},
		{"null ID is not omitted", `{"participants":[{"type":"scorer","athlete":{"id":null,"displayName":"Name"}}]}`},
		{"empty ID is not omitted", `{"participants":[{"type":"scorer","athlete":{"id":"","displayName":"Name"}}]}`},
		{"numeric ID", `{"participants":[{"type":"scorer","athlete":{"id":123,"displayName":"Name"}}]}`},
		{"unsafe ID", `{"participants":[{"type":"scorer","athlete":{"id":"two words","displayName":"Name"}}]}`},
		{"numeric name", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":123}}]}`},
		{"control in name", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Name\nOther"}}]}`},
		{"competing actors", `{"participants":[{"type":"scorer","athlete":{"$key":"actor"}},{"type":"scorer","athlete":{"$key":"other"}}]}`},
		{"same ID conflicting names", `{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"One"}},{"type":"scorer","athlete":{"id":"known","displayName":"Two"}}]}`},
		{"valid actor plus broken row", `{"participants":[{"type":"scorer","athlete":{"$key":"actor"}},null]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := actorTestDecoder()
			actor, _ := d.decodeActors(actorTestPlay(t, tc.raw), "scorer", "play")
			want := []Issue{{Reason: ReasonActor, PlayID: "play"}}
			if actor != nil || !d.partial || !reflect.DeepEqual(d.result.Issues, want) {
				t.Fatalf("uncertain actor selected: actor=%+v partial=%v issues=%+v", actor, d.partial, d.result.Issues)
			}
		})
	}
}

// TestOptionalAffiliationCannotEraseActor preserves usable ID/name and complete
// occurrence coverage even when club association is malformed or contradictory.
func TestOptionalAffiliationCannotEraseActor(t *testing.T) {
	for _, raw := range []string{
		`{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Name","team":{"$key":"missing"}}}]}`,
		`{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Name","team":"foreign"}}]}`,
		`{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Name","team":{"id":"club-1"}}},{"type":"scorer","athlete":{"id":"known","displayName":"Name","team":{"id":"club-2"}}}]}`,
		`{"participants":[{"type":"scorer","athlete":{"id":"known","displayName":"Name","team":{"id":"club-1"}}},{"type":"scorer","athlete":{"id":"known","displayName":"Name"}}]}`,
	} {
		d := actorTestDecoder()
		actor, _ := d.decodeActors(actorTestPlay(t, raw), "scorer", "play")
		if !reflect.DeepEqual(actor, &football.Actor{ID: "known", Name: "Name"}) || !actor.Searchable() || d.partial || !reflect.DeepEqual(d.result.Issues, []Issue{{Reason: ReasonAffiliation, PlayID: "play"}}) {
			t.Fatalf("optional association hid actor: actor=%+v partial=%v issues=%+v", actor, d.partial, d.result.Issues)
		}
	}
}

// TestDecodeActorsReportsOptionalAssistFailures preserves the valid actor and
// does not promote optional-assist uncertainty into an unavailable occurrence.
func TestDecodeActorsReportsOptionalAssistFailures(t *testing.T) {
	for _, extra := range []string{
		`{"type":"assister","athlete":{"$key":"missing"}}`,
		`{"type":"assister","role":"scorer","athlete":{"$key":"assist"}}`,
		`{"type":"assister","athlete":{"$key":"assist"}},{"type":"assister","athlete":{"$key":"other"}}`,
	} {
		d := actorTestDecoder()
		play := actorTestPlay(t, `{"participants":[{"type":"scorer","athlete":{"$key":"actor"}},`+extra+`]}`)
		actor, assist := d.decodeActors(play, "scorer", "play")
		want := []Issue{{Reason: ReasonAssist, PlayID: "play"}}
		if actor == nil || actor.ID != "actor" || assist != nil || d.partial || !reflect.DeepEqual(d.result.Issues, want) {
			t.Fatalf("assist failure hid actor: actor=%+v assist=%+v partial=%v issues=%+v", actor, assist, d.partial, d.result.Issues)
		}
	}
}

// TestDecodeActorsRejectsUnsafeResolvedNamesAndIdentities checks validation on
// entity targets as well as inline values, without retaining their source text.
func TestDecodeActorsRejectsUnsafeResolvedNamesAndIdentities(t *testing.T) {
	for _, athlete := range []string{
		`{"id":"different","displayName":"Name"}`,
		`{"$key":"other"}`,
		`{"id":"actor","$ref":"https://private.invalid/secret"}`,
		`{"id":"actor","displayName":"` + strings.Repeat("x", 257) + `"}`,
	} {
		d := actorTestDecoder()
		d.entities["athletes"]["actor"] = json.RawMessage(athlete)
		actor, _ := d.decodeActors(actorTestPlay(t, `{"participants":[{"type":"scorer","athlete":{"$key":"actor"}}]}`), "scorer", "play")
		if actor != nil || !d.partial || len(d.result.Issues) != 1 || d.result.Issues[0].Reason != ReasonActor {
			t.Fatalf("unsafe resolved actor accepted: %+v %+v", actor, d.result.Issues)
		}
	}
}

// TestSecondYellowRequiresTheVerifiedActorBoundNotice preserves the two real
// notice forms while the mutations below are explicitly synthetic negatives.
func TestSecondYellowRequiresTheVerifiedActorBoundNotice(t *testing.T) {
	for _, tc := range []struct {
		text, actor string
		want        bool
	}{
		{"Second yellow card to Harvey Elliott (Valencia).", "Harvey Elliott", true},
		{"Second yellow card to Alexander Prass (Hoffenheim) for excessive celebration.", "Alexander Prass", true},
		{"Second yellow card to Another Player (Valencia).", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia).", "", false},
		{"Second yellow card to   (Valencia).", "  ", false},
		{"No second yellow card to Harvey Elliott (Valencia).", "Harvey Elliott", false},
		{"Possible second yellow card to Harvey Elliott (Valencia).", "Harvey Elliott", false},
		{"The commentator mentioned a second yellow card to Harvey Elliott (Valencia).", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia)?", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia) for a foul?.", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia). Decision overturned.", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia) for a foul, subsequently overturned.", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia) not given.", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia). trailing", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott ( ).", "Harvey Elliott", false},
		{"Second yellow card to Harvey Elliott (Valencia).\n", "Harvey Elliott", false},
		{"Harvey Elliott (Valencia) is shown the red card.", "Harvey Elliott", false},
		{"Harvey Elliott (Valencia) is shown the red card for violent conduct.", "Harvey Elliott", false},
	} {
		if got := secondYellow(tc.text, tc.actor); got != tc.want {
			t.Fatalf("secondYellow(%q, %q) = %v, want %v", tc.text, tc.actor, got, tc.want)
		}
	}
}
