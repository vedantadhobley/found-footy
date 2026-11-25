//go:build live

// Opt-in acceptance joins real media, Control inference and disposable observation storage without production writes.
package pg_test

import (
	"context"
	"crypto/md5" //nolint:gosec // Mirrors the existing raw-file identity, not authentication.
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/testsuite"

	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	visionactivity "github.com/vedantadhobley/found-footy/internal/activity/vision"
	"github.com/vedantadhobley/found-footy/internal/config"
	vision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// acceptanceMedia refuses object writes and resolves exactly one local, read-only retained clip.
type acceptanceMedia struct{ path string }

// Download exposes no Garage or remote resolver, so a mistaken key cannot touch production media.
func (s acceptanceMedia) Download(_ context.Context, key string) (io.ReadCloser, int64, error) {
	if key != "acceptance/clip.mp4" {
		return nil, 0, fmt.Errorf("unexpected isolated staging key")
	}
	file, err := os.Open(s.path)
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

// Upload makes accidental publication fail even though the hash activity shares a read/write interface.
func (s acceptanceMedia) Upload(context.Context, string, io.Reader, int64, string) error {
	return fmt.Errorf("isolated acceptance forbids object writes")
}

// acceptanceModel bounds the entire probe to one actual inference, including accidental retry paths.
type acceptanceModel struct {
	client *llm.Client
	calls  int
}

// Chat counts before dispatch and never retries for a preferable model answer.
func (m *acceptanceModel) Chat(ctx context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	if m.calls != 0 {
		return nil, fmt.Errorf("isolated acceptance inference allowance exhausted")
	}
	m.calls++
	return m.client.Chat(ctx, request)
}

// TestLiveVisionObservationReuse exercises the exact-media boundary with one real call and three independent evaluations.
// Its revision labels only this disposable experiment; it is not an owner-approved production contract.
func TestLiveVisionObservationReuse(t *testing.T) {
	if os.Getenv("FF_VISION_REUSE_LIVE") != "1" {
		t.Skip("requires explicit isolated live acceptance opt-in")
	}
	path, endpoint := os.Getenv("FF_VISION_REUSE_CLIP"), os.Getenv("FF_VISION_REUSE_ENDPOINT")
	require.NotEmpty(t, path)
	require.NotEmpty(t, endpoint)
	ctx, pool, fixtures := setupRepo(t)
	reg, log := metrics.New(), &logging.TestEmitter{}
	processor, err := ffmpeg.NewClient(config.FFmpegConfig{MaxProcesses: 1, ThreadsPerProc: 2,
		FrameQuality: 3, Timeout: 30 * time.Second, DenseTimeout: 100 * time.Second}, ffmpeg.RegisterMetrics(reg, log))
	require.NoError(t, err)
	meta, err := processor.ProbeMetadata(ctx, path)
	require.NoError(t, err)
	fingerprint, err := processor.MediaFingerprint(ctx, path)
	require.NoError(t, err)
	file, err := os.Open(path)
	require.NoError(t, err)
	digest := md5.New() //nolint:gosec // Existing storage identity is deliberately MD5-based.
	size, err := io.Copy(digest, file)
	require.NoError(t, file.Close())
	require.NoError(t, err)
	media, scratch := acceptanceMedia{path: path}, t.TempDir()
	var suite testsuite.WorkflowTestSuite
	hashEnv := suite.NewTestActivityEnvironment()
	hashEnv.SetTestTimeout(110 * time.Second)
	hashActivities := &videoactivity.Activities{FFmpeg: processor, S3: media,
		ScratchDir: scratch, FrameIntervalSecs: 0.1, MinHashFrames: 30}
	hashEnv.RegisterActivity(hashActivities.HashVideo)
	value, err := hashEnv.ExecuteActivity(hashActivities.HashVideo, videoactivity.HashVideoInput{StagingKey: "acceptance/clip.mp4"})
	require.NoError(t, err)
	var hashes videoactivity.HashVideoOutput
	require.NoError(t, value.Get(&hashes))
	require.Equal(t, videoactivity.OutcomePassed, hashes.Outcome)
	llmCfg := config.LLMConfig{Endpoint: endpoint, APIVersionPath: "/v1", APIKey: "not-required",
		ChatModel: "gemma-4-12b", ChatConcurrencyCap: 1, ConnectTimeout: 10 * time.Second, RequestTimeout: time.Minute}
	client, err := llm.NewClient(ctx, llmCfg, llm.RegisterMetrics(reg, log))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	reuseCfg := config.VisionReuseConfig{Enabled: true, ModelRevision: "isolated-acceptance-20261125"}
	visionCfg := config.VisionConfig{FrameQuality: 3, ToleranceMinutes: 1}
	policy, err := visionactivity.NewObservationPolicy(reuseCfg, visionCfg, llmCfg, client.ChatModel())
	require.NoError(t, err)
	model := &acceptanceModel{client: client}
	activities := &visionactivity.Activities{FFmpeg: processor, S3: media, LLM: model,
		ScratchDir: scratch, Cfg: visionCfg, Observations: pool,
		ObservationRuntime: visionactivity.CurrentObservationRuntime(reuseCfg, llmCfg, client.ChatModel())}
	const fixtureID int64 = 9525
	require.NoError(t, fixtures.Insert(ctx, makeStaging(fixtureID, time.Now())))
	first := observationTestInput(t, ctx, pool, fixtureID, *policy)
	other := observationTestInput(t, ctx, pool, fixtureID, *policy)
	_, err = pool.Exec(ctx, `UPDATE events SET minute=45,extra=2 WHERE id=$1`, first.Evidence.EventID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE events SET minute=70,extra=NULL WHERE id=$1`, other.Evidence.EventID)
	require.NoError(t, err)
	clip := vision.ObservationClip{MD5: hex.EncodeToString(digest.Sum(nil)), MediaFingerprint: fingerprint,
		StagingKey: "acceptance/clip.mp4", HashVersion: string(hashes.HashVersion), FrameHashes: hashes.FrameHashes,
		Width: meta.Width, Height: meta.Height, DurationMS: int(meta.DurationSecs * 1000), SizeBytes: size}
	t.Logf("raw_md5=%s media_fingerprint=%s duration_ms=%d frame_hashes=%d", clip.MD5, fingerprint, clip.DurationMS, len(clip.FrameHashes))
	input := visionactivity.ObserveClipInput{WorkflowID: first.WorkflowID, Policy: *policy, Clip: clip,
		Evidence: first.Evidence, Validate: visionactivity.ValidateClipInput{EventID: first.Evidence.EventID,
			FixtureID: fixtureID, StagingKey: clip.StagingKey, MD5: clip.MD5,
			APIElapsed: 45, APIExtra: 2, CaptureEvidence: true}}
	var originalObservation string
	for i := 0; i < 3; i++ {
		if i == 1 {
			input.Evidence.TweetURL = "https://x.com/i/status/1111111111111111112"
		}
		if i == 2 {
			input.Evidence, input.WorkflowID = other.Evidence, other.WorkflowID
			input.Validate.EventID, input.Validate.APIElapsed, input.Validate.APIExtra = other.Evidence.EventID, 70, 0
		}
		env := suite.NewTestActivityEnvironment()
		env.SetTestTimeout(90 * time.Second)
		env.RegisterActivity(activities.ObserveClip)
		started := time.Now()
		value, err := env.ExecuteActivity(activities.ObserveClip, input)
		require.NoError(t, err)
		var out visionactivity.ObserveClipOutput
		require.NoError(t, value.Get(&out))
		require.NotNil(t, out.Validation, "a model failure/wait is not a successful observation")
		if i < 2 {
			require.Equal(t, "verified", out.Validation.Outcome)
			require.NoError(t, out.Validation.Evidence.Validate())
		} else {
			require.Equal(t, "rejected", out.Validation.Outcome)
			require.Nil(t, out.Validation.Evidence)
		}
		require.Equal(t, i > 0, out.Validation.Observation.Reused)
		if i == 0 {
			originalObservation = out.Validation.Observation.Observation.ID.String()
		} else {
			require.Equal(t, originalObservation, out.Validation.Observation.Observation.ID.String())
			require.Nil(t, out.Validation.ModelResponse)
		}
		require.Equal(t, 1, model.calls)
		frames, err := json.Marshal(out.Validation.Frames)
		require.NoError(t, err)
		t.Logf("evaluation=%d outcome=%s reused=%t elapsed_ms=%d observation_id=%s request_id=%s frames=%s",
			i+1, out.Validation.Outcome, out.Validation.Observation.Reused, time.Since(started).Milliseconds(),
			out.Validation.Observation.Observation.ID, out.Validation.Observation.Observation.RequestID, frames)
	}
	var observations, attempts, candidates, assets int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*),COALESCE(sum(attempts),0) FROM vision_observations`).Scan(&observations, &attempts))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE vision_observation_id IS NOT NULL`).Scan(&candidates))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM video_assets`).Scan(&assets))
	require.Equal(t, 1, observations)
	require.Equal(t, 1, attempts)
	require.Equal(t, 3, candidates)
	require.Zero(t, assets, "this is OCR acceptance, not publication")
}
