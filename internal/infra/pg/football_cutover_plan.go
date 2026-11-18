// Cutover planning reads a bounded, consistent snapshot without granting reader, lifecycle or identity credit.
package pg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// cutoverSnapshot hashes only bounded relational facts, never retained source documents.
type cutoverSnapshot struct {
	Fixture    json.RawMessage
	Source     json.RawMessage
	References json.RawMessage
	Parents    json.RawMessage
	Authority  *football.SourceAuthority
	History    bool
	LeaseUntil *time.Time
	Played     bool
}

// PlanFootballCutover pins one MVCC snapshot; it cannot bind, allocate, audit or probe a provider.
func (r *FootballSourceRepo) PlanFootballCutover(ctx context.Context, manifest FootballCutoverManifest) (FootballCutoverPlan, error) {
	manifest, err := manifest.Normalize()
	if err != nil {
		return FootballCutoverPlan{}, err
	}
	bounded, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tx, err := r.pool.BeginTx(bounded, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return FootballCutoverPlan{}, err
	}
	defer func() { _ = tx.Rollback(bounded) }()
	plan, err := loadFootballCutoverPlan(bounded, tx, manifest)
	if err != nil {
		return plan, err
	}
	return plan, tx.Commit(bounded)
}

// loadFootballCutoverPlan also runs under apply's ordered locks; database time affects eligibility, not the token.
func loadFootballCutoverPlan(ctx context.Context, tx pgx.Tx, manifest FootballCutoverManifest) (FootballCutoverPlan, error) {
	plan := FootballCutoverPlan{Version: 1, Items: []FootballCutoverItem{}, Blocked: []FootballCutoverBlock{}, UnlistedFixtureIDs: []int64{}}
	var err error
	plan.ManifestHash, err = cutoverDigest(manifest)
	if err != nil {
		return plan, err
	}
	var now time.Time
	var health json.RawMessage
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp(),jsonb_build_object('generation',generation,'policy',policy,'last_assessed_at',last_assessed_at)
		FROM football_source_health WHERE source='espn'`).Scan(&now, &health); err != nil {
		return plan, err
	}
	ids := make([]int64, 0, len(manifest.Fixtures))
	snapshots := make([]cutoverSnapshot, 0, len(manifest.Fixtures))
	for _, input := range manifest.Fixtures {
		ids = append(ids, input.FixtureID)
		item, snapshot, err := loadFootballCutoverItem(ctx, tx, input, now)
		if err != nil {
			return plan, err
		}
		plan.Items = append(plan.Items, item)
		snapshots = append(snapshots, snapshot)
	}
	// Every outstanding fixture and every retained fixture in the import window
	// needs a disposition. An omitted row must not become a second native match.
	rows, err := tx.Query(ctx, `SELECT id FROM fixtures WHERE state<>'completed' OR (kickoff >= $1 AND kickoff < $2)
		ORDER BY id LIMIT $3`, manifest.From, manifest.Until, MaximumFootballCutoverFixtures+1)
	if err != nil {
		return plan, err
	}
	defer rows.Close()
	inventory := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return plan, err
		}
		inventory = append(inventory, id)
		if !slices.Contains(ids, id) {
			plan.UnlistedFixtureIDs = append(plan.UnlistedFixtureIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		return plan, err
	}
	if len(inventory) > MaximumFootballCutoverFixtures {
		plan.Blocked = append(plan.Blocked, CutoverInventoryTooLarge)
	}
	if len(plan.UnlistedFixtureIDs) > 0 {
		plan.Blocked = append(plan.Blocked, CutoverUnlistedFixtures)
	}
	plan.Eligible = len(plan.Blocked) == 0
	for _, item := range plan.Items {
		if len(item.Blocked) > 0 {
			plan.Eligible = false
		}
	}
	if plan.Eligible {
		plan.ExpectedToken, err = cutoverDigest(struct {
			Manifest  string
			Health    json.RawMessage
			Inventory []int64
			Fixtures  []cutoverSnapshot
		}{plan.ManifestHash, health, inventory, snapshots})
	}
	return plan, err
}

// loadFootballCutoverItem distinguishes missing state, immutable-reference conflicts and unsafe ownership.
func loadFootballCutoverItem(ctx context.Context, tx pgx.Tx, input FootballCutoverFixture, now time.Time) (FootballCutoverItem, cutoverSnapshot, error) {
	item := FootballCutoverItem{FixtureID: input.FixtureID, Action: input.Action,
		Binding:        football.FixtureBinding{FixtureID: input.FixtureID, Match: input.Match.Ref},
		EvidenceSHA256: input.EvidenceSHA256, Blocked: []FootballCutoverBlock{}}
	snapshot := cutoverSnapshot{}
	f, err := scanFixture(tx.QueryRow(ctx, `SELECT `+fixtureColumns+` FROM fixtures WHERE id=$1`, input.FixtureID))
	if errors.Is(err, fixture.ErrNotFound) {
		item.Blocked = append(item.Blocked, CutoverMissingFixture)
		return item, snapshot, nil
	}
	if err != nil {
		return item, snapshot, err
	}
	item.State = f.State
	var epoch int64
	var source football.Source
	var external football.MatchID
	err = tx.QueryRow(ctx, `SELECT s.authority_epoch,a.source,a.external_id FROM fixture_source_state s
		JOIN fixture_source_authorities a USING(fixture_id,authority_epoch) WHERE s.fixture_id=$1`, input.FixtureID).Scan(&epoch, &source, &external)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return item, snapshot, err
	}
	if err == nil {
		item.Authority = &football.SourceAuthority{FixtureBinding: football.FixtureBinding{FixtureID: input.FixtureID, Match: football.MatchRef{Source: source, ID: external}}, Epoch: epoch}
		snapshot.Authority = item.Authority
	}
	var conflict, parentsMissing bool
	err = tx.QueryRow(ctx, cutoverSnapshotSQL, input.FixtureID, input.Match.Ref.ID,
		input.HomeTeamID, input.AwayTeamID, input.CompetitionID,
		input.Match.Home.ID, input.Match.Away.ID, input.Match.Competition.ID).Scan(
		&snapshot.Fixture, &snapshot.Source, &snapshot.References, &snapshot.Parents,
		&snapshot.History, &snapshot.LeaseUntil, &snapshot.Played, &item.BindingExists, &conflict, &parentsMissing)
	if err != nil {
		return item, snapshot, err
	}
	if f.OriginSource != football.SourceAPIFootball {
		item.Blocked = append(item.Blocked, CutoverUnsupportedOrigin)
	}
	if f.Home.ID != input.HomeTeamID || f.Away.ID != input.AwayTeamID || f.League.ID != input.CompetitionID || !f.Kickoff.Equal(input.Match.Kickoff) {
		item.Blocked = append(item.Blocked, CutoverIdentityChanged)
	}
	if epoch != input.ExpectedEpoch {
		item.Blocked = append(item.Blocked, CutoverEpochChanged)
	}
	if conflict {
		item.Blocked = append(item.Blocked, CutoverReferenceConflict)
	}
	if parentsMissing {
		item.Blocked = append(item.Blocked, CutoverMissingParent)
	}
	liveLease := snapshot.LeaseUntil != nil && snapshot.LeaseUntil.After(now)
	if input.Action == CutoverBindCompleted {
		if f.State != fixture.StateCompleted {
			item.Blocked = append(item.Blocked, CutoverNotCompleted)
		}
		switch input.Match.Phase {
		case football.PhaseFinished, football.PhaseCancelled, football.PhaseAbandoned, football.PhaseAwarded:
		default:
			item.Blocked = append(item.Blocked, CutoverSourceNotTerminal)
		}
		if liveLease {
			item.Blocked = append(item.Blocked, CutoverPlayedOrInflight)
		}
	} else {
		if source == football.SourceESPN {
			item.Blocked = append(item.Blocked, CutoverAlreadyNative)
		}
		if f.State == fixture.StateCompleted || snapshot.History || snapshot.Played || canonicalFixtureProvesPlay(f) || liveLease ||
			(f.APIStatus.Short != apifootball.StatusNotStarted && f.APIStatus.Short != apifootball.StatusPostponed) {
			item.Blocked = append(item.Blocked, CutoverPlayedOrInflight)
		}
		if input.ObservedAt.After(now) || now.Sub(input.ObservedAt) > FootballCutoverObservationWindow {
			item.Blocked = append(item.Blocked, CutoverStaleObservation)
		}
	}
	return item, snapshot, nil
}

// cutoverSnapshotSQL reads narrow reader fields and at most two one-to-one parent refs per identity.
// It neither transfers source JSON bodies nor copies raw event/media histories into the review token.
const cutoverSnapshotSQL = `SELECT to_jsonb(f),
	(SELECT jsonb_build_object('epoch',s.authority_epoch,'generation',s.session_generation,'session',s.session_id,
		'lease',s.lease_until,'continuity',s.continuity,'ordinal',s.delivery_ordinal,'wire',s.wire_mid,'checkpoint',s.checkpoint_mid,
		'revision',s.revision,'readiness',s.readiness,'destructive',s.destructive_allowed,'retry',s.retry_not_before,
		'access_refused',s.access_refused,'failure',s.last_failure,'terminal',s.terminal_since,'baseline',s.baseline,
		'received',s.received_at,'wire_received',s.wire_received_at,'hash',encode(s.delivery_hash,'hex'))
	 FROM fixture_source_state s WHERE s.fixture_id=f.id),
	(SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.source,r.external_id),'[]') FROM fixture_source_refs r
	 WHERE (r.fixture_id=f.id AND r.is_current) OR (r.source='espn' AND r.external_id=$2)),
	jsonb_build_object(
		'teams',(SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY t.id),'[]') FROM football_teams t WHERE t.id IN ($3,$4)),
		'competition',(SELECT to_jsonb(c) FROM football_competitions c WHERE c.id=$5),
		'team_refs',(SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.external_id),'[]') FROM team_source_refs r
			WHERE r.source='espn' AND (r.external_id IN ($6,$7) OR r.team_id IN ($3,$4))),
		'competition_refs',(SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY r.external_id),'[]') FROM competition_source_refs r
			WHERE r.source='espn' AND (r.external_id=$8 OR r.competition_id=$5))),
	EXISTS(SELECT 1 FROM events WHERE fixture_id=f.id) OR EXISTS(SELECT 1 FROM source_occurrences WHERE fixture_id=f.id),
	(SELECT lease_until FROM fixture_source_state WHERE fixture_id=f.id),
	EXISTS(SELECT 1 FROM fixture_source_refs WHERE fixture_id=f.id AND play_observed_at IS NOT NULL),
	EXISTS(SELECT 1 FROM fixture_source_refs WHERE fixture_id=f.id AND source='espn' AND external_id=$2 AND is_current),
	EXISTS(SELECT 1 FROM fixture_source_refs WHERE source='espn' AND
		((external_id=$2 AND (fixture_id<>f.id OR NOT is_current)) OR (fixture_id=f.id AND is_current AND external_id<>$2)))
	OR EXISTS(SELECT 1 FROM team_source_refs WHERE source='espn' AND
		((external_id=$6 AND team_id<>$3) OR (external_id=$7 AND team_id<>$4)
		OR (team_id=$3 AND external_id<>$6) OR (team_id=$4 AND external_id<>$7)))
	OR EXISTS(SELECT 1 FROM competition_source_refs WHERE source='espn' AND
		((external_id=$8 AND competition_id<>$5) OR (competition_id=$5 AND external_id<>$8))),
	NOT EXISTS(SELECT 1 FROM football_teams WHERE id=$3) OR NOT EXISTS(SELECT 1 FROM football_teams WHERE id=$4)
	OR NOT EXISTS(SELECT 1 FROM football_competitions WHERE id=$5)
	FROM fixtures f WHERE f.id=$1`

// cutoverDigest hashes typed normalized input and bounded SQL facts, not map iteration order or wall-clock time.
func cutoverDigest(value any) (string, error) {
	body, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:]), nil
}
