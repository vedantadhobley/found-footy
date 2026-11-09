// ESPN import composes native membership/discovery and guarded storage without registering a production activity.
package ingest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ESPNSchedule reads only native source identities; no API-Football IDs or name matching enter discovery.
type ESPNSchedule interface {
	Membership(context.Context, string, int) ([]football.Team, error)
	Discover(context.Context, time.Time, time.Time, []football.TeamID) ([]football.Match, error)
}

// ESPNFixtureStore is the atomic canonical import boundary, not a live reconciliation interface.
type ESPNFixtureStore interface {
	ImportFixture(context.Context, football.FixtureImport) (football.FixtureImportResult, error)
}

// ESPNMembershipSeed requires an explicit source season; calendar and European seasons differ.
type ESPNMembershipSeed struct {
	Slug   string
	Season int
}

// ESPNImportPlan carries a bounded kickoff interval and explicit new-competition
// ordering policy. Membership seeds choose teams, never the competitions in
// which those teams' fixtures are accepted.
type ESPNImportPlan struct {
	Seeds                    []ESPNMembershipSeed
	From, Until, ObservedAt  time.Time
	ActivationWindow         time.Duration
	CompetitionPriorities    map[football.CompetitionID]int
	OtherCompetitionPriority int
}

// ESPNImport composes the implemented path for isolated acceptance. It is not
// constructed by the worker or called by the current IngestWorkflow.
type ESPNImport struct {
	Schedule ESPNSchedule
	Fixtures ESPNFixtureStore
}

// Run fetches all inventories before writing. Failure never deletes missing
// fixtures or replaces a durable roster with an empty response. Individual
// fixtures commit atomically; a later storage failure may leave an imported
// prefix, which a retry safely revisits by source identity.
func (a ESPNImport) Run(ctx context.Context, plan ESPNImportPlan) ([]football.FixtureImportResult, error) {
	if a.Schedule == nil || a.Fixtures == nil || len(plan.Seeds) == 0 || len(plan.Seeds) > 32 ||
		plan.From.IsZero() || !plan.Until.After(plan.From) || plan.Until.Sub(plan.From) > 14*24*time.Hour ||
		plan.ObservedAt.IsZero() || plan.ActivationWindow < 0 || plan.ActivationWindow > 24*time.Hour ||
		plan.OtherCompetitionPriority < 1 || plan.OtherCompetitionPriority > math.MaxInt32 {
		return nil, errors.New("ingest: invalid ESPN import plan")
	}
	for _, priority := range plan.CompetitionPriorities {
		if priority < 1 || priority > math.MaxInt32 {
			return nil, errors.New("ingest: invalid ESPN competition priority")
		}
	}
	for _, seed := range plan.Seeds {
		if seed.Slug == "" || seed.Season < 1 {
			return nil, errors.New("ingest: invalid ESPN membership seed")
		}
	}
	tracked := make(map[football.TeamID]bool)
	for _, seed := range plan.Seeds {
		members, err := a.Schedule.Membership(ctx, seed.Slug, seed.Season)
		if err != nil {
			return nil, fmt.Errorf("ingest ESPN membership: %w", err)
		}
		if len(members) == 0 {
			return nil, errors.New("ingest: empty ESPN membership")
		}
		for _, member := range members {
			if member.ID == "" {
				return nil, errors.New("ingest: missing ESPN team identity")
			}
			tracked[member.ID] = true
		}
	}
	ids := make([]football.TeamID, 0, len(tracked))
	for id := range tracked {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	matches, err := a.Schedule.Discover(ctx, plan.From, plan.Until, ids)
	if err != nil {
		return nil, fmt.Errorf("ingest ESPN fixtures: %w", err)
	}
	if matches == nil || len(matches) > 1000 {
		return nil, errors.New("ingest: invalid ESPN fixture inventory")
	}
	commands := make([]football.FixtureImport, len(matches))
	seen := make(map[football.MatchRef]bool, len(matches))
	for i, match := range matches {
		if seen[match.Ref] || match.Kickoff.Before(plan.From) || !match.Kickoff.Before(plan.Until) || (!tracked[match.Home.ID] && !tracked[match.Away.ID]) {
			return nil, errors.New("ingest: ESPN discovery returned an invalid member or duplicate")
		}
		seen[match.Ref] = true
		priority, exists := plan.CompetitionPriorities[match.Competition.ID]
		if !exists {
			priority = plan.OtherCompetitionPriority
		}
		commands[i] = football.FixtureImport{Match: match, CompetitionPriority: priority, ObservedAt: plan.ObservedAt.UTC(), ActivationWindow: plan.ActivationWindow}
		if err := commands[i].Validate(); err != nil {
			return nil, fmt.Errorf("ingest ESPN fixture metadata: %w", err)
		}
	}
	results := make([]football.FixtureImportResult, 0, len(commands))
	for _, command := range commands {
		if err := ctx.Err(); err != nil {
			return results, err
		}
		result, err := a.Fixtures.ImportFixture(ctx, command)
		if err != nil {
			return results, fmt.Errorf("ingest ESPN canonical import: %w", err)
		}
		results = append(results, result)
	}
	return results, nil
}
