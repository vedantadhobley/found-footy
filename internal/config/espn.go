// ESPN configuration bounds source-selected native ingestion and process-local socket admission.
package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ESPNConfig is parsed only when FOOTBALL_PROVIDER selects espn. Selection does
// not transfer existing fixture authority or bypass reviewed activation gates.
type ESPNConfig struct {
	ReaderConcurrency int `env:"ESPN_READER_CONCURRENCY" envDefault:"16"`
	// One default-off cap covers negative incident credit and fixture retirement.
	MutationsEnabled bool `env:"ESPN_MUTATIONS_ENABLED" envDefault:"false"`
	// No guessed seasons or provider-ID priority table enters the native lane.
	MembershipSeeds          string        `env:"ESPN_MEMBERSHIP_SEEDS" envDefault:""`
	MembershipTTL            time.Duration `env:"ESPN_MEMBERSHIP_TTL" envDefault:"24h"`
	LookaheadDays            int           `env:"ESPN_LOOKAHEAD_DAYS" envDefault:"30"`
	UnstartedGrace           time.Duration `env:"ESPN_UNSTARTED_GRACE" envDefault:"6h"`
	CompetitionPriorities    string        `env:"ESPN_COMPETITION_PRIORITIES" envDefault:""`
	OtherCompetitionPriority int           `env:"ESPN_OTHER_COMPETITION_PRIORITY" envDefault:"100"`
}

// MutationPermission refuses destructive runtime permission while health only
// observes recommendations. The same result configures both delivery and reconcile.
func (c ESPNConfig) MutationPermission(healthMode string) (bool, error) {
	if c.MutationsEnabled && healthMode != "enforce" {
		return false, fmt.Errorf("ESPN_MUTATIONS_ENABLED requires PROVIDER_INTEGRITY_MODE=enforce")
	}
	return c.MutationsEnabled, nil
}

// validateESPN caps the admitted readers inside each existing worker memory
// ceiling. Actual peak coverage and memory remain live-acceptance gates.
func validateESPN(v *validator, cfg ESPNConfig) {
	v.check(cfg.ReaderConcurrency >= 1 && cfg.ReaderConcurrency <= 64,
		"ESPN_READER_CONCURRENCY must be between 1 and 64")
	v.check(cfg.MembershipTTL >= time.Hour && cfg.MembershipTTL <= 7*24*time.Hour,
		"ESPN_MEMBERSHIP_TTL must be between 1h and 168h")
	v.check(cfg.LookaheadDays >= 2 && cfg.LookaheadDays <= 30, "ESPN_LOOKAHEAD_DAYS must be between 2 and 30")
	v.check(cfg.UnstartedGrace > 0 && cfg.UnstartedGrace <= 24*time.Hour, "ESPN_UNSTARTED_GRACE must be positive and at most 24h")
	v.check(cfg.OtherCompetitionPriority > 0 && cfg.OtherCompetitionPriority <= math.MaxInt32,
		"ESPN_OTHER_COMPETITION_PRIORITY must be a positive 32-bit integer")
	seeds, err := cfg.Seeds()
	v.check(err == nil && len(seeds) > 0, "ESPN_MEMBERSHIP_SEEDS must contain explicit unique slug:season pairs when espn is selected")
	_, err = cfg.Priorities()
	v.check(err == nil, "ESPN_COMPETITION_PRIORITIES must contain unique slug:positive-priority pairs")
}

// Seeds parses explicit reviewed league/season pairs. Selection validation
// requires a nonempty result and never guesses the current season.
func (c ESPNConfig) Seeds() ([]football.MembershipSeed, error) {
	if c.MembershipSeeds == "" {
		return nil, nil
	}
	items := strings.Split(c.MembershipSeeds, ",")
	if len(items) > 32 {
		return nil, fmt.Errorf("too many ESPN membership seeds")
	}
	seeds := make([]football.MembershipSeed, 0, len(items))
	seen := make(map[football.MembershipSeed]bool, len(items))
	for _, item := range items {
		slug, rawSeason, ok := strings.Cut(strings.TrimSpace(item), ":")
		season, err := strconv.Atoi(rawSeason)
		seed := football.MembershipSeed{Slug: slug, Season: season}
		if !ok || err != nil || seed.Validate() != nil || seen[seed] {
			return nil, fmt.Errorf("invalid ESPN membership seed")
		}
		seen[seed] = true
		seeds = append(seeds, seed)
	}
	return seeds, nil
}

// Priorities uses actual source competition routes, independently of which
// seeds supplied the participating teams. Unknown cups use the explicit fallback.
func (c ESPNConfig) Priorities() (map[string]int, error) {
	priorities := make(map[string]int)
	if c.CompetitionPriorities == "" {
		return priorities, nil
	}
	items := strings.Split(c.CompetitionPriorities, ",")
	if len(items) > 128 {
		return nil, fmt.Errorf("too many ESPN competition priorities")
	}
	for _, item := range items {
		slug, rawPriority, ok := strings.Cut(strings.TrimSpace(item), ":")
		priority, err := strconv.Atoi(rawPriority)
		if !ok || err != nil || !football.ValidFeedRoute(football.MatchRef{Source: football.SourceESPN, ID: "1"}, slug) ||
			priority < 1 || priority > math.MaxInt32 || priorities[slug] != 0 {
			return nil, fmt.Errorf("invalid ESPN competition priority")
		}
		priorities[slug] = priority
	}
	return priorities, nil
}
