// Legacy source composition keeps paid acquisition and raw-ID writers out of the native worker runtime.
package worker

import (
	"context"

	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/ingest"
	monitoractivity "github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

// footballRegistrar exposes registration only, so composition tests need no
// Temporal connection, provider request or database.
type footballRegistrar interface {
	RegisterWorkflow(interface{})
	RegisterActivity(interface{})
}

// newLegacyFootballClient does not even register paid-adapter instruments in
// ESPN mode. A nil concrete client never enters a runnable native activity.
func newLegacyFootballClient(ctx context.Context, deps *bootstrap.Deps) (*apifootball.Client, error) {
	if deps.Cfg.Football.IsESPN() {
		return nil, nil
	}
	return apifootball.NewClient(ctx, deps.Cfg.APIFootball, apifootball.RegisterMetrics(deps.Metrics, deps.Log))
}

// registerLegacyFootball installs neither source workflows nor their executors
// when ESPN is selected. Even cached/reset source histories cannot reach shared
// publication through a native poller. Definitions remain for offline replay.
func registerLegacyFootball(reg footballRegistrar, cfg *config.Config, pool *pg.Pool, client *apifootball.Client, spawner monitoractivity.DownstreamSpawner) {
	if cfg.Football.IsESPN() {
		return
	}
	reg.RegisterWorkflow(ffwf.IngestWorkflow)
	reg.RegisterWorkflow(ffwf.ActivePollWorkflow)
	reg.RegisterWorkflow(ffwf.StagingPollWorkflow)
	fixtures, events := pg.NewFixtureRepo(pool), pg.NewEventRepo(pool)
	mutations := pg.NewProviderMutationRepo(pool, providerintegrity.EnforcementMode(cfg.ProviderIntegrity.Mode))
	reg.RegisterActivity(&ingestactivity.Activities{
		APIFootball: client, FixtureRepo: fixtures, ProviderMutations: mutations,
		AliasRepo: pg.NewAliasRepo(pool), TeamRepo: pg.NewTeamRepo(pool),
		TrackedLeagueIDs: cfg.APIFootball.TrackedLeagueIDs, TopFlightCacheHours: cfg.APIFootball.TopFlightCacheHours,
		FetchWindowFutureDays: cfg.APIFootball.FetchWindowFutureDays,
		ActivationWindow:      cfg.Workflows.ActivationWindow, CompletedFixtureDates: cfg.History.CompletedFixtureDates,
	})
	reg.RegisterActivity(&monitoractivity.Activities{
		APIFootball: client, FixtureRepo: fixtures, EventRepo: events, Spawner: spawner,
		ProviderHealth: pg.NewProviderHealthRepo(pool), ProviderMutations: mutations,
		ActivationWindow: cfg.Workflows.ActivationWindow, TerminalGracePeriod: cfg.Workflows.TerminalGracePeriod,
		// Only legacy histories own an event-only warm-up. Explicit discovery
		// acquires by operation even when this retired poller is selected.
		FleetEnabled: cfg.TwitterDiscovery.Mode == "" && browserDiscoveryFleetEnabled(cfg),
	})
}
