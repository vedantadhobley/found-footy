// Reader permission tests prevent queued, catching-up or failed source work from earning destructive credit.
package footballfeed

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	contract "github.com/vedantadhobley/found-footy/internal/contract/footballfeed"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

// TestReaderMutationPermissionOnlyCreditsReadyDelivery keeps the server cap distinct from source readiness.
func TestReaderMutationPermissionOnlyCreditsReadyDelivery(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
	}{{"default_off", false}, {"reviewed_on", true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, in, store, snapshot := readerFixture()
			a.DestructiveAllowed = tc.enabled
			a.Reader.(*fakeFootballReader).run = func(_ context.Context, _ espn.ReaderTopic, sink func(espn.ReaderUpdate) error) error {
				for _, update := range []espn.ReaderUpdate{
					readerUpdate(espn.ReaderCatchingUp, espn.DeliverySession, 0, nil),
					readerUpdate(espn.ReaderCatchingUp, espn.DeliveryCheckpoint, 10, snapshot),
					readerUpdate(espn.ReaderReady, espn.DeliveryReplay, 11, nil),
					readerUpdate(espn.ReaderReady, espn.DeliveryHeartbeat, 11, nil),
				} {
					if err := sink(update); err != nil {
						return err
					}
				}
				failure := readerUpdate(espn.ReaderUnavailable, espn.DeliveryFailure, 11, nil)
				failure.Failure = &espn.ReaderError{Reason: espn.FailureAccess}
				return sink(failure)
			}
			out, err := executeReader(t, a, in, contract.FeedWorkflowID(in.Authority), nil)
			require.NoError(t, err)
			require.True(t, out.AccessRefused)
			require.Len(t, store.deliveries, 5)
			for _, delivery := range store.deliveries {
				require.Equal(t, tc.enabled && delivery.State == football.AcquisitionReady, delivery.DestructiveAllowed)
			}
		})
	}
}
