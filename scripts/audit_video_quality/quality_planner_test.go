// quality_planner_test.go — Frozen multi-layer FF-081 primary/context replay.
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type qualityPlannerReplay struct {
	SchemaVersion int                        `json:"schema_version"`
	Cases         []qualityPlannerReplayCase `json:"cases"`
}

type qualityPlannerReplayCase struct {
	ID                      string          `json:"id"`
	SourceCorpus            string          `json:"source_corpus"`
	LeftPresentationResult  string          `json:"left_presentation_result"`
	RightPresentationResult string          `json:"right_presentation_result"`
	ExpectedTechnical       plannerRelation `json:"expected_technical"`
	ExpectedPresentation    plannerRelation `json:"expected_presentation"`
	ExpectedContext         plannerRelation `json:"expected_context"`
	ExpectedPrimary         plannerRelation `json:"expected_primary"`
	ExpectedSelected        []string        `json:"expected_selected"`
	Finding                 string          `json:"finding"`
}

type frozenPresentationObservation struct {
	CaptureType string `json:"capture_type"`
	Structural  struct {
		Kind string `json:"kind"`
	} `json:"structural_frame"`
	PersistentMarks []struct {
		Kind string `json:"kind"`
	} `json:"persistent_marks"`
}

// TestQualityPlannerNaturalPairReplay combines every available evidence layer
// without fitting a scalar or allowing the human labels to choose the result.
func TestQualityPlannerNaturalPairReplay(t *testing.T) {
	replay := loadQualityPlannerReplay(t)
	measurements := loadQualityPlannerMeasurements(t)
	sources := map[string]map[string]effectiveCadenceSourcePair{
		"cadence-pairs-2026-09-08.json": loadEffectiveCadenceSource(t, "cadence-pairs-2026-09-08.json"),
		"reviewed-pairs.json":           loadEffectiveCadenceSource(t, "reviewed-pairs.json"),
	}
	presentation := loadFrozenPresentationObservations(t)
	if replay.SchemaVersion != 1 || len(replay.Cases) != 6 {
		t.Fatal("invalid quality-planner replay envelope")
	}
	for _, test := range replay.Cases {
		t.Run(test.ID, func(t *testing.T) {
			source, found := sources[test.SourceCorpus][test.ID]
			if !found || test.Finding == "" {
				t.Fatal("replay case lacks source or finding")
			}
			leftMeasurement, leftMeasured := measurements[source.Left.AssetID]
			rightMeasurement, rightMeasured := measurements[source.Right.AssetID]
			if !leftMeasured || !rightMeasured {
				t.Fatal("replay case lacks exact pixel measurements")
			}
			left, err := plannerFeatures(source.Left, leftMeasurement)
			if err != nil {
				t.Fatal(err)
			}
			right, err := plannerFeatures(source.Right, rightMeasurement)
			if err != nil {
				t.Fatal(err)
			}
			leftPresentation := presentation[test.LeftPresentationResult]
			rightPresentation := presentation[test.RightPresentationResult]
			leftAsset, rightAsset := reviewedPairAssets(t, source)
			rightCoversLeft := coveragePairDirectionFor(leftAsset, rightAsset).CoveredAt["full_section_span"]
			leftCoversRight := coveragePairDirectionFor(rightAsset, leftAsset).CoveredAt["full_section_span"]
			distinct := source.Human != nil && source.Human.DedupDecision == "keep_both"
			leftID, rightID := source.Left.AssetID, source.Right.AssetID
			got, err := planPlannerEvent([]plannerNode{
				{ID: leftID, Verified: true, Technical: left, Presentation: leftPresentation},
				{ID: rightID, Verified: true, Technical: right, Presentation: rightPresentation},
			}, func(selectedID, candidateID string) bool {
				if distinct {
					return false
				}
				switch {
				case selectedID == leftID && candidateID == rightID:
					return leftCoversRight && plannerRetainsCandidateQuality(
						plannerNode{Technical: left, Presentation: leftPresentation},
						plannerNode{Technical: right, Presentation: rightPresentation})
				case selectedID == rightID && candidateID == leftID:
					return rightCoversLeft && plannerRetainsCandidateQuality(
						plannerNode{Technical: right, Presentation: rightPresentation},
						plannerNode{Technical: left, Presentation: leftPresentation})
				default:
					return false
				}
			})
			if err != nil {
				t.Fatal(err)
			}
			technical := plannerTechnicalRelation(left, right)
			presentationRelation := plannerPresentationRelation(leftPresentation, rightPresentation)
			context := plannerContextRelation(left, right)
			primary := plannerPrimaryRelation(technical, presentationRelation, context)
			gotPrimary := plannerTradeoff
			switch got.PrimaryID {
			case leftID:
				gotPrimary = plannerLeft
			case rightID:
				gotPrimary = plannerRight
			}
			if technical != test.ExpectedTechnical || presentationRelation != test.ExpectedPresentation ||
				context != test.ExpectedContext || primary != test.ExpectedPrimary || gotPrimary != test.ExpectedPrimary ||
				!slices.Equal(got.Selected, test.ExpectedSelected) {
				t.Fatalf("technical=%s presentation=%s context=%s primary=%s decision=%+v",
					technical, presentationRelation, context, primary, got)
			}
		})
	}
}

// loadQualityPlannerReplay reads the frozen expected decision envelope.
func loadQualityPlannerReplay(t *testing.T) qualityPlannerReplay {
	t.Helper()
	raw, err := os.ReadFile("testdata/quality-planner-replay-2026-09-21.json")
	if err != nil {
		t.Fatal(err)
	}
	var replay qualityPlannerReplay
	if err := json.Unmarshal(raw, &replay); err != nil {
		t.Fatal(err)
	}
	return replay
}

// loadQualityPlannerMeasurements reads the exact pixel-evidence projection.
func loadQualityPlannerMeasurements(t *testing.T) map[string]effectiveCadenceMeasurement {
	t.Helper()
	raw, err := os.ReadFile("testdata/effective-cadence-replay-2026-09-20.json")
	if err != nil {
		t.Fatal(err)
	}
	var replay effectiveCadenceReplay
	if err := json.Unmarshal(raw, &replay); err != nil {
		t.Fatal(err)
	}
	out := make(map[string]effectiveCadenceMeasurement, len(replay.Measurements))
	for _, item := range replay.Measurements {
		out[item.AssetID] = item
	}
	return out
}

// loadFrozenPresentationObservations projects only bounded model categories;
// missing detections remain unknown in the planner relation.
func loadFrozenPresentationObservations(t *testing.T) map[string]plannerPresentationFeatures {
	t.Helper()
	out := make(map[string]plannerPresentationFeatures)
	paths := []string{
		filepath.Join("..", "benchmark_video_presentation", "testdata", "presentation-results-20260920.ndjson"),
		filepath.Join("..", "benchmark_video_presentation", "testdata", "presentation-results-natural-expanded-followup-20260920.ndjson"),
	}
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var row struct {
				Name        string                        `json:"name"`
				Error       string                        `json:"error"`
				Observation frozenPresentationObservation `json:"observation"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if row.Name == "" || row.Error != "" {
				continue
			}
			profile := plannerPresentationFeatures{Measured: true,
				CaptureDefect:   row.Observation.CaptureType != "direct_broadcast" && row.Observation.CaptureType != "unknown",
				StructuralFrame: row.Observation.Structural.Kind == "structural_frame"}
			for _, mark := range row.Observation.PersistentMarks {
				switch mark.Kind {
				case "third_party_watermark":
					profile.ThirdPartyWatermarks++
				case "editorial_overlay":
					profile.EditorialOverlays++
				}
			}
			out[row.Name] = profile
		}
		if err := scanner.Err(); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// reviewedPairAssets reconstructs the frame-hash inputs for coverage replay.
func reviewedPairAssets(t *testing.T, source effectiveCadenceSourcePair) (asset, asset) {
	t.Helper()
	left := reviewedAssetForPolicy(source.Left)
	right := reviewedAssetForPolicy(source.Right)
	var err error
	left.frameHashes, err = decodeFrameHashes(source.Left.FrameHashes)
	if err != nil {
		t.Fatal(err)
	}
	right.frameHashes, err = decodeFrameHashes(source.Right.FrameHashes)
	if err != nil {
		t.Fatal(err)
	}
	return left, right
}

// TestPlannerPrimaryBoundaries pins non-compensation and missing-evidence rules.
func TestPlannerPrimaryBoundaries(t *testing.T) {
	if got := plannerPrimaryRelation(plannerLeft, plannerRight, plannerLeft); got != plannerTradeoff {
		t.Fatalf("opposed presentation must veto technical winner, got %s", got)
	}
	if got := plannerPrimaryRelation(plannerTradeoff, plannerLeft, plannerLeft); got != plannerTradeoff {
		t.Fatalf("presentation or duration bought away technical tradeoff: %s", got)
	}
	if got := plannerPrimaryRelation(plannerEquivalent, plannerUnmeasured, plannerRight); got != plannerRight {
		t.Fatalf("context did not resolve technical equivalence: %s", got)
	}
	if got := plannerPresentationRelation(
		plannerPresentationFeatures{Measured: true},
		plannerPresentationFeatures{Measured: true, ThirdPartyWatermarks: 1},
	); got != plannerUnmeasured {
		t.Fatalf("absence of a model claim was treated as proof of cleanliness: %s", got)
	}
}

// TestPlannerCapsResolutionButNotCompression prevents oversized encodes from
// receiving unlimited resolution credit or a fabricated 1080p bitrate budget.
func TestPlannerCapsResolutionButNotCompression(t *testing.T) {
	item := reviewedAsset{Width: 3840, Height: 2160, DurationMS: 10_000, Bitrate: 8_000_000, FrameRate: 60}
	measured := effectiveCadenceMeasurement{ReportedFPS: 60,
		WindowCounts:       map[string]int{"no_repeat_pattern_detected": 3},
		ActivePictureState: "measured_full_frame", ActiveWidth: 3840, ActiveHeight: 2160}
	got, err := plannerFeatures(item, measured)
	if err != nil {
		t.Fatal(err)
	}
	if got.ResolutionPixels != maximumResolutionCredit ||
		!approximatelyPlannerValue(got.SpatialBitrateDensity, float64(item.Bitrate)/float64(3840*2160)) {
		t.Fatalf("features=%+v", got)
	}
}
