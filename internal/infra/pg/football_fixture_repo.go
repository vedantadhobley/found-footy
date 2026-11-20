// Native fixture import allocates canonical numbers atomically without transferring ownership or rewriting played history.
package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// ImportFixture creates or refreshes an unowned native staging fixture. A source
// reference is the sole lookup key: reviewed BindFixture crosswalks preserve
// existing numbers, while an unmapped ESPN match receives a local number.
// The country-only metadata exception never transfers live ownership. Native
// allocation must not be enabled alongside raw-ID creation by a legacy writer.
func (r *FootballSourceRepo) ImportFixture(ctx context.Context, in football.FixtureImport) (football.FixtureImportResult, error) {
	var result football.FixtureImportResult
	if err := in.Validate(); err != nil {
		return result, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Identity allocation and reviewed binding share one short namespace lock.
	// No network operation or public/workflow effect occurs in this transaction.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, footballIdentityLock); err != nil {
		return result, err
	}
	result.Binding.Match = in.Match.Ref
	var current bool
	err = tx.QueryRow(ctx, `SELECT fixture_id,is_current FROM fixture_source_refs WHERE source=$1 AND external_id=$2`,
		in.Match.Ref.Source, in.Match.Ref.ID).Scan(&result.Binding.FixtureID, &current)
	if err == nil {
		if !current {
			return football.FixtureImportResult{}, football.ErrSourceConflict
		}
		result.Outcome, err = importBoundFootballFixture(ctx, tx, result.Binding, in)
	} else if errors.Is(err, pgx.ErrNoRows) {
		result.Binding.FixtureID, err = createFootballFixture(ctx, tx, in)
		result.Outcome = football.ImportCreated
	}
	if err != nil {
		return football.FixtureImportResult{}, fmt.Errorf("import native fixture: %w", err)
	}
	// Component callers may omit routing. Runtime acquisition validates topic
	// identifiers before import; only verified routes can enable onboarding.
	if football.ValidFeedRoute(in.Match.Ref, in.Match.Competition.Slug) {
		if err := lockFixtureMutation(ctx, tx, result.Binding.FixtureID); err != nil {
			return football.FixtureImportResult{}, err
		}
		if err := persistFixtureFeedRouteTx(ctx, tx, result.Binding, in.Match, in.ObservedAt); err != nil {
			return football.FixtureImportResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return football.FixtureImportResult{}, err
	}
	return result, nil
}

// createFootballFixture commits the fixture, source reference and new typed
// parents together. Sequence gaps after rollback are harmless, orphan rows are not.
func createFootballFixture(ctx context.Context, tx pgx.Tx, in football.FixtureImport) (int64, error) {
	home, err := createFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Home.ID), "football_teams", "team_source_refs", "team_id", 0)
	if err != nil {
		return 0, err
	}
	away, err := createFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Away.ID), "football_teams", "team_source_refs", "team_id", 0)
	if err != nil {
		return 0, err
	}
	competition, err := createFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Competition.ID), "football_competitions", "competition_source_refs", "competition_id", in.CompetitionPriority)
	if err != nil {
		return 0, err
	}
	var priority int
	if err := tx.QueryRow(ctx, `SELECT priority FROM football_competitions WHERE id=$1`, competition).Scan(&priority); err != nil {
		return 0, err
	}
	// Recheck retained fixtures under the allocation lock as tests/import tools may
	// have added reviewed legacy rows since migration. This does not make a future
	// concurrent raw-ID vendor writer safe; runtime cutover must retire that writer.
	if _, err := tx.Exec(ctx, `SELECT setval('football_fixture_ids',GREATEST(COALESCE((SELECT max(id) FROM fixtures),1),(SELECT last_value FROM football_fixture_ids)),true)`); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRow(ctx, `SELECT nextval('football_fixture_ids')`).Scan(&id); err != nil {
		return 0, err
	}
	f, err := fixture.FromFootballMatch(id, in.Match, home, away, competition, priority, in.ObservedAt, in.ActivationWindow)
	if err != nil {
		return 0, err
	}
	if err := insertFixture(ctx, tx, f); err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO fixture_source_refs(source,external_id,fixture_id,is_current) VALUES($1,$2,$3,true)`,
		in.Match.Ref.Source, in.Match.Ref.ID, id)
	return id, err
}

// importBoundFootballFixture validates reviewed identity even when protected
// lifecycle or ownership makes the schedule refresh a no-op.
func importBoundFootballFixture(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, in football.FixtureImport) (football.FixtureImportOutcome, error) {
	if err := lockFixtureMutation(ctx, tx, binding.FixtureID); err != nil {
		return "", err
	}
	current, err := scanFixture(tx.QueryRow(ctx, `SELECT `+fixtureColumns+` FROM fixtures WHERE id=$1 FOR UPDATE`, binding.FixtureID))
	if err != nil {
		return "", err
	}
	home, err := resolveFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Home.ID), "team_source_refs", "team_id")
	if err != nil {
		return "", err
	}
	away, err := resolveFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Away.ID), "team_source_refs", "team_id")
	if err != nil {
		return "", err
	}
	competition, err := resolveFootballIdentity(ctx, tx, in.Match.Ref.Source, string(in.Match.Competition.ID), "competition_source_refs", "competition_id")
	if err != nil {
		return "", err
	}
	if home != current.Home.ID || away != current.Away.ID || competition != current.League.ID {
		return "", football.ErrSourceConflict
	}
	countryFilled, err := fillFootballCountryTx(ctx, tx, binding, current, in.Match.Competition.Country)
	if err != nil {
		return "", err
	}
	var protected bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fixture_source_state WHERE fixture_id=$1)
		OR EXISTS(SELECT 1 FROM events WHERE fixture_id=$1)`, current.ID).Scan(&protected); err != nil {
		return "", err
	}
	if current.OriginSource != football.SourceESPN || current.State != fixture.StateStaging || protected ||
		(current.LastPolledAt != nil && !in.ObservedAt.After(*current.LastPolledAt)) {
		if countryFilled {
			return football.ImportUpdated, nil
		}
		return football.ImportNoop, nil
	}
	target, err := fixture.RefreshFootballSchedule(current, in.Match, in.ObservedAt, in.ActivationWindow)
	if err != nil {
		return "", err
	}
	if target.State == fixture.StateCompleted {
		// This match was already retained before its terminal observation.
		// A lost onboarding response must not turn a known fixture into a
		// fresh historical import and bypass reader/event completion gates.
		target.State, target.CompletedAt = fixture.StateActive, nil
		at := in.ObservedAt.UTC()
		target.ActivatedAt, target.TerminalObservedAt = &at, &at
	}
	const query = `UPDATE fixtures SET
		state=$2,api_status_short=$3,api_status_long=$4,api_elapsed=$5,api_extra=$6,kickoff=$7,
		home_team_id=$8,home_team_name=$9,away_team_id=$10,away_team_name=$11,
		league_id=$12,league_name=$13,league_season=$14,
		home_score=$15,away_score=$16,home_winner=$17,away_winner=$18,
		activated_at=$19,completed_at=$20,terminal_observed_at=$21,last_activity_at=$22,last_polled_at=$23,
		league_country=$24,league_round=$25,home_penalty=$26,away_penalty=$27
		WHERE id=$1 AND state='staging' AND origin_source='espn'
		AND NOT EXISTS(SELECT 1 FROM fixture_source_state WHERE fixture_id=$1)
		AND NOT EXISTS(SELECT 1 FROM events WHERE fixture_id=$1)`
	tag, err := tx.Exec(ctx, query, fixtureArgs(target)...)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return football.ImportNoop, nil
	}
	return football.ImportUpdated, nil
}
