// ESPN catalog discovery shares fixture reads without changing football state.
package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// mediaCatalog is independent of the native football reader/writer.
type mediaCatalog interface {
	Media(context.Context, football.MatchID) ([]espn.MediaClip, error)
}

// ESPNActivities owns bounded, process-local fixture catalog coalescing. Two
// workers may each fetch once per minute; this is not a global quota controller.
type ESPNActivities struct {
	Pool            *pg.Pool
	Source          mediaCatalog
	Country, Device string
	mu              sync.Mutex
	cache           map[football.MatchID]*mediaCatalogEntry
	now             func() time.Time
}

// mediaCatalogEntry limits concurrent same-fixture reads and their retry rate.
type mediaCatalogEntry struct {
	done    chan struct{}
	expires time.Time
	clips   []espn.MediaClip
	err     error
}

// SearchESPNInput identifies an authoritative event, never caller-supplied names.
type SearchESPNInput struct {
	EventID   uuid.UUID
	FixtureID int64
	Attempt   int
}

// SearchESPNOutput contains stable identities; signed download URLs stay private.
type SearchESPNOutput struct {
	Candidates []discoverycontract.CandidateEvidence
	Stats      ESPNDiscoveryStats
}

// ESPNDiscoveryStats distinguishes absent native context from empty/restricted
// summary inventory without persisting provider bodies or delivery locators.
type ESPNDiscoveryStats struct {
	ContextBound  bool `json:"context_bound"`
	ClipsSeen     int  `json:"clips_seen"`
	PolicySkipped int  `json:"policy_skipped"`
}

// SearchESPN routes matching catalog entries through ordinary candidate intake.
func (a *ESPNActivities) SearchESPN(ctx context.Context, in SearchESPNInput) (SearchESPNOutput, error) {
	var out SearchESPNOutput
	if in.EventID == uuid.Nil || in.FixtureID <= 0 || in.Attempt < 1 || in.Attempt > 20 || a.Source == nil || a.Pool == nil {
		return out, fmt.Errorf("invalid ESPN discovery input or dependencies")
	}
	var matchID football.MatchID
	var playID football.PlayID
	err := a.Pool.QueryRow(ctx, `SELECT o.external_match_id, o.play_id
		FROM events e JOIN source_occurrences o ON o.id=e.source_occurrence_id AND o.fixture_id=e.fixture_id
		JOIN fixture_source_refs r ON r.fixture_id=e.fixture_id AND r.source=o.source AND r.external_id=o.external_match_id
		WHERE e.fixture_id=$1 AND e.id=$2 AND NOT e.removed AND r.source='espn' AND r.is_current
		AND o.current_event_id=e.id AND o.current_generation=e.source_generation`,
		in.FixtureID, in.EventID).Scan(&matchID, &playID)
	if err == pgx.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("load ESPN media event context: %w", err)
	}
	out.Stats.ContextBound = true
	clips, err := a.catalog(ctx, matchID)
	if err != nil {
		return out, fmt.Errorf("read ESPN media catalog: %w", err)
	}
	return nominateESPNClips(clips, in, matchID, playID, a.Country, a.Device, a.clock()), nil
}

// nominateESPNClips attaches the expected immutable incident identity, not a
// claim that partial summary metadata proves the clip depicts it. The ordinary
// download resolver checks fresh detail match/play IDs BEFORE fetching bytes;
// wrong/unbound clips receive durable terminal outcomes without ffmpeg or OCR.
// No headline, scorer-name or first-observation-time guessing is needed.
func nominateESPNClips(clips []espn.MediaClip, in SearchESPNInput, matchID football.MatchID, playID football.PlayID, country, device string, now time.Time) SearchESPNOutput {
	out := SearchESPNOutput{Stats: ESPNDiscoveryStats{ContextBound: true, ClipsSeen: len(clips)}}
	seen := make(map[string]bool)
	for _, clip := range clips {
		ref := discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: clip.ID, MatchID: string(matchID), PlayID: string(playID)}
		page := discoverycontract.ESPNPageURL(clip.ID)
		if clip.MatchID != matchID || ref.Validate(page) != nil || seen[clip.ID] {
			continue
		}
		seen[clip.ID] = true
		if clip.Eligibility(country, device, now) != espn.MediaEligible {
			out.Stats.PolicySkipped++
			continue
		}
		out.Candidates = append(out.Candidates, discoverycontract.CandidateEvidence{
			EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: in.Attempt,
			Query: "espn:fixture:" + string(matchID), TweetURL: page, TweetText: clip.Title,
			VideoPageURL: page, DurationSeconds: clip.DurationSeconds, Username: "ESPN", Reference: &ref,
		})
	}
	return out
}

// clock keeps cache/candidate tests deterministic without changing workflow time.
func (a *ESPNActivities) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// catalog bounds retained entries, coalesces one fixture per process and caches
// failures briefly. Cancellation never turns a failed catalog into empty data.
func (a *ESPNActivities) catalog(ctx context.Context, id football.MatchID) ([]espn.MediaClip, error) {
	a.mu.Lock()
	if a.cache == nil {
		a.cache = make(map[football.MatchID]*mediaCatalogEntry)
	}
	if entry := a.cache[id]; entry != nil && (entry.expires.IsZero() || a.clock().Before(entry.expires)) {
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-entry.done:
			return entry.clips, entry.err
		}
	}
	if len(a.cache) >= 128 {
		for key, entry := range a.cache {
			if !entry.expires.IsZero() && !a.clock().Before(entry.expires) {
				delete(a.cache, key)
			}
		}
		if len(a.cache) >= 128 {
			a.mu.Unlock()
			return nil, fmt.Errorf("ESPN media cache capacity reached")
		}
	}
	entry := &mediaCatalogEntry{done: make(chan struct{})}
	a.cache[id] = entry
	a.mu.Unlock()
	clips, err := a.Source.Media(ctx, id)
	a.mu.Lock()
	entry.clips, entry.err = clips, err
	entry.expires = a.clock().Add(time.Minute)
	var sourceError *espn.ScheduleError
	if errors.As(err, &sourceError) && sourceError.RetryAfter > time.Minute {
		entry.expires = a.clock().Add(min(sourceError.RetryAfter, 24*time.Hour))
	}
	// A canceled owner's call must not suppress a healthy later caller.
	if ctx.Err() != nil {
		delete(a.cache, id)
	}
	close(entry.done)
	a.mu.Unlock()
	return clips, err
}

// RecordESPNProgressInput checkpoints this source without changing X budgets.
type RecordESPNProgressInput struct {
	EventID        uuid.UUID
	WorkflowID     string
	PollsCompleted int
	State          string
	Stats          ESPNDiscoveryStats
}

// RecordESPNProgress stores a bounded state and monotonic source-local counter.
func (a *ESPNActivities) RecordESPNProgress(ctx context.Context, in RecordESPNProgressInput) error {
	if in.EventID == uuid.Nil || in.WorkflowID == "" || in.PollsCompleted < 1 || in.PollsCompleted > 20 ||
		(in.State != "available" && in.State != "unavailable") || a.Pool == nil {
		return fmt.Errorf("invalid ESPN progress")
	}
	if in.Stats.ClipsSeen < 0 || in.Stats.ClipsSeen > 128 || in.Stats.PolicySkipped < 0 || in.Stats.PolicySkipped > in.Stats.ClipsSeen {
		return fmt.Errorf("invalid ESPN diagnostics")
	}
	diagnostics, err := json.Marshal(in.Stats)
	if err != nil {
		return fmt.Errorf("encode ESPN diagnostics: %w", err)
	}
	tag, err := a.Pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(
		COALESCE(metadata,'{}'::jsonb),'{sources}',COALESCE(metadata->'sources','{}'::jsonb) ||
		jsonb_build_object('espn',jsonb_build_object('polls_completed',$3::int,'state',$4::text,'diagnostics',$5::jsonb)))
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2
		AND COALESCE((metadata->'sources'->'espn'->>'polls_completed')::int,0) <= $3`,
		in.EventID, in.WorkflowID, in.PollsCompleted, in.State, diagnostics)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var current int
		if err := a.Pool.QueryRow(ctx, `SELECT COALESCE((metadata->'sources'->'espn'->>'polls_completed')::int,0)
			FROM event_downstream_workflows WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`,
			in.EventID, in.WorkflowID).Scan(&current); err != nil {
			return fmt.Errorf("ESPN progress checklist missing: %w", err)
		}
		if current < in.PollsCompleted {
			return fmt.Errorf("ESPN progress checkpoint did not advance")
		}
	}
	return nil
}
