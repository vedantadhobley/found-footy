// Membership validation tests keep unavailable data and ambiguous team identities out of durable caches.
package football

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestMembershipRosterValidation requires a complete bounded response with explicit season provenance.
func TestMembershipRosterValidation(t *testing.T) {
	valid := MembershipRoster{Seed: MembershipSeed{Slug: "eng.1", Season: 2026}, RefreshedAt: time.Now().UTC(), Teams: []Team{{ID: "1", Name: "Arsenal"}}}
	require.NoError(t, valid.Validate())
	for _, mutate := range []func(*MembershipRoster){
		func(r *MembershipRoster) { r.Seed.Season = 0 },
		func(r *MembershipRoster) { r.Seed.Slug = "https://espn.com" },
		func(r *MembershipRoster) { r.RefreshedAt = time.Time{} },
		func(r *MembershipRoster) { r.Teams = nil },
		func(r *MembershipRoster) { r.Teams = []Team{{ID: "1", Name: "Arsenal"}, {ID: "1", Name: "Other"}} },
		func(r *MembershipRoster) { r.Teams = []Team{{ID: "bad id", Name: "Other"}} },
		func(r *MembershipRoster) { r.Teams = []Team{{ID: "1", Name: " "}} },
	} {
		candidate := valid
		mutate(&candidate)
		require.ErrorIs(t, candidate.Validate(), ErrSourceConflict)
	}
}
