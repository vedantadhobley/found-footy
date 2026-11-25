// VisionReuseConfig keeps exact-media observation reuse opt-in and tied to an owner-approved model revision.
package config

// VisionReuseConfig controls only admission of new reusable-observation histories.
// Recorded policies remain usable after disablement so recovery can drain safely.
type VisionReuseConfig struct {
	Enabled       bool   `env:"VISION_REUSE_ENABLED" envDefault:"false"`
	ModelRevision string `env:"VISION_REUSE_MODEL_REVISION" envDefault:""`
}
