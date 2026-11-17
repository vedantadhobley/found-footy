// Database cutover inspection preserves played ownership and blocks unsafe return to raw vendor-ID allocation.
package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/config"
)

// footballCutoverDatabase exposes a read-only query surface, not a repair command.
type footballCutoverDatabase interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// verifyFootballDatabaseCutover checks durable lifecycle prerequisites before
// clients/schedules/pollers start. It does not certify future fixture crosswalks:
// every retained match in a native import window still needs explicit review.
func verifyFootballDatabaseCutover(ctx context.Context, db footballCutoverDatabase, provider config.FootballProvider) error {
	if db == nil {
		return fmt.Errorf("football source cutover: missing database reader")
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var blocked bool
	switch provider {
	case config.FootballProviderESPN:
		err := db.QueryRow(checkCtx, `SELECT EXISTS(SELECT 1 FROM fixtures f WHERE f.state='active'
			AND f.origin_source='api-football' AND NOT EXISTS(
				SELECT 1 FROM fixture_source_state s JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
				JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
				WHERE s.fixture_id=f.id AND a.source='espn' AND r.is_current))`).Scan(&blocked)
		if err != nil {
			return fmt.Errorf("football source cutover: inspect legacy active ownership: %w", err)
		}
		if blocked {
			return fmt.Errorf("football source cutover: legacy active fixtures need completion or reviewed per-fixture disposition")
		}
	case config.FootballProviderAPIFootball:
		err := db.QueryRow(checkCtx, `SELECT EXISTS(SELECT 1 FROM fixtures WHERE origin_source='espn')
			OR EXISTS(SELECT 1 FROM fixture_source_authorities WHERE source='espn')
			OR EXISTS(SELECT 1 FROM football_teams t WHERE NOT EXISTS(
				SELECT 1 FROM team_source_refs r WHERE r.source='api-football' AND r.team_id=t.id AND r.external_id=t.id::text))
			OR EXISTS(SELECT 1 FROM football_players p WHERE NOT EXISTS(
				SELECT 1 FROM player_source_refs r WHERE r.source='api-football' AND r.player_id=p.id AND r.external_id=p.id::text))
			OR EXISTS(SELECT 1 FROM football_competitions c WHERE NOT EXISTS(
				SELECT 1 FROM competition_source_refs r WHERE r.source='api-football' AND r.competition_id=c.id AND r.external_id=c.id::text))`).Scan(&blocked)
		if err != nil {
			return fmt.Errorf("football source cutover: inspect native allocation/ownership: %w", err)
		}
		if blocked {
			return fmt.Errorf("football source cutover: native allocation/ownership exists; raw-ID legacy restart requires reviewed recovery")
		}
	default:
		return fmt.Errorf("football source cutover: invalid selected provider")
	}
	return nil
}
