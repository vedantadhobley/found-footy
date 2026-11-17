// Native slow-controller reaping tests keep provider failures and zero inventories from disabling orphan cleanup.
package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	ingestactivity "github.com/vedantadhobley/found-footy/internal/activity/footballingest"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// nativeReapEnv isolates early config/list exits while making reaper timing observable through the workflow clock.
func nativeReapEnv(t *testing.T, configErr error, configDelay time.Duration) (*testsuite.TestWorkflowEnvironment, time.Time) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	at := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	env.SetStartTime(at)
	env.RegisterWorkflow(FootballScheduleRefreshWorkflow)
	env.RegisterActivity(&ingestactivity.Activities{})
	env.RegisterActivity(&fleetactivity.Activities{})
	cfg := ingestactivity.Config{ActivationWindow: 5 * time.Minute, UnstartedGrace: 6 * time.Hour}
	env.OnActivity("GetFootballIngestConfig", mock.Anything).Return(cfg, configErr).After(configDelay).Once()
	return env, at
}

// expectNativeReap checks the same minimum container age as the legacy slow coordinator.
func expectNativeReap(env *testsuite.TestWorkflowEnvironment, err error, delay time.Duration, attempts int) {
	env.OnActivity("ReapOrphanedFirefox", mock.Anything, fleetactivity.ReapOrphanedFirefoxInput{MinAgeSecs: 120}).
		Return(fleetactivity.ReapOrphanedFirefoxOutput{}, err).After(delay).Times(attempts)
}

// TestFootballReapRunsWithZeroCandidates waits for independent cleanup even when no source work exists.
func TestFootballReapRunsWithZeroCandidates(t *testing.T) {
	env, at := nativeReapEnv(t, nil, 0)
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, nil).Once()
	expectNativeReap(env, nil, time.Second, 1)
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil || env.Now().Before(at.Add(time.Second)) {
		t.Fatalf("empty controller skipped or did not await cleanup: %v", err)
	}
	env.AssertExpectations(t)
}

// TestFootballReapSurvivesEarlyFailures covers configuration and storage failures before source requests can start.
func TestFootballReapSurvivesEarlyFailures(t *testing.T) {
	for _, stage := range []string{"config", "list"} {
		t.Run(stage, func(t *testing.T) {
			failure := temporal.NewNonRetryableApplicationError(stage+" unavailable", "test_controller_failure", nil)
			var configErr error
			if stage == "config" {
				configErr = failure
			}
			env, at := nativeReapEnv(t, configErr, 0)
			if stage == "list" {
				env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, failure).Once()
			}
			expectNativeReap(env, nil, time.Second, 1)
			env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
			if err := env.GetWorkflowError(); err == nil || !strings.Contains(err.Error(), stage+" unavailable") || env.Now().Before(at.Add(time.Second)) {
				t.Fatalf("cleanup masked failure or was not awaited: %v", err)
			}
			env.AssertNotCalled(t, "FetchFootballFixtureRefresh", mock.Anything, mock.Anything)
			env.AssertExpectations(t)
		})
	}
}

// TestFootballReapSurvivesSourceFailure keeps denied or malformed provider data separate from Docker cleanup.
func TestFootballReapSurvivesSourceFailure(t *testing.T) {
	env, at := nativeReapEnv(t, nil, 0)
	binding := football.FixtureBinding{FixtureID: 900001, Match: nativeIngestMatch(1, at).Ref}
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{binding}, nil).Once()
	env.OnActivity("FetchFootballFixtureRefresh", mock.Anything, binding).
		Return(football.Match{}, temporal.NewNonRetryableApplicationError("provider denied", "test_provider_denied", nil)).Once()
	expectNativeReap(env, nil, time.Second, 1)
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var out FootballScheduleRefreshOutput
	if err := env.GetWorkflowResult(&out); err != nil || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "provider denied") || env.Now().Before(at.Add(time.Second)) {
		t.Fatalf("source failure disabled cleanup or was lost: %+v, %v", out, err)
	}
	env.AssertExpectations(t)
}

// TestFootballReapStartsBeforeConfigCompletes proves cleanup is concurrent, not merely an early-return fallback.
func TestFootballReapStartsBeforeConfigCompletes(t *testing.T) {
	env, at := nativeReapEnv(t, nil, 5*time.Second)
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, nil).Once()
	var reapedAt time.Time
	env.OnActivity("ReapOrphanedFirefox", mock.Anything, mock.Anything).Return(func(context.Context, fleetactivity.ReapOrphanedFirefoxInput) (fleetactivity.ReapOrphanedFirefoxOutput, error) {
		reapedAt = env.Now()
		return fleetactivity.ReapOrphanedFirefoxOutput{}, nil
	}).Once()
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil || reapedAt.IsZero() || !reapedAt.Before(at.Add(5*time.Second)) {
		t.Fatalf("cleanup waited for provider configuration: at=%v, %v", reapedAt, err)
	}
	env.AssertExpectations(t)
}

// TestFootballReapRetriesIndependentFailure retries bounded cleanup without repeating configuration or schedule queries.
func TestFootballReapRetriesIndependentFailure(t *testing.T) {
	env, _ := nativeReapEnv(t, nil, 0)
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, nil).Once()
	expectNativeReap(env, errors.New("Docker temporarily unavailable"), 0, 2)
	expectNativeReap(env, nil, 0, 1)
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err != nil {
		t.Fatal(err)
	}
	var out FootballScheduleRefreshOutput
	if err := env.GetWorkflowResult(&out); err != nil || len(out.Errors) != 0 {
		t.Fatalf("recovered cleanup remained failed: %+v, %v", out, err)
	}
	env.AssertExpectations(t)
}

// TestFootballReapExhaustionIsVisibleAndDoesNotMaskPrimaryFailure preserves both failure paths without manufacturing workflow success.
func TestFootballReapExhaustionIsVisibleAndDoesNotMaskPrimaryFailure(t *testing.T) {
	for _, failConfig := range []bool{false, true} {
		t.Run(map[bool]string{false: "cleanup only", true: "primary failure"}[failConfig], func(t *testing.T) {
			var primary error
			if failConfig {
				primary = temporal.NewNonRetryableApplicationError("configuration unavailable", "test_config", nil)
			}
			env, _ := nativeReapEnv(t, primary, 0)
			if !failConfig {
				env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, nil).Once()
			}
			expectNativeReap(env, errors.New("cleanup unavailable"), 0, 3)
			env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
			err := env.GetWorkflowError()
			if failConfig {
				if err == nil || !strings.Contains(err.Error(), "configuration unavailable") {
					t.Fatalf("reaper masked the primary failure: %v", err)
				}
			} else {
				var out FootballScheduleRefreshOutput
				if err != nil {
					t.Fatal(err)
				}
				if err := env.GetWorkflowResult(&out); err != nil || len(out.Errors) != 1 || !strings.Contains(out.Errors[0], "ReapOrphanedFirefox") {
					t.Fatalf("exhausted cleanup disappeared: %+v, %v", out, err)
				}
			}
			env.AssertExpectations(t)
		})
	}
}

// TestFootballReapCancellationStaysAttached keeps a cancelled coordinator from waiting in a detached cleanup context.
func TestFootballReapCancellationStaysAttached(t *testing.T) {
	env, _ := nativeReapEnv(t, nil, 0)
	env.OnActivity("ListFootballScheduleRefresh", mock.Anything, mock.Anything).Return([]football.FixtureBinding{}, nil).Once()
	expectNativeReap(env, nil, time.Minute, 1)
	env.RegisterDelayedCallback(env.CancelWorkflow, time.Second)
	env.ExecuteWorkflow(FootballScheduleRefreshWorkflow, FootballScheduleRefreshInput{})
	if err := env.GetWorkflowError(); err == nil || !temporal.IsCanceledError(err) {
		t.Fatalf("cancelled cleanup became detached success: %v", err)
	}
}
