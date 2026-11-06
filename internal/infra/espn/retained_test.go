// Opt-in retained-campaign checks decode private rich snapshots offline without fetching or modifying evidence.
package espn

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	maxRetainedReports     = 100
	maxRetainedEntries     = 10000
	maxRetainedReportBytes = 64 << 20
)

// TestRetainedCampaignDocuments runs only with an explicit evidence root, normally
// a read-only /retained mount. It samples final report snapshots, not arrival
// history or transport continuity, and never turns partial coverage into parity.
func TestRetainedCampaignDocuments(t *testing.T) {
	root := os.Getenv("ESPN_RETAINED_ROOT")
	if root == "" {
		t.Skip("set ESPN_RETAINED_ROOT to an offline retained-campaign directory")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		t.Fatal("ESPN_RETAINED_ROOT must name an accessible directory, not a symlink")
	}
	var entries, reports, documents, unrelated, tracked, searchable, issueCount, truncated int
	capped := false
	inventories := make(map[football.InventoryState]int)
	reasons := make(map[Reason]int)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return errors.New("retained evidence traversal failed")
		}
		entries++
		if entries > maxRetainedEntries {
			return errors.New("retained evidence traversal exceeds entry limit")
		}
		if entry.IsDir() || entry.Name() != "report.json" || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if reports == maxRetainedReports {
			capped = true
			return filepath.SkipAll
		}
		reports++
		document, rich, err := retainedReportDocument(path)
		if err != nil {
			t.Errorf("retained report %d: %v", reports, err)
			return nil
		}
		if !rich {
			unrelated++
			return nil
		}
		documents++
		result, err := Decode(document)
		if err != nil {
			// Decode returns bounded application errors, never raw source text.
			t.Errorf("retained rich document %d failed Decode: %v", documents, err)
			return nil
		}
		inventories[result.Observation.Inventory.State]++
		issueCount += len(result.Issues)
		for _, issue := range result.Issues {
			reasons[issue.Reason]++
		}
		if result.IssuesTruncated {
			truncated++
		}
		for _, incident := range result.Observation.Inventory.Incidents {
			if incident.State == football.IncidentConfirmed && (incident.Kind == football.KindGoal || incident.Kind == football.KindDismissal || incident.Kind == football.KindMissedPenalty) {
				tracked++
			}
			if incident.HasSearchInputs() {
				searchable++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("retained reports=%d rich_documents=%d unrelated=%d confirmed_tracked=%d searchable=%d issues=%d truncated_documents=%d capped=%t inventory_states=%v issue_reasons=%v",
		reports, documents, unrelated, tracked, searchable, issueCount, truncated, capped, inventories, reasons)
	if documents == 0 {
		t.Fatal("no native rich ESPN documents tested under ESPN_RETAINED_ROOT")
	}
	if tracked == 0 {
		t.Fatal("retained campaign yielded no confirmed native tracked incident")
	}
}

// retainedReportDocument reads only a bounded regular report file. The recorder's
// versioned Data.espn JSON string must contain a rich header plus local teams and
// plays collections; plain summaries and unrelated report formats are skipped.
func retainedReportDocument(path string) ([]byte, bool, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxRetainedReportBytes {
		return nil, false, errors.New("retained report is not a bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false, errors.New("cannot open retained report")
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxRetainedReportBytes {
		return nil, false, errors.New("retained report is not a bounded regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxRetainedReportBytes+1))
	if err != nil || len(data) > maxRetainedReportBytes {
		return nil, false, errors.New("cannot read bounded retained report")
	}
	var report map[string]json.RawMessage
	if json.Unmarshal(data, &report) != nil {
		return nil, false, errors.New("invalid retained report JSON")
	}
	var version int
	var fields map[string]json.RawMessage
	if json.Unmarshal(report["Version"], &version) != nil || version != 3 || json.Unmarshal(report["Data"], &fields) != nil {
		return nil, false, nil
	}
	raw := bytes.TrimSpace(fields["espn"])
	if len(raw) == 0 || raw[0] != '"' {
		return nil, false, nil
	}
	var document string
	if json.Unmarshal(raw, &document) != nil || len(document) > maxDocumentBytes {
		return nil, false, errors.New("invalid bounded retained ESPN string")
	}
	var shape struct {
		Header   json.RawMessage            `json:"header"`
		Entities map[string]json.RawMessage `json:"entities"`
	}
	if json.Unmarshal([]byte(document), &shape) != nil {
		return nil, false, errors.New("invalid retained ESPN document JSON")
	}
	for _, field := range []json.RawMessage{shape.Header, shape.Entities["teams"], shape.Entities["plays"]} {
		field = bytes.TrimSpace(field)
		if len(field) == 0 || field[0] != '{' {
			return nil, false, nil
		}
	}
	return []byte(document), true, nil
}
