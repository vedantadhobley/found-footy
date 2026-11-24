// Season-stage regressions distinguish explicit fixture metadata from generic titles and ambiguous optional input.
package espn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestDecodeSeasonStage pins the deliberately narrow retained title grammar;
// unsupported optional metadata stays unknown rather than breaking acquisition.
func TestDecodeSeasonStage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		title  any
		year   int
		league string
		want   string
	}{
		{"UCL league phase", "2026-27 UEFA Champions League, League Phase", 2026, "UEFA Champions League", "League Phase"},
		{"MLS playoff round", "2026 MLS, Eastern Conference Playoffs - Round One", 2026, "MLS", "Eastern Conference Playoffs - Round One"},
		{"explicit quarterfinals", "2026-27 Concacaf Nations League, Quarterfinals", 2026, "Concacaf Nations League", "Quarterfinals"},
		{"century rollover", "2099-00 MLS, Final", 2099, "MLS", "Final"},
		{"generic EPL season", "2026-27 English Premier League", 2026, "English Premier League", ""},
		{"generic MLS season", "2026 MLS", 2026, "MLS", ""},
		{"wrong league", "2026-27 UEFA Nations League, League Phase", 2026, "UEFA Champions League", ""},
		{"wrong year", "2025-26 UEFA Champions League, League Phase", 2026, "UEFA Champions League", ""},
		{"wrong single year", "2027 MLS, Final", 2026, "MLS", ""},
		{"nonconsecutive range", "2026-28 UEFA Champions League, League Phase", 2026, "UEFA Champions League", ""},
		{"padded year", "02026 MLS, Final", 2026, "MLS", ""},
		{"missing delimiter", "2026 MLS Final", 2026, "MLS", ""},
		{"missing delimiter space", "2026 MLS,Final", 2026, "MLS", ""},
		{"empty stage", "2026 MLS, ", 2026, "MLS", ""},
		{"blank stage", "2026 MLS,   ", 2026, "MLS", ""},
		{"padded stage", "2026 MLS, Final ", 2026, "MLS", ""},
		{"padded title", " 2026 MLS, Final", 2026, "MLS", ""},
		{"extra comma", "2026 MLS, Playoffs, Final", 2026, "MLS", ""},
		{"line break", "2026 MLS, Playoffs\nFinal", 2026, "MLS", ""},
		{"control character", "2026 MLS, Final\x00", 2026, "MLS", ""},
		{"bounded stage", "2026 MLS, " + strings.Repeat("A", seasonStageTextLimit), 2026, "MLS", strings.Repeat("A", seasonStageTextLimit)},
		{"oversized stage", "2026 MLS, " + strings.Repeat("A", seasonStageTextLimit+1), 2026, "MLS", ""},
		{"oversized league", "2026 " + strings.Repeat("A", seasonStageTextLimit+1) + ", Final", 2026, strings.Repeat("A", seasonStageTextLimit+1), ""},
		{"ambiguous league comma", "2026 MLS, League, Final", 2026, "MLS, League", ""},
		{"blank league", "2026 , Final", 2026, "", ""},
		{"padded league", "2026 MLS , Final", 2026, "MLS ", ""},
		{"league control", "2026 MLS\n, Final", 2026, "MLS\n", ""},
		{"zero season", "0 MLS, Final", 0, "MLS", ""},
		{"negative season", "-1 MLS, Final", -1, "MLS", ""},
		{"missing title", nil, 2026, "MLS", ""},
		{"empty title", "", 2026, "MLS", ""},
		{"numeric title", 13839, 2026, "MLS", ""},
		{"object title", map[string]any{"name": "2026 MLS, Final"}, 2026, "MLS", ""},
		{"array title", []string{"2026 MLS, Final"}, 2026, "MLS", ""},
		{"AFCON tournament year differs", "2027 Africa Cup of Nations Qualifying, Group Stage", 2026, "Africa Cup of Nations Qualifying", ""},
		{"Ligue 1 title alias", "2026-27 Ligue 1, Group Stage", 2026, "French Ligue 1", ""},
		{"LaLiga title alias", "2026-27 LALIGA, Group Stage", 2026, "Spanish LALIGA", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.title)
			if err != nil {
				t.Fatal(err)
			}
			if got := decodeSeasonStage(raw, &tc.year, tc.league); got != tc.want {
				t.Fatalf("decodeSeasonStage = %q, want %q", got, tc.want)
			}
		})
	}
	if got := decodeSeasonStage(json.RawMessage(`"2026 MLS, Final"`), nil, "MLS"); got != "" {
		t.Fatalf("unknown season established a stage: %q", got)
	}
	year := 2026
	if got := decodeSeasonStage(nil, &year, "MLS"); got != "" {
		t.Fatalf("missing title established a stage: %q", got)
	}
}

// TestSeasonStageReachesRichAndScheduleDecoders prevents optional metadata
// acquisition from diverging between initial imports, exact refresh and live observations.
func TestSeasonStageReachesRichAndScheduleDecoders(t *testing.T) {
	for _, tc := range []struct {
		name, leagueID, league, slug string
		title                        any
		want                         string
	}{
		{"UCL", "775", "UEFA Champions League", "uefa.champions", "2026-27 UEFA Champions League, League Phase", "League Phase"},
		{"MLS", "19", "MLS", "usa.1", "2026 MLS, Eastern Conference Playoffs - Round One", "Eastern Conference Playoffs - Round One"},
		{"generic season", "23", "English Premier League", "eng.1", "2026-27 English Premier League", ""},
		{"malformed optional title", "775", "UEFA Champions League", "uefa.champions", map[string]any{"name": "League Phase"}, ""},
		{"ambiguous optional title", "775", "UEFA Champions League", "uefa.champions", "2026-27 UEFA Champions League, League Phase, Group A", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			document := nativeDocument("401915300", "382", "183")
			header := document["header"].(map[string]any)
			header["league"] = map[string]any{"id": tc.leagueID, "name": tc.league, "slug": tc.slug}
			header["season"] = map[string]any{"year": 2026, "type": 14534, "name": tc.title}
			// Neither a misleading group nor an opaque type can supply a stage.
			header["groups"] = []any{map[string]any{"name": "Group A"}}
			rich := nativeDecode(t, document)
			if rich.Observation.Match.Competition.Round != tc.want {
				t.Fatalf("rich round = %q, want %q", rich.Observation.Match.Competition.Round, tc.want)
			}
			expected := scheduleIdentity{
				id: "401915300", competition: football.CompetitionID(tc.leagueID),
				home: "382", away: "183", season: 2026,
				kickoff: time.Date(2026, 11, 4, 20, 0, 0, 0, time.UTC),
			}
			initial, err := decodeScheduleSummary(nativeBytes(t, document), expected)
			if err != nil || initial.Competition.Round != tc.want {
				t.Fatalf("schedule round = %q, %v; want %q", initial.Competition.Round, err, tc.want)
			}
			client := newScheduleMock(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/apis/site/v2/sports/soccer/all/summary" || r.URL.Query().Get("event") != "401915300" {
					t.Errorf("unexpected refresh route: %s", r.URL.Redacted())
				}
				scheduleJSON(t, w, document)
			})
			refreshed, err := client.Refresh(context.Background(), football.MatchRef{Source: football.SourceESPN, ID: "401915300"})
			if err != nil || refreshed.Competition.Round != tc.want {
				t.Fatalf("refresh round = %q, %v; want %q", refreshed.Competition.Round, err, tc.want)
			}
		})
	}
}
