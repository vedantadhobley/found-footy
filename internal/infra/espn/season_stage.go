// Fixture-scoped season titles expose explicit stages without guessing matchweeks or following metadata URLs.
package espn

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

const seasonStageTextLimit = 256

// decodeSeasonStage accepts only the observed season/league prefix followed by
// an explicit stage. Optional title uncertainty cannot invalidate a match or
// turn generic season names, groups or opaque type IDs into round evidence.
func decodeSeasonStage(rawName json.RawMessage, year *int, leagueName string) string {
	if year == nil || *year <= 0 || !validSeasonStageText(leagueName) || strings.ContainsRune(leagueName, ',') {
		return ""
	}
	name, err := text(rawName)
	if err != nil {
		return ""
	}
	prefixes := []string{
		fmt.Sprintf("%d %s, ", *year, leagueName),
		fmt.Sprintf("%d-%02d %s, ", *year, (*year%100+1)%100, leagueName),
	}
	for _, prefix := range prefixes {
		stage, ok := strings.CutPrefix(name, prefix)
		if ok && validSeasonStageText(stage) && !strings.ContainsRune(stage, ',') {
			return stage
		}
	}
	return ""
}

// validSeasonStageText refuses ambiguous padding and control characters while
// preserving the exact source wording of a bounded label.
func validSeasonStageText(value string) bool {
	return value != "" && len(value) <= seasonStageTextLimit && strings.TrimSpace(value) == value &&
		!strings.ContainsFunc(value, unicode.IsControl)
}
