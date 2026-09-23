// Tests for the isolated video-presentation benchmark pin its model and persistence contract.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/infra/llm"
)

// TestFrozenResultsMatchContract binds retained evidence to its prompt and schema without blessing its answers.
func TestFrozenResultsMatchContract(t *testing.T) {
	tests := []struct {
		path   string
		calls  int
		errors int
	}{
		{path: "testdata/presentation-results-20260920.ndjson", calls: 8},
		{path: "testdata/presentation-results-natural-expanded-20260920.ndjson", calls: 12, errors: 7},
		{path: "testdata/presentation-results-natural-expanded-followup-20260920.ndjson", calls: 7},
		{path: "testdata/presentation-results-primary-candidates-20260921-1.ndjson", calls: 12},
		{path: "testdata/presentation-results-primary-candidates-20260921-2.ndjson", calls: 12},
		{path: "testdata/presentation-results-primary-candidates-20260921-3.ndjson", calls: 12},
		{path: "testdata/presentation-results-primary-candidates-20260921-4.ndjson", calls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			assertFrozenResult(t, tt.path, tt.calls, tt.errors)
		})
	}
}

// assertFrozenResult validates report completeness and the exact inference contract.
func assertFrozenResult(t *testing.T, path string, wantCalls, wantErrors int) {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		t.Fatal("missing report header")
	}
	var header struct {
		PromptSHA256   string `json:"prompt_sha256"`
		SchemaSHA256   string `json:"schema_sha256"`
		RequestedModel string `json:"requested_model"`
		Reasoning      string `json:"reasoning"`
		PlannedCalls   int    `json:"planned_calls"`
	}
	if err := json.Unmarshal(scanner.Bytes(), &header); err != nil {
		t.Fatal(err)
	}
	if header.PromptSHA256 != digest([]byte(prompt)) || header.SchemaSHA256 != digest(responseSchema) {
		t.Fatal("frozen result no longer matches the benchmark contract")
	}
	if header.RequestedModel != requiredModel || header.Reasoning != "none" || header.PlannedCalls != wantCalls {
		t.Fatalf("unexpected report header: %#v", header)
	}
	var calls int
	var errors int
	var completed bool
	for scanner.Scan() {
		var marker struct {
			Complete bool   `json:"complete"`
			Name     string `json:"name"`
			Error    string `json:"error"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &marker); err != nil {
			t.Fatal(err)
		}
		if marker.Complete {
			completed = true
			continue
		}
		if marker.Name == "" {
			t.Fatalf("invalid frozen call record: %#v", marker)
		}
		if marker.Error != "" {
			errors++
		}
		calls++
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !completed || calls != wantCalls || errors != wantErrors {
		t.Fatalf("unexpected frozen report: complete=%t calls=%d errors=%d", completed, calls, errors)
	}
}

// TestSchemaAndPrompt pin the safety-critical three-frame persistence distinction.
func TestSchemaAndPrompt(t *testing.T) {
	if !json.Valid(responseSchema) {
		t.Fatal("response schema is invalid JSON")
	}
	for _, required := range []string{"ALL THREE", "one or two images is transient", "The structural_frame field describes a PERSISTENT frame only", "Stadium advertising, field markings, players, crowd"} {
		if !strings.Contains(prompt, required) {
			t.Fatalf("prompt lost %q", required)
		}
	}
}

// TestReasoningModes keeps the comparison sequential and restricted to catalog-supported values.
func TestReasoningModes(t *testing.T) {
	modes, err := reasoningModes("both")
	if err != nil {
		t.Fatal(err)
	}
	if len(modes) != 2 || modes[0] != llm.ReasoningEffortNone || modes[1] != llm.ReasoningEffortHigh {
		t.Fatalf("unexpected modes: %#v", modes)
	}
	if _, err := reasoningModes("medium"); err == nil {
		t.Fatal("medium reasoning should be rejected")
	}
}

// TestDifferences verifies that gold remains a post-inference annotation layer.
func TestDifferences(t *testing.T) {
	transient := true
	gold := expectations{CaptureType: "direct_broadcast", StructuralFrame: "none", TransientGraphics: &transient,
		RequiredMarks:           []markExpectation{{Kind: "third_party_watermark", TextContains: "footy"}},
		ForbiddenPersistentText: []string{"GOAL"}}
	var got observation
	got.CaptureType = "direct_broadcast"
	got.StructuralFrame.Kind = "none"
	got.TransientGraphicsPresent = true
	text := "Footy Source"
	got.PersistentMarks = append(got.PersistentMarks, persistentMark{Kind: "third_party_watermark", Location: "bottom_center", VisibleText: &text})
	if diff := differences(gold, got); len(diff) != 0 {
		t.Fatalf("unexpected differences: %v", diff)
	}
	goal := "GOAL"
	got.PersistentMarks = append(got.PersistentMarks, persistentMark{Kind: "editorial_overlay", Location: "center", VisibleText: &goal})
	if diff := differences(gold, got); len(diff) != 1 || !strings.Contains(diff[0], "reported persistent") {
		t.Fatalf("expected transient/persistent difference, got %v", diff)
	}
}
