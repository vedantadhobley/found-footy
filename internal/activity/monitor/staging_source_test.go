// Staging source tests keep native fixture identity out of legacy HTTP requests without narrowing canonical history reads.
package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
)

// sourceScopedStagingRepo models an authoritative selector independently of
// creation provenance: an old legacy row may now have a native source owner.
type sourceScopedStagingRepo struct {
	*fakeFixtureRepo
	legacy []*fixture.Fixture
}

// ListLegacyStaging returns the explicit owned projection, not all state rows.
func (r sourceScopedStagingRepo) ListLegacyStaging(context.Context) ([]*fixture.Fixture, error) {
	return r.legacy, nil
}

// TestPollStagingFixturesSelectsLegacyBeforeHTTP verifies source identity is
// resolved before provider requests, not after a wrong-provider ID was fetched.
func TestPollStagingFixturesSelectsLegacyBeforeHTTP(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for _, includeLegacy := range []bool{true, false} {
		t.Run(map[bool]string{true: "mixed", false: "native-only"}[includeLegacy], func(t *testing.T) {
			all := newFakeFixtureRepo()
			legacy := stagingFixture(1001, now.Add(time.Hour))
			nativeOwned := stagingFixture(1002, now.Add(time.Hour))
			require.NoError(t, all.Upsert(ctx, legacy))
			require.NoError(t, all.Upsert(ctx, nativeOwned))
			repo := sourceScopedStagingRepo{fakeFixtureRepo: all}
			if includeLegacy {
				repo.legacy = []*fixture.Fixture{legacy}
			}
			fetcher := &fakeFetcher{}
			acts := newActs(fetcher, repo, newFakeEventRepo(), now)
			out, err := acts.PollStagingFixtures(ctx, PollStagingFixturesInput{ActivationWindow: 5 * time.Minute})
			require.NoError(t, err)
			if includeLegacy {
				require.Equal(t, []int64{legacy.ID}, fetcher.lastIDs)
				require.Equal(t, 1, out.Considered)
			} else {
				require.Empty(t, fetcher.lastIDs)
				require.Zero(t, out.Considered)
			}
			retained, err := repo.ListByState(ctx, fixture.StateStaging)
			require.NoError(t, err)
			require.Len(t, retained, 2, "the canonical history projection remains all-source")
		})
	}
}
