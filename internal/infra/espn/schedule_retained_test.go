// Opt-in schedule acceptance replays bounded private inventories offline without publishing or modifying vendor payloads.
package espn

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestRetainedScheduleInventories exercises real seed/date shapes plus explicit
// knockout-final status/period fields. For final-header decoding only, league
// name/slug use a synthetic wrapper because all-scoreboards omit those fields;
// this does not claim verified summary metadata or rich incident acceptance.
func TestRetainedScheduleInventories(t *testing.T) {
	root := os.Getenv("ESPN_SCHEDULE_RETAINED_ROOT")
	if root == "" {
		t.Skip("set ESPN_SCHEDULE_RETAINED_ROOT to a read-only independent-inventory evidence mount")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		t.Fatal("ESPN_SCHEDULE_RETAINED_ROOT must name a directory, not a symlink")
	}
	var members, boards, events, aet, penalties int
	for _, slug := range []string{"fifa.world", "eng.1", "fra.1", "ger.1", "ita.1", "esp.1", "tur.1", "usa.1"} {
		raw := scheduleRetainedFile(t, filepath.Join(root, "members-"+slug+".json"))
		teams, err := decodeScheduleMembership(raw, slug, 2026)
		if err != nil {
			t.Fatalf("retained membership %s: %v", slug, err)
		}
		members += len(teams)
	}
	paths, err := filepath.Glob(filepath.Join(root, "*board-*.json"))
	if err != nil || len(paths) == 0 || len(paths) > 32 {
		t.Fatal("retained board set is missing or exceeds the finite audit bound")
	}
	for _, path := range paths {
		raw := scheduleRetainedFile(t, path)
		rows, err := decodeScheduleBoard(raw)
		if err != nil {
			t.Fatalf("retained scoreboard %s: %v", filepath.Base(path), err)
		}
		boards++
		events += len(rows)
		var wire struct {
			Events []map[string]json.RawMessage `json:"events"`
		}
		if json.Unmarshal(raw, &wire) != nil {
			t.Fatal("retained event envelope changed")
		}
		for index, event := range wire.Events {
			var competitions []struct {
				Status struct {
					Type struct {
						Name string `json:"name"`
					} `json:"type"`
				} `json:"status"`
			}
			if json.Unmarshal(event["competitions"], &competitions) != nil || len(competitions) != 1 {
				t.Fatal("retained selected competition changed")
			}
			name := competitions[0].Status.Type.Name
			if name != "STATUS_FINAL_AET" && name != "STATUS_FINAL_PEN" {
				continue
			}
			row := rows[index]
			document := map[string]any{"header": map[string]any{
				"id": event["id"], "season": event["season"], "competitions": event["competitions"],
				"league": map[string]any{"id": string(row.competition), "slug": "retained.fixture", "name": "Synthetic retained-test wrapper"},
			}}
			match, err := decodeScheduleSummary(nativeBytes(t, document), row.scheduleIdentity)
			if err != nil || match.Phase != football.PhaseFinished {
				t.Fatalf("retained final %s: %+v, %v", name, match, err)
			}
			if name == "STATUS_FINAL_AET" {
				aet++
				if match.Clock.Period != football.PeriodExtraSecond {
					t.Fatalf("AET source period was lost: %+v", match.Clock)
				}
			} else {
				penalties++
				if match.Clock.Period != football.PeriodShootout || match.Shootout.Home == nil || match.Shootout.Away == nil {
					t.Fatalf("penalty final source period/totals were lost: %+v", match)
				}
			}
		}
	}
	if aet == 0 || penalties == 0 {
		t.Fatal("retained evidence did not exercise both knockout final forms")
	}
	t.Logf("offline retained acceptance: members=%d boards=%d events=%d AET_finals=%d penalty_finals=%d; final status/period data retained, competition display wrapper synthetic", members, boards, events, aet, penalties)
}

// scheduleRetainedFile refuses symlinks, oversized files and malformed source JSON before pure decoding.
func scheduleRetainedFile(t *testing.T, path string) []byte {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > scheduleBodyLimit {
		t.Fatalf("retained %s is not a bounded regular file", filepath.Base(path))
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > scheduleBodyLimit || !uniqueJSON(raw) || strings.TrimSpace(string(raw)) == "" {
		t.Fatalf("retained %s is not a valid bounded document", filepath.Base(path))
	}
	return raw
}
