// PostgreSQL regressions for deferred Firefox sightings and search-end ownership.
package pg_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

const browserFile = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4?tag=12"

// browserSighting uses the same canonical fallback as the Firefox producer.
func browserSighting(owner discovery.BrowserOwner, id string) discovery.CandidateEvidence {
	return discovery.CandidateEvidence{
		EventID: owner.EventID, FixtureID: 919022, SearchAttempt: 1, Query: "offline",
		TweetURL: "https://x.com/example/status/" + id, TweetText: "original",
		VideoPageURL: discovery.TwitterTweetURL(id), DurationSeconds: 8, BrowserWorkflowID: owner.WorkflowID,
	}
}

// TestBrowserSightingUpgrade preserves the first observation across activity
// retries and makes the file durable before it can enter the download queue.
func TestBrowserSightingUpgrade(t *testing.T) {
	ctx, pool, _, owner := setupPendingBrowser(t)
	acts := &discoveryactivity.Activities{Pool: pool}
	recoverInput := discoveryactivity.LoadEventRecoveryStateInput{
		EventID: owner.EventID, WorkflowType: "discovery", WorkflowID: owner.WorkflowID,
	}
	first := browserSighting(owner, "1790000000000000001")
	file := first
	file.VideoPageURL, file.DurationSeconds = browserFile, 12.5
	_, err := acts.StoreCandidate(ctx, file)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict, "an upgrade cannot create a candidate")
	for _, wantInserted := range []bool{true, false} {
		out, err := acts.StoreCandidate(ctx, first)
		require.NoError(t, err)
		require.Equal(t, wantInserted, out.Inserted)
	}
	before, err := acts.LoadEventRecoveryState(ctx, recoverInput)
	require.NoError(t, err)
	require.Len(t, before.Candidates, 1)
	require.True(t, before.Candidates[0].Pending)
	require.Equal(t, owner.WorkflowID, before.Candidates[0].BrowserWorkflowID)
	require.Empty(t, before.Candidates[0].Evidence.BrowserWorkflowID)

	wrong := file
	wrong.BrowserWorkflowID += "-foreign"
	_, err = acts.StoreCandidate(ctx, wrong)
	require.Error(t, err)
	wrong = file
	wrong.VideoPageURL += "&signature=private"
	_, err = acts.StoreCandidate(ctx, wrong)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	for _, observation := range []discovery.CandidateEvidence{file, file, first} {
		out, err := acts.StoreCandidate(ctx, observation)
		require.NoError(t, err)
		require.False(t, out.Inserted)
	}
	wrong = file
	wrong.DurationSeconds++
	_, err = acts.StoreCandidate(ctx, wrong)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	wrong = file
	wrong.VideoPageURL += "3"
	_, err = acts.StoreCandidate(ctx, wrong)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	require.NoError(t, pool.EndBrowserSearch(ctx, owner, 0, 0))
	after, err := acts.LoadEventRecoveryState(ctx, recoverInput)
	require.NoError(t, err)
	require.Len(t, after.Candidates, 1)
	require.True(t, after.Candidates[0].Pending)
	require.Empty(t, after.Candidates[0].BrowserWorkflowID)
	file.BrowserWorkflowID = ""
	require.Equal(t, file, after.Candidates[0].Evidence)
}

// TestBrowserSightingClose only rejects this operation's waiting permalinks.
func TestBrowserSightingClose(t *testing.T) {
	ctx, pool, _, owner := setupPendingBrowser(t)
	store := pg.NewCandidateRepo(pool)
	wait := browserSighting(owner, "1790000000000000001")
	legacy := browserSighting(owner, "1790000000000000002")
	legacy.BrowserWorkflowID = ""
	for _, candidate := range []discovery.CandidateEvidence{wait, legacy} {
		inserted, err := store.Observe(ctx, candidate)
		require.NoError(t, err)
		require.True(t, inserted)
	}
	legacy.BrowserWorkflowID = owner.WorkflowID
	_, err := store.Observe(ctx, legacy)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict, "cannot adopt an existing unmarked observation")
	legacy.VideoPageURL = browserFile
	_, err = store.Observe(ctx, legacy)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	require.ErrorIs(t, pool.EndBrowserSearch(ctx, owner, 1, 0), pg.ErrTwitterRouteConflict)
	var previous time.Time
	for range 2 {
		require.NoError(t, pool.EndBrowserSearch(ctx, owner, 0, 0))
		var at time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_at FROM event_search_candidates
			WHERE event_id=$1 AND tweet_url=$2 AND outcome_class='rejected'
			  AND reject_reason='no_public_mp4' AND outcome_detail IS NULL`, owner.EventID, wait.TweetURL).Scan(&at))
		if !previous.IsZero() {
			require.Equal(t, previous, at)
		}
		previous = at
	}
	var pending string
	require.NoError(t, pool.QueryRow(ctx, `SELECT tweet_url FROM event_search_candidates
		WHERE event_id=$1 AND outcome_class='pending'`, owner.EventID).Scan(&pending))
	require.Equal(t, legacy.TweetURL, pending)
	wait.VideoPageURL = browserFile
	_, err = store.Observe(ctx, wait)
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	_, err = store.Observe(ctx, browserSighting(owner, "1790000000000000003"))
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
}

// TestBrowserSightingVAR keeps removal authoritative even if a match arrives late.
func TestBrowserSightingVAR(t *testing.T) {
	ctx, pool, events, owner := setupPendingBrowser(t)
	store := pg.NewCandidateRepo(pool)
	wait := browserSighting(owner, "1790000000000000001")
	wait.BrowserMedia = &discovery.BrowserMedia{Decision: "placeholder"}
	_, err := store.Observe(ctx, wait)
	require.NoError(t, err)
	for _, vote := range []string{"c4", "c5", "c6"} {
		_, removed, err := events.RegisterEventAbsence(ctx, owner.EventID, vote)
		require.NoError(t, err)
		require.Equal(t, vote == "c6", removed)
	}
	wait.VideoPageURL = browserFile
	_, err = store.Observe(ctx, wait)
	require.Error(t, err)
	require.Error(t, pool.EndBrowserSearch(ctx, owner, 0, 0))
	var reason, decision string
	require.NoError(t, pool.QueryRow(ctx, `SELECT reject_reason,browser_media->>'decision' FROM event_search_candidates
		WHERE event_id=$1 AND tweet_url=$2 AND outcome_class='rejected'`, owner.EventID, wait.TweetURL).Scan(&reason, &decision))
	require.Equal(t, discovery.RejectReasonEventRemoved, reason)
	require.Equal(t, "placeholder", decision)
}
