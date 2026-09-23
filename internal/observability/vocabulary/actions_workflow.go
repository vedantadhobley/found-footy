// Workflow timing Action enum values + init-time registration.
package vocabulary

const (
	ActionEventLifecycleMeasured Action = "event_lifecycle_measured"
	ActionEventSearchMeasured    Action = "event_search_measured"
	ActionEventCandidateMeasured Action = "event_candidate_measured"
	ActionEventPublishMeasured   Action = "event_publish_measured"
	ActionVideoQualityMeasured   Action = "video_quality_shadow_measured"
)

func init() {
	registerActions(
		ActionEventLifecycleMeasured,
		ActionEventSearchMeasured,
		ActionEventCandidateMeasured,
		ActionEventPublishMeasured,
		ActionVideoQualityMeasured,
	)
}
