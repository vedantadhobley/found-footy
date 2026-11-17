// Access-recovery command tests prove explicit consent, dry-run purity and no silent re-planning without external connections.
package main

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// footballAccessStoreFake records only the two permitted store operations.
type footballAccessStoreFake struct {
	plans, applies int
	request        pg.SourceAccessRecoveryRequest
	err            error
}

// PlanSourceAccessRecovery exposes no mutation even when a token was supplied.
func (f *footballAccessStoreFake) PlanSourceAccessRecovery(context.Context, int64) (pg.SourceAccessRecoveryPlan, error) {
	f.plans++
	return pg.SourceAccessRecoveryPlan{}, f.err
}

// RecoverSourceAccess records the exact reviewed request instead of obtaining a new token.
func (f *footballAccessStoreFake) RecoverSourceAccess(_ context.Context, request pg.SourceAccessRecoveryRequest) (pg.SourceAccessRecoveryResult, error) {
	f.applies++
	f.request = request
	return pg.SourceAccessRecoveryResult{}, f.err
}

// TestFootballAccessArgumentsRequireExplicitReviewedApply rejects incomplete commands before configuration or DB access.
func TestFootballAccessArgumentsRequireExplicitReviewedApply(t *testing.T) {
	for _, args := range [][]string{
		nil, {"--fixture-id", "0"}, {"--fixture-id", "1", "extra"},
		{"--fixture-id", "1", "--operation", "bad"},
		{"--fixture-id", "1", "--operation", uuid.Nil.String()},
		{"--fixture-id", "1", "--expected-token", "bad"},
		{"--fixture-id", "1", "--expected-token", strings.Repeat("A", 64)},
		{"--fixture-id", "1", "--apply"},
		{"--fixture-id", "1", "--apply", "--expected-token", strings.Repeat("a", 64), "--operation", uuid.NewString()},
	} {
		_, err := parseFootballAccessOptions(args)
		require.Error(t, err, "%v", args)
	}
	options, err := parseFootballAccessOptions([]string{"--fixture-id", "123"})
	require.NoError(t, err)
	require.False(t, options.apply)
	require.EqualValues(t, 123, options.request.FixtureID)
}

// TestFootballAccessDryRunCannotApply preserves the default safety boundary independently of CLI parsing.
func TestFootballAccessDryRunCannotApply(t *testing.T) {
	store := &footballAccessStoreFake{}
	require.NoError(t, executeFootballAccess(context.Background(), footballAccessOptions{request: pg.SourceAccessRecoveryRequest{FixtureID: 123}}, store))
	require.Equal(t, 1, store.plans)
	require.Zero(t, store.applies)
}

// TestFootballAccessApplyUsesOnlyExactExpectedToken refuses a stale token rather than silently planning its replacement.
func TestFootballAccessApplyUsesOnlyExactExpectedToken(t *testing.T) {
	id := uuid.New()
	options, err := parseFootballAccessOptions([]string{"--fixture-id", "123", "--apply", "--access-reviewed",
		"--expected-token", strings.Repeat("a", 64), "--operation", id.String()})
	require.NoError(t, err)
	store := &footballAccessStoreFake{err: football.ErrSourceFence}
	require.ErrorIs(t, executeFootballAccess(context.Background(), options, store), football.ErrSourceFence)
	require.Zero(t, store.plans)
	require.Equal(t, 1, store.applies)
	require.Equal(t, options.request, store.request)
	require.Equal(t, id, store.request.OperationID)
}
