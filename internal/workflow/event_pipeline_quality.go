// Post-placement quality evidence runs concurrently without delaying clip publication.
package workflow

import (
	"github.com/google/uuid"
	"go.temporal.io/sdk/workflow"

	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// scheduleQualityShadow starts only after durable placement and event.update.
// The selector tracks it separately from candidate ownership: failure is a
// diagnostic gap, not a reason to roll back or fail an accepted clip.
func (p *pipeline) scheduleQualityShadow(c clip) {
	if !p.qualityShadow || p.canceled() || c.md5 == "" {
		return
	}
	assetID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(p.in.EventID.String()+":"+c.md5))
	startedAt := workflow.Now(p.ctx)
	p.qualityInFlight++
	future := workflow.ExecuteActivity(p.qualityCtx,
		(*videoactivity.QualityActivities).MeasureQualityShadow,
		videoactivity.MeasureQualityShadowInput{AssetID: assetID, EventID: p.in.EventID, FixtureID: p.in.FixtureID},
	)
	p.selector.AddFuture(future, func(f workflow.Future) {
		defer func() { p.qualityInFlight-- }()
		var out videoactivity.MeasureQualityShadowOutput
		if err := f.Get(p.qualityCtx, &out); err != nil {
			emitWorkflowMeasurement(p.log, vocabulary.ActionVideoQualityMeasured,
				"video quality shadow measured",
				"asset_id", assetID.String(), "event_id", p.in.EventID.String(),
				"fixture_id", p.in.FixtureID, "outcome", "failed", "err", err,
				"duration_ms", elapsedMilliseconds(startedAt, workflow.Now(p.ctx)))
			return
		}
		emitWorkflowMeasurement(p.log, vocabulary.ActionVideoQualityMeasured,
			"video quality shadow measured",
			"asset_id", assetID.String(),
			"event_id", p.in.EventID.String(),
			"fixture_id", p.in.FixtureID,
			"outcome", "passed",
			"measured", out.Measured,
			"evidence_reused", out.EvidenceReused,
			"skipped", out.Skipped,
			"plan_id", out.PlanID.String(),
			"anchored_changed", out.AnchoredChanged,
			"anchors", out.Anchors,
			"proposed", out.Proposed,
			"graph_proposed", out.GraphProposed,
			"graph_visible", out.GraphVisible,
			"graph_changed", out.GraphChanged,
			"graph_support_complete", out.GraphSupportComplete,
			"graph_skipped", out.GraphSkipped,
			"missing_evidence", out.MissingEvidence,
			"duration_ms", elapsedMilliseconds(startedAt, workflow.Now(p.ctx)))
	})
}
