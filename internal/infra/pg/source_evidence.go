// Ordered source evidence preserves bounded incident episodes before owner notifications can coalesce.
package pg

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const maximumIncidentEvidenceBytes = 16384
const maximumNativeOccurrences = 4096

// incidentEvidenceEnvelope versions bounded source episodes independently of packet payloads.
type incidentEvidenceEnvelope struct {
	Version  int                       `json:"version"`
	Evidence football.IncidentEvidence `json:"evidence"`
}

// acceptedIncidentEnvelope retains the exact source facts represented by the current ordinary event generation.
type acceptedIncidentEnvelope struct {
	Version  int               `json:"version"`
	Incident football.Incident `json:"incident"`
}

// encodeIncidentEvidence refuses unbounded or incoherent timer state before SQL serialization.
func encodeIncidentEvidence(evidence football.IncidentEvidence) ([]byte, error) {
	if evidence.Validate() != nil {
		return nil, football.ErrInvalidObservation
	}
	raw, err := json.Marshal(incidentEvidenceEnvelope{Version: 1, Evidence: evidence})
	if err != nil || len(raw) > maximumIncidentEvidenceBytes {
		return nil, football.ErrInvalidObservation
	}
	return raw, nil
}

// decodeIncidentEvidence never treats a malformed persisted episode as absent source evidence.
func decodeIncidentEvidence(raw []byte) (*football.IncidentEvidence, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var envelope incidentEvidenceEnvelope
	if len(raw) > maximumIncidentEvidenceBytes || json.Unmarshal(raw, &envelope) != nil || envelope.Version != 1 || envelope.Evidence.Validate() != nil {
		return nil, football.ErrInvalidObservation
	}
	return &envelope.Evidence, nil
}

// encodeAcceptedIncident retains bounded normalized facts, not a raw vendor document.
func encodeAcceptedIncident(incident football.Incident) ([]byte, error) {
	if !incident.Ref.Valid() {
		return nil, football.ErrInvalidObservation
	}
	raw, err := json.Marshal(acceptedIncidentEnvelope{Version: 1, Incident: incident})
	if err != nil || len(raw) > maximumIncidentEvidenceBytes {
		return nil, football.ErrInvalidObservation
	}
	return raw, nil
}

// decodeAcceptedIncident requires explicit occurrence ownership; the reconciler checks full match membership.
func decodeAcceptedIncident(raw []byte) (*football.Incident, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var envelope acceptedIncidentEnvelope
	if len(raw) > maximumIncidentEvidenceBytes || json.Unmarshal(raw, &envelope) != nil || envelope.Version != 1 || !envelope.Incident.Ref.Valid() {
		return nil, football.ErrInvalidObservation
	}
	return &envelope.Incident, nil
}

// nativeEvidenceRow keeps at most one bounded episode for each retained source occurrence.
type nativeEvidenceRow struct {
	id       uuid.UUID
	ref      football.OccurrenceRef
	evidence *football.IncidentEvidence
}

// loadNativeEvidenceRows shares the fixture lock already held by source writers and native reconciliation.
func loadNativeEvidenceRows(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding) ([]nativeEvidenceRow, error) {
	rows, err := tx.Query(ctx, `SELECT id,play_id,evidence FROM source_occurrences
		WHERE fixture_id=$1 AND source=$2 AND external_match_id=$3 ORDER BY play_id FOR UPDATE`, binding.FixtureID, binding.Match.Source, binding.Match.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]nativeEvidenceRow, 0)
	for rows.Next() {
		if len(out) == maximumNativeOccurrences {
			return nil, football.ErrSourceConflict
		}
		row := nativeEvidenceRow{ref: football.OccurrenceRef{Match: binding.Match}}
		var raw []byte
		if err := rows.Scan(&row.id, &row.ref.PlayID, &raw); err != nil {
			return nil, err
		}
		row.evidence, err = decodeIncidentEvidence(raw)
		if err != nil || (row.evidence != nil && row.evidence.Ref != row.ref) {
			return nil, football.ErrInvalidObservation
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// resetNativeEvidenceTx revokes unfinished timer credit on a claim/release even
// when no new football document exists. Retained facts remain diagnostic only.
func resetNativeEvidenceTx(ctx context.Context, tx pgx.Tx, binding football.FixtureBinding, at time.Time) error {
	rows, err := loadNativeEvidenceRows(ctx, tx, binding)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.evidence == nil {
			continue
		}
		evidence := *row.evidence
		// Pre-fix negative envelopes still carry their retired candidate's
		// cutoff. A claim/release/gap must not turn it into positive history.
		if evidence.State == football.EvidenceOmitted || evidence.State == football.EvidenceWithdrawn || evidence.State == football.EvidenceReclassified {
			evidence.FirstSeenAt = nil
		}
		evidence.State, evidence.Since, evidence.UpdatedAt = football.EvidenceUncertain, nil, at.UTC()
		evidence.DestructiveSince = nil
		raw, err := encodeIncidentEvidence(evidence)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE source_occurrences SET evidence=$2 WHERE id=$1`, row.id, raw); err != nil {
			return err
		}
	}
	return nil
}

// advanceNativeEvidenceTx processes every ordered delivery before the latest
// snapshot can hide withdrawal/return or semantic-correction episodes. Heartbeats
// reuse the retained snapshot; they prove continuity, not new football facts.
func advanceNativeEvidenceTx(ctx context.Context, tx pgx.Tx, fence football.SourceFence, previous football.SourceState, delivery football.SourceDelivery, snapshot *football.Observation, at time.Time) error {
	if snapshot == nil {
		return resetNativeEvidenceTx(ctx, tx, fence.Authority.FixtureBinding, at)
	}
	rows, err := loadNativeEvidenceRows(ctx, tx, fence.Authority.FixtureBinding)
	if err != nil {
		return err
	}
	known := make(map[football.PlayID]bool, len(rows))
	for _, row := range rows {
		known[row.ref.PlayID] = true
	}
	incoming := make(map[football.PlayID]*football.Incident, len(snapshot.Inventory.Incidents))
	for index := range snapshot.Inventory.Incidents {
		incident := &snapshot.Inventory.Incidents[index]
		incoming[incident.Ref.PlayID] = incident
		if known[incident.Ref.PlayID] || !incident.Trackable() || incident.TeamID == "" || incident.State == football.IncidentWithdrawn {
			continue
		}
		if len(rows) == maximumNativeOccurrences {
			return football.ErrSourceConflict
		}
		row := nativeEvidenceRow{id: uuid.New(), ref: incident.Ref}
		if _, err := tx.Exec(ctx, `INSERT INTO source_occurrences(id,fixture_id,source,external_match_id,play_id)
			VALUES($1,$2,$3,$4,$5)`, row.id, fence.Authority.FixtureID, row.ref.Match.Source, row.ref.Match.ID, row.ref.PlayID); err != nil {
			return err
		}
		known[row.ref.PlayID] = true
		rows = append(rows, row)
	}
	for _, row := range rows {
		old := football.IncidentEvidence{}
		if row.evidence != nil {
			old = *row.evidence
		}
		omissionAllowed := true
		if old.Incident != nil && old.Incident.Kind == football.KindGoal {
			omissionAllowed = sourceGoalOmissionAllowed(*snapshot, old.Incident.TeamID)
		}
		next, err := football.AdvanceIncidentEvidence(old, row.ref, football.IncidentEvidenceInput{
			Match: snapshot.Match, Incident: incoming[row.ref.PlayID], Inventory: snapshot.Inventory.State,
			Ready: delivery.State == football.AcquisitionReady, ContinuityChanged: previous.Continuity != delivery.Continuity,
			DestructiveAllowed: delivery.DestructiveAllowed, OmissionAllowed: omissionAllowed, At: at,
		})
		if err != nil {
			return err
		}
		raw, err := encodeIncidentEvidence(next)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE source_occurrences SET evidence=$2 WHERE id=$1`, row.id, raw); err != nil {
			return err
		}
	}
	return nil
}

// sourceGoalOmissionAllowed retains goals while the same snapshot's score still
// requires an omitted goal. Unknown scoreboard precision does not invent parity.
func sourceGoalOmissionAllowed(snapshot football.Observation, team football.TeamID) bool {
	var score *int
	switch team {
	case snapshot.Match.Home.ID:
		score = snapshot.Match.Score.Home
	case snapshot.Match.Away.ID:
		score = snapshot.Match.Score.Away
	default:
		return false
	}
	if score == nil {
		return false
	}
	count := 0
	for _, incident := range snapshot.Inventory.Incidents {
		if incident.Kind == football.KindGoal && incident.Scope == football.ScopeMatch && incident.TeamID == team && incident.State != football.IncidentWithdrawn {
			count++
		}
	}
	return *score <= count
}
