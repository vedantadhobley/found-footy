// Terminal acquisition errors remain bounded reader failures rather than raw decoder errors.
package espn

import (
	"errors"
	"testing"
)

// TestTerminalSummaryMalformedHeaderIsClassified keeps a bad historical
// document on the durable parking path instead of failing its reader owner.
func TestTerminalSummaryMalformedHeaderIsClassified(t *testing.T) {
	doc, _ := terminalSiteFixture()
	doc["header"] = map[string]any{"id": nil}
	_, err := readTerminalFixture(t, doc, "", 0)
	var failure *ReaderError
	if !errors.As(err, &failure) || failure.Reason != FailureDocument {
		t.Fatalf("lost terminal document classification: %v", err)
	}
}
