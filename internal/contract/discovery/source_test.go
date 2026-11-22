// Reference tests pin stable identities and historical Temporal payload compatibility.
package discovery

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestCandidateReference rejects forged aliases and keeps old payloads unchanged.
func TestCandidateReference(t *testing.T) {
	ref := CandidateReference{Source: CandidateSourceESPN, ID: "50550290", MatchID: "401882799", PlayID: "55461856"}
	if err := ref.Validate(ESPNPageURL(ref.ID)); err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{ESPNPageURL(ref.ID) + "?token=secret", "https://evil.example/video/50550290", ESPNPageURL("50550291")} {
		if err := ref.Validate(page); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unsafe reference accepted: %v", err)
		}
	}
	ref.MatchID = "../secret"
	if err := ref.Validate(ESPNPageURL(ref.ID)); err == nil {
		t.Fatal("unsafe match identity accepted")
	}
	data, err := json.Marshal(CandidateEvidence{TweetURL: "legacy"})
	if err != nil || strings.Contains(string(data), "Reference") {
		t.Fatalf("legacy payload changed: %s %v", data, err)
	}
	var legacy CandidateEvidence
	if err := json.Unmarshal([]byte(`{"TweetURL":"legacy"}`), &legacy); err != nil || legacy.Reference != nil {
		t.Fatalf("legacy decode: %+v %v", legacy, err)
	}
}
