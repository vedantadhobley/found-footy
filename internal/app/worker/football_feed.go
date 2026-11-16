// Opt-in native feed composition isolates socket admission inside the existing worker processes.
package worker

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/worker"

	feedactivity "github.com/vedantadhobley/found-footy/internal/activity/footballfeed"
	monitoractivity "github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	feedcontract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/temporal"
	ffwf "github.com/vedantadhobley/found-footy/internal/workflow"
)

// newFootballFeedWorker registers no native caller when disabled. Enabling it
// makes the reviewed owner executable, but creates no schedule or source owner.
func newFootballFeedWorker(deps *bootstrap.Deps, client *temporal.Client, instruments *temporal.Instruments, pool *pg.Pool, general *temporal.Worker, spawner monitoractivity.DownstreamSpawner) (*temporal.Worker, error) {
	if !deps.Cfg.ESPN.Enabled {
		return nil, nil
	}
	if cap := deps.Cfg.ESPN.ReaderConcurrency; cap < 1 || cap > 64 {
		return nil, fmt.Errorf("invalid native reader admission cap")
	}
	reader, err := espn.NewReader(espn.RegisterMetrics(deps.Metrics, deps.Log))
	if err != nil {
		return nil, err
	}
	deps.RegisterCloser("espn-reader", func(_ context.Context) error { reader.Close(); return nil })
	sources, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementMode(deps.Cfg.ProviderIntegrity.Mode))
	if err != nil {
		return nil, err
	}
	fixtures := pg.NewFixtureRepo(pool)
	general.RegisterWorkflow(ffwf.FootballFeedWorkflow)
	general.RegisterActivity(&feedactivity.ReconcileActivities{
		Sources: sources, Health: sources, Fixtures: fixtures, Events: pg.NewEventRepo(pool), Spawner: spawner,
		FleetEnabled: deps.Cfg.FirefoxFleet.Enabled,
		// Native health is recorded/evaluated locally. Destructive runtime
		// permission still awaits bounded live acceptance and reviewed cutover.
		Options: pg.NativeReconcileOptions{DestructiveAllowed: false, LifecycleEnabled: true,
			TerminalGracePeriod: deps.Cfg.Workflows.TerminalGracePeriod},
	})
	w := temporal.NewWorkerForQueue(client, instruments, feedcontract.ReaderTaskQueue(client.TaskQueue()),
		footballReaderWorkerOptions(deps.Cfg.ESPN.ReaderConcurrency))
	w.RegisterActivity(&feedactivity.ReaderActivities{
		Reader: reader, Sources: sources, Fixtures: fixtures,
		Identities: pg.NewFootballIdentityRepo(pool), Notifier: client,
	})
	return w, nil
}

// footballReaderWorkerOptions reserves bounded sockets without consuming the
// activity slots used by downloads or inference. No fixed request-rate delay is added.
func footballReaderWorkerOptions(cap int) worker.Options {
	return worker.Options{DisableWorkflowWorker: true, MaxConcurrentActivityExecutionSize: cap}
}
