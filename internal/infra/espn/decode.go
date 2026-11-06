// Rich-document decoding preserves unusable incident coverage instead of manufacturing an empty inventory.
package espn

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	maxDocumentBytes  = 8 << 20
	maxInventoryItems = 4096
	maxIssues         = 64
)

// ErrInvalidDocument means the document cannot supply a coherent match observation.
var ErrInvalidDocument = errors.New("espn: invalid rich document")

// Reason is bounded decoder evidence; no raw source text or URLs cross this boundary.
type Reason string

const (
	ReasonMissingInventory   Reason = "missing_inventory"
	ReasonNullInventory      Reason = "null_inventory"
	ReasonMalformedInventory Reason = "malformed_inventory"
	ReasonInventoryLimit     Reason = "inventory_limit"
	ReasonReference          Reason = "unresolved_reference"
	ReasonDuplicatePlay      Reason = "duplicate_play"
	ReasonUnsupportedType    Reason = "unsupported_play_type"
	ReasonScoringEvidence    Reason = "conflicting_scoring_evidence"
	ReasonScope              Reason = "unresolved_scope"
	ReasonActor              Reason = "unresolved_actor"
	ReasonAssist             Reason = "unresolved_assist"
	ReasonAffiliation        Reason = "unresolved_affiliation"
	ReasonClock              Reason = "unusable_clock"
	ReasonPhase              Reason = "unknown_phase"
	ReasonInvalidIncident    Reason = "invalid_incident"
)

// Issue names uncertainty without retaining an arbitrary provider error or prose.
type Issue struct {
	Reason Reason          `json:"reason"`
	PlayID football.PlayID `json:"play_id,omitempty"`
}

// Result separates normalized facts from bounded decoding diagnostics. Neither
// complete inventory nor an empty issue list grants permission to mutate state.
type Result struct {
	Observation     football.Observation `json:"observation"`
	Issues          []Issue              `json:"issues"`
	IssuesTruncated bool                 `json:"issues_truncated"`
}

// decoder owns one bounded immutable input; no package state or cache is shared.
type decoder struct {
	root     object
	entities map[string]map[string]json.RawMessage
	result   Result
	partial  bool
}

// Decode converts a materialized source document, not HTML, JSON patches or a
// Fastcast envelope. Header failure is fatal; uncertain incidents retain a
// partial/unavailable inventory while preserving usable match metadata.
func Decode(data []byte) (Result, error) {
	if len(data) == 0 || len(data) > maxDocumentBytes || !utf8.Valid(data) || !uniqueJSON(data) {
		return Result{}, ErrInvalidDocument
	}
	root, err := asObject(data)
	if err != nil {
		return Result{}, ErrInvalidDocument
	}
	d := decoder{root: root, result: Result{Issues: []Issue{}}}
	if !absent(root["entities"]) {
		if err := json.Unmarshal(root["entities"], &d.entities); err != nil {
			return Result{}, fmt.Errorf("%w: entities", ErrInvalidDocument)
		}
	}
	m, err := d.decodeMatch()
	if err != nil {
		return Result{}, fmt.Errorf("%w: match", ErrInvalidDocument)
	}
	d.result.Observation = football.Observation{Match: m, Inventory: football.IncidentInventory{State: football.InventoryUnavailable}}
	if err := d.result.Observation.Validate(); err != nil {
		return Result{}, fmt.Errorf("%w: match contract", ErrInvalidDocument)
	}
	d.decodeInventory()
	if err := d.result.Observation.Validate(); err != nil {
		return Result{}, fmt.Errorf("%w: normalized contract", ErrInvalidDocument)
	}
	return d.result, nil
}

// add bounds diagnostic cardinality and refuses unsafe identity tokens.
func (d *decoder) add(reason Reason, id string) {
	if len(d.result.Issues) >= maxIssues {
		d.result.IssuesTruncated = true
		return
	}
	if !safeID(id) {
		id = ""
	}
	d.result.Issues = append(d.result.Issues, Issue{Reason: reason, PlayID: football.PlayID(id)})
}

// decodeInventory resolves only published key events plus explicit outside-list lifecycle markers.
func (d *decoder) decodeInventory() {
	raw, present := d.root["keyEvents"]
	state := football.InventoryComplete
	rows := []json.RawMessage{}
	switch {
	case !present:
		state = football.InventoryUnavailable
		d.add(ReasonMissingInventory, "")
	case absent(raw):
		state = football.InventoryUnavailable
		d.add(ReasonNullInventory, "")
	default:
		if err := json.Unmarshal(raw, &rows); err != nil || rows == nil {
			state = football.InventoryPartial
			d.partial = true
			rows = nil
			d.add(ReasonMalformedInventory, "")
		}
	}
	if len(rows) > maxInventoryItems {
		rows = nil
		state = football.InventoryPartial
		d.partial = true
		d.add(ReasonInventoryLimit, "")
	}
	incidents := []football.Incident{}
	seen := map[string]bool{}
	for index, raw := range rows {
		play, id, err := d.resolve(raw, "plays")
		if err != nil {
			d.partial = true
			d.add(ReasonReference, id)
			continue
		}
		if seen[id] {
			d.partial = true
			d.add(ReasonDuplicatePlay, id)
			continue
		}
		seen[id] = true
		i, ok := d.decodePlay(play, id, true)
		if !ok {
			continue
		}
		order := index
		i.SourceOrder = &order
		incidents = append(incidents, i)
	}
	keys := []string{}
	for id := range d.entities["plays"] {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	for _, id := range keys {
		if seen[id] {
			continue
		}
		play, err := asObject(d.entities["plays"][id])
		if err != nil {
			continue
		}
		typ, known := classifyPlay(play["type"])
		if !known || (typ.state != football.IncidentProvisional && typ.state != football.IncidentWithdrawn) {
			continue
		}
		if len(incidents) >= maxInventoryItems {
			d.partial = true
			d.add(ReasonInventoryLimit, "")
			break
		}
		resolved, resolvedID, err := d.resolve(json.RawMessage(fmt.Sprintf(`{"$key":%q}`, id)), "plays")
		if err != nil {
			d.partial = true
			d.add(ReasonReference, id)
			continue
		}
		i, ok := d.decodePlay(resolved, resolvedID, false)
		if ok {
			incidents = append(incidents, i)
		}
	}
	if d.partial || (state == football.InventoryUnavailable && len(incidents) > 0) {
		state = football.InventoryPartial
	}
	if state == football.InventoryUnavailable {
		incidents = nil
	}
	d.result.Observation.Inventory = football.IncidentInventory{State: state, Incidents: incidents}
}
