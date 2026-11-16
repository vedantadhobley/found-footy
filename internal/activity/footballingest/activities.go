// Package footballingest separates native schedule acquisition, canonical writes and recoverable owner assurance.
package footballingest

import (
	"context"
	"errors"
	"math"
	"time"

	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/activity/ingest"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// Schedule is the bounded ESPN HTTP surface; source reads never allocate canonical identities.
type Schedule interface {
	ingest.ESPNSchedule
	Refresh(context.Context, football.MatchRef) (football.Match, error)
}

// MembershipStore preserves each configured seed independently across source failures.
type MembershipStore interface {
	LoadMembership(context.Context, football.MembershipSeed) (*football.MembershipRoster, error)
	ReplaceMembership(context.Context, football.MembershipRoster) error
}

// FixtureStore admits native schedule facts without bypassing source ownership or played-proof guards.
type FixtureStore interface {
	ImportFixture(context.Context, football.FixtureImport) (football.FixtureImportResult, error)
	PrepareFixtureFeed(context.Context, football.FixtureBinding, football.FeedPolicy) (*football.FeedTarget, error)
	ListFixtureFeedCandidates(context.Context, time.Time, time.Duration) ([]football.FixtureBinding, error)
	ListFixtureScheduleRefresh(context.Context, time.Time) ([]football.FixtureBinding, error)
	RefreshFixtureSchedule(context.Context, football.Match, time.Time, football.FeedPolicy) (football.FixtureImportResult, error)
}

// OwnerEnsurer starts the deterministic owner or accepts an already-running owner.
type OwnerEnsurer interface {
	EnsureFootballFeed(context.Context, football.FeedTarget) error
}

// Config freezes source selection and product policy into each new workflow's history.
type Config struct {
	Seeds                    []football.MembershipSeed
	MembershipTTL            time.Duration
	ActivationWindow         time.Duration
	UnstartedGrace           time.Duration
	LookaheadDays            int
	CompetitionPriorities    map[string]int
	OtherCompetitionPriority int
	CompletedFixtureDates    int
}

// Activities contains injectable dependencies only; construction creates no schedules or background work.
type Activities struct {
	Schedule    Schedule
	Memberships MembershipStore
	Fixtures    FixtureStore
	Owners      OwnerEnsurer
	Config      Config
}

// GetFootballIngestConfig returns a validated copy instead of reading environment inside workflow code.
func (a *Activities) GetFootballIngestConfig(context.Context) (Config, error) {
	cfg := a.Config
	if len(cfg.Seeds) < 1 || len(cfg.Seeds) > 32 || cfg.MembershipTTL <= 0 || cfg.MembershipTTL > 7*24*time.Hour ||
		cfg.ActivationWindow < 0 || cfg.ActivationWindow > 24*time.Hour || cfg.UnstartedGrace <= 0 || cfg.UnstartedGrace > 24*time.Hour ||
		cfg.LookaheadDays < 1 || cfg.LookaheadDays > 30 || cfg.OtherCompetitionPriority < 1 || cfg.OtherCompetitionPriority > math.MaxInt32 ||
		cfg.CompletedFixtureDates < 1 {
		return Config{}, invalid("invalid native ingestion configuration")
	}
	seen := make(map[football.MembershipSeed]bool, len(cfg.Seeds))
	for _, seed := range cfg.Seeds {
		if !validSeed(seed) || seen[seed] {
			return Config{}, invalid("invalid or duplicate native membership seed")
		}
		seen[seed] = true
	}
	cfg.Seeds = append([]football.MembershipSeed(nil), cfg.Seeds...)
	priorities := make(map[string]int, len(cfg.CompetitionPriorities))
	for slug, priority := range cfg.CompetitionPriorities {
		if !validSlug(slug) || priority < 1 || priority > math.MaxInt32 {
			return Config{}, invalid("invalid native competition priority")
		}
		priorities[slug] = priority
	}
	cfg.CompetitionPriorities = priorities
	return cfg, nil
}

// MembershipInput fixes a seed, observation time and cache lifetime for retries.
type MembershipInput struct {
	Seed football.MembershipSeed
	At   time.Time
	TTL  time.Duration
}

// MembershipOutput distinguishes a successful refresh from preserved stale coverage.
type MembershipOutput struct {
	Roster    football.MembershipRoster
	Refreshed bool
	Stale     bool
}

// RefreshFootballMembership never clears coverage on source failure or infers a season from the calendar.
// Stale fallback keeps its original timestamp so a later invocation tries again.
func (a *Activities) RefreshFootballMembership(ctx context.Context, in MembershipInput) (MembershipOutput, error) {
	var out MembershipOutput
	if a.Schedule == nil || a.Memberships == nil || !validSeed(in.Seed) || in.At.IsZero() || in.TTL <= 0 || in.TTL > 7*24*time.Hour {
		return out, invalid("invalid native membership request")
	}
	cached, err := a.Memberships.LoadMembership(ctx, in.Seed)
	if err != nil {
		return out, err
	}
	if cached != nil && !validRoster(*cached, in.Seed) {
		return out, invalid("invalid cached native membership")
	}
	if cached != nil && in.At.Sub(cached.RefreshedAt) < in.TTL {
		return MembershipOutput{Roster: *cached}, nil
	}
	teams, err := a.Schedule.Membership(ctx, in.Seed.Slug, in.Seed.Season)
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if cached != nil {
			return MembershipOutput{Roster: *cached, Stale: true}, nil
		}
		return out, sourceError(err)
	}
	roster := football.MembershipRoster{Seed: in.Seed, Teams: teams, RefreshedAt: in.At.UTC()}
	if !validRoster(roster, in.Seed) {
		if cached != nil {
			return MembershipOutput{Roster: *cached, Stale: true}, nil
		}
		return out, invalid("incomplete native membership response")
	}
	if err := a.Memberships.ReplaceMembership(ctx, roster); err != nil {
		return out, err
	}
	// Another workflow can commit a newer successful roster during this HTTP
	// request. Storage rejects the older replacement; discovery must use that
	// winning durable roster rather than the locally fetched loser.
	winner, err := a.Memberships.LoadMembership(ctx, in.Seed)
	if err != nil {
		return out, err
	}
	if winner == nil || !validRoster(*winner, in.Seed) || winner.RefreshedAt.Before(in.At) {
		return out, errors.New("native membership commit is not durably readable")
	}
	return MembershipOutput{Roster: *winner, Refreshed: true}, nil
}

// validSeed accepts explicit source seasons and validated ESPN route slugs only.
func validSeed(seed football.MembershipSeed) bool {
	return seed.Validate() == nil && seed.Season >= 1900 && seed.Season <= 9999
}

// validSlug excludes URL controls before any stored route can reach a reader.
func validSlug(slug string) bool {
	return football.ValidFeedRoute(football.MatchRef{Source: football.SourceESPN, ID: "1"}, slug)
}

// validRoster rejects truncated substitutes, duplicate membership and blank participant names.
func validRoster(roster football.MembershipRoster, seed football.MembershipSeed) bool {
	return roster.Seed == seed && roster.Validate() == nil
}

// invalid prevents deterministic bad commands from consuming repeated activity attempts.
func invalid(message string) error {
	return temporal.NewNonRetryableApplicationError(message, "football_ingest_invalid", nil)
}

// sourceError keeps backoff in Temporal and does not spin retries inside the HTTP adapter.
func sourceError(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	opts := temporal.ApplicationErrorOptions{Cause: err}
	var source *espn.ScheduleError
	if errors.As(err, &source) {
		switch source.Reason {
		case espn.ScheduleTransport, espn.ScheduleRateLimited:
			opts.NonRetryable = false
		case espn.ScheduleHTTP:
			opts.NonRetryable = source.HTTPStatus < 500 && source.HTTPStatus != 408
		default:
			opts.NonRetryable = true
		}
		if source.RetryAfter > 0 {
			opts.NextRetryDelay = min(source.RetryAfter, 24*time.Hour)
		}
	}
	return temporal.NewApplicationErrorWithOptions("native ESPN schedule acquisition failed", "football_ingest_source", opts)
}
