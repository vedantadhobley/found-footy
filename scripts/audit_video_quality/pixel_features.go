// pixel_features.go — Validated local pixel evidence joins exact MD5 graph nodes.
package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
)

const (
	pixelFeatureVersion         = "video-pixel-features-v2"
	maximumPixelFeatureFileSize = 16 << 20
)

type pixelFeatureEvidence struct {
	Version     string         `json:"version"`
	MD5         string         `json:"md5"`
	SHA256      string         `json:"sha256"`
	ReportedFPS float64        `json:"reported_fps"`
	Counts      map[string]int `json:"window_counts"`
	Windows     []struct {
		Classification string `json:"classification"`
		RepeatFactor   int    `json:"repeat_factor"`
	} `json:"windows"`
	ActivePicture struct {
		Status                    string  `json:"status"`
		SampledFrames             int     `json:"sampled_frames"`
		UsableSamples             int     `json:"usable_samples"`
		BlackLumaThreshold        int     `json:"black_luma_threshold"`
		BlackLineRequiredFraction float64 `json:"black_line_required_fraction"`
		EstimatedActiveWidth      int     `json:"estimated_active_width"`
		EstimatedActiveHeight     int     `json:"estimated_active_height"`
	} `json:"active_picture"`
}

func readPixelFeatureEvidence(path string) (map[string]pixelFeatureEvidence, error) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat pixel features: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maximumPixelFeatureFileSize {
		return nil, fmt.Errorf("pixel features must be a regular file no larger than %d bytes", maximumPixelFeatureFileSize)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read pixel features: %w", err)
	}
	var items []pixelFeatureEvidence
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("decode pixel features: %w", err)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("empty pixel feature evidence")
	}
	result := make(map[string]pixelFeatureEvidence, len(items))
	for index, item := range items {
		if err := item.validate(); err != nil {
			return nil, fmt.Errorf("pixel feature %d: %w", index, err)
		}
		if _, duplicate := result[item.MD5]; duplicate {
			return nil, fmt.Errorf("duplicate pixel evidence MD5 %s", item.MD5)
		}
		result[item.MD5] = item
	}
	return result, nil
}

func (p pixelFeatureEvidence) validate() error {
	if p.Version != pixelFeatureVersion {
		return fmt.Errorf("version %q, want %q", p.Version, pixelFeatureVersion)
	}
	if !validHexDigest(p.MD5, 16) || !validHexDigest(p.SHA256, 32) {
		return fmt.Errorf("invalid MD5 or SHA-256")
	}
	if math.IsNaN(p.ReportedFPS) || math.IsInf(p.ReportedFPS, 0) || p.ReportedFPS < 1 || p.ReportedFPS > 240 {
		return fmt.Errorf("invalid reported frame rate")
	}
	if p.ActivePicture.SampledFrames < 0 || p.ActivePicture.UsableSamples < 0 ||
		p.ActivePicture.UsableSamples > p.ActivePicture.SampledFrames ||
		p.ActivePicture.BlackLumaThreshold < 0 || p.ActivePicture.BlackLumaThreshold > 255 ||
		math.IsNaN(p.ActivePicture.BlackLineRequiredFraction) ||
		math.IsInf(p.ActivePicture.BlackLineRequiredFraction, 0) ||
		p.ActivePicture.BlackLineRequiredFraction <= 0 || p.ActivePicture.BlackLineRequiredFraction > 1 {
		return fmt.Errorf("invalid active-picture evidence")
	}
	switch p.ActivePicture.Status {
	case "measured_full_frame", "measured_persistent_black_padding":
		if p.ActivePicture.SampledFrames < 3 || p.ActivePicture.UsableSamples < 3 ||
			p.ActivePicture.EstimatedActiveWidth < 1 || p.ActivePicture.EstimatedActiveHeight < 1 {
			return fmt.Errorf("complete active-picture result lacks evidence")
		}
	case "inconclusive_samples":
		if p.ActivePicture.UsableSamples >= 3 || p.ActivePicture.EstimatedActiveWidth != 0 ||
			p.ActivePicture.EstimatedActiveHeight != 0 {
			return fmt.Errorf("inconclusive active-picture result claims a measurement")
		}
	default:
		return fmt.Errorf("invalid active-picture status %q", p.ActivePicture.Status)
	}
	if len(p.Counts) == 0 || len(p.Windows) == 0 {
		return fmt.Errorf("cadence result lacks windows")
	}
	for name, count := range p.Counts {
		if count < 1 || !validCadenceClassification(name) {
			return fmt.Errorf("invalid cadence count %q=%d", name, count)
		}
	}
	reconstructed := make(map[string]int, len(p.Counts))
	for index, item := range p.Windows {
		if !validCadenceClassification(item.Classification) {
			return fmt.Errorf("invalid cadence window %d classification %q", index, item.Classification)
		}
		if item.Classification == "periodic_repeat_evidence" {
			if item.RepeatFactor < 2 || item.RepeatFactor > 6 {
				return fmt.Errorf("cadence window %d has invalid repeat factor %d", index, item.RepeatFactor)
			}
		} else if item.RepeatFactor != 0 {
			return fmt.Errorf("cadence window %d claims a repeat factor without repeat evidence", index)
		}
		reconstructed[item.Classification]++
	}
	if !maps.Equal(p.Counts, reconstructed) {
		return fmt.Errorf("cadence summary does not match windows")
	}
	return nil
}

func validHexDigest(value string, bytes int) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == bytes
}

func validCadenceClassification(value string) bool {
	switch value {
	case "periodic_repeat_evidence", "no_repeat_pattern_detected", "inconclusive_low_motion",
		"inconclusive_timing", "inconclusive_short_window":
		return true
	default:
		return false
	}
}

func (p pixelFeatureEvidence) nodeMeasurement() nodePixelMeasurements {
	repeatFactors := make(map[int]int)
	for _, window := range p.Windows {
		if window.Classification == "periodic_repeat_evidence" && window.RepeatFactor > 1 {
			repeatFactors[window.RepeatFactor]++
		}
	}
	if len(repeatFactors) == 0 {
		repeatFactors = nil
	}
	return nodePixelMeasurements{
		EvidenceVersion: p.Version, EvidenceSHA256: p.SHA256,
		ActivePicture: nodeActivePictureMeasurement{
			Status: p.ActivePicture.Status, SampledFrames: p.ActivePicture.SampledFrames,
			UsableSamples: p.ActivePicture.UsableSamples, BlackLumaThreshold: p.ActivePicture.BlackLumaThreshold,
			BlackLineRequiredFraction: p.ActivePicture.BlackLineRequiredFraction,
			EstimatedActiveWidth:      p.ActivePicture.EstimatedActiveWidth,
			EstimatedActiveHeight:     p.ActivePicture.EstimatedActiveHeight,
		},
		Cadence: nodeCadenceMeasurement{
			Status: measurementMeasured, WindowCounts: p.Counts, RepeatFactors: repeatFactors,
		},
	}
}

func approximatelyEqualFrameRate(left, right float64) bool {
	return math.Abs(left-right) <= 0.1
}
