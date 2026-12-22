// Provisional warm-up is cancellable; only durable demand decides disposal.
package fleet

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// lateBrowser models a daemon accepting a create just before cancellation.
type lateBrowser struct {
	cancel            context.CancelFunc
	created, released bool
}

// ProvisionOwned simulates a late physical receipt after control returns to the feed.
func (b *lateBrowser) ProvisionOwned(context.Context, discovery.BrowserOwner) (string, error) {
	b.created = true
	b.cancel()
	return "late-id", context.Canceled
}

// ReleaseOwned refuses a canceled cleanup context or a name-based deletion.
func (b *lateBrowser) ReleaseOwned(ctx context.Context, _ discovery.BrowserOwner, id string) error {
	if _, bounded := ctx.Deadline(); !bounded || ctx.Err() != nil || id != "late-id" {
		return errors.New("unsafe cleanup")
	}
	b.released = true
	return nil
}

// TestProvisionOwnedCancellation checks both withdrawal and takeover by a live search.
func TestProvisionOwnedCancellation(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		before, after, fail, release bool
	}{
		{name: "withdrawn before create"},
		{name: "removed during create", before: true, release: true},
		{name: "confirmed during create", before: true, after: true},
		{name: "ownership unavailable", before: true, fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f := &lateBrowser{cancel: cancel}
			owner := discovery.NaturalBrowserOwner(uuid.New())
			out, err := provisionOwned(ctx, f, owner, func(check context.Context, current discovery.BrowserOwner) (bool, error) {
				require.Equal(t, owner, current)
				require.NoError(t, check.Err())
				if !f.created {
					return tc.before, nil
				}
				if tc.fail {
					return false, errors.New("database unavailable")
				}
				return tc.after, nil
			})
			require.Empty(t, out.ContainerID)
			require.Equal(t, tc.before, f.created)
			require.Equal(t, tc.release, f.released)
			if tc.before {
				require.ErrorIs(t, err, context.Canceled)
			} else {
				require.NoError(t, err)
			}
		})
	}
}
