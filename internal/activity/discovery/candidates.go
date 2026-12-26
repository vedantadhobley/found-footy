// Durable candidate observation, recovery, progress, and terminal-outcome activities.
package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// StoreCandidateInput is the workflow-owned evidence persisted when a
// candidate is first observed. The alias preserves the registered activity's
// historical payload shape while keeping one canonical evidence contract.
type StoreCandidateInput = discoverycontract.CandidateEvidence

// StoreCandidateOutput counts first observations only. A successful browser
// upgrade and an idempotent retry both return Inserted=false.
type StoreCandidateOutput struct {
	Inserted bool
}

// StoreCandidate records a sighting or its owner-scoped file upgrade. The
// repository serializes both with event removal.
func (a *Activities) StoreCandidate(ctx context.Context, in StoreCandidateInput) (StoreCandidateOutput, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	inserted, err := pg.NewCandidateRepo(a.Pool).Observe(callCtx, in)
	if err != nil {
		return StoreCandidateOutput{}, fmt.Errorf("discovery.StoreCandidate: event=%s tweet=%s: %w", in.EventID, in.TweetURL, err)
	}
	return StoreCandidateOutput{Inserted: inserted}, nil
}

// RecoveryCandidate is one candidate already owned by the event. Evidence and
// State are the FF-034 contract. TweetURL and Pending remain populated for
// replay of histories recorded before that contract existed.
type RecoveryCandidate struct {
	Evidence discoverycontract.CandidateEvidence
	State    ddiscovery.CandidateState
	// Only a pending permalink can await another sighting by this operation.
	BrowserWorkflowID string `json:"browser_workflow_id,omitempty"`
	// Only marked histories read and restore the exact shared generation.
	ObservationBinding *dvision.ObservationBinding `json:"ObservationBinding,omitempty"`

	TweetURL string
	Pending  bool
}

// LoadEventRecoveryStateInput identifies the EventWorkflow checklist row.
type LoadEventRecoveryStateInput struct {
	EventID      uuid.UUID
	WorkflowType string
	WorkflowID   string
	// Positive only for FF-091 histories; initialize the fixed floor from the
	// stored event observation, never execution time. Zero retains legacy reads.
	SearchLookbackMinutes int `json:"search_lookback_minutes,omitempty"`
	// New API histories restore their page receipt without changing legacy reads.
	LoadTwitterAPIState bool `json:"load_twitter_api_state,omitempty"`
	// Only marked histories resolve the natural-operation policy and v2 lane.
	LoadTwitterLiveState bool                                 `json:"load_twitter_live_state,omitempty"`
	TwitterLivePolicy    *discoverycontract.TwitterLivePolicy `json:"twitter_live_policy,omitempty"`
	// New histories verify an override against the exact prepared replay row.
	LoadReplaySearchSource     bool                                 `json:"load_replay_search_source,omitempty"`
	TwitterRoute               *discoverycontract.TwitterRoute      `json:"twitter_route,omitempty"`
	ExpectedReplaySearchSource discoverycontract.ReplaySearchSource `json:"expected_replay_search_source,omitempty"`
	// The version marker opts into atomic enabled/disabled policy resolution.
	LoadObservationState bool                       `json:"load_observation_state,omitempty"`
	ObservationPolicy    *dvision.ObservationPolicy `json:"observation_policy,omitempty"`
}

// LoadEventRecoveryStateOutput is the durable progress a replacement
// EventWorkflow execution restores before it starts children or searches.
type LoadEventRecoveryStateOutput struct {
	BrowserSearchEnded  *bool `json:"browser_search_ended,omitempty"`
	AttemptsCompleted   int
	UnavailableAttempts int
	ESPNPollsCompleted  int  `json:"ESPNPollsCompleted,omitempty"`
	SuppressDiscovery   bool `json:"SuppressDiscovery,omitempty"`
	LastSearchState     twittercontract.ResultState
	LastSearchEvidence  twittercontract.SearchEvidence
	Candidates          []RecoveryCandidate
	Window              *twittercontract.SearchWindow             `json:"window,omitempty"`
	TwitterAPI          *discoverycontract.TwitterAPISearchState  `json:"twitter_api,omitempty"`
	TwitterLive         *discoverycontract.TwitterLiveSearchState `json:"twitter_live,omitempty"`
	TwitterLivePolicy   *discoverycontract.TwitterLivePolicy      `json:"twitter_live_policy,omitempty"`
	ReplaySearchSource  discoverycontract.ReplaySearchSource      `json:"replay_search_source,omitempty"`
	TwitterRoute        *discoverycontract.TwitterRoute           `json:"twitter_route,omitempty"`
	ObservationPolicy   *dvision.ObservationPolicy                `json:"observation_policy,omitempty"`
}

// LoadEventRecoveryState reads the monotonic attempt checkpoint and every
// candidate URL already owned by the event. The checklist row must exist before
// spawn; failing closed here prevents an untracked recovery run from repeating
// side effects without durable ownership state. FF-091 inputs also initialize
// an absent fixed search window before returning recovery data. Historical
// retry-only operator/candidate replays derive source-independent suppression
// from their retained mode/selector, never from exhausted Twitter counters.
func (a *Activities) LoadEventRecoveryState(
	ctx context.Context,
	in LoadEventRecoveryStateInput,
) (LoadEventRecoveryStateOutput, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var out LoadEventRecoveryStateOutput
	if in.TwitterRoute != nil {
		if in.WorkflowType != "discovery" || !in.LoadTwitterLiveState || !in.LoadTwitterAPIState || !in.LoadReplaySearchSource {
			return out, fmt.Errorf("explicit Twitter route requires full discovery recovery")
		}
		route, policy, suppress, err := a.Pool.ResolveTwitterRoute(callCtx, in.EventID, in.WorkflowID,
			*in.TwitterRoute, in.TwitterLivePolicy, in.ExpectedReplaySearchSource)
		if err != nil {
			return out, fmt.Errorf("resolve Twitter route: %w", err)
		}
		out.TwitterRoute, out.TwitterLivePolicy = &route, policy
		out.SuppressDiscovery = suppress
		if route.Mode == discoverycontract.TwitterFirefox {
			ended, err := a.Pool.BrowserSearchEnded(callCtx, discoverycontract.BrowserOwner{EventID: in.EventID, WorkflowID: in.WorkflowID})
			if err != nil {
				return out, fmt.Errorf("load browser search state: %w", err)
			}
			out.BrowserSearchEnded = &ended
		}
	} else if in.LoadTwitterLiveState {
		policy, err := a.Pool.ResolveTwitterLivePolicy(callCtx, in.EventID, in.WorkflowID, in.TwitterLivePolicy)
		if err != nil {
			return out, fmt.Errorf("resolve Twitter live policy: %w", err)
		}
		out.TwitterLivePolicy = policy
	}
	loadAPI := out.TwitterRoute == nil || out.TwitterRoute.Mode == discoverycontract.TwitterAPI
	if in.LoadTwitterLiveState && loadAPI {
		state, err := a.Pool.LoadTwitterLiveSearch(callCtx, in.EventID, in.WorkflowID)
		if err != nil {
			return out, fmt.Errorf("load Twitter live recovery state: %w", err)
		}
		out.TwitterLive = state
	}
	if in.LoadObservationState {
		policy, err := a.Pool.ResolveVisionObservationPolicy(callCtx, in.EventID, in.WorkflowID, in.ObservationPolicy)
		if err != nil {
			return out, fmt.Errorf("resolve vision observation policy: %w", err)
		}
		out.ObservationPolicy = policy
	}
	if in.SearchLookbackMinutes != 0 && (out.TwitterRoute == nil || out.TwitterRoute.Mode != discoverycontract.TwitterDisabled) &&
		(out.BrowserSearchEnded == nil || !*out.BrowserSearchEnded) {
		window, err := a.loadSearchWindow(callCtx, in)
		if err != nil {
			return out, err
		}
		out.Window = &window
	}
	var evidenceJSON []byte
	var legacySuppression bool
	var replaySearchSource discoverycontract.ReplaySearchSource
	if err := a.Pool.QueryRow(callCtx, `
		SELECT COALESCE((metadata->>'attempts_completed')::int, 0),
		       COALESCE((metadata->>'unavailable_attempts')::int, 0),
		       COALESCE((metadata#>>'{sources,espn,polls_completed}')::int, 0),
		       COALESCE((metadata->>'suppress_discovery')::boolean,
		           CASE
		               WHEN metadata->>'replay_kind' = 'operator-event-recovery-v1'
		               THEN metadata->>'replay_mode' = 'retry-transient'
		                    AND metadata->>'replay_selector' = 'transient-failure-v1'
		               WHEN COALESCE(metadata->>'replay_kind', '') <> ''
		                    AND jsonb_typeof(metadata->'replay_selector') = 'object'
		               THEN metadata#>>'{replay_selector,outcome_class}' = 'rejected'
		                    AND COALESCE(metadata#>>'{replay_selector,reject_reason}', '') <> ''
		               ELSE false
		           END, false),
		       COALESCE(metadata->>'last_search_state', ''),
		       COALESCE(metadata->'last_search_evidence', '{}'::jsonb),
		       COALESCE(metadata->>'replay_search_source', '')
		FROM event_downstream_workflows
		WHERE event_id = $1 AND workflow_type = $2 AND workflow_id = $3
	`, in.EventID, in.WorkflowType, in.WorkflowID).Scan(
		&out.AttemptsCompleted,
		&out.UnavailableAttempts,
		&out.ESPNPollsCompleted,
		&legacySuppression,
		&out.LastSearchState,
		&evidenceJSON,
		&replaySearchSource,
	); err != nil {
		return out, fmt.Errorf("discovery.LoadEventRecoveryState: checklist event=%s workflow=%s: %w",
			in.EventID, in.WorkflowID, err)
	}
	if in.TwitterRoute == nil {
		out.SuppressDiscovery = legacySuppression
	}
	if err := json.Unmarshal(evidenceJSON, &out.LastSearchEvidence); err != nil {
		return out, fmt.Errorf("discovery.LoadEventRecoveryState: search evidence event=%s: %w",
			in.EventID, err)
	}
	if in.LoadReplaySearchSource {
		if !replaySearchSource.Valid() || in.WorkflowType != "discovery" {
			return out, fmt.Errorf("invalid prepared replay search source")
		}
		if replaySearchSource != discoverycontract.ReplaySearchSourceConfigured {
			var err error
			out.ReplaySearchSource, err = a.Pool.LoadEventReplaySearchSource(callCtx, in.EventID, in.WorkflowID)
			if err != nil {
				return out, fmt.Errorf("load prepared replay source: %w", err)
			}
		}
	}

	// Old histories do not require the additive observation columns to exist.
	observationColumns := "NULL::uuid, NULL::jsonb"
	if in.LoadObservationState {
		observationColumns = "vision_observation_id, vision_processing"
	}
	rows, err := a.Pool.Query(callCtx, `
		SELECT fixture_id, search_attempt, query,
		       tweet_url, tweet_text, video_page_url, duration_seconds,
		       username, age_minutes_at_discovery, outcome_class, source_ref, browser_media,
		       CASE WHEN outcome_class='pending' THEN COALESCE(outcome_detail->>'browser_wait','') ELSE '' END,
		       `+observationColumns+`
		FROM event_search_candidates
		WHERE event_id = $1
		ORDER BY discovered_at, tweet_url
	`, in.EventID)
	if err != nil {
		return out, fmt.Errorf("discovery.LoadEventRecoveryState: candidates event=%s: %w", in.EventID, err)
	}
	defer rows.Close()
	for rows.Next() {
		var candidate RecoveryCandidate
		var age *float64
		var outcome CandidateOutcome
		var referenceJSON, mediaJSON []byte
		var observationID *uuid.UUID
		var processingJSON []byte
		candidate.Evidence.EventID = in.EventID
		if err := rows.Scan(
			&candidate.Evidence.FixtureID,
			&candidate.Evidence.SearchAttempt,
			&candidate.Evidence.Query,
			&candidate.Evidence.TweetURL,
			&candidate.Evidence.TweetText,
			&candidate.Evidence.VideoPageURL,
			&candidate.Evidence.DurationSeconds,
			&candidate.Evidence.Username,
			&age,
			&outcome,
			&referenceJSON,
			&mediaJSON,
			&candidate.BrowserWorkflowID,
			&observationID,
			&processingJSON,
		); err != nil {
			return out, fmt.Errorf("discovery.LoadEventRecoveryState: scan event=%s: %w", in.EventID, err)
		}
		if age != nil {
			candidate.Evidence.AgeMinutesAtDiscovery = *age
		}
		if referenceJSON != nil {
			var reference discoverycontract.CandidateReference
			if err := json.Unmarshal(referenceJSON, &reference); err != nil {
				return out, fmt.Errorf("discovery.LoadEventRecoveryState: source reference event=%s: %w", in.EventID, err)
			}
			if err := reference.Validate(candidate.Evidence.TweetURL); err != nil {
				return out, fmt.Errorf("discovery.LoadEventRecoveryState: source reference event=%s: %w", in.EventID, err)
			}
			candidate.Evidence.Reference = &reference
		}
		if mediaJSON != nil {
			var media discoverycontract.BrowserMedia
			if err := json.Unmarshal(mediaJSON, &media); err != nil {
				return out, fmt.Errorf("discovery.LoadEventRecoveryState: decode browser media: %w", err)
			}
			candidate.Evidence.BrowserMedia = &media
			if err := candidate.Evidence.ValidateBrowserMedia(); err != nil {
				return out, fmt.Errorf("discovery.LoadEventRecoveryState: browser media: %w", err)
			}
		}
		candidate.TweetURL = candidate.Evidence.TweetURL
		candidate.Pending = outcome == "pending"
		if observationID != nil || processingJSON != nil {
			if !candidate.Pending || observationID == nil || len(processingJSON) == 0 || out.ObservationPolicy == nil {
				return out, fmt.Errorf("invalid candidate observation recovery binding")
			}
			var binding dvision.ObservationBinding
			if err := json.Unmarshal(processingJSON, &binding); err != nil {
				return out, fmt.Errorf("decode candidate observation recovery: %w", err)
			}
			if err := binding.Validate(); err != nil {
				return out, fmt.Errorf("validate candidate observation recovery: %w", err)
			}
			if binding.ObservationID != *observationID || binding.EventID != in.EventID ||
				binding.FixtureID != candidate.Evidence.FixtureID || binding.TweetURL != candidate.Evidence.TweetURL {
				return out, fmt.Errorf("candidate observation recovery identity mismatch")
			}
			if !binding.Policy.Equal(*out.ObservationPolicy) {
				return out, fmt.Errorf("candidate observation recovery policy mismatch")
			}
			candidate.ObservationBinding = &binding
		}
		if candidate.Pending {
			candidate.State = ddiscovery.CandidateObserved
		} else {
			candidate.State = ddiscovery.CandidateTerminal
		}
		out.Candidates = append(out.Candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("discovery.LoadEventRecoveryState: rows event=%s: %w", in.EventID, err)
	}
	if in.LoadTwitterAPIState && loadAPI {
		state, err := a.Pool.LoadTwitterAPISearch(callCtx, in.EventID, in.WorkflowID)
		if err != nil {
			return out, fmt.Errorf("load Twitter API recovery state: %w", err)
		}
		out.TwitterAPI = state
	}
	return out, nil
}

// EndBrowserSearchInput fences the end receipt against newer scan progress.
type EndBrowserSearchInput struct {
	Owner       discoverycontract.BrowserOwner
	Attempts    int
	Unavailable int
}

// EndBrowserSearch closes waiting permalinks and ends browser demand, not
// discovery or downloads already in progress.
func (a *Activities) EndBrowserSearch(ctx context.Context, in EndBrowserSearchInput) error {
	return a.Pool.EndBrowserSearch(ctx, in.Owner, in.Attempts, in.Unavailable)
}

// RecordDiscoveryProgressInput checkpoints usable-search and unavailable-probe
// progress plus the latest bounded search evidence.
type RecordDiscoveryProgressInput struct {
	EventID             uuid.UUID
	WorkflowType        string
	WorkflowID          string
	Attempt             int
	UnavailableAttempts int                             `json:"unavailable_attempts,omitempty"`
	LastSearchState     twittercontract.ResultState     `json:"last_search_state,omitempty"`
	LastSearchEvidence  *twittercontract.SearchEvidence `json:"last_search_evidence,omitempty"`
	Window              *twittercontract.SearchWindow   `json:"window,omitempty"`
}

// RecordDiscoveryProgress monotonically advances both counters. Older replayed
// progress cannot replace the latest state/evidence. A missing checklist row is
// an invariant failure because monitor must register before spawning. Fixed-
// window progress may update eligibility, but cannot replace the chosen cutoff.
func (a *Activities) RecordDiscoveryProgress(ctx context.Context, in RecordDiscoveryProgressInput) error {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	evidence := twittercontract.SearchEvidence{}
	if in.LastSearchEvidence != nil {
		evidence = *in.LastSearchEvidence
	}
	evidenceJSON, err := json.Marshal(evidence)
	if err != nil {
		return fmt.Errorf("discovery.RecordDiscoveryProgress: encode evidence: %w", err)
	}
	var windowJSON []byte
	if in.Window != nil {
		if err := in.Window.Validate(); err != nil {
			return fmt.Errorf("discovery.RecordDiscoveryProgress: %w", err)
		}
		windowJSON, err = json.Marshal(in.Window)
		if err != nil {
			return fmt.Errorf("discovery.RecordDiscoveryProgress: encode window: %w", err)
		}
	}
	tag, err := a.Pool.Exec(callCtx, `
		UPDATE event_downstream_workflows
		SET metadata = jsonb_set(
			jsonb_set(
				jsonb_set(
					jsonb_set(
						COALESCE(metadata, '{}'::jsonb),
						'{attempts_completed}',
						to_jsonb(GREATEST(COALESCE((metadata->>'attempts_completed')::int, 0), $4::int)),
						true
					),
					'{unavailable_attempts}',
					to_jsonb(GREATEST(COALESCE((metadata->>'unavailable_attempts')::int, 0), $5::int)),
					true
				),
				'{last_search_state}',
				to_jsonb(
					CASE
						WHEN $4::int + $5::int >=
						     COALESCE((metadata->>'attempts_completed')::int, 0) +
						     COALESCE((metadata->>'unavailable_attempts')::int, 0)
						THEN $6::text
						ELSE COALESCE(metadata->>'last_search_state', '')
					END
				),
				true
			),
			'{last_search_evidence}',
			CASE
				WHEN $4::int + $5::int >=
				     COALESCE((metadata->>'attempts_completed')::int, 0) +
				     COALESCE((metadata->>'unavailable_attempts')::int, 0)
				THEN $7::jsonb
				ELSE COALESCE(metadata->'last_search_evidence', '{}'::jsonb)
			END,
			true
		) || CASE
			WHEN $8::jsonb IS NOT NULL AND $4::int + $5::int >=
			     COALESCE((metadata->>'attempts_completed')::int, 0) +
			     COALESCE((metadata->>'unavailable_attempts')::int, 0)
			THEN jsonb_build_object('search_window', $8::jsonb)
			ELSE '{}'::jsonb
		END
		WHERE event_id = $1 AND workflow_type = $2 AND workflow_id = $3
		  AND NOT (COALESCE(metadata,'{}'::jsonb) ? 'browser_search_ended')
		  AND ($8::jsonb IS NULL OR
		       (metadata->'search_window'->>'earliest_tweet_at')::timestamptz =
		       ($8::jsonb->>'earliest_tweet_at')::timestamptz)
	`, in.EventID, in.WorkflowType, in.WorkflowID, in.Attempt,
		in.UnavailableAttempts, in.LastSearchState, evidenceJSON, windowJSON)
	if err != nil {
		return fmt.Errorf("discovery.RecordDiscoveryProgress: event=%s attempt=%d: %w", in.EventID, in.Attempt, err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("discovery.RecordDiscoveryProgress: checklist missing or search boundary changed for event=%s workflow=%s",
			in.EventID, in.WorkflowID)
	}
	return nil
}

// CandidateOutcome is the shared terminal candidate class. The aliases remain
// here so existing activity and workflow callers keep their package surface.
type CandidateOutcome = discoverycontract.CandidateOutcome

const (
	OutcomePromoted   = discoverycontract.OutcomePromoted   // surfaced as an asset/share
	OutcomeDuplicate  = discoverycontract.OutcomeDuplicate  // collapsed onto a durable asset winner
	OutcomeSuperseded = discoverycontract.OutcomeSuperseded // promoted, then replaced by a better clip
	OutcomeRejected   = discoverycontract.OutcomeRejected   // deterministic content rejection
	OutcomeFailed     = discoverycontract.OutcomeFailed     // infrastructure failure without a clean verdict
)

// RecordCandidateOutcomeInput carries a candidate's terminal fate. Detail is a
// pre-marshaled JSON object (nil = SQL NULL); RejectReason is a stable slug
// when Outcome is rejected/failed, empty otherwise.
type RecordCandidateOutcomeInput struct {
	EventID      uuid.UUID
	TweetURL     string
	Outcome      CandidateOutcome
	RejectReason string
	Detail       json.RawMessage
}

// UpsertCandidateOutcomeInput joins the immutable observation evidence to one
// terminal result. A single idempotent activity can therefore create a missing
// candidate row or finish an existing pending row without a cross-call race.
type UpsertCandidateOutcomeInput struct {
	Evidence     discoverycontract.CandidateEvidence
	Outcome      CandidateOutcome
	RejectReason string
	Detail       json.RawMessage
	// Cancellation must not overwrite a placement whose completion was lost.
	OnlyIfPending bool `json:"only_if_pending,omitempty"`
}

// UpsertCandidateOutcome durably records one terminal candidate state. The
// repository preserves first-observation evidence and serializes the write
// with event removal so event_removed cannot be overwritten by late work.
func (a *Activities) UpsertCandidateOutcome(ctx context.Context, in UpsertCandidateOutcomeInput) error {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if in.Evidence.EventID == uuid.Nil || in.Evidence.FixtureID <= 0 ||
		in.Evidence.SearchAttempt <= 0 || in.Evidence.Query == "" || in.Evidence.TweetURL == "" {
		return fmt.Errorf("discovery.UpsertCandidateOutcome: incomplete evidence for event=%s tweet=%s",
			in.Evidence.EventID, in.Evidence.TweetURL)
	}
	if !in.Outcome.Terminal() {
		return fmt.Errorf("discovery.UpsertCandidateOutcome: non-terminal outcome %q", in.Outcome)
	}

	repo := pg.NewCandidateRepo(a.Pool)
	complete := repo.Complete
	if in.OnlyIfPending {
		complete = repo.CompletePending
	}
	if err := complete(
		callCtx, in.Evidence, in.Outcome, in.RejectReason, in.Detail,
	); err != nil {
		return fmt.Errorf("discovery.UpsertCandidateOutcome: event=%s tweet=%s: %w",
			in.Evidence.EventID, in.Evidence.TweetURL, err)
	}
	return nil
}

// RecordCandidateOutcome stamps a candidate's terminal outcome onto its
// event_search_candidates row for histories created before FF-034. New
// histories use UpsertCandidateOutcome; this compatibility activity retains
// the old zero-row behavior until those histories have expired.
func (a *Activities) RecordCandidateOutcome(ctx context.Context, in RecordCandidateOutcomeInput) error {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pg.NewCandidateRepo(a.Pool).CompleteLegacy(
		callCtx, in.EventID, in.TweetURL, in.Outcome, in.RejectReason, in.Detail,
	); err != nil {
		return fmt.Errorf("discovery.RecordCandidateOutcome: event=%s tweet=%s: %w", in.EventID, in.TweetURL, err)
	}
	return nil
}
