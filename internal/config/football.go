// Football source selection chooses one worker ingestion runtime without a fallback registry.
package config

// FootballProvider identifies the two reviewed migration sources, not an extensible registry.
type FootballProvider string

const (
	FootballProviderAPIFootball FootballProvider = "api-football"
	FootballProviderESPN        FootballProvider = "espn"
)

// FootballConfig selects which source settings and worker runtime are consumed.
// Changing this switch never transfers existing fixture authority.
type FootballConfig struct {
	Provider FootballProvider `env:"FOOTBALL_PROVIDER" envDefault:"api-football"`
}

// EffectiveProvider retains legacy behavior for directly constructed zero-value configurations.
// Environment-loaded workers always receive the explicit default from their tag.
func (c FootballConfig) EffectiveProvider() FootballProvider {
	if c.Provider == "" {
		return FootballProviderAPIFootball
	}
	return c.Provider
}

// IsESPN selects native composition only for the explicit reviewed source value.
func (c FootballConfig) IsESPN() bool { return c.EffectiveProvider() == FootballProviderESPN }

// validateFootballSource rejects misspelled selectors before unused adapter parsing or external effects.
func validateFootballSource(v *validator, cfg FootballConfig) {
	provider := cfg.EffectiveProvider()
	v.check(provider == FootballProviderAPIFootball || provider == FootballProviderESPN,
		"FOOTBALL_PROVIDER must be api-football or espn")
}
