// Membership caches retain explicit season provenance without turning source team numbers into canonical IDs.
package football

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// MembershipSeed selects source teams, not a whitelist of fixture competitions.
// Seasons are explicit because calendar-year and European leagues differ.
type MembershipSeed struct {
	Slug   string `json:"slug"`
	Season int    `json:"season"`
}

// Validate rejects guessed or malformed source routes before HTTP or storage.
func (s MembershipSeed) Validate() error {
	if !ValidFeedRoute(MatchRef{Source: SourceESPN, ID: "1"}, s.Slug) || s.Season < 1900 || s.Season > 9999 {
		return fmt.Errorf("%w: invalid membership seed", ErrSourceConflict)
	}
	return nil
}

// MembershipRoster is one complete successful seed response. A failed or empty
// acquisition must never replace the last known roster.
type MembershipRoster struct {
	Seed        MembershipSeed `json:"seed"`
	Teams       []Team         `json:"teams"`
	RefreshedAt time.Time      `json:"refreshed_at"`
}

// Validate bounds the whole cache entry and rejects ambiguous duplicate teams.
func (r MembershipRoster) Validate() error {
	if err := r.Seed.Validate(); err != nil {
		return err
	}
	if r.RefreshedAt.IsZero() || len(r.Teams) < 1 || len(r.Teams) > 4096 {
		return fmt.Errorf("%w: invalid membership roster", ErrSourceConflict)
	}
	seen := make(map[TeamID]bool, len(r.Teams))
	for _, team := range r.Teams {
		if len(team.ID) < 1 || len(team.ID) > 128 || strings.ContainsFunc(string(team.ID), func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }) ||
			strings.TrimSpace(team.Name) == "" || len(team.Name) > 512 || seen[team.ID] {
			return fmt.Errorf("%w: invalid membership team", ErrSourceConflict)
		}
		seen[team.ID] = true
	}
	return nil
}
