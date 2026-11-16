// Legacy mutation fences share the native authority lock before obsolete provider facts can change canonical rows.
package pg

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// legacyFixtureSourcePredicate scopes legacy-specific selectors without hiding
// native fixtures from generic public/history readers. Binding alone is not
// authority, and a lost reader lease never restores the old provider's rights.
const legacyFixtureSourcePredicate = `fixtures.origin_source='api-football'
	AND NOT EXISTS(SELECT 1 FROM fixture_source_state s
		JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		WHERE s.fixture_id=fixtures.id AND a.source<>'api-football')`

// lockLegacyFixtureMutation serializes direct legacy writers with native
// authority assignment, then checks stored provenance and current authority.
// A missing fixture remains eligible for legacy ingest creation; event callers
// resolve their own immutable parent and handle missing rows separately.
func lockLegacyFixtureMutation(ctx context.Context, tx pgx.Tx, fixtureID int64) error {
	if fixtureID <= 0 {
		return football.ErrSourceFence
	}
	if err := lockFixtureMutation(ctx, tx, fixtureID); err != nil {
		return err
	}
	return checkLegacyFixtureSource(ctx, tx, &fixture.Fixture{ID: fixtureID})
}
