// Native fixture activities keep bounded source acquisition independent of guarded canonical writes and owner starts.
package footballingest

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// FetchFixturesInput identifies a bounded actual-kickoff window and the configured native team union.
type FetchFixturesInput struct {
	From, Until time.Time
	Tracked     []football.TeamID
}

// FetchFootballFixtures validates every selected native route before returning anything for import.
func (a *Activities) FetchFootballFixtures(ctx context.Context, in FetchFixturesInput) ([]football.Match, error) {
	if a.Schedule == nil || in.From.IsZero() || !in.Until.After(in.From) || in.Until.Sub(in.From) > 14*24*time.Hour || len(in.Tracked) == 0 || len(in.Tracked) > 4096 {
		return nil, invalid("invalid native fixture window")
	}
	tracked := make(map[football.TeamID]bool, len(in.Tracked))
	for _, id := range in.Tracked {
		if id == "" {
			return nil, invalid("missing native tracked team")
		}
		tracked[id] = true
	}
	matches, err := a.Schedule.Discover(ctx, in.From, in.Until, in.Tracked)
	if err != nil {
		return nil, sourceError(err)
	}
	if matches == nil || len(matches) > 1000 {
		return nil, invalid("incomplete native fixture inventory")
	}
	seen := make(map[football.MatchRef]bool, len(matches))
	for _, match := range matches {
		if err := validMatch(match); err != nil {
			return nil, err
		}
		if seen[match.Ref] || match.Kickoff.Before(in.From) || !match.Kickoff.Before(in.Until) || (!tracked[match.Home.ID] && !tracked[match.Away.ID]) {
			return nil, invalid("native fixture inventory violated its selection boundary")
		}
		seen[match.Ref] = true
	}
	return matches, nil
}

// ImportFixturesInput freezes fetched facts and product priority for idempotent retry after a committed prefix.
type ImportFixturesInput struct {
	Matches                  []football.Match
	ObservedAt               time.Time
	ActivationWindow         time.Duration
	CompetitionPriorities    map[string]int
	OtherCompetitionPriority int
}

// ImportFootballFixtures returns every canonical identity, including noops, so a lost commit acknowledgement cannot lose effects.
func (a *Activities) ImportFootballFixtures(ctx context.Context, in ImportFixturesInput) ([]football.FixtureImportResult, error) {
	if a.Fixtures == nil || in.ObservedAt.IsZero() || len(in.Matches) > 1000 {
		return nil, invalid("invalid native fixture import")
	}
	commands := make([]football.FixtureImport, len(in.Matches))
	seen := make(map[football.MatchRef]bool, len(in.Matches))
	for i, match := range in.Matches {
		if err := validMatch(match); err != nil {
			return nil, err
		}
		if seen[match.Ref] {
			return nil, invalid("duplicate native fixture import")
		}
		seen[match.Ref] = true
		priority, ok := in.CompetitionPriorities[match.Competition.Slug]
		if !ok {
			priority = in.OtherCompetitionPriority
		}
		commands[i] = football.FixtureImport{Match: match, CompetitionPriority: priority, ObservedAt: in.ObservedAt.UTC(), ActivationWindow: in.ActivationWindow}
		if err := commands[i].Validate(); err != nil {
			return nil, invalid("invalid native fixture metadata or priority")
		}
	}
	out := make([]football.FixtureImportResult, 0, len(commands))
	for _, command := range commands {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result, err := a.Fixtures.ImportFixture(ctx, command)
		if err != nil {
			return nil, err
		}
		if !result.Binding.ValidBinding() || result.Binding.Match != command.Match.Ref {
			return nil, invalid("native import returned a conflicting binding")
		}
		out = append(out, result)
	}
	return out, nil
}

// FeedPolicyInput carries deterministic cycle time and the existing activation plus never-played grace policy.
type FeedPolicyInput struct {
	At               time.Time
	ActivationWindow time.Duration
	UnstartedGrace   time.Duration
}

// Policy converts the activity payload without consulting the wall clock.
func (in FeedPolicyInput) Policy() football.FeedPolicy {
	return football.FeedPolicy{At: in.At.UTC(), ActivationWindow: in.ActivationWindow, UnstartedGrace: in.UnstartedGrace}
}

// ListFootballFeedCandidates performs no source request and does not filter on an owner-start transition edge.
func (a *Activities) ListFootballFeedCandidates(ctx context.Context, in FeedPolicyInput) ([]football.FixtureBinding, error) {
	if a.Fixtures == nil || !validPolicy(in) {
		return nil, invalid("invalid native feed candidate request")
	}
	rows, err := a.Fixtures.ListFixtureFeedCandidates(ctx, in.At.UTC(), in.ActivationWindow)
	return validBindings(rows, err)
}

// EnsureFeedsInput carries identities, never stale routing or ownership captured before a database retry.
type EnsureFeedsInput struct {
	Bindings []football.FixtureBinding
	Policy   FeedPolicyInput
}

// EnsureFeedsOutput counts starts and already-running owners equally as successfully ensured work.
type EnsureFeedsOutput struct {
	Considered int
	Ensured    int
}

// EnsureFootballFixtureFeeds reloads guarded eligibility and safely revisits every imported or watched binding.
// Activation/demotion changes internal tracking only and does not generate a public fixture-update edge.
func (a *Activities) EnsureFootballFixtureFeeds(ctx context.Context, in EnsureFeedsInput) (EnsureFeedsOutput, error) {
	var out EnsureFeedsOutput
	if a.Fixtures == nil || a.Owners == nil || !validPolicy(in.Policy) {
		return out, invalid("invalid native feed assurance")
	}
	bindings, err := validBindings(in.Bindings, nil)
	if err != nil {
		return out, err
	}
	var failures []error
	for _, binding := range bindings {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		out.Considered++
		target, err := a.Fixtures.PrepareFixtureFeed(ctx, binding, in.Policy.Policy())
		if err != nil {
			failures = append(failures, fmt.Errorf("prepare fixture %d: %w", binding.FixtureID, err))
			continue
		}
		if target == nil {
			continue
		}
		if target.Authority.FixtureBinding != binding || target.Authority.Epoch < 1 || !validSlug(target.League) {
			failures = append(failures, invalid("native feed preparation returned a conflicting route"))
			continue
		}
		if err := a.Owners.EnsureFootballFeed(ctx, *target); err != nil {
			failures = append(failures, fmt.Errorf("ensure fixture %d: %w", binding.FixtureID, err))
			continue
		}
		out.Ensured++
	}
	return out, errors.Join(failures...)
}

// ListFootballScheduleRefresh lists retained staging identities without inferring absence from a scoreboard.
func (a *Activities) ListFootballScheduleRefresh(ctx context.Context, in FeedPolicyInput) ([]football.FixtureBinding, error) {
	if a.Fixtures == nil || !validPolicy(in) {
		return nil, invalid("invalid native schedule-refresh candidate request")
	}
	rows, err := a.Fixtures.ListFixtureScheduleRefresh(ctx, in.At.UTC())
	return validBindings(rows, err)
}

// FetchFootballFixtureRefresh reads one retained source identity independently of its obsolete kickoff date.
func (a *Activities) FetchFootballFixtureRefresh(ctx context.Context, binding football.FixtureBinding) (football.Match, error) {
	if a.Schedule == nil || !binding.ValidBinding() || binding.Match.Source != football.SourceESPN {
		return football.Match{}, invalid("invalid native fixture refresh identity")
	}
	match, err := a.Schedule.Refresh(ctx, binding.Match)
	if err != nil {
		return football.Match{}, sourceError(err)
	}
	if match.Ref != binding.Match {
		return football.Match{}, invalid("native fixture refresh changed source identity")
	}
	if err := validMatch(match); err != nil {
		return football.Match{}, err
	}
	return match, nil
}

// ApplyFixtureRefreshInput freezes source observation time before the HTTP request starts.
type ApplyFixtureRefreshInput struct {
	Match      football.Match
	ObservedAt time.Time
	Policy     FeedPolicyInput
}

// ApplyFootballFixtureRefresh commits a guarded schedule correction without reconciling incidents.
func (a *Activities) ApplyFootballFixtureRefresh(ctx context.Context, in ApplyFixtureRefreshInput) (football.FixtureImportResult, error) {
	if a.Fixtures == nil || in.ObservedAt.IsZero() || !validPolicy(in.Policy) {
		return football.FixtureImportResult{}, invalid("invalid native fixture schedule correction")
	}
	if err := validMatch(in.Match); err != nil {
		return football.FixtureImportResult{}, err
	}
	result, err := a.Fixtures.RefreshFixtureSchedule(ctx, in.Match, in.ObservedAt.UTC(), in.Policy.Policy())
	if err != nil {
		return result, err
	}
	if !result.Binding.ValidBinding() || result.Binding.Match != in.Match.Ref {
		return football.FixtureImportResult{}, invalid("native schedule correction returned a conflicting binding")
	}
	return result, nil
}

// validMatch requires the actual summary route and complete import facts before writes or owner admission.
func validMatch(match football.Match) error {
	if !football.ValidFeedRoute(match.Ref, match.Competition.Slug) {
		return invalid("missing or invalid native competition route")
	}
	command := football.FixtureImport{Match: match, CompetitionPriority: 1, ObservedAt: time.Unix(1, 0).UTC()}
	if err := command.Validate(); err != nil {
		return invalid("invalid native fixture source metadata")
	}
	return nil
}

// validPolicy rejects unbounded durations and unknown observation times at every controller entry.
func validPolicy(in FeedPolicyInput) bool {
	return in.Policy().Validate() == nil
}

// validBindings bounds worklists and rejects ambiguous canonical/source duplicates before effects begin.
func validBindings(rows []football.FixtureBinding, err error) ([]football.FixtureBinding, error) {
	if err != nil {
		return nil, err
	}
	if len(rows) > football.MaximumManagedFixtures {
		return nil, invalid("native fixture controller worklist limit exceeded")
	}
	canonical := make(map[int64]football.MatchRef, len(rows))
	sources := make(map[football.MatchRef]int64, len(rows))
	out := make([]football.FixtureBinding, 0, len(rows))
	for _, row := range rows {
		if !row.ValidBinding() || row.Match.Source != football.SourceESPN {
			return nil, invalid("invalid native fixture controller binding")
		}
		if old, ok := canonical[row.FixtureID]; ok {
			if old != row.Match {
				return nil, invalid("conflicting native canonical fixture bindings")
			}
			continue
		}
		if old, ok := sources[row.Match]; ok && old != row.FixtureID {
			return nil, invalid("conflicting native source fixture bindings")
		}
		canonical[row.FixtureID], sources[row.Match] = row.Match, row.FixtureID
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FixtureID < out[j].FixtureID })
	return out, nil
}
