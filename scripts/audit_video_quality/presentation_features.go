// presentation_features.go — Validated bounded model evidence for offline FF-081 planning.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
)

const (
	presentationModel                   = "gemma-4-12b"
	maximumPresentationEvidenceFileSize = 16 << 20
)

type presentationFeatureEvidence struct {
	Status      string
	Features    plannerPresentationFeatures
	Explanation string
}

type presentationEvidenceObservation struct {
	CaptureType string `json:"capture_type"`
	Structural  struct {
		Kind string `json:"kind"`
	} `json:"structural_frame"`
	PersistentMarks []struct {
		Kind string `json:"kind"`
	} `json:"persistent_marks"`
}

type presentationEvidenceRow struct {
	Name            string                          `json:"name"`
	ReasoningEffort string                          `json:"reasoning_effort"`
	PromptSHA256    string                          `json:"prompt_sha256"`
	SchemaSHA256    string                          `json:"schema_sha256"`
	ImageSHA256     []string                        `json:"image_sha256"`
	Model           string                          `json:"model"`
	Error           string                          `json:"error"`
	Observation     presentationEvidenceObservation `json:"observation"`
}

// readPresentationFeatureEvidence accepts concatenated benchmark NDJSON. A
// failed request remains an explicit failed observation; it never becomes a
// clean presentation profile.
func readPresentationFeatureEvidence(path string) (map[string]presentationFeatureEvidence, error) {
	if path == "" {
		return nil, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat presentation evidence: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maximumPresentationEvidenceFileSize {
		return nil, fmt.Errorf("presentation evidence must be a regular file no larger than %d bytes", maximumPresentationEvidenceFileSize)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open presentation evidence: %w", err)
	}
	defer file.Close()

	result := make(map[string]presentationFeatureEvidence)
	var promptDigest, schemaDigest string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	for line := 1; scanner.Scan(); line++ {
		var row presentationEvidenceRow
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("decode presentation evidence line %d: %w", line, err)
		}
		// Benchmark headers and completion sentinels deliberately have no name.
		if row.Name == "" {
			continue
		}
		if _, duplicate := result[row.Name]; duplicate {
			return nil, fmt.Errorf("duplicate presentation evidence asset %s", row.Name)
		}
		if row.ReasoningEffort != "none" {
			return nil, fmt.Errorf("presentation evidence asset %s uses reasoning %q", row.Name, row.ReasoningEffort)
		}
		if !validHexDigest(row.PromptSHA256, 32) || !validHexDigest(row.SchemaSHA256, 32) || len(row.ImageSHA256) != 3 {
			return nil, fmt.Errorf("presentation evidence asset %s has invalid provenance", row.Name)
		}
		for _, digest := range row.ImageSHA256 {
			if !validHexDigest(digest, 32) {
				return nil, fmt.Errorf("presentation evidence asset %s has invalid image digest", row.Name)
			}
		}
		if promptDigest == "" {
			promptDigest, schemaDigest = row.PromptSHA256, row.SchemaSHA256
		} else if promptDigest != row.PromptSHA256 || schemaDigest != row.SchemaSHA256 {
			return nil, fmt.Errorf("presentation evidence mixes prompt or schema versions")
		}
		if row.Error != "" {
			if len(row.Error) > 1024 {
				return nil, fmt.Errorf("presentation evidence asset %s has oversized error", row.Name)
			}
			result[row.Name] = presentationFeatureEvidence{
				Status: "request_failed", Explanation: "model request failed; presentation remains unknown: " + row.Error,
			}
			continue
		}
		if row.Model != presentationModel {
			return nil, fmt.Errorf("presentation evidence asset %s uses model %q", row.Name, row.Model)
		}
		features, err := presentationFeaturesFromObservation(row.Observation)
		if err != nil {
			return nil, fmt.Errorf("presentation evidence asset %s: %w", row.Name, err)
		}
		result[row.Name] = presentationFeatureEvidence{
			Status: "measured", Features: features,
			Explanation: "bounded positive observations from gemma-4-12b; zero values are unknown, not proof of cleanliness",
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read presentation evidence: %w", err)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("empty presentation feature evidence")
	}
	return result, nil
}

func presentationFeaturesFromObservation(observation presentationEvidenceObservation) (plannerPresentationFeatures, error) {
	features := plannerPresentationFeatures{Measured: true}
	switch observation.CaptureType {
	case "direct_broadcast", "unknown":
	case "camera_filming_display", "software_player_capture", "stadium_or_fan_camera":
		features.CaptureDefect = true
	default:
		return plannerPresentationFeatures{}, fmt.Errorf("invalid capture type %q", observation.CaptureType)
	}
	switch observation.Structural.Kind {
	case "none":
	case "structural_frame":
		features.StructuralFrame = true
	default:
		return plannerPresentationFeatures{}, fmt.Errorf("invalid structural frame %q", observation.Structural.Kind)
	}
	for _, mark := range observation.PersistentMarks {
		switch mark.Kind {
		case "third_party_watermark":
			features.ThirdPartyWatermarks++
		case "editorial_overlay":
			features.EditorialOverlays++
		case "scorebug", "broadcaster_brand", "unknown":
		default:
			return plannerPresentationFeatures{}, fmt.Errorf("invalid persistent mark %q", mark.Kind)
		}
	}
	return features, nil
}
