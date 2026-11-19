// Reviewed parent catalogs preserve identities beyond the cutover fixture window without allocating or renaming them.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// cutoverParentSnapshot pins catalog metadata and both directions of the source relation.
type cutoverParentSnapshot struct {
	Catalog    json.RawMessage
	References json.RawMessage
}

// cutoverParent carries only validated identities and package-owned SQL identifiers.
type cutoverParent struct {
	id                    int
	external              string
	observed              time.Time
	evidence              string
	catalog, refs, column string
}

// cutoverTeams keeps canonical/source team identity separate from competition identity.
func (m FootballCutoverManifest) cutoverTeams() []cutoverParent {
	parents := make([]cutoverParent, 0, len(m.Teams))
	for _, p := range m.Teams {
		parents = append(parents, cutoverParent{p.TeamID, string(p.SourceTeamID), p.ObservedAt, p.EvidenceSHA256,
			"football_teams", "team_source_refs", "team_id"})
	}
	return parents
}

// cutoverCompetitions pins stored priorities without applying runtime priority defaults.
func (m FootballCutoverManifest) cutoverCompetitions() []cutoverParent {
	parents := make([]cutoverParent, 0, len(m.Competitions))
	for _, p := range m.Competitions {
		parents = append(parents, cutoverParent{p.CompetitionID, string(p.SourceCompetitionID), p.ObservedAt, p.EvidenceSHA256,
			"football_competitions", "competition_source_refs", "competition_id"})
	}
	return parents
}

// loadFootballCutoverParents reads each declared identity once, including parents absent from every listed fixture.
func loadFootballCutoverParents(ctx context.Context, tx pgx.Tx, parents []cutoverParent, now time.Time) ([]FootballCutoverParentItem, []cutoverParentSnapshot, error) {
	items := make([]FootballCutoverParentItem, 0, len(parents))
	snapshots := make([]cutoverParentSnapshot, 0, len(parents))
	for _, p := range parents {
		item := FootballCutoverParentItem{CanonicalID: p.id, ExternalID: p.external,
			EvidenceSHA256: p.evidence, Blocked: []FootballCutoverBlock{}}
		var snapshot cutoverParentSnapshot
		var missing, conflict bool
		query := fmt.Sprintf(`SELECT
			(SELECT to_jsonb(p) FROM %s p WHERE id=$1),
			(SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.external_id),'[]') FROM %s r
			 WHERE r.source='espn' AND (r.external_id=$2 OR r.%s=$1)),
			EXISTS(SELECT 1 FROM %s WHERE source='espn' AND external_id=$2 AND %s=$1),
			NOT EXISTS(SELECT 1 FROM %s WHERE id=$1),
			EXISTS(SELECT 1 FROM %s WHERE source='espn' AND
			 ((external_id=$2 AND %s<>$1) OR (%s=$1 AND external_id<>$2)))`,
			pgx.Identifier{p.catalog}.Sanitize(), pgx.Identifier{p.refs}.Sanitize(), pgx.Identifier{p.column}.Sanitize(),
			pgx.Identifier{p.refs}.Sanitize(), pgx.Identifier{p.column}.Sanitize(), pgx.Identifier{p.catalog}.Sanitize(),
			pgx.Identifier{p.refs}.Sanitize(), pgx.Identifier{p.column}.Sanitize(), pgx.Identifier{p.column}.Sanitize())
		if err := tx.QueryRow(ctx, query, p.id, p.external).Scan(&snapshot.Catalog, &snapshot.References,
			&item.BindingExists, &missing, &conflict); err != nil {
			return nil, nil, err
		}
		if missing {
			item.Blocked = append(item.Blocked, CutoverMissingParent)
		}
		if conflict {
			item.Blocked = append(item.Blocked, CutoverReferenceConflict)
		}
		if p.observed.After(now) {
			item.Blocked = append(item.Blocked, CutoverFutureParentEvidence)
		}
		items, snapshots = append(items, item), append(snapshots, snapshot)
	}
	return items, snapshots, nil
}

// lockFootballCutoverParents fences ordinary catalog edits while the identity namespace excludes other binding writers.
// The caller already holds the identity, health and fixture locks; parent order is normalized team then competition ID.
func lockFootballCutoverParents(ctx context.Context, tx pgx.Tx, manifest FootballCutoverManifest) error {
	for _, parents := range [][]cutoverParent{manifest.cutoverTeams(), manifest.cutoverCompetitions()} {
		for _, p := range parents {
			var id int
			query := fmt.Sprintf(`SELECT id FROM %s WHERE id=$1 FOR UPDATE`, pgx.Identifier{p.catalog}.Sanitize())
			if err := tx.QueryRow(ctx, query, p.id).Scan(&id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	return nil
}

// bindFootballCutoverParentsTx adds only reviewed source references; audit/fixture failure rolls them all back.
func bindFootballCutoverParentsTx(ctx context.Context, tx pgx.Tx, manifest FootballCutoverManifest) error {
	for _, parents := range [][]cutoverParent{manifest.cutoverTeams(), manifest.cutoverCompetitions()} {
		for _, p := range parents {
			if err := bindFootballIdentityTx(ctx, tx, football.SourceESPN, p.external, p.id, p.refs, p.column); err != nil {
				return err
			}
		}
	}
	return nil
}
