// presentation_features_test.go — Bounded model evidence stays explicit and fail-closed.
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadPresentationFeatureEvidencePreservesSuccessAndFailure(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	rows := []any{
		map[string]any{"manifest_sha256": digest, "planned_calls": 2},
		map[string]any{
			"name": "measured", "reasoning_effort": "none", "prompt_sha256": digest,
			"schema_sha256": digest, "image_sha256": []string{digest, digest, digest},
			"model": presentationModel,
			"observation": map[string]any{
				"capture_type":     "camera_filming_display",
				"structural_frame": map[string]any{"kind": "structural_frame"},
				"persistent_marks": []map[string]any{{"kind": "third_party_watermark"}, {"kind": "editorial_overlay"}, {"kind": "scorebug"}},
			},
		},
		map[string]any{
			"name": "failed", "reasoning_effort": "none", "prompt_sha256": digest,
			"schema_sha256": digest, "image_sha256": []string{digest, digest, digest},
			"error": "context deadline exceeded",
		},
		map[string]any{"complete": true, "calls": 2},
	}
	path := writePresentationEvidenceRows(t, rows)
	got, err := readPresentationFeatureEvidence(path)
	if err != nil {
		t.Fatal(err)
	}
	measured := got["measured"]
	if measured.Status != "measured" || !measured.Features.Measured || !measured.Features.CaptureDefect ||
		!measured.Features.StructuralFrame || measured.Features.ThirdPartyWatermarks != 1 || measured.Features.EditorialOverlays != 1 {
		t.Fatalf("measured=%+v", measured)
	}
	failed := got["failed"]
	if failed.Status != "request_failed" || failed.Features.Measured || !strings.Contains(failed.Explanation, "deadline") {
		t.Fatalf("failed=%+v", failed)
	}
}

func TestReadPresentationFeatureEvidenceRejectsMixedVersionsAndDuplicates(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	otherDigest := strings.Repeat("cd", 32)
	base := func(name, prompt string) map[string]any {
		return map[string]any{
			"name": name, "reasoning_effort": "none", "prompt_sha256": prompt,
			"schema_sha256": digest, "image_sha256": []string{digest, digest, digest},
			"model": presentationModel,
			"observation": map[string]any{
				"capture_type": "direct_broadcast", "structural_frame": map[string]any{"kind": "none"},
				"persistent_marks": []any{},
			},
		}
	}
	if _, err := readPresentationFeatureEvidence(writePresentationEvidenceRows(t,
		[]any{base("a", digest), base("b", otherDigest)})); err == nil {
		t.Fatal("accepted mixed prompt versions")
	}
	if _, err := readPresentationFeatureEvidence(writePresentationEvidenceRows(t,
		[]any{base("duplicate", digest), base("duplicate", digest)})); err == nil {
		t.Fatal("accepted duplicate asset evidence")
	}
}

func writePresentationEvidenceRows(t *testing.T, rows []any) string {
	t.Helper()
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "presentation.ndjson")
	if err := os.WriteFile(path, body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
