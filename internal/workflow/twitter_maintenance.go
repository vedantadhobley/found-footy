// Twitter maintenance checks the session without requiring a search on quiet days.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	twittermaintenance "github.com/vedantadhobley/found-footy/internal/activity/twittermaintenance"
)

const (
	sessionOnlyMaintenanceChangeID = "ff-109-session-only-maintenance-v1"
	defaultTwitterCanaryQuery      = "football goal filter:videos"
	defaultTwitterCanaryMaxAge     = 1440
	defaultTwitterCanaryMinTweets  = 3
	defaultTwitterCanaryMinVideos  = 3
)

// TwitterMaintenanceWorkflowInput leaves Query empty for scheduled verification.
// Only a caller supplying a query also requests the search health check.
type TwitterMaintenanceWorkflowInput struct {
	Query         string
	MaxAgeMinutes int
	MinTweets     int
	MinVideos     int
}

// TwitterMaintenanceWorkflow executes one non-retrying maintenance probe. A
// failure remains visible until the next scheduled run rather than becoming a
// burst of repeated X traffic.
func TwitterMaintenanceWorkflow(
	ctx workflow.Context,
	in TwitterMaintenanceWorkflowInput,
) (twittermaintenance.RunTwitterMaintenanceOutput, error) {
	// Older scheduled runs recorded the default search in their activity input.
	version := workflow.GetVersion(ctx, sessionOnlyMaintenanceChangeID, workflow.DefaultVersion, 1)
	if version == workflow.DefaultVersion && in.Query == "" {
		in.Query = defaultTwitterCanaryQuery
	}
	if in.Query != "" {
		if in.MaxAgeMinutes == 0 {
			in.MaxAgeMinutes = defaultTwitterCanaryMaxAge
		}
		if in.MinTweets == 0 {
			in.MinTweets = defaultTwitterCanaryMinTweets
		}
		if in.MinVideos == 0 {
			in.MinVideos = defaultTwitterCanaryMinVideos
		}
	}

	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 3 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumAttempts: 1},
	})
	var out twittermaintenance.RunTwitterMaintenanceOutput
	err := workflow.ExecuteActivity(ctx, "RunTwitterMaintenance", twittermaintenance.RunTwitterMaintenanceInput{
		Query:         in.Query,
		MaxAgeMinutes: in.MaxAgeMinutes,
		MinTweets:     in.MinTweets,
		MinVideos:     in.MinVideos,
	}).Get(ctx, &out)
	if err != nil {
		return out, fmt.Errorf("TwitterMaintenanceWorkflow: %w", err)
	}
	message := "Twitter maintenance passed"
	if out.Skipped {
		message = "Twitter maintenance skipped"
	} else if out.StopReason == "session_verified" {
		message = "Twitter session verified; search not tested"
	}
	workflow.GetLogger(ctx).Info(message,
		"skipped", out.Skipped,
		"result_state", out.ResultState,
		"stop_reason", out.StopReason,
		"initial_articles", out.InitialArticles,
		"tweets_parsed", out.TweetsParsed,
		"video_tweets", out.VideoTweets,
		"videos_found", out.VideosFound,
		"timeline_seen", out.Evidence.TimelineSeen,
		"timeline_status", out.Evidence.TimelineStatus,
	)
	return out, nil
}
