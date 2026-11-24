// Native fixture enrichment fills missing display facts without taking ownership of football or lifecycle state.
package pg

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// fillFootballMetadataTx requires the caller's fixture/row locks and validated
// canonical parents. A reviewed reference alone does not authorize enrichment
// of legacy history; only native creation or the exact current authority does.
// Completion freezes football facts, not missing descriptions. Successful fills
// update the caller's snapshot so a later full-row write cannot restore blanks.
func fillFootballMetadataTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, current *fixture.Fixture, metadata football.Competition) (bool, error) {
	if current == nil || !binding.ValidBinding() || binding.Match.Source != football.SourceESPN || current.ID != binding.FixtureID {
		return false, nil
	}
	country := missingFootballMetadata(current.League.Country, metadata.Country)
	round := missingFootballMetadata(current.League.Round, metadata.Round)
	season := 0
	if metadata.Season != nil && *metadata.Season > 0 && *metadata.Season == current.League.Season {
		season = *metadata.Season
	} else {
		round = ""
	}
	if country == "" && round == "" {
		return false, nil
	}
	var storedCountry, storedRound string
	err := tx.QueryRow(ctx, `UPDATE fixtures f SET
		league_country=CASE WHEN f.league_country='' AND $4<>'' THEN $4 ELSE f.league_country END,
		league_round=CASE WHEN f.league_round='' AND $5<>'' AND f.league_season=$6 AND $6>0 THEN $5 ELSE f.league_round END
		WHERE f.id=$1 AND ((f.league_country='' AND $4<>'')
			OR (f.league_round='' AND $5<>'' AND f.league_season=$6 AND $6>0))
		AND EXISTS(SELECT 1 FROM fixture_source_refs r
			WHERE r.fixture_id=f.id AND r.source=$2 AND r.external_id=$3 AND r.is_current)
		AND ((f.origin_source='espn' AND NOT EXISTS(
			SELECT 1 FROM fixture_source_state s WHERE s.fixture_id=f.id))
			OR EXISTS(SELECT 1 FROM fixture_source_state s
				JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
				WHERE s.fixture_id=f.id AND a.source=$2 AND a.external_id=$3))
		RETURNING f.league_country,f.league_round`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID, country, round, season).Scan(&storedCountry, &storedRound)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	current.League.Country, current.League.Round = storedCountry, storedRound
	return true, nil
}

// missingFootballMetadata accepts a bounded source fact only for a truly blank
// stored value; absent, invalid or conflicting input never erases known data.
func missingFootballMetadata(current, incoming string) string {
	if current != "" || strings.TrimSpace(incoming) == "" || len(incoming) > 256 || strings.ContainsFunc(incoming, unicode.IsControl) {
		return ""
	}
	return incoming
}
