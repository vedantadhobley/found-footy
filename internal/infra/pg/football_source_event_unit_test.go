// Native classification tests retain subtype uncertainty and exclude shootout scoring from highlight creation.
package pg

import (
	"errors"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// TestNativeEventClassificationUsesOnlyExplicitSourceMeaning pins the normalized-to-retained-label boundary without a provider wire object.
func TestNativeEventClassificationUsesOnlyExplicitSourceMeaning(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  football.Incident
		kind   event.Type
		detail apifootball.APIEventDetail
		valid  bool
	}{
		{"generic goal", football.Incident{Kind: football.KindGoal, Scope: football.ScopeMatch}, event.TypeGoal, "goal", true},
		{"normal goal", football.Incident{Kind: football.KindGoal, Scope: football.ScopeMatch, GoalType: football.GoalNormal}, event.TypeGoal, apifootball.DetailNormalGoal, true},
		{"own goal", football.Incident{Kind: football.KindGoal, Scope: football.ScopeMatch, GoalType: football.GoalOwn}, event.TypeGoal, apifootball.DetailOwnGoal, true},
		{"penalty", football.Incident{Kind: football.KindGoal, Scope: football.ScopeMatch, GoalType: football.GoalPenalty}, event.TypeGoal, apifootball.DetailPenalty, true},
		{"missed penalty", football.Incident{Kind: football.KindMissedPenalty, Scope: football.ScopeMatch}, event.TypeMissedPenalty, apifootball.DetailMissedPenalty, true},
		{"generic red", football.Incident{Kind: football.KindDismissal, Scope: football.ScopeMatch}, event.TypeCard, apifootball.DetailRedCard, true},
		{"second yellow", football.Incident{Kind: football.KindDismissal, Scope: football.ScopeMatch, DismissalType: football.DismissalSecondYellow}, event.TypeCard, apifootball.DetailYellowRedCard, true},
		{"shootout card", football.Incident{Kind: football.KindDismissal, Scope: football.ScopeShootout}, event.TypeCard, apifootball.DetailRedCard, true},
		{"shootout goal", football.Incident{Kind: football.KindGoal, Scope: football.ScopeShootout}, "", "", false},
		{"shootout miss", football.Incident{Kind: football.KindMissedPenalty, Scope: football.ScopeShootout}, "", "", false},
		{"unknown kind", football.Incident{Scope: football.ScopeMatch}, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kind, detail, err := nativeEventClassification(tc.input)
			if tc.valid && (err != nil || kind != tc.kind || detail != tc.detail) {
				t.Fatalf("classification=%s/%s/%v", kind, detail, err)
			}
			if !tc.valid && !errors.Is(err, football.ErrSourceConflict) {
				t.Fatalf("unsupported incident accepted: %v", err)
			}
		})
	}
}
