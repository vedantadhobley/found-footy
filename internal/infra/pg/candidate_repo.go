// candidate_repo.go — Event-serialized candidate observation and terminal writes.
package pg

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// CandidateRepo owns candidate writes that must serialize with event removal.
// The event row is the shared lock boundary used by observation, terminal
// persistence, replay preparation, accepted placement, and VAR removal.
type CandidateRepo struct {
	pool *Pool
}

// NewCandidateRepo constructs a candidate store over one Postgres pool.
func NewCandidateRepo(pool *Pool) *CandidateRepo { return &CandidateRepo{pool: pool} }

// Observe records first sightings. Only the owning browser may enrich a waiting
// permalink with a public file. Ordinary late sightings close as event_removed.
func (r *CandidateRepo) Observe(
	ctx context.Context,
	evidence discoverycontract.CandidateEvidence,
) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("pg.CandidateRepo.Observe: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	removed, err := lockCandidateEvent(ctx, tx, evidence.EventID, evidence.FixtureID)
	if err != nil {
		return false, fmt.Errorf("pg.CandidateRepo.Observe: %w", err)
	}
	var inserted bool
	if evidence.BrowserWorkflowID != "" {
		inserted, err = observeBrowserCandidate(ctx, tx, evidence)
	} else {
		inserted, err = insertCandidateObservation(ctx, tx, evidence)
	}
	if err != nil {
		return false, fmt.Errorf("pg.CandidateRepo.Observe: %w", err)
	}
	if removed {
		if _, err := terminalizePendingCandidatesForRemovedEvent(
			ctx, tx, evidence.EventID, evidence.TweetURL, time.Now().UTC(),
		); err != nil {
			return false, fmt.Errorf("pg.CandidateRepo.Observe: terminalize removed candidate: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("pg.CandidateRepo.Observe: commit: %w", err)
	}
	return inserted, nil
}

// observeBrowserCandidate runs under the event lock. The checklist lock fences
// both the first sighting and its one allowed enrichment against search end.
func observeBrowserCandidate(ctx context.Context, tx pgx.Tx, e discoverycontract.CandidateEvidence) (bool, error) {
	owner := discoverycontract.BrowserOwner{EventID: e.EventID, WorkflowID: e.BrowserWorkflowID}
	page := discoverycontract.TwitterTweetURL(discoverycontract.TwitterTweetID(e.TweetURL))
	if e.FixtureID <= 0 || e.Reference != nil || page == "" ||
		e.DurationSeconds < 0 || math.IsNaN(e.DurationSeconds) || math.IsInf(e.DurationSeconds, 0) {
		return false, ErrTwitterRouteConflict
	}
	state, err := loadBrowserSearch(ctx, tx, owner, true)
	if err != nil {
		return false, err
	}
	if state.ended {
		return false, ErrTwitterRouteConflict
	}
	if e.VideoPageURL == page {
		inserted, err := insertCandidateRow(ctx, tx, e, owner.WorkflowID)
		if err != nil || inserted {
			return inserted, err
		}
		// Retrying the original observation must never downgrade a later file.
		var owned bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM event_search_candidates
			WHERE event_id=$1 AND fixture_id=$2 AND tweet_url=$3 AND source_ref IS NULL
			  AND outcome_class='pending' AND (outcome_detail->>'browser_wait'=$4
			      OR outcome_detail->>'browser_upgraded'=$4))`,
			e.EventID, e.FixtureID, e.TweetURL, owner.WorkflowID).Scan(&owned)
		if err != nil {
			return false, err
		}
		if !owned {
			return false, ErrTwitterRouteConflict
		}
		return false, nil
	}
	if _, _, _, ok := discoverycontract.TwitterRendition(e.TweetURL, e.VideoPageURL); !ok {
		return false, ErrTwitterRouteConflict
	}
	media, err := browserMediaJSON(e)
	if err != nil {
		return false, err
	}
	// Keep a receipt until terminal placement so a lost response can repeat
	// only this owner's exact resolution. An unknown ID may become known,
	// but attribution already observed on the permalink cannot change or vanish.
	tag, err := tx.Exec(ctx, `UPDATE event_search_candidates
		SET video_page_url=$4, duration_seconds=$5, browser_media=$8::jsonb,
		    outcome_detail=jsonb_build_object('browser_upgraded',$6::text)
		WHERE event_id=$1 AND fixture_id=$2 AND tweet_url=$3 AND source_ref IS NULL
		  AND outcome_class='pending' AND vision_processing IS NULL AND vision_observation_id IS NULL
		  AND ((outcome_detail->>'browser_wait'=$6 AND video_page_url=$7
		        AND (browser_media IS NULL OR $8::jsonb @> (browser_media - 'decision' - 'variants')))
		    OR (outcome_detail->>'browser_upgraded'=$6 AND video_page_url=$4 AND duration_seconds=$5
		        AND browser_media IS NOT DISTINCT FROM $8::jsonb))`,
		e.EventID, e.FixtureID, e.TweetURL, e.VideoPageURL, e.DurationSeconds, owner.WorkflowID, page, media)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, ErrTwitterRouteConflict
	}
	return false, nil
}

// browserMediaJSON keeps legacy candidates SQL NULL and never persists the raw provider response.
func browserMediaJSON(e discoverycontract.CandidateEvidence) ([]byte, error) {
	if e.BrowserMedia == nil {
		return nil, nil
	}
	if err := e.ValidateBrowserMedia(); err != nil {
		return nil, fmt.Errorf("candidate browser media: %w", err)
	}
	return json.Marshal(e.BrowserMedia)
}

// Complete atomically creates missing observation evidence or updates the
// existing row with one terminal outcome. When removal owns the event first,
// only a still-pending row changes and event_removed remains authoritative.
func (r *CandidateRepo) Complete(
	ctx context.Context,
	evidence discoverycontract.CandidateEvidence,
	outcome discoverycontract.CandidateOutcome,
	rejectReason string,
	detail json.RawMessage,
) error {
	return r.complete(ctx, evidence, outcome, rejectReason, detail, false)
}

// CompletePending releases canceled work without overwriting a terminal result whose completion was lost.
func (r *CandidateRepo) CompletePending(
	ctx context.Context,
	evidence discoverycontract.CandidateEvidence,
	outcome discoverycontract.CandidateOutcome,
	rejectReason string,
	detail json.RawMessage,
) error {
	return r.complete(ctx, evidence, outcome, rejectReason, detail, true)
}

// complete serializes both terminal policies with event removal and preserves historical unconditional writes.
func (r *CandidateRepo) complete(
	ctx context.Context,
	evidence discoverycontract.CandidateEvidence,
	outcome discoverycontract.CandidateOutcome,
	rejectReason string,
	detail json.RawMessage,
	onlyPending bool,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.CandidateRepo.Complete: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	removed, err := lockCandidateEvent(ctx, tx, evidence.EventID, evidence.FixtureID)
	if err != nil {
		return fmt.Errorf("pg.CandidateRepo.Complete: %w", err)
	}
	if _, err := insertCandidateObservation(ctx, tx, evidence); err != nil {
		return fmt.Errorf("pg.CandidateRepo.Complete: %w", err)
	}
	if removed {
		if _, err := terminalizePendingCandidatesForRemovedEvent(
			ctx, tx, evidence.EventID, evidence.TweetURL, time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("pg.CandidateRepo.Complete: terminalize removed candidate: %w", err)
		}
	} else {
		updated, err := updateCandidateTerminalOutcome(
			ctx, tx, evidence.EventID, evidence.TweetURL, outcome, rejectReason, detail, onlyPending,
		)
		if err != nil {
			return fmt.Errorf("pg.CandidateRepo.Complete: %w", err)
		}
		if !updated && !onlyPending {
			return fmt.Errorf("pg.CandidateRepo.Complete: candidate %s is missing", evidence.TweetURL)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pg.CandidateRepo.Complete: commit: %w", err)
	}
	return nil
}

// CompleteLegacy preserves the old update-only activity shape while applying
// the same event-removal serialization. Missing rows remain a compatibility
// no-op because this payload does not carry enough evidence to create one.
func (r *CandidateRepo) CompleteLegacy(
	ctx context.Context,
	eventID uuid.UUID,
	tweetURL string,
	outcome discoverycontract.CandidateOutcome,
	rejectReason string,
	detail json.RawMessage,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("pg.CandidateRepo.CompleteLegacy: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	removed, err := lockCandidateEvent(ctx, tx, eventID, 0)
	if err != nil {
		return fmt.Errorf("pg.CandidateRepo.CompleteLegacy: %w", err)
	}
	if removed {
		if _, err := terminalizePendingCandidatesForRemovedEvent(
			ctx, tx, eventID, tweetURL, time.Now().UTC(),
		); err != nil {
			return fmt.Errorf("pg.CandidateRepo.CompleteLegacy: terminalize removed candidate: %w", err)
		}
	} else {
		if _, err := updateCandidateTerminalOutcome(
			ctx, tx, eventID, tweetURL, outcome, rejectReason, detail, false,
		); err != nil {
			return fmt.Errorf("pg.CandidateRepo.CompleteLegacy: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("pg.CandidateRepo.CompleteLegacy: commit: %w", err)
	}
	return nil
}

// lockCandidateEvent serializes a candidate mutation with removal and
// placement. fixtureID zero selects the compatibility event-only identity.
func lockCandidateEvent(
	ctx context.Context,
	tx pgx.Tx,
	eventID uuid.UUID,
	fixtureID int64,
) (bool, error) {
	var removed bool
	var err error
	if fixtureID > 0 {
		err = tx.QueryRow(ctx, `
			SELECT removed FROM events
			WHERE id = $1 AND fixture_id = $2
			FOR UPDATE
		`, eventID, fixtureID).Scan(&removed)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT removed FROM events WHERE id = $1 FOR UPDATE
		`, eventID).Scan(&removed)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("event/fixture identity not found")
	}
	if err != nil {
		return false, fmt.Errorf("lock event: %w", err)
	}
	return removed, nil
}

// insertCandidateObservation writes immutable first-observation evidence and
// reports whether this transaction created the row.
func insertCandidateObservation(
	ctx context.Context,
	tx pgx.Tx,
	evidence discoverycontract.CandidateEvidence,
) (bool, error) {
	if evidence.BrowserWorkflowID != "" {
		return false, ErrTwitterRouteConflict
	}
	return insertCandidateRow(ctx, tx, evidence, "")
}

// insertCandidateRow reserves the wait marker for a previously fenced observation.
func insertCandidateRow(
	ctx context.Context,
	tx pgx.Tx,
	evidence discoverycontract.CandidateEvidence,
	waitOwner string,
) (bool, error) {
	media, err := browserMediaJSON(evidence)
	if err != nil {
		return false, err
	}
	var referenceJSON []byte
	if evidence.Reference != nil {
		if err := evidence.Reference.Validate(evidence.TweetURL); err != nil {
			return false, fmt.Errorf("candidate source reference: %w", err)
		}
		if evidence.Reference.Source == discoverycontract.CandidateSourceESPN {
			// The locked event's historical occurrence is immutable. Do not
			// require its current pointer: late outcomes for removed/older
			// generations still belong in their original event's audit trail.
			var bound bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM events e
					JOIN source_occurrences o
					  ON o.id=e.source_occurrence_id AND o.fixture_id=e.fixture_id
					WHERE e.id=$1 AND e.fixture_id=$2 AND o.source='espn'
					  AND o.external_match_id=$3 AND o.play_id=$4
				)
			`, evidence.EventID, evidence.FixtureID, evidence.Reference.MatchID, evidence.Reference.PlayID).Scan(&bound); err != nil {
				return false, fmt.Errorf("read candidate occurrence binding: %w", err)
			}
			if !bound {
				return false, fmt.Errorf("candidate ESPN reference does not match immutable event occurrence")
			}
		}
		referenceJSON, err = json.Marshal(evidence.Reference)
		if err != nil {
			return false, fmt.Errorf("encode candidate source reference: %w", err)
		}
	}
	var age *float64
	if evidence.AgeMinutesAtDiscovery > 0 {
		age = &evidence.AgeMinutesAtDiscovery
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO event_search_candidates (
			event_id, fixture_id, search_attempt, query,
			tweet_url, tweet_text, video_page_url, duration_seconds,
			username, age_minutes_at_discovery, source_ref, outcome_detail, browser_media
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,
		    CASE WHEN $12::text<>'' THEN jsonb_build_object('browser_wait',$12::text) END,$13::jsonb)
		ON CONFLICT (event_id, tweet_url) DO NOTHING
	`, evidence.EventID, evidence.FixtureID, evidence.SearchAttempt, evidence.Query,
		evidence.TweetURL, evidence.TweetText, evidence.VideoPageURL,
		evidence.DurationSeconds, evidence.Username, age, referenceJSON, waitOwner, media)
	if err != nil {
		return false, fmt.Errorf("insert candidate %s: %w", evidence.TweetURL, err)
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	// A source-native reference is immutable once present. Historical payloads
	// without one remain retry-compatible; they never erase a newer reference.
	// Only explicit Twitter references agree with the historical nil resolver.
	if evidence.Reference != nil {
		var compatible bool
		if err := tx.QueryRow(ctx, `
			SELECT CASE WHEN source_ref IS NULL THEN $4::text = 'twitter'
			            ELSE source_ref = $3::jsonb END
			FROM event_search_candidates WHERE event_id = $1 AND tweet_url = $2
		`, evidence.EventID, evidence.TweetURL, referenceJSON, string(evidence.Reference.Source)).Scan(&compatible); err != nil {
			return false, fmt.Errorf("read candidate source reference: %w", err)
		}
		if !compatible {
			return false, fmt.Errorf("candidate source reference conflicts with durable observation")
		}
	}
	return false, nil
}

// updateCandidateTerminalOutcome applies the FF-034 idempotent terminal
// result while retaining replay metadata owned by historical repair runs.
func updateCandidateTerminalOutcome(
	ctx context.Context,
	tx pgx.Tx,
	eventID uuid.UUID,
	tweetURL string,
	outcome discoverycontract.CandidateOutcome,
	rejectReason string,
	detail json.RawMessage,
	onlyPending bool,
) (bool, error) {
	var reason *string
	if rejectReason != "" {
		reason = &rejectReason
	}
	var rawDetail []byte
	if len(detail) > 0 {
		rawDetail = detail
	}
	tag, err := tx.Exec(ctx, `
		UPDATE event_search_candidates
		SET outcome_class = $3,
		    reject_reason = $4,
		    outcome_detail = CASE
		        WHEN outcome_detail ? 'replay'
		        THEN COALESCE(NULLIF($5::jsonb, 'null'::jsonb), '{}'::jsonb) ||
		             jsonb_build_object('replay', outcome_detail->'replay')
		        ELSE $5::jsonb
		    END,
		    outcome_at = CASE
		        WHEN outcome_class = $3
		         AND reject_reason IS NOT DISTINCT FROM $4
		         AND outcome_detail IS NOT DISTINCT FROM CASE
		             WHEN outcome_detail ? 'replay'
		             THEN COALESCE(NULLIF($5::jsonb, 'null'::jsonb), '{}'::jsonb) ||
		                  jsonb_build_object('replay', outcome_detail->'replay')
		             ELSE $5::jsonb
		         END
		        THEN COALESCE(outcome_at, NOW())
		        ELSE NOW()
		    END
		WHERE event_id = $1 AND tweet_url = $2
		  AND (NOT $6::boolean OR outcome_class = 'pending')
	`, eventID, tweetURL, string(outcome), reason, rawDetail, onlyPending)
	if err != nil {
		return false, fmt.Errorf("update candidate %s: %w", tweetURL, err)
	}
	return tag.RowsAffected() == 1, nil
}

// terminalizePendingCandidatesForRemovedEvent closes either one URL or every
// pending row for an event. Terminal outcomes that committed before removal
// remain immutable, and replay evidence survives under previous_detail.
func terminalizePendingCandidatesForRemovedEvent(
	ctx context.Context,
	tx pgx.Tx,
	eventID uuid.UUID,
	tweetURL string,
	at time.Time,
) (int64, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	tag, err := tx.Exec(ctx, `
		UPDATE event_search_candidates
		SET outcome_class = 'rejected',
		    reject_reason = $4,
		    outcome_detail = CASE
		        WHEN outcome_detail IS NULL THEN '{}'::jsonb
		        WHEN jsonb_typeof(outcome_detail) = 'object' THEN outcome_detail
		        ELSE jsonb_build_object('previous_detail', outcome_detail)
		    END || jsonb_build_object('reason', $4::text),
		    outcome_at = $3,
		    credited_asset_id = NULL
		WHERE event_id = $1
		  AND outcome_class = 'pending'
		  AND ($2 = '' OR tweet_url = $2)
	`, eventID, tweetURL, at, discoverycontract.RejectReasonEventRemoved)
	if err != nil {
		return 0, fmt.Errorf("terminalize pending candidates: %w", err)
	}
	return tag.RowsAffected(), nil
}
