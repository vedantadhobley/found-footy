// Command repair_barcelona_1570385 repairs one reviewed fixture and sequentially
// starts its missing goals through the deployed EventWorkflow, never a dev trigger.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/vedantadhobley/found-footy/internal/config"
	contract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/event"
	"github.com/vedantadhobley/found-footy/internal/infra/firefoxfleet"
	"github.com/vedantadhobley/found-footy/internal/infra/nats"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
)

const operation = "ff075-barcelona-1570385-20260917"

//go:embed repair.sql
var repairSQL string

// main requires a named operation; errors leave durable registrations resumable.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "BARCELONA_REPAIR_FAILED:", err)
		os.Exit(1)
	}
}

// run separates the SQL transaction from the explicitly requested external effects.
func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "--prepare" && os.Args[1] != "--recover") {
		return fmt.Errorf("use --prepare or --recover after reviewing README.md")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	conn, err := pgx.Connect(ctx, os.Getenv("PG_DSN"))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	// One operator owns this run. This session lock does not block provider polls.
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(75517,1570385)`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("repair runner already active")
	}
	if os.Args[1] == "--prepare" {
		if err := prepare(ctx, conn); err != nil {
			return err
		}
		fmt.Println("BARCELONA_REPAIR_COMMITTED; no workflow or notification started")
		return nil
	}
	return recoverGoals(ctx, conn)
}

// prepare atomically closes provider polling and registers verified goals without fake votes.
func prepare(ctx context.Context, conn *pgx.Conn) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('found_footy.repair_approval',$1,true)`, operation); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, repairSQL); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// recoverGoals uses the same event IDs, retry policy and pipeline as natural discovery.
// Registration precedes every external side effect; a restarted runner rejoins active runs.
func recoverGoals(ctx context.Context, conn *pgx.Conn) error {
	var fleetConfig config.FirefoxFleetConfig
	if err := env.Parse(&fleetConfig); err != nil {
		return err
	}
	if !fleetConfig.Enabled || fleetConfig.Network != "found-footy-prod" ||
		fleetConfig.Image != "found-footy-prod-twitter:abfea7a23a7d08acf8ffe4c9ef47cae94613c110" ||
		os.Getenv("NATS_URL") != "nats://nats:4222" || os.Getenv("TEMPORAL_NAMESPACE") != "default" {
		return fmt.Errorf("reviewed deployment configuration changed")
	}
	var ready bool
	if err := conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM event_log WHERE fixture_id=1570385
	 AND event_type='operator.fixture_repaired' AND payload->>'operation'=$1)
	 AND EXISTS(SELECT 1 FROM fixtures WHERE id=1570385 AND state='completed' AND api_status_short='ft'
	 AND home_score=7 AND away_score=2)`, operation).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return fmt.Errorf("reviewed fixture repair is not present")
	}
	inputs := make([]contract.EventWorkflowInput, 0, 3)
	rows, err := conn.Query(ctx, `SELECT e.id,e.fixture_id,e.player_name,e.team_name,e.team_id,e.minute,e.extra,e.first_seen_at
	 FROM events e JOIN event_downstream_workflows d ON d.event_id=e.id
	 WHERE e.fixture_id=1570385 AND e.telemetry->>'operator_repair'=$1 AND NOT e.removed
	 AND d.workflow_type='discovery' AND d.workflow_id='event-'||e.id::text
	 AND d.metadata->>'operator_repair'=$1 ORDER BY e.minute`, operation)
	if err != nil {
		return err
	}
	for rows.Next() {
		var in contract.EventWorkflowInput
		if err := rows.Scan(&in.EventID, &in.FixtureID, &in.PlayerName, &in.TeamName, &in.TeamID, &in.Minute, &in.Extra, &in.FirstSeenAt); err != nil {
			rows.Close()
			return err
		}
		inputs = append(inputs, in)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(inputs) != 3 {
		return fmt.Errorf("expected exactly three repaired events")
	}
	tc, err := client.Dial(client.Options{HostPort: os.Getenv("TEMPORAL_HOSTPORT"), Namespace: "default"})
	if err != nil {
		return err
	}
	defer tc.Close()
	nc, err := nats.New(ctx, config.NATSConfig{URL: os.Getenv("NATS_URL"), ClientName: operation,
		ConnectTimeout: 5 * time.Second, ReconnectWait: time.Second, MaxReconnects: 0},
		nats.RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		return err
	}
	defer nc.Close()
	pub, err := event.NewPublisher(nc, "prod")
	if err != nil {
		return err
	}
	if err := pub.PublishFixtureUpdate([]int64{1570385}); err != nil {
		return err
	}
	if err := nc.FlushTimeout(5 * time.Second); err != nil {
		return err
	}
	fleet, err := firefoxfleet.New(fleetConfig)
	if err != nil {
		return err
	}
	defer func() { _ = fleet.Close() }()
	for _, in := range inputs {
		workflowID := "event-" + in.EventID.String()
		var done bool
		if err := conn.QueryRow(ctx, `SELECT completed_at IS NOT NULL FROM event_downstream_workflows
		 WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, in.EventID, workflowID).Scan(&done); err != nil {
			return err
		}
		if done {
			if err := verifyFinished(ctx, conn, tc, in.EventID, workflowID); err != nil {
				return err
			}
			fmt.Println("ALREADY_COMPLETE", workflowID)
			continue
		}
		addr, err := fleet.Provision(ctx, in.EventID)
		if err != nil {
			return err
		}
		if err := waitBrowser(ctx, addr); err != nil {
			return err
		}
		run, err := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: workflowID,
			TaskQueue:             os.Getenv("TEMPORAL_TASK_QUEUE"),
			WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_ALLOW_DUPLICATE_FAILED_ONLY}, "EventWorkflow", in)
		if err != nil {
			var already *serviceerror.WorkflowExecutionAlreadyStarted
			if !errors.As(err, &already) {
				return err
			}
			run = tc.GetWorkflow(ctx, workflowID, "")
		}
		fmt.Printf("RECOVERY_STARTED minute=%d player=%q workflow=%s run=%s\n", in.Minute, in.PlayerName, workflowID, run.GetRunID())
		// A nil result avoids assuming an output shape; inspect durable completion below.
		if err := run.Get(ctx, nil); err != nil {
			return err
		}
		if err := verifyFinished(ctx, conn, tc, in.EventID, workflowID); err != nil {
			return err
		}
		fmt.Println("RECOVERY_EVENT_COMPLETE", workflowID)
	}
	fmt.Println("BARCELONA_RECOVERY_SUCCESS: all three workflows and durable checklists completed")
	return nil
}

// verifyFinished refuses to advance on a failed workflow or stranded candidate/checklist.
func verifyFinished(ctx context.Context, conn *pgx.Conn, tc client.Client, id uuid.UUID, workflowID string) error {
	desc, err := tc.DescribeWorkflowExecution(ctx, workflowID, "")
	if err != nil {
		return err
	}
	if desc.WorkflowExecutionInfo.GetStatus() != enumspb.WORKFLOW_EXECUTION_STATUS_COMPLETED {
		return fmt.Errorf("workflow not successfully complete: %s", workflowID)
	}
	var done bool
	var pending int
	var outcome string
	if err := conn.QueryRow(ctx, `SELECT completed_at IS NOT NULL,COALESCE(outcome_class,''),
	 (SELECT count(*) FROM event_search_candidates WHERE event_id=$1 AND outcome_class='pending')
	 FROM event_downstream_workflows WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, id, workflowID).Scan(&done, &outcome, &pending); err != nil {
		return err
	}
	if !done || pending != 0 {
		return fmt.Errorf("incomplete durable outcome for %s", workflowID)
	}
	fmt.Printf("RECOVERY_VERIFIED workflow=%s outcome=%s pending=%d\n", workflowID, outcome, pending)
	return nil
}

// waitBrowser bounds browser warmup without issuing a search or consuming attempts.
func waitBrowser(ctx context.Context, addr string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	hc := &http.Client{Timeout: 5 * time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr+"/status", nil)
		if err != nil {
			return err
		}
		resp, err := hc.Do(req)
		if err == nil {
			var status struct {
				State string `json:"state"`
				Busy  bool   `json:"busy"`
			}
			decodeErr := json.NewDecoder(resp.Body).Decode(&status)
			_ = resp.Body.Close()
			if resp.StatusCode == 200 && decodeErr == nil && status.State == "healthy" && !status.Busy {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("browser warmup: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}
