// VisionReuseConfig keeps exact-media observation reuse opt-in and tied to an explicit cache epoch.
package config

// VisionReuseConfig controls only admission of new reusable-observation histories.
// Recorded policies remain usable after disablement so recovery can drain safely.
type VisionReuseConfig struct {
	Enabled bool `env:"VISION_REUSE_ENABLED" envDefault:"false"`
	// ModelRevision is currently a manual cache epoch under the fixed-12B assumption,
	// not a gateway-verified deployment identity. Automatic invalidation is deferred.
	ModelRevision string `env:"VISION_REUSE_MODEL_REVISION" envDefault:""`
}
