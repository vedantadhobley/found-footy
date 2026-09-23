// node_features.go — Policy-free per-MD5 facts for FF-081 historical replay.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

const nodeFeatureExperiment = "video-node-features-v1"

type measurementStatus string

const (
	measurementNotMeasured  measurementStatus = "not_measured"
	measurementReportedOnly measurementStatus = "reported_only"
	measurementMeasured     measurementStatus = "measured"
)

// nodeFeatureReport keeps factual node evidence separate from graph edges and
// selection policy. Every input MD5 appears exactly once.
type nodeFeatureReport struct {
	Experiment string             `json:"experiment"`
	Scope      string             `json:"scope"`
	Summary    nodeFeatureSummary `json:"summary"`
	Nodes      []nodeFeature      `json:"nodes"`
}

type nodeFeatureSummary struct {
	Nodes                    int `json:"nodes"`
	SelectedRoots            int `json:"selected_roots"`
	SupersededNodes          int `json:"superseded_nodes"`
	CurrentSelectedShares    int `json:"current_selected_shares"`
	ReclaimedObjects         int `json:"reclaimed_objects"`
	MissingReportedFrameRate int `json:"missing_reported_frame_rate"`
	MissingBitrate           int `json:"missing_bitrate"`
	MissingOwnVerification   int `json:"missing_own_verification"`
	NodesWithPixelEvidence   int `json:"nodes_with_pixel_evidence"`
	NodesWithBlackPadding    int `json:"nodes_with_black_padding"`
	NodesWithRepeatEvidence  int `json:"nodes_with_repeat_evidence"`
}

type nodeFeature struct {
	EventID              string                   `json:"event_id"`
	FixtureID            int64                    `json:"fixture_id"`
	AssetID              string                   `json:"asset_id"`
	MD5                  string                   `json:"md5"`
	FirstSeenAt          string                   `json:"first_seen_at"`
	HashVersion          string                   `json:"hash_version"`
	HashSamples          int                      `json:"hash_samples"`
	Technical            nodeTechnicalFeatures    `json:"technical"`
	Reliability          nodeReliabilityFeatures  `json:"reliability"`
	Recurrence           nodeRecurrenceFeatures   `json:"recurrence"`
	Lifecycle            nodeLifecycleFeatures    `json:"lifecycle"`
	PixelMeasurements    nodePixelMeasurements    `json:"pixel_measurements"`
	PresentationEvidence nodePresentationEvidence `json:"presentation_evidence"`
}

type nodeTechnicalFeatures struct {
	EncodedWidth              int      `json:"encoded_width"`
	EncodedHeight             int      `json:"encoded_height"`
	EncodedPixelArea          int64    `json:"encoded_pixel_area"`
	EncodedAspectRatio        float64  `json:"encoded_aspect_ratio"`
	DurationMS                int      `json:"duration_ms"`
	FileSizeBytes             int64    `json:"file_size_bytes"`
	BitrateBPS                *int     `json:"bitrate_bps"`
	ReportedFrameRate         *float64 `json:"reported_frame_rate"`
	SpatialBitsPerPixelSecond *float64 `json:"spatial_bits_per_pixel_second"`
	BitsPerPixelFrame         *float64 `json:"bits_per_pixel_frame"`
}

type nodeReliabilityFeatures struct {
	EffectiveTimestampVerified bool  `json:"effective_timestamp_verified"`
	OwnTimestampVerified       *bool `json:"own_timestamp_verified"`
}

type nodeRecurrenceFeatures struct {
	StoredDirectSupport int `json:"stored_direct_support"`
	ExactObservations   int `json:"exact_observations"`
}

type nodeLifecycleFeatures struct {
	SelectedRoot         bool   `json:"selected_root"`
	SupersededBy         string `json:"superseded_by,omitempty"`
	ShareID              string `json:"share_id,omitempty"`
	ShareState           string `json:"share_state"`
	ObjectReclaimed      bool   `json:"object_reclaimed"`
	EventRemoved         bool   `json:"event_removed"`
	CurrentSelectedShare bool   `json:"current_selected_share"`
}

// nodePixelMeasurements makes missing pixel-derived evidence explicit. The
// CSV corpus contains encoded metadata and dHashes, not source frames.
type nodePixelMeasurements struct {
	EvidenceVersion string                       `json:"evidence_version,omitempty"`
	EvidenceSHA256  string                       `json:"evidence_sha256,omitempty"`
	ActivePicture   nodeActivePictureMeasurement `json:"active_picture"`
	Cadence         nodeCadenceMeasurement       `json:"cadence"`
}

type nodeActivePictureMeasurement struct {
	Status                    string  `json:"status"`
	SampledFrames             int     `json:"sampled_frames,omitempty"`
	UsableSamples             int     `json:"usable_samples,omitempty"`
	BlackLumaThreshold        int     `json:"black_luma_threshold,omitempty"`
	BlackLineRequiredFraction float64 `json:"black_line_required_fraction,omitempty"`
	EstimatedActiveWidth      int     `json:"estimated_active_width,omitempty"`
	EstimatedActiveHeight     int     `json:"estimated_active_height,omitempty"`
}

type nodeCadenceMeasurement struct {
	Status        measurementStatus `json:"status"`
	WindowCounts  map[string]int    `json:"window_counts,omitempty"`
	RepeatFactors map[int]int       `json:"repeat_factors,omitempty"`
}

// nodePresentationEvidence prevents an absent model observation from being
// serialized as a clean presentation.
type nodePresentationEvidence struct {
	Status measurementStatus `json:"status"`
}

// validateNodeFeatureFlags keeps the factual export mutually exclusive with
// every report that applies graph or selection policy.
func validateNodeFeatureFlags(enabled bool, other ...bool) error {
	if !enabled {
		return nil
	}
	for _, value := range other {
		if value {
			return fmt.Errorf("node-features-json cannot be combined with another output mode")
		}
	}
	return nil
}

// writeNodeFeaturesJSON emits every retained input node without graph
// traversal, model inference, database access, or keeper selection.
func writeNodeFeaturesJSON(w io.Writer, assets []asset, pixelEvidence map[string]pixelFeatureEvidence) error {
	report, err := extractNodeFeatureReport(assets, pixelEvidence)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("write node feature report: %w", err)
	}
	return nil
}

func extractNodeFeatureReport(assets []asset, pixelEvidence map[string]pixelFeatureEvidence) (nodeFeatureReport, error) {
	report := nodeFeatureReport{
		Experiment: nodeFeatureExperiment,
		Scope:      "all_retained_md5_nodes; factual_evidence_only; no_graph_or_selection_decisions",
	}
	seen := make(map[string]bool, len(assets))
	matchedEvidence := make(map[string]bool, len(pixelEvidence))
	for _, item := range assets {
		if item.id == "" || item.eventID == "" || item.md5 == "" {
			return report, fmt.Errorf("node is missing event, asset, or MD5 identity")
		}
		if seen[item.id] {
			return report, fmt.Errorf("duplicate asset %q", item.id)
		}
		seen[item.id] = true
		evidence, measured := pixelEvidence[item.md5]
		if measured {
			matchedEvidence[item.md5] = true
		}
		feature, err := extractNodeFeature(item, evidence, measured)
		if err != nil {
			return report, fmt.Errorf("asset %s: %w", item.id, err)
		}
		report.Nodes = append(report.Nodes, feature)
		report.Summary.Nodes++
		if feature.Lifecycle.SelectedRoot {
			report.Summary.SelectedRoots++
		} else {
			report.Summary.SupersededNodes++
		}
		if feature.Lifecycle.CurrentSelectedShare {
			report.Summary.CurrentSelectedShares++
		}
		if feature.Lifecycle.ObjectReclaimed {
			report.Summary.ReclaimedObjects++
		}
		if feature.Technical.ReportedFrameRate == nil {
			report.Summary.MissingReportedFrameRate++
		}
		if feature.Technical.BitrateBPS == nil {
			report.Summary.MissingBitrate++
		}
		if feature.Reliability.OwnTimestampVerified == nil {
			report.Summary.MissingOwnVerification++
		}
		if measured {
			report.Summary.NodesWithPixelEvidence++
			if feature.PixelMeasurements.ActivePicture.Status == "measured_persistent_black_padding" {
				report.Summary.NodesWithBlackPadding++
			}
			if feature.PixelMeasurements.Cadence.RepeatFactors != nil {
				report.Summary.NodesWithRepeatEvidence++
			}
		}
	}
	for md5 := range pixelEvidence {
		if !matchedEvidence[md5] {
			return report, fmt.Errorf("pixel evidence MD5 %s has no corpus node", md5)
		}
	}
	sort.Slice(report.Nodes, func(i, j int) bool {
		if report.Nodes[i].EventID != report.Nodes[j].EventID {
			return report.Nodes[i].EventID < report.Nodes[j].EventID
		}
		return report.Nodes[i].AssetID < report.Nodes[j].AssetID
	})
	return report, nil
}

func extractNodeFeature(item asset, evidence pixelFeatureEvidence, measured bool) (nodeFeature, error) {
	technical := nodeTechnicalFeatures{
		EncodedWidth: item.width, EncodedHeight: item.height,
		EncodedPixelArea: int64(item.width) * int64(item.height),
		DurationMS:       item.durationMS, FileSizeBytes: item.fileSizeBytes,
	}
	if item.height > 0 {
		technical.EncodedAspectRatio = float64(item.width) / float64(item.height)
	}
	if item.bitrate > 0 {
		value := item.bitrate
		technical.BitrateBPS = &value
		density := item.spatialBitrateDensity()
		technical.SpatialBitsPerPixelSecond = &density
	}
	cadenceStatus := measurementNotMeasured
	if item.frameRate > 0 {
		value := item.frameRate
		technical.ReportedFrameRate = &value
		cadenceStatus = measurementReportedOnly
		if item.bitrate > 0 {
			perFrame := item.bitsPerPixelFrame()
			technical.BitsPerPixelFrame = &perFrame
		}
	}
	selected := item.supersededBy == ""
	reclaimed := item.objectReclaimedAt != ""
	currentShare := selected && !item.eventRemoved && item.shareState == "active" && item.shareID != ""
	pixels := nodePixelMeasurements{
		ActivePicture: nodeActivePictureMeasurement{Status: string(measurementNotMeasured)},
		Cadence:       nodeCadenceMeasurement{Status: cadenceStatus},
	}
	if measured {
		if item.frameRate > 0 && !approximatelyEqualFrameRate(item.frameRate, evidence.ReportedFPS) {
			return nodeFeature{}, fmt.Errorf("reported frame rate %.6f disagrees with pixel evidence %.6f", item.frameRate, evidence.ReportedFPS)
		}
		pixels = evidence.nodeMeasurement()
	}
	return nodeFeature{
		EventID: item.eventID, FixtureID: item.fixtureID, AssetID: item.id, MD5: item.md5,
		FirstSeenAt: item.firstSeenAt, HashVersion: string(item.hashVersion), HashSamples: len(item.frameHashes),
		Technical: technical,
		Reliability: nodeReliabilityFeatures{
			EffectiveTimestampVerified: item.verified, OwnTimestampVerified: item.ownVerified,
		},
		Recurrence: nodeRecurrenceFeatures{
			StoredDirectSupport: item.popularity, ExactObservations: item.observedPopularity,
		},
		Lifecycle: nodeLifecycleFeatures{
			SelectedRoot: selected, SupersededBy: item.supersededBy, ShareID: item.shareID,
			ShareState: item.shareState, ObjectReclaimed: reclaimed, EventRemoved: item.eventRemoved,
			CurrentSelectedShare: currentShare,
		},
		PixelMeasurements:    pixels,
		PresentationEvidence: nodePresentationEvidence{Status: measurementNotMeasured},
	}, nil
}
