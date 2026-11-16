// Native health coverage must remain observable while no source reader is ready.
package footballfeed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// fakeNativeHealth records watchdog assessment independently of reader traffic.
type fakeNativeHealth struct{ calls int }

// RefreshSourceHealth exposes missing source coverage without returning a document.
func (f *fakeNativeHealth) RefreshSourceHealth(context.Context, football.SourceAuthority) (*pg.NativeHealthDecision, error) {
	f.calls++
	return &pg.NativeHealthDecision{AppliedPolicy: providerintegrity.PolicyRejected, Requested: 2, Ready: 0}, nil
}

// TestNativeHealthRunsDuringAnAllSourceOutage prevents a healthy-data-only
// collector from hiding a complete upstream outage until data returns.
func TestNativeHealthRunsDuringAnAllSourceOutage(t *testing.T) {
	a, sources, authority, session := nativeActivityFixture()
	health := &fakeNativeHealth{}
	a.Health = health
	sources.state.State = football.AcquisitionUnavailable
	out, err := a.ReconcileFootballFeed(context.Background(), ReconcileFootballFeedInput{Authority: authority, SessionID: session})
	require.NoError(t, err)
	require.Equal(t, 1, health.calls)
	require.Equal(t, providerintegrity.PolicyRejected, out.Health.AppliedPolicy)
	require.Equal(t, 2, out.Health.Requested)
	require.Zero(t, out.Health.Ready)
	require.Zero(t, sources.reconcileCalls)
	require.False(t, out.Ready)
}
