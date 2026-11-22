// Media discovery settings keep optional sources separate from football authority.
package config

// MediaDiscoveryConfig enables the ESPN catalog only after access acceptance.
// Region is explicit: timezone and fixture nationality do not establish rights.
type MediaDiscoveryConfig struct {
	ESPNEnabled bool   `env:"MEDIA_ESPN_ENABLED" envDefault:"false"`
	Country     string `env:"MEDIA_COUNTRY" envDefault:""`
	Device      string `env:"MEDIA_DEVICE" envDefault:"desktop"`
}

// validateMediaDiscovery refuses an enabled source without a concrete context.
func validateMediaDiscovery(v *validator, cfg MediaDiscoveryConfig) {
	if !cfg.ESPNEnabled && cfg.Country == "" {
		return
	}
	v.check(len(cfg.Country) == 2 && cfg.Country[0] >= 'A' && cfg.Country[0] <= 'Z' && cfg.Country[1] >= 'A' && cfg.Country[1] <= 'Z',
		"MEDIA_COUNTRY must be an explicit uppercase two-letter country when ESPN media is enabled")
	v.check(cfg.Device == "desktop", "MEDIA_DEVICE must be desktop for the supported ESPN media delivery path")
}
