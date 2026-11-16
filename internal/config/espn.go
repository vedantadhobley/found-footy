// ESPN runtime configuration keeps native readers opt-in and bounds their process-local socket admission.
package config

// ESPNConfig registers native ownership only when explicitly enabled. It does
// not transfer authority or replace the production ingestion schedules.
type ESPNConfig struct {
	Enabled           bool `env:"ESPN_RUNTIME_ENABLED" envDefault:"false"`
	ReaderConcurrency int  `env:"ESPN_READER_CONCURRENCY" envDefault:"16"`
}

// validateESPN caps the admitted readers inside each existing worker memory
// ceiling. Actual peak coverage and memory remain live-acceptance gates.
func validateESPN(v *validator, cfg ESPNConfig) {
	v.check(cfg.ReaderConcurrency >= 1 && cfg.ReaderConcurrency <= 64,
		"ESPN_READER_CONCURRENCY must be between 1 and 64")
}
