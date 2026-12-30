// EventConfig identifies the publisher in the live-feed envelope.
package config

// EventConfig supplies deployment provenance on a host-local broker.
type EventConfig struct {
	Environment string `env:"EVENT_ENV" envDefault:"dev"`
}

// ValidEventEnvironment limits source stamps to the two identities in the event schemas.
func ValidEventEnvironment(env string) bool { return env == "dev" || env == "prod" }
