// pixel_features_test.go — Exact-MD5 joins preserve measured pixel evidence and unknowns.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPixelFeatureEvidenceJoinsExactMD5(t *testing.T) {
	evidence := testPixelEvidence(strings.Repeat("ab", 16))
	report, err := extractNodeFeatureReport([]asset{{eventID: "event", id: "asset", md5: evidence.MD5}},
		map[string]pixelFeatureEvidence{evidence.MD5: evidence})
	if err != nil {
		t.Fatal(err)
	}
	got := report.Nodes[0].PixelMeasurements
	if got.EvidenceVersion != pixelFeatureVersion || got.Cadence.Status != measurementMeasured ||
		got.Cadence.RepeatFactors[2] != 1 || got.ActivePicture.EstimatedActiveWidth != 1280 ||
		report.Summary.NodesWithPixelEvidence != 1 || report.Summary.NodesWithRepeatEvidence != 1 {
		t.Fatalf("joined evidence = %+v summary=%+v", got, report.Summary)
	}
}

func TestPixelFeatureEvidenceRejectsUnmatchedAndCadenceDrift(t *testing.T) {
	evidence := testPixelEvidence(strings.Repeat("ab", 16))
	if _, err := extractNodeFeatureReport([]asset{{eventID: "event", id: "asset", md5: strings.Repeat("cd", 16)}},
		map[string]pixelFeatureEvidence{evidence.MD5: evidence}); err == nil {
		t.Fatal("accepted pixel evidence for an absent MD5")
	}
	evidence.ReportedFPS = 30
	if _, err := extractNodeFeatureReport([]asset{{eventID: "event", id: "asset", md5: evidence.MD5, frameRate: 60}},
		map[string]pixelFeatureEvidence{evidence.MD5: evidence}); err == nil {
		t.Fatal("accepted pixel evidence for a different reported cadence")
	}
}

func TestReadPixelFeatureEvidenceValidatesEnvelope(t *testing.T) {
	evidence := testPixelEvidence(strings.Repeat("ab", 16))
	raw, err := json.Marshal([]pixelFeatureEvidence{evidence})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "pixels.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readPixelFeatureEvidence(path)
	if err != nil || len(got) != 1 {
		t.Fatalf("read evidence: len=%d err=%v", len(got), err)
	}
	evidence.Version = "future"
	raw, _ = json.Marshal([]pixelFeatureEvidence{evidence})
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readPixelFeatureEvidence(path); err == nil {
		t.Fatal("accepted unknown evidence version")
	}
}

func TestPixelFeatureEvidenceRejectsContradictoryMeasurements(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*pixelFeatureEvidence)
	}{
		{"summary_does_not_match_windows", func(e *pixelFeatureEvidence) {
			e.Counts = map[string]int{"periodic_repeat_evidence": 2}
		}},
		{"repeat_factor_without_repeat_class", func(e *pixelFeatureEvidence) {
			e.Windows[0].Classification = "no_repeat_pattern_detected"
		}},
		{"repeat_class_without_supported_factor", func(e *pixelFeatureEvidence) {
			e.Windows[0].RepeatFactor = 7
		}},
		{"usable_samples_exceed_samples", func(e *pixelFeatureEvidence) {
			e.ActivePicture.UsableSamples = e.ActivePicture.SampledFrames + 1
		}},
		{"inconclusive_result_claims_dimensions", func(e *pixelFeatureEvidence) {
			e.ActivePicture.Status = "inconclusive_samples"
			e.ActivePicture.UsableSamples = 2
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evidence := testPixelEvidence(strings.Repeat("ab", 16))
			test.mutate(&evidence)
			if err := evidence.validate(); err == nil {
				t.Fatal("accepted contradictory evidence")
			}
		})
	}
}

func testPixelEvidence(md5 string) pixelFeatureEvidence {
	var evidence pixelFeatureEvidence
	evidence.Version, evidence.MD5 = pixelFeatureVersion, md5
	evidence.SHA256 = strings.Repeat("cd", 32)
	evidence.ReportedFPS = 60
	evidence.Counts = map[string]int{"periodic_repeat_evidence": 1}
	evidence.Windows = append(evidence.Windows, struct {
		Classification string `json:"classification"`
		RepeatFactor   int    `json:"repeat_factor"`
	}{Classification: "periodic_repeat_evidence", RepeatFactor: 2})
	evidence.ActivePicture.Status = "measured_full_frame"
	evidence.ActivePicture.SampledFrames, evidence.ActivePicture.UsableSamples = 9, 9
	evidence.ActivePicture.BlackLumaThreshold = 24
	evidence.ActivePicture.BlackLineRequiredFraction = .98
	evidence.ActivePicture.EstimatedActiveWidth, evidence.ActivePicture.EstimatedActiveHeight = 1280, 720
	return evidence
}
