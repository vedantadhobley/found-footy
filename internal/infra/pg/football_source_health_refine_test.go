// Restricted enrichment must never manufacture hybrid actor identity or overwrite known accepted clock facts.
package pg

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// TestPositiveNativeActorRequiresProof prevents assist refinements from joining
// one player's retained identifier to another player's newly reported name.
func TestPositiveNativeActorRequiresProof(t *testing.T) {
	for _, tc := range []struct{ accepted, observed, want *football.Actor }{
		{&football.Actor{ID: "old"}, &football.Actor{ID: "new", Name: "New Player"}, &football.Actor{ID: "old"}},
		{&football.Actor{ID: "old"}, &football.Actor{Name: "Unproven name"}, &football.Actor{ID: "old"}},
		{&football.Actor{Name: "Old name"}, &football.Actor{ID: "new", Name: "New name"}, &football.Actor{Name: "Old name"}},
		{&football.Actor{Name: "Same name"}, &football.Actor{ID: "id", Name: "Same name"}, &football.Actor{ID: "id", Name: "Same name"}},
		{&football.Actor{ID: "same"}, &football.Actor{ID: "same", Name: "Known name"}, &football.Actor{ID: "same", Name: "Known name"}},
	} {
		require.Equal(t, tc.want, positiveNativeActor(tc.accepted, tc.observed))
	}
}
