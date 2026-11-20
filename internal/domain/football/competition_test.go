// Optional competition enrichment retains old delivery serialization and validates display facts.
package football

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestCompetitionCountryPreservesOldDeliveryShape prevents empty enrichment
// from changing persisted source-delivery hashes after a rolling release.
func TestCompetitionCountryPreservesOldDeliveryShape(t *testing.T) {
	season := 2026
	c := Competition{ID: "710", Slug: "fra.1", Name: "French Ligue 1", Season: &season}
	old, err := json.Marshal(struct {
		ID     CompetitionID `json:"id"`
		Slug   string        `json:"slug"`
		Name   string        `json:"name"`
		Season *int          `json:"season"`
		Round  string        `json:"round"`
	}{c.ID, c.Slug, c.Name, c.Season, c.Round})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(c)
	if err != nil || string(raw) != string(old) {
		t.Fatalf("empty country changed existing serialization: %s versus %s (%v)", raw, old, err)
	}
	c.Country = "France"
	raw, err = json.Marshal(c)
	if err != nil || !strings.Contains(string(raw), `"country":"France"`) {
		t.Fatalf("known country missing: %s (%v)", raw, err)
	}
}

// TestCompetitionCountryValidation applies the same bounded display-text rules
// as other optional match metadata, without requiring a country to exist.
func TestCompetitionCountryValidation(t *testing.T) {
	for _, country := range []string{"", "France", "Türkiye", strings.Repeat("a", 257), "France\n"} {
		m := testObservation().Match
		m.Competition.Country = country
		valid := len(country) <= 256 && !strings.Contains(country, "\n")
		if (m.Validate() == nil) != valid {
			t.Fatalf("country validity mismatch for %q", country)
		}
	}
}
