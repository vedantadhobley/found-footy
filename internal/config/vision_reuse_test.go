// Observation reuse configuration tests prevent implicit production activation or cross-binary coupling.
package config

import (
	"strings"
	"testing"
)

// TestVisionReuseDefaultsOff preserves the ordinary validation path without a revision.
func TestVisionReuseDefaultsOff(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("VISION_REUSE_ENABLED", "")
	t.Setenv("VISION_REUSE_MODEL_REVISION", "")
	cfg, err := LoadFor(BinaryWorker)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.VisionReuse.Enabled || cfg.VisionReuse.ModelRevision != "" {
		t.Fatal("reuse must default off without a revision")
	}
}

// TestVisionReuseRequiresRevision rejects unsafe or ambiguous operator identities.
func TestVisionReuseRequiresRevision(t *testing.T) {
	for _, revision := range []string{"", " contains-spaces", "revision\n", strings.Repeat("x", 129)} {
		t.Run(revision, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			t.Setenv("VISION_REUSE_ENABLED", "true")
			t.Setenv("VISION_REUSE_MODEL_REVISION", revision)
			if _, err := LoadFor(BinaryWorker); err == nil || !strings.Contains(err.Error(), "VISION_REUSE_MODEL_REVISION") {
				t.Fatalf("error = %v, want revision validation", err)
			}
		})
	}
	setValidWorkerEnvironment(t)
	t.Setenv("VISION_REUSE_ENABLED", "true")
	t.Setenv("VISION_REUSE_MODEL_REVISION", "unit-test-contract:v1")
	if _, err := LoadFor(BinaryWorker); err != nil {
		t.Fatal(err)
	}
}

// TestVisionReuseIsWorkerOnly leaves API and migration processes independent of OCR controls.
func TestVisionReuseIsWorkerOnly(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("VISION_REUSE_ENABLED", "not-a-boolean")
	if _, err := LoadFor(BinaryAPI); err != nil {
		t.Fatal(err)
	}
}
