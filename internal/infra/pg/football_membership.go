// Native membership storage replaces complete source rosters atomically and never overwrites a newer refresh.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// LoadMembership returns nil only for an absent seed. Corrupt durable state is
// an explicit error, not an empty source inventory.
func (r *FootballSourceRepo) LoadMembership(ctx context.Context, seed football.MembershipSeed) (*football.MembershipRoster, error) {
	if err := seed.Validate(); err != nil {
		return nil, err
	}
	roster := football.MembershipRoster{Seed: seed}
	var body []byte
	err := r.pool.QueryRow(ctx, `SELECT teams,refreshed_at FROM football_memberships
		WHERE source='espn' AND seed_slug=$1 AND season=$2`, seed.Slug, seed.Season).Scan(&body, &roster.RefreshedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	roster.RefreshedAt = roster.RefreshedAt.UTC()
	if err := json.Unmarshal(body, &roster.Teams); err != nil {
		return nil, football.ErrSourceConflict
	}
	if err := roster.Validate(); err != nil {
		return nil, err
	}
	return &roster, nil
}

// ReplaceMembership commits one complete seed roster. Retry order cannot erase
// a newer success; an altered receipt at the same instant fails explicitly.
func (r *FootballSourceRepo) ReplaceMembership(ctx context.Context, roster football.MembershipRoster) error {
	if err := roster.Validate(); err != nil {
		return err
	}
	teams := append([]football.Team(nil), roster.Teams...)
	sort.Slice(teams, func(i, j int) bool { return teams[i].ID < teams[j].ID })
	body, err := json.Marshal(teams)
	if err != nil {
		return err
	}
	if len(body) > 1024*1024 {
		return football.ErrSourceConflict
	}
	var accepted bool
	err = r.pool.QueryRow(ctx, `INSERT INTO football_memberships(source,seed_slug,season,refreshed_at,teams)
		VALUES('espn',$1,$2,$3,$4) ON CONFLICT(source,seed_slug,season) DO UPDATE
		SET refreshed_at=EXCLUDED.refreshed_at,teams=EXCLUDED.teams
		WHERE football_memberships.refreshed_at < EXCLUDED.refreshed_at
		OR (football_memberships.refreshed_at=EXCLUDED.refreshed_at AND football_memberships.teams=EXCLUDED.teams)
		RETURNING true`, roster.Seed.Slug, roster.Seed.Season, roster.RefreshedAt, body).Scan(&accepted)
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	// Older observations are safe no-ops. Equal-time divergent responses are
	// not: accepting them would hide a non-idempotent caller or bad receipt.
	var newer bool
	err = r.pool.QueryRow(ctx, `SELECT refreshed_at>$3 FROM football_memberships
		WHERE source='espn' AND seed_slug=$1 AND season=$2`, roster.Seed.Slug, roster.Seed.Season, roster.RefreshedAt).Scan(&newer)
	if err != nil {
		return err
	}
	if !newer {
		return football.ErrSourceConflict
	}
	return nil
}
