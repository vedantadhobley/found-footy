// Opt-in native feed composition isolates socket admission inside the existing worker processes.
package worker

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/worker"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	monitoractivity "github.com/vedantadhobley/found-footy/internal/activity/monitor"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/temporal"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

// newFootballFeedWorker registers native callers only when ESPN is selected.
// Schedule installation belongs to the separate guarded startup path.
func newFootballFeedWorker(deps *bootstrap.Deps, client *temporal.Client, instruments *temporal.Instruments, pool *pg.Pool, general *temporal.Worker, spawner monitoractivity.DownstreamSpawner, mediaConsumer *videoactivity.Activities) (*temporal.Worker, error) {
	if !deps.Cfg.Football.IsESPN() {
		return nil, nil
	}
	allowMutations, err := deps.Cfg.ESPN.MutationPermission(deps.Cfg.ProviderIntegrity.Mode)
	if err != nil {
		return nil, err
	}
	if cap := deps.Cfg.ESPN.ReaderConcurrency; cap < 1 || cap > 64 {
		return nil, fmt.Errorf("invalid native reader admission cap")
	}
	seeds, err := deps.Cfg.ESPN.Seeds()
	if err != nil || len(seeds) == 0 {
		return nil, fmt.Errorf("native ingestion requires explicit ESPN membership seeds")
	}
	priorities, err := deps.Cfg.ESPN.Priorities()
	if err != nil {
		return nil, err
	}
	ins := espn.RegisterMetrics(deps.Metrics, deps.Log)
	reader, err := espn.NewReader(ins)
	if err != nil {
		return nil, err
	}
	deps.RegisterCloser("espn-reader", func(_ context.Context) error { reader.Close(); return nil })
	schedule, err := espn.NewScheduleClient(nil, ins)
	if err != nil {
		return nil, err
	}
	deps.RegisterCloser("espn-schedule", func(_ context.Context) error { schedule.Close(); return nil })
	// Registration survives disabling new discovery. Retain the configured media
	// context until histories and pending ESPN candidates drain.
	general.RegisterActivity(&discoveryactivity.ESPNActivities{
		Pool: pool, Source: schedule, Country: deps.Cfg.MediaDiscovery.Country, Device: deps.Cfg.MediaDiscovery.Device,
	})
	if deps.Cfg.MediaDiscovery.Country != "" {
		if mediaConsumer == nil {
			return nil, fmt.Errorf("ESPN media requires a candidate download consumer")
		}
		media, err := espn.NewMediaClient(schedule, deps.Cfg.MediaDiscovery.Country, deps.Cfg.MediaDiscovery.Device, nil)
		if err != nil {
			return nil, err
		}
		deps.RegisterCloser("espn-media", func(_ context.Context) error { media.Close(); return nil })
		mediaConsumer.ESPN = media
	}
	sources, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementMode(deps.Cfg.ProviderIntegrity.Mode))
	if err != nil {
		return nil, err
	}
	fixtures := pg.NewFixtureRepo(pool)
	general.RegisterWorkflow(ffwf.FootballFeedWorkflow)
	general.RegisterActivity(&feedactivity.ReconcileActivities{
		Sources: sources, Health: sources, Management: sources, Fixtures: fixtures, Events: pg.NewEventRepo(pool), Spawner: spawner,
		FleetEnabled: browserDiscoveryFleetEnabled(deps.Cfg),
		OwnedBrowser: deps.Cfg.TwitterDiscovery.Mode == discoverycontract.TwitterFirefox,
		// Config permission is default-off and enforcement-only. SQL also requires
		// stored permission, trusted current health and qualified source evidence.
		Options: pg.NativeReconcileOptions{DestructiveAllowed: allowMutations, LifecycleEnabled: true,
			TerminalGracePeriod: deps.Cfg.Workflows.TerminalGracePeriod},
	})
	// The startup cutover gate precedes every poller; retained fixture crosswalks
	// and explicit schedule enablement still belong to the reviewed rollout.
	general.RegisterWorkflow(ffwf.FootballIngestWorkflow)
	general.RegisterWorkflow(ffwf.FootballFeedWatchdogWorkflow)
	general.RegisterWorkflow(ffwf.FootballScheduleRefreshWorkflow)
	general.RegisterActivity(&ingestactivity.Activities{
		Schedule: schedule, Memberships: sources, Fixtures: sources,
		Owners: temporal.NewFootballFeedStarter(client, client.TaskQueue()),
		Config: ingestactivity.Config{
			Seeds: seeds, MembershipTTL: deps.Cfg.ESPN.MembershipTTL,
			ActivationWindow: deps.Cfg.Workflows.ActivationWindow, UnstartedGrace: deps.Cfg.ESPN.UnstartedGrace,
			LookaheadDays: deps.Cfg.ESPN.LookaheadDays, CompetitionPriorities: priorities,
			OtherCompetitionPriority: deps.Cfg.ESPN.OtherCompetitionPriority,
			CompletedFixtureDates:    deps.Cfg.History.CompletedFixtureDates,
		},
	})
	w := temporal.NewWorkerForQueue(client, instruments, feedcontract.ReaderTaskQueue(client.TaskQueue()),
		footballReaderWorkerOptions(deps.Cfg.ESPN.ReaderConcurrency))
	w.RegisterActivity(&feedactivity.ReaderActivities{
		Reader: reader, Sources: sources, Management: sources, Fixtures: fixtures,
		Identities: pg.NewFootballIdentityRepo(pool), Notifier: client,
		DestructiveAllowed:  allowMutations,
		TerminalGracePeriod: deps.Cfg.Workflows.TerminalGracePeriod,
	})
	return w, nil
}

// footballReaderWorkerOptions reserves bounded sockets without consuming the
// activity slots used by downloads or inference. No fixed request-rate delay is added.
func footballReaderWorkerOptions(cap int) worker.Options {
	return worker.Options{DisableWorkflowWorker: true, MaxConcurrentActivityExecutionSize: cap}
}
