// node_features_test.go — Factual node extraction stays independent of keeper policy.
package main

import (
	"bytes"
	"encoding/json"
	"testing"

	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
)

// TestExtractNodeFeatureSeparatesReportedAndUnmeasuredFacts prevents encoded
// metadata from masquerading as pixel-derived evidence.
func TestExtractNodeFeatureSeparatesReportedAndUnmeasuredFacts(t *testing.T) {
	item := asset{
		eventID: "event", fixtureID: 42, id: "asset", md5: "abcd", firstSeenAt: "now",
		hashVersion: dvideo.CurrentFrameHashVersion(0.1), frameHashes: []uint64{1, 2, 3},
		width: 1920, height: 1080, durationMS: 12_000, fileSizeBytes: 4_000_000,
		bitrate: 2_400_000, frameRate: 60, popularity: 7, observedPopularity: 3,
		verified: true, ownVerified: boolPointer(true), shareState: "active", shareID: "share",
	}
	got, err := extractNodeFeature(item, pixelFeatureEvidence{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Technical.EncodedPixelArea != 1920*1080 || got.Technical.EncodedAspectRatio != 16.0/9.0 {
		t.Fatalf("encoded geometry = %+v", got.Technical)
	}
	if got.Technical.ReportedFrameRate == nil || *got.Technical.ReportedFrameRate != 60 ||
		got.PixelMeasurements.Cadence.Status != measurementReportedOnly {
		t.Fatalf("reported cadence was lost or promoted: %+v", got)
	}
	if got.PixelMeasurements.ActivePicture.Status != string(measurementNotMeasured) ||
		got.PresentationEvidence.Status != measurementNotMeasured {
		t.Fatalf("missing pixel evidence was invented: %+v", got)
	}
	if !got.Lifecycle.CurrentSelectedShare || got.Lifecycle.ObjectReclaimed ||
		got.Recurrence.StoredDirectSupport != 7 ||
		got.Recurrence.ExactObservations != 3 {
		t.Fatalf("node state = %+v", got)
	}
}

func boolPointer(value bool) *bool { return &value }

// TestNodeFeatureReportIncludesTerminalNodes keeps superseded and reclaimed
// MD5 variants in the evidence layer even when they are not playable.
func TestNodeFeatureReportIncludesTerminalNodes(t *testing.T) {
	assets := []asset{
		{eventID: "b", id: "root", md5: "bb", shareState: "active", shareID: "s"},
		{eventID: "a", id: "old", md5: "aa", supersededBy: "root", objectReclaimedAt: "then"},
	}
	report, err := extractNodeFeatureReport(assets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Nodes != 2 || report.Summary.SelectedRoots != 1 ||
		report.Summary.SupersededNodes != 1 || report.Summary.ReclaimedObjects != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	if report.Nodes[0].AssetID != "old" || report.Nodes[1].AssetID != "root" {
		t.Fatalf("unstable node order: %+v", report.Nodes)
	}
}

// TestNodeFeatureOutputAndFlags pin the isolated report boundary.
func TestNodeFeatureOutputAndFlags(t *testing.T) {
	if validateNodeFeatureFlags(true, false, false) != nil ||
		validateNodeFeatureFlags(true, false, true) == nil || validateNodeFeatureFlags(false, true) != nil {
		t.Fatal("invalid node-feature flag validation")
	}
	item := asset{eventID: "event", id: "asset", md5: "aa"}
	var output bytes.Buffer
	if err := writeNodeFeaturesJSON(&output, []asset{item}, nil); err != nil {
		t.Fatal(err)
	}
	var report nodeFeatureReport
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Experiment != nodeFeatureExperiment || len(report.Nodes) != 1 {
		t.Fatalf("report = %+v", report)
	}
}
