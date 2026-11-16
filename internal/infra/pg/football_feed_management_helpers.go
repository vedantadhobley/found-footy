// Feed-management helpers preserve ownership fences and monotonic played evidence without network effects.
package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// loadFixtureFeedTx reads the current binding and ownership under the caller's fixture lock.
func loadFixtureFeedTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding) (*fixture.Fixture, string, bool, *football.SourceAuthority, error) {
	f, err := scanFixture(tx.QueryRow(ctx, `SELECT `+fixtureColumns+` FROM fixtures WHERE id=$1 FOR UPDATE`, binding.FixtureID))
	if err != nil {
		return nil, "", false, nil, err
	}
	var route *string
	var playAt *time.Time
	err = tx.QueryRow(ctx, `SELECT reader_league,play_observed_at FROM fixture_source_refs
		WHERE fixture_id=$1 AND source=$2 AND external_id=$3 AND is_current FOR SHARE`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID).Scan(&route, &playAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", false, nil, football.ErrSourceConflict
	}
	if err != nil {
		return nil, "", false, nil, err
	}
	var history bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE fixture_id=$1)
		OR EXISTS(SELECT 1 FROM source_occurrences WHERE fixture_id=$1)`, f.ID).Scan(&history); err != nil {
		return nil, "", false, nil, err
	}
	played := playAt != nil || history || canonicalFixtureProvesPlay(f)
	var authority football.SourceAuthority
	authority.FixtureID = f.ID
	err = tx.QueryRow(ctx, `SELECT s.authority_epoch,a.source,a.external_id FROM fixture_source_state s
		JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
		WHERE s.fixture_id=$1 FOR UPDATE OF s`, f.ID).Scan(&authority.Epoch, &authority.Match.Source, &authority.Match.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", false, nil, err
	}
	var owner *football.SourceAuthority
	if err == nil {
		owner = &authority
	}
	league := ""
	if route != nil {
		league = *route
	}
	return f, league, played, owner, nil
}

// canonicalFixtureProvesPlay protects retained legacy facts even without native delivery history.
func canonicalFixtureProvesPlay(f *fixture.Fixture) bool {
	switch f.APIStatus.Short {
	case apifootball.StatusFirstHalf, apifootball.StatusSecondHalf, apifootball.StatusHalftime,
		apifootball.StatusBreakTime, apifootball.StatusExtraTime, apifootball.StatusPenaltyPlay,
		apifootball.StatusFullTime, apifootball.StatusAfterExtra, apifootball.StatusPenaltyDone, apifootball.StatusLive:
		return true
	}
	for _, value := range []*int{f.APIElapsed, f.APIExtra, f.HomeScore, f.AwayScore, f.HomePenalty, f.AwayPenalty} {
		if value != nil && *value > 0 {
			return true
		}
	}
	return false
}

// assignFixtureFeedAuthorityTx installs only the caller-reviewed assignment; no lease implies ownership.
func assignFixtureFeedAuthorityTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, expected int64) (football.SourceAuthority, error) {
	out := football.SourceAuthority{FixtureBinding: binding}
	var epoch int64
	var source football.Source
	var external football.MatchID
	err := tx.QueryRow(ctx, `SELECT s.authority_epoch,a.source,a.external_id FROM fixture_source_state s
		JOIN fixture_source_authorities a ON a.fixture_id=s.fixture_id AND a.authority_epoch=s.authority_epoch
		WHERE s.fixture_id=$1 FOR UPDATE OF s`, binding.FixtureID).Scan(&epoch, &source, &external)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	if source == binding.Match.Source && external == binding.Match.ID {
		if epoch != expected && epoch != expected+1 {
			return out, football.ErrSourceFence
		}
		out.Epoch = epoch
		return out, nil
	}
	if epoch != expected {
		return out, football.ErrSourceFence
	}
	out.Epoch = epoch + 1
	if _, err := tx.Exec(ctx, `INSERT INTO fixture_source_authorities(fixture_id,authority_epoch,source,external_id)
		VALUES($1,$2,$3,$4)`, binding.FixtureID, out.Epoch, binding.Match.Source, binding.Match.ID); err != nil {
		return out, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO fixture_source_state(fixture_id,authority_epoch) VALUES($1,$2)
		ON CONFLICT(fixture_id) DO UPDATE SET authority_epoch=EXCLUDED.authority_epoch,
		session_generation=0,session_id=NULL,lease_until=NULL,readiness='unavailable',destructive_allowed=false,
		continuity=0,delivery_ordinal=0,wire_mid=0,checkpoint_mid=0,revision=0,
		baseline=true,normalized_observation=NULL,received_at=NULL,wire_received_at=NULL,delivery_hash=NULL,
		retry_not_before=NULL,access_refused=false,last_failure='',terminal_since=NULL,health_evidence=NULL`, binding.FixtureID, out.Epoch)
	return out, err
}

// revokeFixtureFeedTx drains eligibility without erasing health or access-recovery controls.
func revokeFixtureFeedTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, at time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE fixture_source_state SET readiness='unavailable',destructive_allowed=false,
		lease_until=CASE WHEN lease_until IS NULL THEN NULL ELSE LEAST(lease_until,clock_timestamp()) END,
		normalized_observation=NULL WHERE fixture_id=$1`, binding.FixtureID); err != nil {
		return err
	}
	return resetNativeEvidenceTx(ctx, tx, binding, at)
}

// storeManagedFixtureTx writes one already-fenced lifecycle projection without changing provenance.
func storeManagedFixtureTx(ctx context.Context, tx pgx.Tx, f *fixture.Fixture) error {
	if err := f.ValidateInvariants(); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE fixtures SET
		state=$2,api_status_short=$3,api_status_long=$4,api_elapsed=$5,api_extra=$6,kickoff=$7,
		home_team_id=$8,home_team_name=$9,away_team_id=$10,away_team_name=$11,
		league_id=$12,league_name=$13,league_season=$14,
		home_score=$15,away_score=$16,home_winner=$17,away_winner=$18,
		activated_at=$19,completed_at=$20,terminal_observed_at=$21,last_activity_at=$22,last_polled_at=$23,
		league_country=$24,league_round=$25,home_penalty=$26,away_penalty=$27 WHERE id=$1`, fixtureArgs(f)...)
	return err
}

// verifyFixtureFeedParentsTx proves orientation through existing explicit source bindings.
func verifyFixtureFeedParentsTx(ctx context.Context, tx pgx.Tx, f *fixture.Fixture, match football.Match) error {
	home, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Home.ID), "team_source_refs", "team_id")
	if err != nil {
		return err
	}
	away, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Away.ID), "team_source_refs", "team_id")
	if err != nil {
		return err
	}
	league, err := resolveFootballIdentity(ctx, tx, match.Ref.Source, string(match.Competition.ID), "competition_source_refs", "competition_id")
	if err != nil {
		return err
	}
	if home != f.Home.ID || away != f.Away.ID || league != f.League.ID {
		return football.ErrSourceConflict
	}
	return nil
}

// persistFixtureFeedRouteTx accepts only newer verified headers and never clears affirmative play history.
func persistFixtureFeedRouteTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, match football.Match, at time.Time) error {
	if match.Validate() != nil || !football.ValidFeedRoute(match.Ref, match.Competition.Slug) || match.Ref != binding.Match || at.IsZero() {
		return football.ErrSourceConflict
	}
	var previousRoute *string
	var previousAt *time.Time
	if err := tx.QueryRow(ctx, `SELECT reader_league,route_observed_at FROM fixture_source_refs
		WHERE fixture_id=$1 AND source=$2 AND external_id=$3 AND is_current FOR UPDATE`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID).Scan(&previousRoute, &previousAt); err != nil {
		return err
	}
	if previousRoute != nil && *previousRoute != match.Competition.Slug && previousAt != nil {
		if previousAt.Equal(at) {
			return football.ErrSourceConflict
		}
		if at.After(*previousAt) {
			// Route changes invalidate an old reader atomically, even when its
			// read-only owner check raced this transaction. Recovery controls stay.
			if err := revokeFixtureFeedTx(ctx, tx, binding, at); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, `UPDATE fixture_source_refs SET
		reader_league=CASE WHEN route_observed_at IS NULL OR route_observed_at<$4 THEN $5 ELSE reader_league END,
		route_observed_at=CASE WHEN route_observed_at IS NULL OR route_observed_at<$4 THEN $4 ELSE route_observed_at END,
		play_observed_at=CASE WHEN $6 THEN COALESCE(play_observed_at,$4) ELSE play_observed_at END
		WHERE fixture_id=$1 AND source=$2 AND external_id=$3 AND is_current`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID, at.UTC(), match.Competition.Slug, football.MatchProvesPlay(match))
	return err
}

// recordFixtureFeedPlayTx makes positive reader evidence survive later NS/PST regressions.
func recordFixtureFeedPlayTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, observation *football.Observation, at time.Time) error {
	if observation == nil || !football.ObservationProvesPlay(*observation) {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE fixture_source_refs SET play_observed_at=COALESCE(play_observed_at,$4)
		WHERE fixture_id=$1 AND source=$2 AND external_id=$3 AND is_current`,
		binding.FixtureID, binding.Match.Source, binding.Match.ID, at.UTC())
	return err
}

// requireManagedFeedActiveTx preserves low-level fixtures without routes while fencing stopped runtime owners.
func requireManagedFeedActiveTx(ctx context.Context, tx pgx.Tx, authority football.SourceAuthority) error {
	var eligible bool
	err := tx.QueryRow(ctx, `SELECT r.reader_league IS NULL OR f.state='active' FROM fixture_source_refs r
		JOIN fixtures f ON f.id=r.fixture_id WHERE r.fixture_id=$1 AND r.source=$2 AND r.external_id=$3 AND r.is_current`,
		authority.FixtureID, authority.Match.Source, authority.Match.ID).Scan(&eligible)
	if err != nil {
		return err
	}
	if !eligible {
		return football.ErrSourceFence
	}
	return nil
}
