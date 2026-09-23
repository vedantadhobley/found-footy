// effective_cadence.go — Conservative offline interpretation of measured repeat evidence.
package main

import (
	"fmt"
	"math"
)

const (
	minimumDominantRepeatWindows = 3
	dominantRepeatNumerator      = 2
	dominantRepeatDenominator    = 3
)

type effectiveCadenceBasis string

const (
	cadenceUnmeasured           effectiveCadenceBasis = "unmeasured"
	cadenceReportedOnly         effectiveCadenceBasis = "reported_repeat_not_measured"
	cadenceReported             effectiveCadenceBasis = "reported_no_dominant_repeat"
	cadenceDominantRepeat       effectiveCadenceBasis = "dominant_periodic_repeat"
	cadenceInconclusiveEvidence effectiveCadenceBasis = "reported_inconclusive_evidence"
)

// effectiveCadenceInterpretation removes only a strongly supported duplicate-
// frame bonus. It does not certify that an unadjusted reported rate is native.
type effectiveCadenceInterpretation struct {
	ReportedFPS       float64
	EffectiveFPS      float64
	Basis             effectiveCadenceBasis
	RepeatFactor      int
	RepeatWindows     int
	ConclusiveWindows int
}

// effectiveCadenceMeasurement is the compact exact-media evidence consumed by
// quality-planner replays. Asset, MD5 and SHA-256 bind derived measurements to
// the retained bytes without making the filename an identity.
type effectiveCadenceMeasurement struct {
	AssetID            string         `json:"asset_id"`
	MD5                string         `json:"md5"`
	SHA256             string         `json:"sha256"`
	ReportedFPS        float64        `json:"reported_fps"`
	WindowCounts       map[string]int `json:"window_counts"`
	RepeatFactors      map[int]int    `json:"repeat_factors,omitempty"`
	ActivePictureState string         `json:"active_picture_status"`
	ActiveWidth        int            `json:"active_width"`
	ActiveHeight       int            `json:"active_height"`
}

// interpretEffectiveCadence treats only one dominant, internally consistent
// repeat factor as an adjustment. Sparse or mixed evidence retains the
// reported rate so an uncertain observation cannot become a quality penalty.
func interpretEffectiveCadence(
	reportedFPS float64,
	windowCounts map[string]int,
	repeatFactors map[int]int,
) (effectiveCadenceInterpretation, error) {
	result := effectiveCadenceInterpretation{
		ReportedFPS:  reportedFPS,
		EffectiveFPS: reportedFPS,
		Basis:        cadenceReported,
	}
	if math.IsNaN(reportedFPS) || math.IsInf(reportedFPS, 0) || reportedFPS < 1 || reportedFPS > 240 {
		return result, fmt.Errorf("invalid reported frame rate")
	}
	for name, count := range windowCounts {
		if count < 1 || !validCadenceClassification(name) {
			return result, fmt.Errorf("invalid cadence count %q=%d", name, count)
		}
	}
	result.RepeatWindows = windowCounts["periodic_repeat_evidence"]
	result.ConclusiveWindows = result.RepeatWindows + windowCounts["no_repeat_pattern_detected"]
	factorWindows := 0
	dominantFactor := 0
	for factor, count := range repeatFactors {
		if factor < 2 || factor > 6 || count < 1 {
			return result, fmt.Errorf("invalid repeat factor %d=%d", factor, count)
		}
		factorWindows += count
		dominantFactor = factor
	}
	if factorWindows != result.RepeatWindows {
		return result, fmt.Errorf("repeat-factor counts do not match repeat windows")
	}
	if result.ConclusiveWindows == 0 {
		result.Basis = cadenceInconclusiveEvidence
		return result, nil
	}
	if result.RepeatWindows < minimumDominantRepeatWindows || len(repeatFactors) != 1 ||
		result.RepeatWindows*dominantRepeatDenominator < result.ConclusiveWindows*dominantRepeatNumerator {
		return result, nil
	}
	result.EffectiveFPS = reportedFPS / float64(dominantFactor)
	result.Basis = cadenceDominantRepeat
	result.RepeatFactor = dominantFactor
	return result, nil
}

// effectiveCadencePreference compares cadence only. Content identity,
// presentation, resolution, compression and duration remain independent.
func effectiveCadencePreference(left, right effectiveCadenceInterpretation) string {
	if math.Abs(left.EffectiveFPS-right.EffectiveFPS) <= 0.1 {
		return "tie"
	}
	if left.EffectiveFPS > right.EffectiveFPS {
		return "left"
	}
	return "right"
}
