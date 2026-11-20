// Native fixture enrichment fills missing display facts without taking ownership of football or lifecycle state.
package pg

import (
	"context"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// fillFootballCountryTx requires the caller's fixture/row locks and validated
// canonical parents. A reviewed reference alone does not authorize enrichment
// of legacy history; only native creation or the exact current authority does.
// Successful fills update the caller's snapshot to prevent a later write in
// this transaction from restoring its formerly empty country.
func fillFootballCountryTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, current *fixture.Fixture, country string) (bool, error) {
	if current == nil || !binding.ValidBinding() || binding.Match.Source != football.SourceESPN || current.ID != binding.FixtureID ||
		current.State == fixture.StateCompleted || current.League.Country != "" || strings.TrimSpace(country) == "" ||
		len(country) > 256 || strings.ContainsFunc(country, unicode.IsControl) {
		return false, nil
	}
	tag, err := tx.Exec(ctx, `UPDATE fixtures f SET league_country=$4
		WHERE f.id=$1 AND f.state<>'completed' AND f.league_country=''
		AND EXISTS(SELECT 1 FROM fixture_source_refs r
			WHERE r.fixture_id=f.id AND r.source=$2 AND r.external_id=$3 AND r.is_current)
		AND ((f.origin_source='espn' AND NOT EXISTS(
			SELECT 1 FROM fixture_source_state s WHERE s.fixture_id=f.id))
			OR EXISTS(SELECT 1 FROM fixture_source_state s
				JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
				WHERE s.fixture_id=f.id AND a.source=$2 AND a.external_id=$3))`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID, country)
	if err != nil {
		return false, err
	}
	changed := tag.RowsAffected() != 0
	if changed {
		current.League.Country = country
	}
	return changed, nil
}
