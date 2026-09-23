// Tests pin the isolated combined vision candidate to the production clock projection and bounded presentation vocabulary.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// TestFrozenCombinedResult binds the retained failed qualification screen to
// its exact candidate without blessing the model's answers.
func TestFrozenCombinedResult(t *testing.T) {
	file, err := os.Open("testdata/combined-results-20260921.ndjson")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		t.Fatal("missing report header")
	}
	var header struct {
		CandidatePromptSHA256 string `json:"candidate_prompt_sha256"`
		CandidateSchemaSHA256 string `json:"candidate_schema_sha256"`
		RequestedModel        string `json:"requested_model"`
		PlannedCalls          int    `json:"planned_calls"`
	}
	if err := json.Unmarshal(scanner.Bytes(), &header); err != nil {
		t.Fatal(err)
	}
	schema, err := candidateSchema()
	if err != nil {
		t.Fatal(err)
	}
	if header.CandidatePromptSHA256 != digest([]byte(dvision.DefaultPrompt+presentationPrompt)) ||
		header.CandidateSchemaSHA256 != digest(schema) || header.RequestedModel != requiredModel || header.PlannedCalls != 12 {
		t.Fatalf("frozen report does not match candidate contract: %#v", header)
	}
	var calls, failures int
	var complete bool
	for scanner.Scan() {
		var row struct {
			Variant  string `json:"variant"`
			Error    string `json:"error"`
			Complete bool   `json:"complete"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if row.Complete {
			complete = true
			continue
		}
		if row.Variant == "" {
			t.Fatal("call record is missing its variant")
		}
		calls++
		if row.Error != "" {
			failures++
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !complete || calls != 12 || failures != 1 {
		t.Fatalf("unexpected frozen report: complete=%t calls=%d failures=%d", complete, calls, failures)
	}
}

// TestCandidateSchemaPreservesProductionFrames proves the experiment extends rather than rewrites the clock schema.
func TestCandidateSchemaPreservesProductionFrames(t *testing.T) {
	candidate, err := candidateSchema()
	if err != nil {
		t.Fatal(err)
	}
	var current, combined map[string]any
	if err := json.Unmarshal(dvision.ResponseSchema, &current); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(candidate, &combined); err != nil {
		t.Fatal(err)
	}
	currentFrames := current["properties"].(map[string]any)["frames"]
	combinedFrames := combined["properties"].(map[string]any)["frames"]
	if !reflect.DeepEqual(currentFrames, combinedFrames) {
		t.Fatal("candidate changed the production frame schema")
	}
	if !strings.HasPrefix(dvision.DefaultPrompt+presentationPrompt, dvision.DefaultPrompt) {
		t.Fatal("candidate does not retain the production prompt verbatim")
	}
}

// TestDecodeCombinedUsesProductionDecoder ensures current frames survive the candidate envelope exactly.
func TestDecodeCombinedUsesProductionDecoder(t *testing.T) {
	body := []byte(`{
      "frames": [
        {"soccer":true,"screen":false,"clock":"32:14","period_label":"1H","added":null,"stoppage_clock":null},
        {"soccer":true,"screen":false,"clock":"32:18","period_label":"1H","added":null,"stoppage_clock":null},
        {"soccer":true,"screen":false,"clock":"32:22","period_label":"1H","added":null,"stoppage_clock":null}
      ],
      "presentation": {
        "capture_type":"direct_broadcast",
        "structural_frame":{"kind":"none","origin":"not_applicable","locations":[]},
        "persistent_marks":[{"kind":"scorebug","location":"top_left"}]
      }
    }`)
	got, presentation, err := decodeCombined(body)
	if err != nil {
		t.Fatal(err)
	}
	currentEnvelope := []byte(`{"frames":[{"soccer":true,"screen":false,"clock":"32:14","period_label":"1H","added":null,"stoppage_clock":null},{"soccer":true,"screen":false,"clock":"32:18","period_label":"1H","added":null,"stoppage_clock":null},{"soccer":true,"screen":false,"clock":"32:22","period_label":"1H","added":null,"stoppage_clock":null}]}`)
	want, err := dvision.DecodeResponse(currentEnvelope)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(want, got) || presentation.CaptureType != "direct_broadcast" || len(presentation.PersistentMarks) != 1 {
		t.Fatalf("unexpected projection: frames=%#v presentation=%#v", got, presentation)
	}
	if _, _, err := decodeCombined(append(body[:len(body)-1], []byte(`,"extra":true}`)...)); err == nil {
		t.Fatal("unknown top-level field should fail")
	}
}

// TestValidatePresentationRejectsContradictions keeps absence semantic, not merely syntactic.
func TestValidatePresentationRejectsContradictions(t *testing.T) {
	var got presentationObservation
	got.CaptureType = "direct_broadcast"
	got.StructuralFrame.Kind = "none"
	got.StructuralFrame.Origin = "native_broadcast"
	if err := validatePresentation(got); err == nil {
		t.Fatal("contradictory absent frame should fail")
	}
	got.StructuralFrame.Origin = "not_applicable"
	if err := validatePresentation(got); err != nil {
		t.Fatal(err)
	}
}

// TestPresentationDifferences scores only fields explicitly supplied by held-out gold.
func TestPresentationDifferences(t *testing.T) {
	gold := &presentationExpectation{CaptureType: "direct_broadcast", StructuralFrame: "none", RequiredMarks: []mark{{Kind: "third_party_watermark", Location: "bottom_center"}}}
	var got presentationObservation
	got.CaptureType = "direct_broadcast"
	got.StructuralFrame.Kind = "none"
	got.StructuralFrame.Origin = "not_applicable"
	got.PersistentMarks = []mark{{Kind: "third_party_watermark", Location: "bottom_center"}}
	if differences := presentationDifferences(gold, got); len(differences) != 0 {
		t.Fatalf("unexpected differences: %v", differences)
	}
	got.PersistentMarks = nil
	if differences := presentationDifferences(gold, got); len(differences) != 1 {
		t.Fatalf("expected one missing mark, got %v", differences)
	}
}
