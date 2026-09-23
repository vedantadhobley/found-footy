// effective_cadence_test.go — Natural pair replay keeps reported and effective cadence distinct.
package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type effectiveCadenceReplay struct {
	SchemaVersion   int                           `json:"schema_version"`
	EvidenceVersion string                        `json:"evidence_version"`
	Measurements    []effectiveCadenceMeasurement `json:"measurements"`
	Pairs           []effectiveCadencePair        `json:"pairs"`
}

type effectiveCadencePair struct {
	ID                      string `json:"id"`
	SourceCorpus            string `json:"source_corpus"`
	LeftAssetID             string `json:"left_asset_id"`
	RightAssetID            string `json:"right_asset_id"`
	ReviewQualityPreference string `json:"review_quality_preference,omitempty"`
	ReviewDedupDecision     string `json:"review_dedup_decision,omitempty"`
	ReviewBasis             string `json:"review_basis,omitempty"`
	ExpectedCadence         string `json:"expected_cadence_preference"`
}

func TestInterpretEffectiveCadenceBoundaries(t *testing.T) {
	tests := []struct {
		name    string
		counts  map[string]int
		factors map[int]int
		wantFPS float64
		want    effectiveCadenceBasis
	}{
		{"no repeats", map[string]int{"no_repeat_pattern_detected": 4}, nil, 60, cadenceReported},
		{"dominant factor two", map[string]int{"periodic_repeat_evidence": 3, "no_repeat_pattern_detected": 1}, map[int]int{2: 3}, 30, cadenceDominantRepeat},
		{"two windows are sparse", map[string]int{"periodic_repeat_evidence": 2, "no_repeat_pattern_detected": 1}, map[int]int{2: 2}, 60, cadenceReported},
		{"below two thirds", map[string]int{"periodic_repeat_evidence": 3, "no_repeat_pattern_detected": 2}, map[int]int{2: 3}, 60, cadenceReported},
		{"mixed factors remain reported", map[string]int{"periodic_repeat_evidence": 4}, map[int]int{2: 2, 3: 2}, 60, cadenceReported},
		{"motion inconclusive", map[string]int{"inconclusive_low_motion": 4}, nil, 60, cadenceInconclusiveEvidence},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := interpretEffectiveCadence(60, test.counts, test.factors)
			if err != nil || math.Abs(got.EffectiveFPS-test.wantFPS) > 0.000001 || got.Basis != test.want {
				t.Fatalf("interpretation=%+v err=%v", got, err)
			}
		})
	}
	if _, err := interpretEffectiveCadence(60,
		map[string]int{"periodic_repeat_evidence": 3}, map[int]int{2: 2}); err == nil {
		t.Fatal("accepted repeat-factor counts that contradict the windows")
	}
}

func TestEffectiveCadenceNaturalPairReplay(t *testing.T) {
	raw, err := os.ReadFile("testdata/effective-cadence-replay-2026-09-20.json")
	if err != nil {
		t.Fatal(err)
	}
	var replay effectiveCadenceReplay
	if err := json.Unmarshal(raw, &replay); err != nil {
		t.Fatal(err)
	}
	if replay.SchemaVersion != 1 || replay.EvidenceVersion != pixelFeatureVersion ||
		len(replay.Measurements) != 12 || len(replay.Pairs) != 6 {
		t.Fatal("invalid effective-cadence replay envelope")
	}
	measurements := make(map[string]effectiveCadenceInterpretation, len(replay.Measurements))
	rawMeasurements := make(map[string]effectiveCadenceMeasurement, len(replay.Measurements))
	for _, item := range replay.Measurements {
		if item.AssetID == "" || measurements[item.AssetID].ReportedFPS != 0 ||
			!validHexDigest(item.MD5, 16) || !validHexDigest(item.SHA256, 32) ||
			item.ActivePictureState != "measured_full_frame" || item.ActiveWidth < 1 || item.ActiveHeight < 1 {
			t.Fatalf("invalid or duplicate measurement %s", item.AssetID)
		}
		got, err := interpretEffectiveCadence(item.ReportedFPS, item.WindowCounts, item.RepeatFactors)
		if err != nil {
			t.Fatalf("asset %s: %v", item.AssetID, err)
		}
		measurements[item.AssetID] = got
		rawMeasurements[item.AssetID] = item
	}
	sources := map[string]map[string]effectiveCadenceSourcePair{
		"cadence-pairs-2026-09-08.json": loadEffectiveCadenceSource(t, "cadence-pairs-2026-09-08.json"),
		"reviewed-pairs.json":           loadEffectiveCadenceSource(t, "reviewed-pairs.json"),
	}

	seen := make(map[string]bool)
	for _, pair := range replay.Pairs {
		if pair.ID == "" || pair.SourceCorpus == "" || seen[pair.ID] {
			t.Fatalf("invalid or duplicate pair %s", pair.ID)
		}
		seen[pair.ID] = true
		left, leftOK := measurements[pair.LeftAssetID]
		right, rightOK := measurements[pair.RightAssetID]
		if !leftOK || !rightOK {
			t.Fatalf("pair %s lacks a measurement", pair.ID)
		}
		source, sourceOK := sources[pair.SourceCorpus][pair.ID]
		if !sourceOK || source.Left.AssetID != pair.LeftAssetID || source.Right.AssetID != pair.RightAssetID {
			t.Fatalf("pair %s does not match source corpus %s", pair.ID, pair.SourceCorpus)
		}
		for _, comparison := range []struct {
			source   reviewedAsset
			measured effectiveCadenceMeasurement
		}{{source.Left, rawMeasurements[pair.LeftAssetID]}, {source.Right, rawMeasurements[pair.RightAssetID]}} {
			if math.Abs(comparison.source.FrameRate-comparison.measured.ReportedFPS) > 0.1 ||
				(comparison.source.SHA256 != "" && comparison.source.SHA256 != comparison.measured.SHA256) ||
				comparison.source.Width != comparison.measured.ActiveWidth ||
				comparison.source.Height != comparison.measured.ActiveHeight {
				t.Fatalf("pair %s measurement provenance disagrees with source corpus", pair.ID)
			}
		}
		if source.Human != nil {
			qualityPreference := source.Human.QualityWinner
			if qualityPreference == "not_applicable" || qualityPreference == "uncertain" {
				qualityPreference = ""
			}
			if pair.ReviewDedupDecision != source.Human.DedupDecision ||
				pair.ReviewQualityPreference != qualityPreference || pair.ReviewBasis != "accepted_human_corpus" {
				t.Fatalf("pair %s changed its accepted human judgment", pair.ID)
			}
		}
		got := effectiveCadencePreference(left, right)
		if got != pair.ExpectedCadence {
			t.Fatalf("pair %s cadence=%s, want %s", pair.ID, got, pair.ExpectedCadence)
		}
		if pair.ReviewQualityPreference != "" && got != pair.ReviewQualityPreference {
			t.Fatalf("pair %s cadence contradicts review preference %s", pair.ID, pair.ReviewQualityPreference)
		}
		if (pair.ReviewQualityPreference != "" || pair.ReviewDedupDecision != "") && pair.ReviewBasis == "" {
			t.Fatalf("pair %s lacks review provenance", pair.ID)
		}
		if pair.ReviewDedupDecision == "keep_both" && pair.ReviewQualityPreference != "" {
			t.Fatalf("pair %s assigns a winner to distinct content", pair.ID)
		}
	}
	if len(seen) != 6 {
		t.Fatal("natural replay did not cover every pair")
	}
}

type effectiveCadenceSourcePair struct {
	Left  reviewedAsset
	Right reviewedAsset
	Human *reviewedHumanJudgment
}

func loadEffectiveCadenceSource(t *testing.T, name string) map[string]effectiveCadenceSourcePair {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Cases []struct {
			ID    string                 `json:"id"`
			Left  reviewedAsset          `json:"left"`
			Right reviewedAsset          `json:"right"`
			Human *reviewedHumanJudgment `json:"human"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	result := make(map[string]effectiveCadenceSourcePair, len(corpus.Cases))
	for _, pair := range corpus.Cases {
		result[pair.ID] = effectiveCadenceSourcePair{Left: pair.Left, Right: pair.Right, Human: pair.Human}
	}
	return result
}
