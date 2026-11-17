// Football access recovery is an explicit PostgreSQL-only operation, never a source probe or worker restart.
package main

import (
	"context"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	"github.com/vedantadhobley/found-footy/migrations"
)

// footballAccessOptions separates safe argument validation from database construction.
type footballAccessOptions struct {
	request pg.SourceAccessRecoveryRequest
	apply   bool
}

// footballAccessStore exposes only the dry run and explicitly reviewed mutation.
type footballAccessStore interface {
	PlanSourceAccessRecovery(context.Context, int64) (pg.SourceAccessRecoveryPlan, error)
	RecoverSourceAccess(context.Context, pg.SourceAccessRecoveryRequest) (pg.SourceAccessRecoveryResult, error)
}

// parseFootballAccessOptions rejects incomplete apply requests before reading configuration or opening PostgreSQL.
func parseFootballAccessOptions(args []string) (footballAccessOptions, error) {
	var options footballAccessOptions
	flags := flag.NewFlagSet("recover-football-access", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.Int64Var(&options.request.FixtureID, "fixture-id", 0, "canonical fixture ID")
	flags.StringVar(&options.request.ExpectedToken, "expected-token", "", "exact token from the reviewed dry run")
	operation := flags.String("operation", "", "stable operation UUID; reuse only for the same request")
	flags.BoolVar(&options.request.AccessReviewed, "access-reviewed", false, "acknowledge that source access has been reviewed")
	flags.BoolVar(&options.apply, "apply", false, "commit this exact reviewed recovery")
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if flags.NArg() != 0 || options.request.FixtureID < 1 {
		return options, fmt.Errorf("recover-football-access requires --fixture-id and no positional arguments")
	}
	if *operation != "" {
		id, err := uuid.Parse(*operation)
		if err != nil || id == uuid.Nil {
			return options, fmt.Errorf("--operation must be a nonzero UUID")
		}
		options.request.OperationID = id
	}
	if token := options.request.ExpectedToken; token != "" {
		if len(token) != 64 {
			return options, fmt.Errorf("--expected-token must be the lowercase SHA-256 token from a dry run")
		}
		decoded, err := hex.DecodeString(token)
		if err != nil || len(decoded) != 32 || token != hex.EncodeToString(decoded) {
			return options, fmt.Errorf("--expected-token must be the lowercase SHA-256 token from a dry run")
		}
	}
	if options.apply && (options.request.ExpectedToken == "" || options.request.OperationID == uuid.Nil || !options.request.AccessReviewed) {
		return options, fmt.Errorf("--apply requires --expected-token, --operation and --access-reviewed")
	}
	return options, nil
}

// recoverFootballAccess constructs only a bounded traced pool. It neither
// parses Firefox/Temporal settings nor starts a replacement reader itself.
func recoverFootballAccess(args []string) error {
	options, err := parseFootballAccessOptions(args)
	if err != nil {
		return err
	}
	cfg, err := config.LoadFor(config.BinaryOpsDB)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	registry := metrics.New()
	log := logging.New(config.ObservabilityConfig{LogLevel: "ERROR", LogFormat: "json"}, registry)
	pgConfig := cfg.Postgres
	pgConfig.MaxConns, pgConfig.MinConns = 1, 0
	pool, err := pg.New(ctx, pgConfig, pg.RegisterMetrics(registry, log))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.VerifyMigrations(ctx, migrations.FS); err != nil {
		return err
	}
	store, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	if err != nil {
		return err
	}
	return executeFootballAccess(ctx, options, store)
}

// executeFootballAccess makes dry-run purity testable without a database. A
// committed receipt reports current blocking separately from historical success.
func executeFootballAccess(ctx context.Context, options footballAccessOptions, store footballAccessStore) error {
	if !options.apply {
		plan, err := store.PlanSourceAccessRecovery(ctx, options.request.FixtureID)
		if err != nil {
			return err
		}
		if err := printJSON("SOURCE_ACCESS_RECOVERY_PLAN", plan); err != nil {
			return err
		}
		fmt.Println("SOURCE_ACCESS_RECOVERY_DRY_RUN: no writes; applying requires the reviewed token, operation UUID and --access-reviewed")
		return nil
	}
	result, err := store.RecoverSourceAccess(ctx, options.request)
	if err != nil {
		return err
	}
	return printJSON("SOURCE_ACCESS_RECOVERY_RESULT", result)
}
