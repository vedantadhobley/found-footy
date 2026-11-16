// Source identity storage preserves canonical IDs and uses compare-and-swap authority assignments without enabling a provider runtime.
package pg

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// FootballSourceRepo stores reviewed source bindings, ordered evidence and
// fenced canonical transitions. Temporal and public effects stay outside SQL.
type FootballSourceRepo struct {
	pool       *Pool
	healthMode providerintegrity.EnforcementMode
}

// NewFootballSourceRepo reuses the traced pool without installing an application caller.
func NewFootballSourceRepo(pool *Pool) *FootballSourceRepo { return &FootballSourceRepo{pool: pool} }

// NewFootballSourceRepoWithHealth enables application-owned native health. The
// component-only constructor does not install policy or certify live readiness.
func NewFootballSourceRepoWithHealth(pool *Pool, mode providerintegrity.EnforcementMode) (*FootballSourceRepo, error) {
	if !mode.Valid() {
		return nil, football.ErrSourceConflict
	}
	return &FootballSourceRepo{pool: pool, healthMode: mode}, nil
}

// BindFixture is retry-idempotent and never retargets an existing external ID.
// Review of competition, participants, orientation and kickoff precedes this RPC.
func (r *FootballSourceRepo) BindFixture(ctx context.Context, binding football.FixtureBinding) error {
	if !binding.ValidBinding() {
		return football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockFixtureMutation(ctx, tx, binding.FixtureID); err != nil {
		return err
	}
	// ON CONFLICT does not rewrite history. Inspect the existing row after
	// conflict, including conflicts with another fixture's concurrent binder.
	_, err = tx.Exec(ctx, `INSERT INTO fixture_source_refs (fixture_id,source,external_id,is_current)
		VALUES ($1,$2,$3,true) ON CONFLICT DO NOTHING`, binding.FixtureID, binding.Match.Source, binding.Match.ID)
	if err != nil {
		return err
	}
	var fixtureID int64
	var current bool
	err = tx.QueryRow(ctx, `SELECT fixture_id,is_current FROM fixture_source_refs
		WHERE source=$1 AND external_id=$2`, binding.Match.Source, binding.Match.ID).Scan(&fixtureID, &current)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (fixtureID != binding.FixtureID || !current)) {
		return football.ErrSourceConflict
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ResolveFixture reads a source identity without name matching or copying external numbers into canonical IDs.
func (r *FootballSourceRepo) ResolveFixture(ctx context.Context, ref football.MatchRef) (football.FixtureBinding, error) {
	binding := football.FixtureBinding{Match: ref}
	err := r.pool.QueryRow(ctx, `SELECT fixture_id FROM fixture_source_refs
		WHERE source=$1 AND external_id=$2`, ref.Source, ref.ID).Scan(&binding.FixtureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return binding, football.ErrSourceNotFound
	}
	return binding, err
}

// AssignAuthority commits an explicit reviewed assignment, never an automatic
// active-fixture transfer policy. expectedEpoch is zero only before any owner;
// retries of the same assignment return the committed epoch without clearing a
// reader. The future coordinator must also prove lifecycle transfer eligibility.
func (r *FootballSourceRepo) AssignAuthority(ctx context.Context, binding football.FixtureBinding, expectedEpoch int64) (football.SourceAuthority, error) {
	var out football.SourceAuthority
	if !binding.ValidBinding() || expectedEpoch < 0 {
		return out, football.ErrSourceConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockFixtureMutation(ctx, tx, binding.FixtureID); err != nil {
		return out, err
	}
	var current bool
	err = tx.QueryRow(ctx, `SELECT is_current FROM fixture_source_refs
		WHERE fixture_id=$1 AND source=$2 AND external_id=$3 FOR SHARE`, binding.FixtureID, binding.Match.Source, binding.Match.ID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !current) {
		return out, football.ErrSourceConflict
	}
	if err != nil {
		return out, err
	}
	var epoch int64
	var source, external string
	err = tx.QueryRow(ctx, `SELECT s.authority_epoch,a.source,a.external_id
		FROM fixture_source_state s JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		WHERE s.fixture_id=$1 FOR UPDATE OF s`, binding.FixtureID).Scan(&epoch, &source, &external)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if source == string(binding.Match.Source) && external == string(binding.Match.ID) {
		if epoch != expectedEpoch && epoch != expectedEpoch+1 {
			return out, football.ErrSourceFence
		}
		return football.SourceAuthority{FixtureBinding: binding, Epoch: epoch}, tx.Commit(ctx)
	}
	if epoch != expectedEpoch {
		return out, football.ErrSourceFence
	}
	out = football.SourceAuthority{FixtureBinding: binding, Epoch: epoch + 1}
	_, err = tx.Exec(ctx, `INSERT INTO fixture_source_authorities(fixture_id,authority_epoch,source,external_id)
		VALUES($1,$2,$3,$4)`, binding.FixtureID, out.Epoch, binding.Match.Source, binding.Match.ID)
	if err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO fixture_source_state(fixture_id,authority_epoch)
		VALUES($1,$2) ON CONFLICT(fixture_id) DO UPDATE SET authority_epoch=EXCLUDED.authority_epoch,
		session_generation=0,session_id=NULL,lease_until=NULL,readiness='unavailable',destructive_allowed=false,
		continuity=0,delivery_ordinal=0,wire_mid=0,checkpoint_mid=0,revision=0,
		baseline=true,normalized_observation=NULL,received_at=NULL,wire_received_at=NULL,delivery_hash=NULL,
		retry_not_before=NULL,access_refused=false,last_failure='',terminal_since=NULL,health_evidence=NULL`, binding.FixtureID, out.Epoch)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// lockSourceAuthority serializes source operations under the same fixture lock
// as canonical writers. Authority validation precedes any retry result.
func lockSourceAuthority(ctx context.Context, tx pgx.Tx, authority football.SourceAuthority) error {
	if !authority.ValidBinding() || authority.Epoch < 1 {
		return football.ErrSourceFence
	}
	if err := lockFixtureMutation(ctx, tx, authority.FixtureID); err != nil {
		return err
	}
	var valid bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM fixture_source_state s
		JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
		WHERE s.fixture_id=$1 AND s.authority_epoch=$2 AND a.source=$3 AND a.external_id=$4 AND r.is_current)`,
		authority.FixtureID, authority.Epoch, authority.Match.Source, authority.Match.ID).Scan(&valid)
	if err != nil {
		return fmt.Errorf("lock football source: %w", err)
	}
	if !valid {
		return football.ErrSourceFence
	}
	return nil
}
