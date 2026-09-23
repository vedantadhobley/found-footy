// quality_planner.go — Staged, non-scalar primary and context selection for offline FF-081 replay.
package main

import (
	"fmt"
	"math"
)

const maximumResolutionCredit = 1920 * 1080

type plannerRelation string

const (
	plannerLeft       plannerRelation = "left"
	plannerRight      plannerRelation = "right"
	plannerEquivalent plannerRelation = "equivalent"
	plannerTradeoff   plannerRelation = "tradeoff"
	plannerUnmeasured plannerRelation = "unmeasured"
)

// plannerTechnicalFeatures keeps every quality dimension independent. It has
// no score and deliberately excludes recurrence/popularity.
type plannerTechnicalFeatures struct {
	ResolutionPixels         float64               `json:"resolution_pixels"`
	EffectiveCadence         float64               `json:"effective_cadence"`
	SpatialBitrateDensity    float64               `json:"spatial_bitrate_density"`
	DurationMS               int                   `json:"duration_ms"`
	EffectiveCadenceBasis    effectiveCadenceBasis `json:"effective_cadence_basis"`
	ActivePictureMeasurement string                `json:"active_picture_measurement"`
}

// plannerPresentationFeatures contains bounded observations from one complete
// three-frame presentation call. Native broadcast graphics and transient edits
// are not defects. A zero means not observed, not proven absent.
type plannerPresentationFeatures struct {
	Measured             bool `json:"measured"`
	CaptureDefect        bool `json:"capture_defect"`
	StructuralFrame      bool `json:"structural_frame"`
	ThirdPartyWatermarks int  `json:"third_party_watermarks"`
	EditorialOverlays    int  `json:"editorial_overlays"`
}

// plannerFeatures projects measured active picture and cadence evidence onto
// one retained asset. Compression uses active picture area when measured; a
// 1080 cap prevents oversized encodes from receiving unlimited resolution
// credit while retaining their actual compression evidence.
func plannerFeatures(item reviewedAsset, measured effectiveCadenceMeasurement) (plannerTechnicalFeatures, error) {
	if measured.AssetID != "" && measured.AssetID != item.AssetID {
		return plannerTechnicalFeatures{}, fmt.Errorf("measurement asset %q does not match %q", measured.AssetID, item.AssetID)
	}
	if measured.ReportedFPS > 0 && math.Abs(measured.ReportedFPS-item.FrameRate) > 0.1 {
		return plannerTechnicalFeatures{}, fmt.Errorf("measurement frame rate %.6f does not match %.6f", measured.ReportedFPS, item.FrameRate)
	}
	if measured.SHA256 != "" && item.SHA256 != "" && measured.SHA256 != item.SHA256 {
		return plannerTechnicalFeatures{}, fmt.Errorf("measurement SHA-256 does not match asset")
	}
	cadence, err := interpretEffectiveCadence(item.FrameRate, measured.WindowCounts, measured.RepeatFactors)
	if err != nil {
		return plannerTechnicalFeatures{}, err
	}
	activeWidth, activeHeight := item.Width, item.Height
	activeState := "encoded_fallback"
	if (measured.ActiveWidth == 0) != (measured.ActiveHeight == 0) || measured.ActiveWidth > item.Width || measured.ActiveHeight > item.Height {
		return plannerTechnicalFeatures{}, fmt.Errorf("invalid active-picture bounds")
	}
	if measured.ActiveWidth > 0 && measured.ActiveHeight > 0 {
		if measured.ActivePictureState != "measured_full_frame" && measured.ActivePictureState != "measured_persistent_black_padding" {
			return plannerTechnicalFeatures{}, fmt.Errorf("invalid active-picture state %q", measured.ActivePictureState)
		}
		activeWidth, activeHeight = measured.ActiveWidth, measured.ActiveHeight
		activeState = measured.ActivePictureState
	}
	activePixels := activeWidth * activeHeight
	resolutionPixels := activePixels
	if resolutionPixels > maximumResolutionCredit {
		resolutionPixels = maximumResolutionCredit
	}
	density := 0.0
	if item.Bitrate > 0 && activePixels > 0 {
		density = float64(item.Bitrate) / float64(activePixels)
	}
	return plannerTechnicalFeatures{
		ResolutionPixels: float64(resolutionPixels), EffectiveCadence: cadence.EffectiveFPS,
		SpatialBitrateDensity: density, DurationMS: item.DurationMS,
		EffectiveCadenceBasis: cadence.Basis, ActivePictureMeasurement: activeState,
	}, nil
}

// plannerTechnicalRelation applies the existing material margin without an
// exchange rate between resolution, cadence, and compression.
func plannerTechnicalRelation(left, right plannerTechnicalFeatures) plannerRelation {
	leftDominates := plannerTechnicalDominates(left, right)
	rightDominates := plannerTechnicalDominates(right, left)
	switch {
	case leftDominates && !rightDominates:
		return plannerLeft
	case rightDominates && !leftDominates:
		return plannerRight
	case plannerTechnicalRetains(left, right) && plannerTechnicalRetains(right, left):
		return plannerEquivalent
	default:
		return plannerTradeoff
	}
}

// plannerTechnicalDominates requires retention in every technical dimension
// and a material gain in at least one.
func plannerTechnicalDominates(candidate, incumbent plannerTechnicalFeatures) bool {
	if !plannerTechnicalRetains(candidate, incumbent) {
		return false
	}
	return materiallyBetter(candidate.ResolutionPixels, incumbent.ResolutionPixels) ||
		materiallyBetter(candidate.EffectiveCadence, incumbent.EffectiveCadence) ||
		materiallyBetter(candidate.SpatialBitrateDensity, incumbent.SpatialBitrateDensity)
}

// plannerTechnicalRetains rejects cross-dimension compensation.
func plannerTechnicalRetains(candidate, incumbent plannerTechnicalFeatures) bool {
	return retainsSignal(candidate.ResolutionPixels, incumbent.ResolutionPixels) &&
		retainsSignal(candidate.EffectiveCadence, incumbent.EffectiveCadence) &&
		retainsSignal(candidate.SpatialBitrateDensity, incumbent.SpatialBitrateDensity)
}

// plannerPresentationRelation is Pareto-only. It compares differing counts
// only when both sides contain positive observations; zero cannot win because
// the behavior screen proved that the model can miss a real defect.
func plannerPresentationRelation(left, right plannerPresentationFeatures) plannerRelation {
	if !left.Measured || !right.Measured {
		return plannerUnmeasured
	}
	leftValues := []int{boolInt(left.CaptureDefect), boolInt(left.StructuralFrame), left.ThirdPartyWatermarks, left.EditorialOverlays}
	rightValues := []int{boolInt(right.CaptureDefect), boolInt(right.StructuralFrame), right.ThirdPartyWatermarks, right.EditorialOverlays}
	leftNoWorse, rightNoWorse := true, true
	leftBetter, rightBetter := false, false
	for index := range leftValues {
		if leftValues[index] != rightValues[index] && (leftValues[index] == 0 || rightValues[index] == 0) {
			return plannerUnmeasured
		}
		leftNoWorse = leftNoWorse && leftValues[index] <= rightValues[index]
		rightNoWorse = rightNoWorse && rightValues[index] <= leftValues[index]
		leftBetter = leftBetter || leftValues[index] < rightValues[index]
		rightBetter = rightBetter || rightValues[index] < leftValues[index]
	}
	switch {
	case leftNoWorse && leftBetter:
		return plannerLeft
	case rightNoWorse && rightBetter:
		return plannerRight
	case !leftBetter && !rightBetter:
		return plannerEquivalent
	default:
		return plannerTradeoff
	}
}

// plannerContextRelation describes duration only. It never buys away a
// technical or presentation loss.
func plannerContextRelation(left, right plannerTechnicalFeatures) plannerRelation {
	leftDuration := float64(min(left.DurationMS, durationCapMS))
	rightDuration := float64(min(right.DurationMS, durationCapMS))
	switch {
	case materiallyBetter(leftDuration, rightDuration):
		return plannerLeft
	case materiallyBetter(rightDuration, leftDuration):
		return plannerRight
	default:
		return plannerEquivalent
	}
}

// plannerPrimaryRelation makes the strongest technical presentation lead.
// Presentation can veto an opposed technical winner but cannot compensate for
// a technical tradeoff. Context resolves only technical near-equivalence.
func plannerPrimaryRelation(technical, presentation, context plannerRelation) plannerRelation {
	switch technical {
	case plannerLeft:
		if presentation == plannerRight || presentation == plannerTradeoff {
			return plannerTradeoff
		}
		return plannerLeft
	case plannerRight:
		if presentation == plannerLeft || presentation == plannerTradeoff {
			return plannerTradeoff
		}
		return plannerRight
	case plannerEquivalent:
		switch presentation {
		case plannerLeft, plannerRight:
			return presentation
		case plannerTradeoff:
			return plannerTradeoff
		default:
			return context
		}
	default:
		return plannerTradeoff
	}
}

// plannerRetainsCandidateQuality prevents direct content coverage from hiding
// a technically stronger candidate or one with positive opposed presentation
// evidence. Unmeasured presentation remains neutral rather than clean.
func plannerRetainsCandidateQuality(selected, candidate plannerNode) bool {
	if !plannerTechnicalRetains(selected.Technical, candidate.Technical) {
		return false
	}
	switch plannerPresentationRelation(selected.Presentation, candidate.Presentation) {
	case plannerRight, plannerTradeoff:
		return false
	default:
		return true
	}
}

// boolInt projects a bounded observation into the presentation Pareto vector.
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// approximatelyPlannerValue keeps arithmetic regression checks readable.
func approximatelyPlannerValue(left, right float64) bool {
	return math.Abs(left-right) <= 0.000001
}
