// Typed football identity resolution preserves existing integers without making raw provider IDs a future allocation strategy.
package pg

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const footballIdentityLock int64 = 7381240941004933444

// FootballIdentityRepo resolves typed source references. It has no runtime
// caller: mixed local allocation remains unsafe until all creation paths are
// source-aware or legacy raw-ID ingestion has been retired.
type FootballIdentityRepo struct{ pool *Pool }

// NewFootballIdentityRepo reuses the traced pool without registering a live allocator.
func NewFootballIdentityRepo(pool *Pool) *FootballIdentityRepo {
	return &FootballIdentityRepo{pool: pool}
}

// BackfillLegacy registers retained legacy IDs without changing public integers.
// It fails on conflicting existing mappings rather than retargeting a native ID.
func (r *FootballIdentityRepo) BackfillLegacy(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `SELECT backfill_legacy_football_identities()`)
	return err
}

// BindTeam records a reviewed crosswalk to an existing canonical team.
func (r *FootballIdentityRepo) BindTeam(ctx context.Context, source football.Source, externalID football.TeamID, canonicalID int) error {
	return r.bind(ctx, source, string(externalID), canonicalID, "team_source_refs", "team_id")
}

// BindPlayer records an identified player; absent source IDs are never synthesized.
func (r *FootballIdentityRepo) BindPlayer(ctx context.Context, source football.Source, externalID football.PlayerID, canonicalID int) error {
	return r.bind(ctx, source, string(externalID), canonicalID, "player_source_refs", "player_id")
}

// BindCompetition records a reviewed crosswalk without overwriting product priority.
func (r *FootballIdentityRepo) BindCompetition(ctx context.Context, source football.Source, externalID football.CompetitionID, canonicalID int) error {
	return r.bind(ctx, source, string(externalID), canonicalID, "competition_source_refs", "competition_id")
}

// ResolveTeam uses source identity, never a name join.
func (r *FootballIdentityRepo) ResolveTeam(ctx context.Context, source football.Source, externalID football.TeamID) (int, error) {
	return resolveFootballIdentity(ctx, r.pool, source, string(externalID), "team_source_refs", "team_id")
}

// ResolvePlayer preserves missing identification as an error, not a fake ID.
func (r *FootballIdentityRepo) ResolvePlayer(ctx context.Context, source football.Source, externalID football.PlayerID) (int, error) {
	return resolveFootballIdentity(ctx, r.pool, source, string(externalID), "player_source_refs", "player_id")
}

// ResolveCompetition is independent of any league ID's numeric ordering.
func (r *FootballIdentityRepo) ResolveCompetition(ctx context.Context, source football.Source, externalID football.CompetitionID) (int, error) {
	return resolveFootballIdentity(ctx, r.pool, source, string(externalID), "competition_source_refs", "competition_id")
}

// ResolveOrCreateTeam allocates only for a concrete previously unseen source identity.
func (r *FootballIdentityRepo) ResolveOrCreateTeam(ctx context.Context, source football.Source, externalID football.TeamID) (int, error) {
	return r.create(ctx, source, string(externalID), "football_teams", "team_source_refs", "team_id", 0)
}

// ResolveOrCreatePlayer never requires a name, but an unavailable source ID must remain unavailable.
func (r *FootballIdentityRepo) ResolveOrCreatePlayer(ctx context.Context, source football.Source, externalID football.PlayerID) (int, error) {
	return r.create(ctx, source, string(externalID), "football_players", "player_source_refs", "player_id", 0)
}

// ResolveOrCreateCompetition requires explicit positive product priority for a new identity.
func (r *FootballIdentityRepo) ResolveOrCreateCompetition(ctx context.Context, source football.Source, externalID football.CompetitionID, priority int) (int, error) {
	if priority < 1 || priority > math.MaxInt32 {
		return 0, football.ErrSourceConflict
	}
	return r.create(ctx, source, string(externalID), "football_competitions", "competition_source_refs", "competition_id", priority)
}

// CompetitionPriority returns stored product metadata rather than deriving it from a provider number.
func (r *FootballIdentityRepo) CompetitionPriority(ctx context.Context, canonicalID int) (int, error) {
	var priority int
	err := r.pool.QueryRow(ctx, `SELECT priority FROM football_competitions WHERE id=$1`, canonicalID).Scan(&priority)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, football.ErrSourceNotFound
	}
	return priority, err
}

// bind serializes the rare crosswalk/allocation operations against legacy backfill.
// Table/column names below originate only from typed methods, never caller data.
func (r *FootballIdentityRepo) bind(ctx context.Context, source football.Source, externalID string, canonicalID int, table, column string) error {
	if !validFootballIdentity(source, externalID) || canonicalID < 1 || canonicalID > math.MaxInt32 {
		return football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return err
	}
	if err := bindFootballIdentityTx(ctx, tx, source, externalID, canonicalID, table, column); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// bindFootballIdentityTx lets a reviewed batch share one atomic commit rather
// than leaving immutable parent mappings behind after a later fixture fails.
// The caller validates the typed identity and holds footballIdentityLock; table
// and column come only from package-owned typed paths, never manifest strings.
func bindFootballIdentityTx(ctx context.Context, tx pgx.Tx, source football.Source, externalID string, canonicalID int, table, column string) error {
	query := fmt.Sprintf(`INSERT INTO %s(source,external_id,%s) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, pgx.Identifier{table}.Sanitize(), pgx.Identifier{column}.Sanitize())
	if _, err := tx.Exec(ctx, query, source, externalID, canonicalID); err != nil {
		return err
	}
	got, err := resolveFootballIdentity(ctx, tx, source, externalID, table, column)
	if errors.Is(err, football.ErrSourceNotFound) || (err == nil && got != canonicalID) {
		return football.ErrSourceConflict
	}
	if err != nil {
		return err
	}
	return nil
}

// create commits parent and source reference atomically; retries cannot orphan parents or allocate twice.
func (r *FootballIdentityRepo) create(ctx context.Context, source football.Source, externalID, parent, refs, column string, priority int) (int, error) {
	if !validFootballIdentity(source, externalID) {
		return 0, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return 0, err
	}
	id, err := createFootballIdentity(ctx, tx, source, externalID, parent, refs, column, priority)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

// createFootballIdentity joins an existing registry-locked transaction so a
// fixture and all newly required typed parents either commit together or not at all.
func createFootballIdentity(ctx context.Context, tx pgx.Tx, source football.Source, externalID, parent, refs, column string, priority int) (int, error) {
	if existing, err := resolveFootballIdentity(ctx, tx, source, externalID, refs, column); !errors.Is(err, football.ErrSourceNotFound) {
		if err != nil {
			return 0, err
		}
		return existing, nil
	}
	query := fmt.Sprintf(`INSERT INTO %s DEFAULT VALUES RETURNING id`, pgx.Identifier{parent}.Sanitize())
	var id int
	var err error
	if priority > 0 {
		query = `INSERT INTO football_competitions(priority) VALUES($1) RETURNING id`
		err = tx.QueryRow(ctx, query, priority).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, query).Scan(&id)
	}
	if err != nil {
		return 0, err
	}
	query = fmt.Sprintf(`INSERT INTO %s(source,external_id,%s) VALUES($1,$2,$3)`, pgx.Identifier{refs}.Sanitize(), pgx.Identifier{column}.Sanitize())
	if _, err := tx.Exec(ctx, query, source, externalID, id); err != nil {
		return 0, err
	}
	return id, nil
}

// resolveFootballIdentity keeps source namespaces separate and does not turn absence into allocation.
func resolveFootballIdentity(ctx context.Context, q sourceQuerier, source football.Source, externalID, table, column string) (int, error) {
	if !validFootballIdentity(source, externalID) {
		return 0, football.ErrSourceConflict
	}
	var id int
	query := fmt.Sprintf(`SELECT %s FROM %s WHERE source=$1 AND external_id=$2`, pgx.Identifier{column}.Sanitize(), pgx.Identifier{table}.Sanitize())
	err := q.QueryRow(ctx, query, source, externalID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, football.ErrSourceNotFound
	}
	return id, err
}

// validFootballIdentity matches the bounded opaque source-ID contract without accepting unknown sources.
func validFootballIdentity(source football.Source, externalID string) bool {
	return (source == football.SourceESPN || source == football.SourceAPIFootball) && len(externalID) > 0 && len(externalID) <= 128 && !strings.ContainsFunc(externalID, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}
