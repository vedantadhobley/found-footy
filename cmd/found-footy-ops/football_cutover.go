// Reviewed cutover preparation stays PostgreSQL-only so it cannot activate a provider or start source work.
package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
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

// footballCutoverOptions keeps reviewed file validation ahead of database construction.
type footballCutoverOptions struct {
	request pg.FootballCutoverRequest
	apply   bool
}

// footballCutoverStore excludes source acquisition, schedule changes and downstream dispatch.
type footballCutoverStore interface {
	PlanFootballCutover(context.Context, pg.FootballCutoverManifest) (pg.FootballCutoverPlan, error)
	ApplyFootballCutover(context.Context, pg.FootballCutoverRequest) (pg.FootballCutoverResult, error)
}

// parseFootballCutoverOptions rejects an unreviewed apply or invalid manifest before loading any service config.
func parseFootballCutoverOptions(args []string) (footballCutoverOptions, error) {
	var options footballCutoverOptions
	flags := flag.NewFlagSet("prepare-football-cutover", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	manifestPath := flags.String("manifest", "", "regular JSON file containing the complete reviewed cutover manifest")
	flags.StringVar(&options.request.ExpectedToken, "expected-token", "", "exact lowercase SHA-256 token from the reviewed dry run")
	operation := flags.String("operation", "", "stable operation UUID; reuse only for the same request")
	flags.BoolVar(&options.request.MappingsReviewed, "mappings-reviewed", false, "acknowledge all canonical mappings and source evidence were reviewed")
	flags.BoolVar(&options.request.WritersDrained, "writers-drained", false, "acknowledge all competing source writers are drained and excluded")
	flags.BoolVar(&options.apply, "apply", false, "commit this exact reviewed manifest without enabling source work")
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if flags.NArg() != 0 || *manifestPath == "" {
		return options, fmt.Errorf("prepare-football-cutover requires --manifest and no positional arguments")
	}
	if *operation != "" {
		id, err := uuid.Parse(*operation)
		if err != nil || id == uuid.Nil {
			return options, fmt.Errorf("--operation must be a nonzero UUID")
		}
		options.request.OperationID = id
	}
	if token := options.request.ExpectedToken; token != "" {
		decoded, err := hex.DecodeString(token)
		if err != nil || len(decoded) != 32 || token != hex.EncodeToString(decoded) {
			return options, fmt.Errorf("--expected-token must be the lowercase SHA-256 token from a dry run")
		}
	}
	if options.apply && (options.request.ExpectedToken == "" || options.request.OperationID == uuid.Nil ||
		!options.request.MappingsReviewed || !options.request.WritersDrained) {
		return options, fmt.Errorf("--apply requires --expected-token, --operation, --mappings-reviewed and --writers-drained")
	}
	manifest, err := readFootballCutoverManifest(*manifestPath)
	if err != nil {
		return options, err
	}
	options.request.Manifest = manifest
	return options, nil
}

// readFootballCutoverManifest bounds untrusted local input and rejects typos instead of silently weakening a review.
func readFootballCutoverManifest(path string) (pg.FootballCutoverManifest, error) {
	var manifest pg.FootballCutoverManifest
	// Check before opening so directories and ordinary special-file inputs cannot become blocking reads.
	info, err := os.Stat(path)
	if err != nil {
		return manifest, fmt.Errorf("stat cutover manifest: %w", err)
	}
	if !info.Mode().IsRegular() {
		return manifest, fmt.Errorf("cutover manifest must be a regular file")
	}
	if info.Size() > pg.MaximumFootballCutoverBytes {
		return manifest, fmt.Errorf("cutover manifest exceeds %d bytes", pg.MaximumFootballCutoverBytes)
	}
	file, err := os.Open(path)
	if err != nil {
		return manifest, fmt.Errorf("open cutover manifest: %w", err)
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return manifest, fmt.Errorf("stat opened cutover manifest: %w", err)
	}
	if !info.Mode().IsRegular() {
		return manifest, fmt.Errorf("cutover manifest must be a regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(file, pg.MaximumFootballCutoverBytes+1))
	if err != nil {
		return manifest, fmt.Errorf("read cutover manifest: %w", err)
	}
	if len(raw) > pg.MaximumFootballCutoverBytes {
		return manifest, fmt.Errorf("cutover manifest exceeds %d bytes", pg.MaximumFootballCutoverBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, fmt.Errorf("decode cutover manifest: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return manifest, fmt.Errorf("cutover manifest must contain exactly one JSON document")
	}
	normalized, err := manifest.Normalize()
	if err != nil {
		return manifest, fmt.Errorf("validate cutover manifest: %w", err)
	}
	return normalized, nil
}

// prepareFootballCutover opens only a bounded migration-verified pool; preparation never probes a provider or starts a worker.
func prepareFootballCutover(args []string) error {
	options, err := parseFootballCutoverOptions(args)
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
	return executeFootballCutover(ctx, options, store)
}

// executeFootballCutover preserves dry-run purity and never substitutes a freshly planned token during apply.
func executeFootballCutover(ctx context.Context, options footballCutoverOptions, store footballCutoverStore) error {
	if !options.apply {
		plan, err := store.PlanFootballCutover(ctx, options.request.Manifest)
		if err != nil {
			return err
		}
		if err := printJSON("FOOTBALL_CUTOVER_PLAN", plan); err != nil {
			return err
		}
		fmt.Println("FOOTBALL_CUTOVER_DRY_RUN: no writes; applying requires the reviewed token, operation UUID, --mappings-reviewed and --writers-drained")
		return nil
	}
	result, err := store.ApplyFootballCutover(ctx, options.request)
	if err != nil {
		return err
	}
	return printJSON("FOOTBALL_CUTOVER_RESULT", result)
}
