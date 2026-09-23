// Video quality evidence storage retains immutable pixel facts and shadow-plan receipts.
package pg

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/vedantadhobley/found-footy/internal/domain/video"
)

// QualityRepo implements video.QualityRepo over one Postgres pool.
type QualityRepo struct{ pool *Pool }

// NewQualityRepo constructs the versioned quality-evidence repository.
func NewQualityRepo(pool *Pool) *QualityRepo { return &QualityRepo{pool: pool} }

// GetPixelEvidence reads one exact measurement contract for an asset.
func (r *QualityRepo) GetPixelEvidence(ctx context.Context, assetID uuid.UUID, version string) (video.PixelEvidence, error) {
	var body []byte
	if err := r.pool.QueryRow(ctx, `SELECT evidence FROM video_asset_pixel_evidence
		WHERE asset_id=$1 AND version=$2`, assetID, version).Scan(&body); err != nil {
		if err == pgx.ErrNoRows {
			return video.PixelEvidence{}, video.ErrNotFound
		}
		return video.PixelEvidence{}, fmt.Errorf("pg.QualityRepo.GetPixelEvidence: %w", err)
	}
	var out video.PixelEvidence
	if err := json.Unmarshal(body, &out); err != nil {
		return out, fmt.Errorf("pg.QualityRepo.GetPixelEvidence: decode: %w", err)
	}
	return out, nil
}

// ListPixelEvidenceByEvent returns one version's facts in stable asset order.
func (r *QualityRepo) ListPixelEvidenceByEvent(ctx context.Context, eventID uuid.UUID, version string) ([]video.PixelEvidence, error) {
	rows, err := r.pool.Query(ctx, `SELECT evidence FROM video_asset_pixel_evidence
		WHERE event_id=$1 AND version=$2 ORDER BY asset_id`, eventID, version)
	if err != nil {
		return nil, fmt.Errorf("pg.QualityRepo.ListPixelEvidenceByEvent: %w", err)
	}
	defer rows.Close()
	var out []video.PixelEvidence
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, fmt.Errorf("pg.QualityRepo.ListPixelEvidenceByEvent: scan: %w", err)
		}
		var item video.PixelEvidence
		if err := json.Unmarshal(body, &item); err != nil {
			return nil, fmt.Errorf("pg.QualityRepo.ListPixelEvidenceByEvent: decode: %w", err)
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// PutPixelEvidence inserts immutable evidence. A retry must reproduce the same
// body; a changed body under one version is a contract error.
func (r *QualityRepo) PutPixelEvidence(ctx context.Context, evidence video.PixelEvidence) (video.PixelEvidence, error) {
	assetID, eventID, err := qualityEvidenceIdentity(evidence)
	if err != nil {
		return video.PixelEvidence{}, err
	}
	body, err := json.Marshal(evidence)
	if err != nil {
		return video.PixelEvidence{}, fmt.Errorf("pg.QualityRepo.PutPixelEvidence: encode: %w", err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO video_asset_pixel_evidence
		(asset_id,event_id,fixture_id,version,evidence) VALUES($1,$2,$3,$4,$5)
		ON CONFLICT (asset_id,version) DO NOTHING`, assetID, eventID, evidence.FixtureID, evidence.Version, body); err != nil {
		return video.PixelEvidence{}, fmt.Errorf("pg.QualityRepo.PutPixelEvidence: insert: %w", err)
	}
	stored, err := r.GetPixelEvidence(ctx, assetID, evidence.Version)
	if err != nil {
		return stored, err
	}
	if !reflect.DeepEqual(stored, evidence) {
		return stored, fmt.Errorf("pg.QualityRepo.PutPixelEvidence: immutable evidence mismatch")
	}
	return stored, nil
}

// PutQualityShadow preserves the first plan evaluated for one trigger and
// policy. A retry returns that receipt even if later event state now differs.
func (r *QualityRepo) PutQualityShadow(ctx context.Context, record video.QualityShadowRecord) (video.QualityShadowRecord, error) {
	if record.ID == uuid.Nil || record.TriggerAssetID == uuid.Nil || record.EventID == uuid.Nil || record.FixtureID <= 0 ||
		record.EvidenceVersion == "" || record.PolicyVersion == "" || len(record.SnapshotHash) != 64 ||
		record.Plan.Version != record.PolicyVersion || record.Plan.EvidenceVersion != record.EvidenceVersion ||
		record.Plan.EventID != record.EventID || record.Plan.FixtureID != record.FixtureID || record.Plan.SnapshotHash != record.SnapshotHash {
		return video.QualityShadowRecord{}, fmt.Errorf("pg.QualityRepo.PutQualityShadow: incomplete receipt")
	}
	if record.EvaluatedAt.IsZero() {
		record.EvaluatedAt = time.Now().UTC()
	} else {
		record.EvaluatedAt = record.EvaluatedAt.UTC()
	}
	body, err := json.Marshal(record.Plan)
	if err != nil {
		return video.QualityShadowRecord{}, fmt.Errorf("pg.QualityRepo.PutQualityShadow: encode: %w", err)
	}
	if _, err := r.pool.Exec(ctx, `INSERT INTO video_quality_shadow_plans
		(id,trigger_asset_id,event_id,fixture_id,evidence_version,policy_version,snapshot_hash,result,evaluated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (trigger_asset_id,evidence_version,policy_version) DO NOTHING`,
		record.ID, record.TriggerAssetID, record.EventID, record.FixtureID, record.EvidenceVersion,
		record.PolicyVersion, record.SnapshotHash, body, record.EvaluatedAt); err != nil {
		return video.QualityShadowRecord{}, fmt.Errorf("pg.QualityRepo.PutQualityShadow: insert: %w", err)
	}
	var out video.QualityShadowRecord
	var result []byte
	if err := r.pool.QueryRow(ctx, `SELECT id,trigger_asset_id,event_id,fixture_id,evidence_version,
		policy_version,snapshot_hash,result,evaluated_at FROM video_quality_shadow_plans
		WHERE trigger_asset_id=$1 AND evidence_version=$2 AND policy_version=$3`,
		record.TriggerAssetID, record.EvidenceVersion, record.PolicyVersion).Scan(
		&out.ID, &out.TriggerAssetID, &out.EventID, &out.FixtureID, &out.EvidenceVersion,
		&out.PolicyVersion, &out.SnapshotHash, &result, &out.EvaluatedAt,
	); err != nil {
		return out, fmt.Errorf("pg.QualityRepo.PutQualityShadow: read: %w", err)
	}
	if err := json.Unmarshal(result, &out.Plan); err != nil {
		return out, fmt.Errorf("pg.QualityRepo.PutQualityShadow: decode: %w", err)
	}
	return out, nil
}

func qualityEvidenceIdentity(evidence video.PixelEvidence) (uuid.UUID, uuid.UUID, error) {
	assetID, assetErr := uuid.Parse(evidence.AssetID)
	eventID, eventErr := uuid.Parse(evidence.EventID)
	if assetErr != nil || eventErr != nil || assetID == uuid.Nil || eventID == uuid.Nil || evidence.FixtureID <= 0 ||
		evidence.Version != video.PixelEvidenceVersion || evidence.DecodedFrames < 2 || evidence.ReportedFPS <= 0 ||
		evidence.WindowCounts == nil || evidence.Windows == nil || evidence.ActivePicture.Status == "" {
		return uuid.Nil, uuid.Nil, fmt.Errorf("pg.QualityRepo.PutPixelEvidence: invalid evidence")
	}
	return assetID, eventID, nil
}

var _ video.QualityRepo = (*QualityRepo)(nil)
