// Native health persists bounded source/authority evidence with the same locks and rollback boundary as ordered deliveries.
package pg

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/footballhealth"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

const maximumNativeHealthBytes = 262144

// requireNativeHealthLane prevents a component-only repository from bypassing
// policy once an authority has entered the health-aware runtime lane.
func (r *FootballSourceRepo) requireNativeHealthLane(ctx context.Context, tx pgx.Tx, id int64) error {
	if r.healthMode != "" {
		return nil
	}
	var tracked bool
	if err := tx.QueryRow(ctx, `SELECT health_evidence IS NOT NULL FROM fixture_source_state WHERE fixture_id=$1`, id).Scan(&tracked); err != nil {
		return err
	}
	if tracked {
		return football.ErrSourceFence
	}
	return nil
}

// NativeHealthDecision is internal evidence, not a public fixture update. The
// explicit application destructive cap remains separate from applied policy.
type NativeHealthDecision struct {
	Mode              providerintegrity.EnforcementMode
	SourceGeneration  int64
	SourcePolicy      providerintegrity.MutationPolicy
	FixturePolicy     providerintegrity.MutationPolicy
	RecommendedPolicy providerintegrity.MutationPolicy
	AppliedPolicy     providerintegrity.MutationPolicy
	Requested         int
	Ready             int
}

// nativeHealthEnvelope ties unfinished destructive credit to the last source
// policy generation seen by this authority. A missed open/recovery still resets
// credit on its next read, without changing a positive candidate's tweet cutoff.
type nativeHealthEnvelope struct {
	Version          int                  `json:"version"`
	SourceGeneration int64                `json:"source_generation"`
	DeliveredAt      time.Time            `json:"delivered_at"`
	DocumentAt       time.Time            `json:"document_at,omitzero"`
	State            footballhealth.State `json:"state"`
}

// lockNativeHealthTx precedes fixture locks. No source/network or public effect
// runs inside this short source-policy serialization boundary.
func (r *FootballSourceRepo) lockNativeHealthTx(ctx context.Context, tx pgx.Tx) (*footballhealth.SourceState, error) {
	if r.healthMode == "" {
		return nil, nil
	}
	var raw []byte
	var generation int64
	var policy providerintegrity.MutationPolicy
	var assessed *time.Time
	err := tx.QueryRow(ctx, `SELECT generation,policy,last_assessed_at,evidence FROM football_source_health WHERE source='espn' FOR UPDATE`).Scan(&generation, &policy, &assessed, &raw)
	if err != nil {
		return nil, err
	}
	state := footballhealth.SourceState{}
	if len(raw) > 0 {
		if len(raw) > maximumNativeHealthBytes || json.Unmarshal(raw, &state) != nil || state.Validate() != nil || state.Generation != generation || state.Policy != policy || assessed == nil || !state.LastAt.Equal(*assessed) {
			return nil, football.ErrInvalidObservation
		}
	} else if generation != 0 || policy != providerintegrity.PolicyTrusted || assessed != nil {
		return nil, football.ErrInvalidObservation
	}
	return &state, nil
}

// loadNativeHealthTx rejects malformed evidence instead of silently forgetting
// a pre-outage baseline. A new authority alone starts an empty envelope.
func loadNativeHealthTx(ctx context.Context, tx pgx.Tx, id int64) (nativeHealthEnvelope, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT health_evidence FROM fixture_source_state WHERE fixture_id=$1`, id).Scan(&raw)
	if err != nil {
		return nativeHealthEnvelope{}, err
	}
	var envelope nativeHealthEnvelope
	if len(raw) > 0 && (len(raw) > maximumNativeHealthBytes || json.Unmarshal(raw, &envelope) != nil || envelope.Version != 1 || envelope.SourceGeneration < 0 || envelope.State.Version != footballhealth.Version || envelope.State.Validate() != nil || envelope.DeliveredAt.After(envelope.State.LastAt) || envelope.DocumentAt.After(envelope.DeliveredAt)) {
		return envelope, football.ErrInvalidObservation
	}
	return envelope, nil
}

// loadNativeHealthPlays separates stable-play coverage from pending goals that
// ESPN can explicitly withdraw. Both use the current generation's accepted facts.
func loadNativeHealthPlays(ctx context.Context, tx pgx.Tx, state football.SourceState, in *footballhealth.Input) error {
	rows, err := tx.Query(ctx, `SELECT o.play_id,o.accepted_incident,e.downstream_triggered FROM source_occurrences o
		JOIN events e ON e.id=o.current_event_id WHERE o.fixture_id=$1 AND o.source=$2 AND o.external_match_id=$3
		AND (e.downstream_triggered OR e.event_type='goal') AND NOT e.removed ORDER BY o.play_id`, state.Fence.Authority.FixtureID, state.Fence.Authority.Match.Source, state.Fence.Authority.Match.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(in.Stable)+len(in.PendingGoals) >= maximumNativeOccurrences {
			return football.ErrSourceConflict
		}
		var id football.PlayID
		var raw []byte
		var triggered bool
		if err := rows.Scan(&id, &raw, &triggered); err != nil {
			return err
		}
		incident, err := decodeAcceptedIncident(raw)
		if err != nil || incident == nil || incident.Ref.PlayID != id || incident.Ref.Match != state.Fence.Authority.Match {
			return football.ErrInvalidObservation
		}
		play := footballhealth.Play{ID: id, TeamID: incident.TeamID, Kind: incident.Kind, Clock: incident.Clock}
		if triggered {
			in.Stable = append(in.Stable, play)
		} else if incident.Kind == football.KindGoal && incident.Scope == football.ScopeMatch && incident.State == football.IncidentConfirmed {
			in.PendingGoals = append(in.PendingGoals, play)
		} else {
			return football.ErrInvalidObservation
		}
	}
	return rows.Err()
}

// foldNativeHealthTx observes before incident evidence, preserving ordered
// contradictions even when an owner sees only a later snapshot. Source rounds
// evaluate every active authority and cannot be accelerated by one busy stream.
func (r *FootballSourceRepo) foldNativeHealthTx(ctx context.Context, tx pgx.Tx, current football.SourceState, delivery football.SourceDelivery, snapshot *football.Observation, at time.Time, source *footballhealth.SourceState, ordered bool) (*NativeHealthDecision, error) {
	if source == nil {
		return nil, nil
	}
	previous, err := loadNativeHealthTx(ctx, tx, current.Fence.Authority.FixtureID)
	if err != nil {
		return nil, err
	}
	deliveredAt := previous.DeliveredAt
	if ordered {
		deliveredAt = at
	}
	ready := delivery.State == football.AcquisitionReady && !deliveredAt.IsZero()
	// Heartbeats and reconciliation can see a cached snapshot. Only an
	// actual ordered document from this continuous ready session can vote.
	documentAt := previous.DocumentAt
	if !ready || previous.State.Generation != current.Fence.Generation || previous.State.Continuity != delivery.Continuity {
		documentAt = time.Time{}
	}
	if ready && ordered && delivery.Observation != nil {
		documentAt = at
	}
	next := previous.State
	if current.Fence.Generation > 0 {
		input := footballhealth.Input{At: at, Ready: ready, AssessmentOnly: !ordered,
			Generation: current.Fence.Generation, Continuity: delivery.Continuity, Observation: snapshot}
		if err := loadNativeHealthPlays(ctx, tx, current, &input); err != nil {
			return nil, err
		}
		next, err = footballhealth.Observe(previous.State, input)
		if err != nil {
			return nil, err
		}
	}
	// Reading every peer on every packet adds no evidence between rounds.
	if source.Version == 0 || at.Sub(source.LastAt) >= footballhealth.RoundInterval {
		coverage, err := nativeHealthCoverage(ctx, tx, at)
		if err != nil {
			return nil, err
		}
		for i := range coverage {
			if coverage[i].FixtureID == current.Fence.Authority.FixtureID {
				coverage[i].Ready = ready
				coverage[i].TerminalEpisode = sourceTerminalSince(current.TerminalSince, delivery.State, snapshot, at) != nil
				coverage[i].AcceptedAt = deliveredAt
				coverage[i].DocumentAt = documentAt
				coverage[i].State = next
			}
		}
		updated, advanced, err := footballhealth.AssessSource(*source, at, coverage)
		if err != nil {
			return nil, err
		}
		if err := updated.Validate(); err != nil {
			return nil, err
		}
		if !advanced {
			return nil, football.ErrInvalidObservation
		}
		data, err := json.Marshal(updated)
		if err != nil || len(data) > maximumNativeHealthBytes {
			return nil, football.ErrInvalidObservation
		}
		if _, err = tx.Exec(ctx, `UPDATE football_source_health SET generation=$2,policy=$3,last_assessed_at=$4,evidence=$5 WHERE source=$1`, football.SourceESPN, updated.Generation, updated.Policy, updated.LastAt, data); err != nil {
			return nil, err
		}
		*source = updated
	}
	decision, applied := providerintegrity.DecideMutation(r.healthMode, source.Policy, next.Policy(), providerintegrity.PolicyTrusted)
	if !ready || snapshot == nil {
		applied = providerintegrity.PolicyRejected
	}
	out := &NativeHealthDecision{Mode: r.healthMode, SourceGeneration: source.Generation, SourcePolicy: source.Policy, FixturePolicy: next.Policy(), RecommendedPolicy: decision.RecommendedPolicy, AppliedPolicy: applied}
	out.Requested, out.Ready = source.Requested, source.Ready
	if previous.Version != 0 && (previous.SourceGeneration != source.Generation || applied != providerintegrity.PolicyTrusted) {
		if err := restrictNativeEvidenceTx(ctx, tx, current.Fence.Authority.FixtureBinding, at); err != nil {
			return nil, err
		}
	}
	if current.Fence.Generation == 0 {
		return out, nil
	}
	data, err := json.Marshal(nativeHealthEnvelope{Version: 1, SourceGeneration: source.Generation, DeliveredAt: deliveredAt, DocumentAt: documentAt, State: next})
	if err != nil || len(data) > maximumNativeHealthBytes {
		return nil, football.ErrInvalidObservation
	}
	_, err = tx.Exec(ctx, `UPDATE fixture_source_state SET health_evidence=$2 WHERE fixture_id=$1`, current.Fence.Authority.FixtureID, data)
	return out, err
}

// nativeHealthCoverage reads effective lease readiness and the current authority
// in one database snapshot. Unclaimed/queued/expired readers are missing coverage,
// not healthy samples. Completed fixtures do not hold recovery open forever.
func nativeHealthCoverage(ctx context.Context, tx pgx.Tx, at time.Time) ([]footballhealth.Coverage, error) {
	rows, err := tx.Query(ctx, `SELECT s.fixture_id,s.authority_epoch,s.readiness='ready' AND COALESCE(s.lease_until>$1,false) AND NOT s.access_refused,s.terminal_since IS NOT NULL,s.health_evidence
		FROM fixture_source_state s JOIN fixture_source_authorities a USING(fixture_id,authority_epoch)
		JOIN fixture_source_refs r ON r.fixture_id=a.fixture_id AND r.source=a.source AND r.external_id=a.external_id
		JOIN fixtures f ON f.id=s.fixture_id WHERE a.source='espn' AND r.is_current AND f.state='active' ORDER BY s.fixture_id LIMIT 1025`, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []footballhealth.Coverage
	for rows.Next() {
		if len(out) == 1024 {
			return nil, football.ErrSourceConflict
		}
		var sample footballhealth.Coverage
		var raw []byte
		var envelope nativeHealthEnvelope
		if err := rows.Scan(&sample.FixtureID, &sample.Epoch, &sample.Ready, &sample.TerminalEpisode, &raw); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if len(raw) > maximumNativeHealthBytes || json.Unmarshal(raw, &envelope) != nil || envelope.Version != 1 || envelope.SourceGeneration < 0 || envelope.State.Version != footballhealth.Version || envelope.State.Validate() != nil || envelope.DeliveredAt.After(envelope.State.LastAt) {
				return nil, football.ErrInvalidObservation
			}
			sample.State = envelope.State
			sample.AcceptedAt = envelope.DeliveredAt
			sample.DocumentAt = envelope.DocumentAt
			if sample.AcceptedAt.IsZero() {
				sample.Ready = false
			}
		} else {
			sample.Ready = false
		}
		out = append(out, sample)
	}
	return out, rows.Err()
}

// restrictNativeEvidenceTx removes destructive credit only. Positive
// confirmation, first-seen cutoffs and diagnostic incident facts survive.
func restrictNativeEvidenceTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, at time.Time) error {
	rows, err := loadNativeEvidenceRows(ctx, tx, binding)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.evidence == nil {
			continue
		}
		next := *row.evidence
		next.DestructiveSince = nil
		switch next.State {
		case football.EvidenceOmitted, football.EvidenceWithdrawn, football.EvidenceReclassified:
			next.State, next.Since = football.EvidenceUncertain, nil
			next.FirstSeenAt = nil
		}
		next.UpdatedAt = at
		raw, err := encodeIncidentEvidence(next)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE source_occurrences SET evidence=$2 WHERE id=$1`, row.id, raw); err != nil {
			return err
		}
	}
	return nil
}

// RefreshSourceHealth also runs during acquisition outages, so complete source
// failure cannot leave source-wide diagnostics frozen until a healthy packet.
func (r *FootballSourceRepo) RefreshSourceHealth(ctx context.Context, authority football.SourceAuthority) (*NativeHealthDecision, error) {
	if r.healthMode == "" {
		return nil, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	source, err := r.lockNativeHealthTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := lockSourceAuthority(ctx, tx, authority); err != nil {
		return nil, err
	}
	state, live, _, err := loadSourceState(ctx, tx, authority.FixtureID)
	if err != nil {
		return nil, err
	}
	var at time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&at); err != nil {
		return nil, err
	}
	delivery := state.SourceDelivery
	if !live || state.LeaseUntil == nil || !state.LeaseUntil.After(at) {
		delivery.State = football.AcquisitionUnavailable
	}
	decision, err := r.foldNativeHealthTx(ctx, tx, state, delivery, state.Observation, at, source, false)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return decision, nil
}
