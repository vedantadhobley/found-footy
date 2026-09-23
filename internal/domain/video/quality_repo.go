// Quality evidence persistence keeps immutable media facts separate from shadow policy receipts.
package video

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// QualityShadowRecord binds one trigger asset to the first successfully
// evaluated event snapshot under a named policy.
type QualityShadowRecord struct {
	ID              uuid.UUID         `json:"id"`
	TriggerAssetID  uuid.UUID         `json:"trigger_asset_id"`
	EventID         uuid.UUID         `json:"event_id"`
	FixtureID       int64             `json:"fixture_id"`
	EvidenceVersion string            `json:"evidence_version"`
	PolicyVersion   string            `json:"policy_version"`
	SnapshotHash    string            `json:"snapshot_hash"`
	Plan            QualityShadowPlan `json:"plan"`
	EvaluatedAt     time.Time         `json:"evaluated_at"`
}

// QualityRepo stores versioned deterministic facts and read-only shadow
// decisions. Neither method can mutate public shares or supersession edges.
type QualityRepo interface {
	GetPixelEvidence(context.Context, uuid.UUID, string) (PixelEvidence, error)
	ListPixelEvidenceByEvent(context.Context, uuid.UUID, string) ([]PixelEvidence, error)
	PutPixelEvidence(context.Context, PixelEvidence) (PixelEvidence, error)
	PutQualityShadow(context.Context, QualityShadowRecord) (QualityShadowRecord, error)
}
