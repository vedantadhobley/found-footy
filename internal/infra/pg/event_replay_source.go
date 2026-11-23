// Prepared replay metadata authorizes one explicit discovery source without reopening mutable progress.
package pg

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

const eventReplayTransientSelector = "transient-failure-v1"

// eventReplayMetadata separates immutable operation identity from monotonic
// search progress. Unknown sibling metadata remains opaque and is never reset.
type eventReplayMetadata struct {
	Kind               string                               `json:"replay_kind"`
	Operation          string                               `json:"replay_operation"`
	Mode               EventReplayMode                      `json:"replay_mode"`
	Attempts           int                                  `json:"attempts_completed"`
	SelectedCandidates int                                  `json:"selected_candidates"`
	Selector           string                               `json:"replay_selector"`
	SearchSource       discoverycontract.ReplaySearchSource `json:"replay_search_source"`
}

// decodeEventReplayMetadata validates the preparation receipt shared by
// retry planning and source authorization. Only an absent source is legacy
// default; a malformed explicit field cannot silently become that default.
func decodeEventReplayMetadata(raw []byte) (eventReplayMetadata, error) {
	var metadata eventReplayMetadata
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return metadata, fmt.Errorf("pg.EventReplayStore: invalid replay metadata")
	}
	for _, field := range []string{"replay_kind", "replay_operation", "replay_mode", "attempts_completed", "selected_candidates", "replay_selector"} {
		value, exists := fields[field]
		if !exists || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return metadata, fmt.Errorf("pg.EventReplayStore: incomplete replay metadata")
		}
	}
	if source, exists := fields["replay_search_source"]; exists && bytes.Equal(bytes.TrimSpace(source), []byte("null")) {
		return metadata, fmt.Errorf("pg.EventReplayStore: invalid replay search source")
	}
	if json.Unmarshal(raw, &metadata) != nil || metadata.Kind != eventReplayKind ||
		!eventReplayOperationPattern.MatchString(metadata.Operation) || !metadata.Mode.Valid() ||
		metadata.Selector != eventReplayTransientSelector || !metadata.SearchSource.Valid() ||
		(metadata.SearchSource != discoverycontract.ReplaySearchSourceConfigured && !metadata.Mode.Searches()) {
		return metadata, fmt.Errorf("pg.EventReplayStore: invalid prepared replay identity")
	}
	if metadata.Attempts < 0 || metadata.SelectedCandidates < 0 {
		return metadata, fmt.Errorf("pg.EventReplayStore: negative replay progress or selected candidate count")
	}
	if rawSuppressed, exists := fields["suppress_discovery"]; exists {
		var suppressed *bool
		if json.Unmarshal(rawSuppressed, &suppressed) != nil || suppressed == nil || *suppressed == metadata.Mode.Searches() {
			return metadata, fmt.Errorf("pg.EventReplayStore: inconsistent replay discovery suppression")
		}
	}
	return metadata, nil
}

// validateIdentity rejects source/mode changes under an already prepared
// operation, including changing an old unset source to an explicit API source.
func (metadata eventReplayMetadata) validateIdentity(in EventReplayRequest) error {
	if err := validateEventReplayRequest(in); err != nil {
		return err
	}
	if metadata.Operation != in.Operation || metadata.Mode != in.Mode || metadata.SearchSource != in.SearchSource {
		return fmt.Errorf("pg.EventReplayStore: prepared replay identity does not match request")
	}
	return nil
}

// validateStoredReplayMetadata preserves immutable operation identity while
// accepting nonnegative attempts_completed as mutable runtime progress.
func validateStoredReplayMetadata(raw []byte, in EventReplayRequest) (int, error) {
	metadata, err := decodeEventReplayMetadata(raw)
	if err != nil {
		return 0, err
	}
	if err := metadata.validateIdentity(in); err != nil {
		return 0, err
	}
	return metadata.SelectedCandidates, nil
}

// LoadEventReplaySearchSource authorizes only an explicit source recorded on
// one exact pending prepared operator search replay. Ordinary workflows,
// completed rows and source-less historical replays cannot grant an override.
func (p *Pool) LoadEventReplaySearchSource(ctx context.Context, eventID uuid.UUID, workflowID string) (discoverycontract.ReplaySearchSource, error) {
	if p == nil || p.Pool == nil || eventID == uuid.Nil || workflowID == "" {
		return discoverycontract.ReplaySearchSourceConfigured, fmt.Errorf("invalid replay search authorization identity")
	}
	var completed bool
	var raw []byte
	if err := p.QueryRow(ctx, `SELECT completed_at IS NOT NULL, metadata
		FROM event_downstream_workflows
		WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, eventID, workflowID).Scan(&completed, &raw); err != nil {
		return discoverycontract.ReplaySearchSourceConfigured, fmt.Errorf("load prepared replay search authorization: %w", err)
	}
	if completed {
		return discoverycontract.ReplaySearchSourceConfigured, fmt.Errorf("completed replay cannot authorize discovery")
	}
	metadata, err := decodeEventReplayMetadata(raw)
	if err != nil {
		return discoverycontract.ReplaySearchSourceConfigured, err
	}
	request := EventReplayRequest{EventID: eventID, WorkflowID: workflowID, Operation: metadata.Operation,
		Mode: metadata.Mode, SearchSource: metadata.SearchSource}
	if err := metadata.validateIdentity(request); err != nil {
		return discoverycontract.ReplaySearchSourceConfigured, err
	}
	if !metadata.Mode.Searches() || metadata.SearchSource == discoverycontract.ReplaySearchSourceConfigured {
		return discoverycontract.ReplaySearchSourceConfigured, fmt.Errorf("prepared search replay has no explicit source authorization")
	}
	return metadata.SearchSource, nil
}
