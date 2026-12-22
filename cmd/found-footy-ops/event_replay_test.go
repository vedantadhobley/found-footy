// Replay CLI tests keep source overrides scoped to one prepared operation without external effects.
package main

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// TestEventReplaySourceArgumentsFailBeforeConfiguration rejects invalid trial requests without opening dependencies.
func TestEventReplaySourceArgumentsFailBeforeConfiguration(t *testing.T) {
	t.Setenv("PG_MAX_CONNS", "not-an-integer")
	base := []string{"replay-event", "--event-id", "11111111-1111-4111-8111-111111111111", "--operation", "api-trial"}
	for _, tc := range []struct {
		name, want string
		extra      []string
	}{
		{name: "unknown source", extra: []string{"--search-source", "other"}, want: "--search-source must be empty or twitterapi"},
		{name: "case-sensitive source", extra: []string{"--search-source", "TwitterAPI"}, want: "--search-source must be empty or twitterapi"},
		{name: "retry-only source", extra: []string{"--mode", "retry-transient", "--search-source", "twitterapi"}, want: "--search-source requires fresh-search or recover mode"},
		{name: "unknown mode", extra: []string{"--mode", "other"}, want: "--mode must be fresh-search, retry-transient, or recover"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string(nil), base...), tc.extra...)
			err := run(args)
			require.ErrorContains(t, err, tc.want)
			require.NotContains(t, err.Error(), "config:", "arguments must fail before configuration is parsed")
		})
	}
}

// TestEventReplayOptionsPreserveIdentityAndDefaultShape keeps source selection outside the stable workflow identity.
func TestEventReplayOptionsPreserveIdentityAndDefaultShape(t *testing.T) {
	eventID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	base := []string{"--event-id", eventID.String(), "--operation", "api-trial"}
	defaults, err := parseEventReplayOptions(base)
	require.NoError(t, err)
	require.False(t, defaults.apply)
	require.Equal(t, pg.EventReplayRequest{
		EventID: eventID, WorkflowID: "event-replay-11111111-1111-4111-8111-111111111111-api-trial",
		Operation: "api-trial", Mode: pg.EventReplayRecover,
	}, defaults.request)
	legacyInput, err := json.Marshal(discoverycontract.EventWorkflowInput{EventID: eventID})
	require.NoError(t, err)
	require.NotContains(t, string(legacyInput), "replay_search_source")
	for _, mode := range []pg.EventReplayMode{pg.EventReplayFreshSearch, pg.EventReplayRecover} {
		args := append(append([]string(nil), base...), "--mode", string(mode), "--search-source", "twitterapi", "--apply")
		trial, err := parseEventReplayOptions(args)
		require.NoError(t, err)
		require.True(t, trial.apply)
		require.Equal(t, defaults.request.WorkflowID, trial.request.WorkflowID)
		require.Equal(t, defaults.request.Operation, trial.request.Operation)
		require.Equal(t, eventID, trial.request.EventID)
		require.Equal(t, mode, trial.request.Mode)
		require.Equal(t, discoverycontract.ReplaySearchSourceTwitterAPI, trial.request.SearchSource)
	}
	legacyRetry, err := parseEventReplayOptions(append(append([]string(nil), base...), "--mode", "retry-transient"))
	require.NoError(t, err)
	require.Equal(t, discoverycontract.ReplaySearchSourceConfigured, legacyRetry.request.SearchSource)
}

// TestReplayNeedsFirefoxUsesPreparedSource separates cleanup capability from search ownership.
func TestReplayNeedsFirefoxUsesPreparedSource(t *testing.T) {
	const (
		disabled = discoverycontract.TwitterDisabled
		api      = discoverycontract.TwitterAPI
		firefox  = discoverycontract.TwitterFirefox
	)
	enrolled := &discoverycontract.TwitterRoute{Version: 1}
	for _, tc := range []struct {
		name       string
		mode       pg.EventReplayMode
		configured discoverycontract.TwitterMode
		pin        *discoverycontract.TwitterRoute
		override   discoverycontract.ReplaySearchSource
		want       bool
	}{
		{"legacy browser", pg.EventReplayRecover, "", nil, "", true},
		{"unproven legacy", pg.EventReplayRecover, firefox, nil, "", false},
		{"new browser", pg.EventReplayFreshSearch, firefox, enrolled, "", false},
		{"api", pg.EventReplayRecover, api, enrolled, "", false},
		{"off", pg.EventReplayRecover, disabled, enrolled, "", false},
		{"candidates", pg.EventReplayRetryTransient, firefox, enrolled, "", false},
		{"override", pg.EventReplayRecover, firefox, enrolled, discoverycontract.ReplaySearchSourceTwitterAPI, false},
		{"invalid", pg.EventReplayRecover, firefox, enrolled, "invalid", false},
		{"saved off", pg.EventReplayRecover, firefox, &discoverycontract.TwitterRoute{Version: 1, Mode: disabled}, "", false},
		{"saved api", pg.EventReplayRecover, firefox, &discoverycontract.TwitterRoute{Version: 1, Mode: api, Provider: discoverycontract.TwitterProviderIO}, "", false},
		{"saved browser", pg.EventReplayRecover, api, &discoverycontract.TwitterRoute{Version: 1, Mode: firefox}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := pg.EventReplayPlan{Mode: tc.mode, TwitterRoute: tc.pin}
			plan.Input.ReplaySearchSource = tc.override
			require.Equal(t, tc.want, replayNeedsFirefox(true, tc.configured, plan))
			require.False(t, replayNeedsFirefox(false, tc.configured, plan))
		})
	}
}

// TestEventReplayResultChecksRemainSourceIndependent preserves the existing durable completion gate.
func TestEventReplayResultChecksRemainSourceIndependent(t *testing.T) {
	require.NoError(t, verifyReplayResult(pg.EventReplayResult{ChecklistCompleted: true}))
	require.NoError(t, verifyReplayResult(pg.EventReplayResult{ChecklistCompleted: true, ReplayCandidates: 2}))
	require.Error(t, verifyReplayResult(pg.EventReplayResult{}))
	require.Error(t, verifyReplayResult(pg.EventReplayResult{ChecklistCompleted: true, PendingCandidates: 1}))
}
