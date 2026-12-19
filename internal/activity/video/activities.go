// activities.go — per-candidate download, staging, metadata, and hashing activities:
//
//	DownloadAndStage — external Twitter fetch (once) → pre-download filter →
//	  download to worker-local scratch (md5 inline) → probe → hard-filter →
//	  stage the raw bytes to Garage. Returns md5 + staging pointer + metadata.
//	HashVideo — internal Garage fetch → dense frame extract → dHash each.
//
// Split at the staging boundary so a HashVideo retry re-fetches from Garage
// (cheap, internal) rather than re-hitting Twitter. Terminal-but-normal
// results (reject / geo / deleted) are OUTCOMES (nil error); transients
// (rate-limit / timeout / blip) are errors the workflow's RetryPolicy bounds
// — matching the codebase's "plain errors + RetryPolicy" convention (no
// NonRetryableApplicationError needed).
package video

import (
	"context"
	"crypto/md5" //nolint:gosec // MD5 is a content fingerprint, never a security primitive.
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/google/uuid"
	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/infra/syndication"
)

// --- dep interfaces (interface-shaped so tests inject fakes) ---

type syndicationClient interface {
	ResolveVideo(ctx context.Context, tweetURL string) (*syndication.ResolvedVideo, error)
	Download(ctx context.Context, variantURL string, w io.Writer) (int64, error)
}

// espnMediaClient re-resolves native identity and policy before delivering bytes.
type espnMediaClient interface {
	ResolveMedia(context.Context, football.MatchID, string, football.PlayID) (espn.MediaClip, error)
	DownloadMedia(context.Context, espn.MediaClip, io.Writer) (int64, error)
}

type ffmpegClient interface {
	ProbeMetadata(ctx context.Context, path string) (*ffmpeg.VideoMetadata, error)
	MediaFingerprint(ctx context.Context, path string) (string, error)
	ExtractDenseFrames(ctx context.Context, path string, intervalSecs float64, workingWidth int, onFrame func(ffmpeg.Frame) error) error
}

type s3Client interface {
	Upload(ctx context.Context, key string, body io.Reader, size int64, contentType string) error
	Download(ctx context.Context, key string) (io.ReadCloser, int64, error)
}

// Activities bundles the per-candidate video activities and dependencies.
type Activities struct {
	Syndication syndicationClient
	ESPN        espnMediaClient
	FFmpeg      ffmpegClient
	S3          s3Client

	ScratchDir        string
	StagingPrefix     string
	Thresholds        dvideo.FilterThresholds
	FrameIntervalSecs float64
	MinHashFrames     int
}

// ThresholdsFromConfig maps env-driven config onto the domain type, so the
// worker can populate Activities.Thresholds without importing the domain.
func ThresholdsFromConfig(c config.HardFilterConfig) dvideo.FilterThresholds {
	return dvideo.FilterThresholds{
		MinDurationSecs: c.MinDurationSecs,
		MaxDurationSecs: c.MaxDurationSecs,
		MinAspectRatio:  c.MinAspectRatio,
		MaxAspectRatio:  c.MaxAspectRatio,
		MinShortEdge:    c.MinShortEdge,
		MinFrameRate:    c.MinFrameRate,
	}
}

// DownloadAndStage fetches + fingerprints one candidate. It only returns an
// error on a transient failure the workflow should retry; every definitive
// verdict (passed / rejected) comes back as a nil-error Outcome.
func (a *Activities) DownloadAndStage(ctx context.Context, in DownloadAndStageInput) (DownloadAndStageOutput, error) {
	var out DownloadAndStageOutput
	// Covers the CDN fetch (up to ~100MB) + probe + upload — any can exceed the
	// 30s HeartbeatTimeout (#184).
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()

	rv, err := a.resolveCandidate(ctx, in)
	if err != nil {
		if reason, terminal := classifyMediaSource(err); terminal {
			return rejected(reason), nil
		}
		return out, downloadFailure(DownloadFailureResolve, classifyTransient(err), err)
	}

	// Pre-download filter — reject portrait / compilation with 0 bytes fetched.
	if reason, ok := dvideo.PreFilter(rv.width, rv.height, float64(rv.durationMS)/1000, a.Thresholds); !ok {
		return rejected(reason), nil
	}

	dir, err := a.candidateScratchDir(in, rv)
	if err != nil {
		return out, downloadFailure(DownloadFailureScratch, DownloadFailureFilesystem, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	srcPath := filepath.Join(dir, "source.mp4")

	md5hex, size, failureClass, derr := a.downloadTo(ctx, rv.download, srcPath)
	if derr != nil {
		if reason, terminal := classifyMediaSource(derr); terminal {
			return rejected(reason), nil
		}
		return out, downloadFailure(DownloadFailureCDNDownload, failureClass, derr)
	}
	out.MD5, out.SizeBytes = md5hex, size

	meta, err := a.FFmpeg.ProbeMetadata(ctx, srcPath)
	if err != nil {
		if errors.Is(err, ffmpeg.ErrInputCorrupted) {
			return rejectedMeta(out, "corrupt"), nil
		}
		return out, downloadFailure(DownloadFailureProbe, classifyProbe(err), err)
	}
	out.Width, out.Height = meta.Width, meta.Height
	out.DurationMS = int(meta.DurationSecs * 1000)
	out.Bitrate, out.FrameRate = meta.Bitrate, meta.FrameRate

	if reason, ok := dvideo.HardFilter(meta.Width, meta.Height, meta.DurationSecs, meta.FrameRate, a.Thresholds); !ok {
		return rejectedMeta(out, reason), nil
	}
	if in.ComputeMediaFingerprint {
		// Incomplete/unsupported probe evidence does not reject a playable
		// clip. Empty identity safely retains the old raw-MD5 path.
		fingerprint, err := a.FFmpeg.MediaFingerprint(ctx, srcPath)
		if err == nil {
			out.MediaFingerprint = fingerprint
		}
	}

	key := a.stagingKey(in.FixtureID, in.EventID, rv.storageID)
	if err := a.uploadFile(ctx, srcPath, key, size); err != nil {
		return out, downloadFailure(DownloadFailureStagingUpload, DownloadFailureStorage, err)
	}
	out.Outcome, out.StagingKey = OutcomePassed, key
	return out, nil
}

// HashVideo fetches staged bytes from Garage, dense-extracts, and dHashes
// each frame. Retries re-fetch from Garage (internal) — never Twitter.
func (a *Activities) HashVideo(ctx context.Context, in HashVideoInput) (HashVideoOutput, error) {
	out := HashVideoOutput{
		HashVersion: dvideo.CurrentFrameHashVersion(a.FrameIntervalSecs),
	}
	// Covers the pre-decode Garage fetch + ffmpeg-semaphore wait + the extract;
	// the old frame-only heartbeat missed the pre-decode waits (#184 audit
	// P1-3). ffmpeg DenseTimeout + StartToClose remain the real bounds.
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	if err := os.MkdirAll(a.ScratchDir, 0o755); err != nil {
		return out, fmt.Errorf("video.HashVideo: scratch: %w", err)
	}
	dir, err := os.MkdirTemp(a.ScratchDir, "hash-*")
	if err != nil {
		return out, fmt.Errorf("video.HashVideo: tmp: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	vidPath := filepath.Join(dir, "video.mp4")
	if err := a.fetchStaged(ctx, in.StagingKey, vidPath); err != nil {
		return out, fmt.Errorf("video.HashVideo: fetch %s: %w", in.StagingKey, err)
	}

	// Stream frames: hash each bounded grayscale PNG to an 8-byte dHash the
	// moment it is parsed off ffmpeg's stdout, so peak memory is one frame.
	hashes := make([]uint64, 0, 256)
	err = a.FFmpeg.ExtractDenseFrames(ctx, vidPath, a.FrameIntervalSecs, dvideo.FrameHashWorkingWidth, func(fr ffmpeg.Frame) error {
		h, herr := dvideo.DHashPNG(fr.Data)
		if herr != nil {
			return nil // skip one unreadable frame rather than fail the clip
		}
		hashes = append(hashes, h)
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("video.HashVideo: extract: %w", err)
	}
	out.FrameHashes = hashes
	minFrames := a.MinHashFrames
	if minFrames <= 0 {
		minFrames = 1
	}
	if len(hashes) < minFrames {
		out.Outcome = OutcomeRejected
		out.RejectReason = RejectInsufficientHashFrames
		return out, nil
	}
	out.Outcome = OutcomePassed
	return out, nil
}

// --- internal helpers ---

// downloadTo streams the variant into dstPath, computing md5 inline.
func (a *Activities) downloadTo(
	ctx context.Context,
	download func(context.Context, io.Writer) (int64, error),
	dstPath string,
) (md5hex string, size int64, failureClass DownloadFailureClass, err error) {
	f, err := os.Create(dstPath)
	if err != nil {
		return "", 0, DownloadFailureFilesystem, err
	}
	h := md5.New() //nolint:gosec // Existing storage identity is intentionally MD5-based.
	n, derr := download(ctx, io.MultiWriter(f, h))
	cerr := f.Close()
	if derr != nil {
		return "", 0, classifyTransient(derr), derr
	}
	if cerr != nil {
		return "", 0, DownloadFailureFilesystem, cerr
	}
	return hex.EncodeToString(h.Sum(nil)), n, "", nil
}

func (a *Activities) uploadFile(ctx context.Context, srcPath, key string, size int64) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return a.S3.Upload(ctx, key, f, size, "video/mp4")
}

func (a *Activities) fetchStaged(ctx context.Context, key, dstPath string) error {
	rc, _, err := a.S3.Download(ctx, key)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rc); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// stagingKey mirrors the local scratch layout: <prefix>/<fixture>/<event>/<tweet>.mp4.
func (a *Activities) stagingKey(fixtureID int64, eventID uuid.UUID, tweetID string) string {
	return path.Join(a.StagingPrefix, fmt.Sprint(fixtureID), eventID.String(), tweetID+".mp4")
}

func rejected(reason string) DownloadAndStageOutput {
	return DownloadAndStageOutput{Outcome: OutcomeRejected, RejectReason: reason}
}

// rejectedMeta keeps the probed metadata already set on out (for the
// candidate record) while marking the terminal reject.
func rejectedMeta(out DownloadAndStageOutput, reason string) DownloadAndStageOutput {
	out.Outcome, out.RejectReason = OutcomeRejected, reason
	return out
}

// classifySyndication maps a syndication error to a terminal reject reason,
// or terminal=false for transient errors the workflow should retry.
func classifySyndication(err error) (reason string, terminal bool) {
	switch {
	case errors.Is(err, syndication.ErrMalformedTweetURL):
		return "malformed_url", true
	case errors.Is(err, syndication.ErrTruncatedSnowflake):
		return "truncated_snowflake", true
	case errors.Is(err, syndication.ErrVideoNotAvailable):
		return "not_available", true
	case errors.Is(err, syndication.ErrMetadataForbidden):
		return "metadata_forbidden", true
	case errors.Is(err, syndication.ErrCDNGeoRestricted):
		return RejectCDNGeoRestricted, true
	case errors.Is(err, syndication.ErrNoVideoVariants):
		return "no_video_variant", true
	case errors.Is(err, syndication.ErrCDNForbidden),
		errors.Is(err, syndication.ErrRateLimited),
		errors.Is(err, syndication.ErrCDNTimeout):
		return "", false
	default: // unexpected infrastructure failures remain transient
		return "", false
	}
}

// classifyTransient maps adapter errors onto the bounded durable class. The
// caller supplies the stage, so the same timeout or transport class remains
// actionable without encoding adapter error strings into Postgres.
func classifyTransient(err error) DownloadFailureClass {
	if class, ok := classifyMediaTransient(err); ok {
		return class
	}
	switch {
	case errors.Is(err, syndication.ErrCDNForbidden):
		return DownloadFailureForbidden
	case errors.Is(err, syndication.ErrRateLimited):
		return DownloadFailureRateLimited
	case errors.Is(err, syndication.ErrCDNTimeout):
		return DownloadFailureTimeout
	case errors.Is(err, syndication.ErrTransport):
		return DownloadFailureTransport
	case errors.Is(err, syndication.ErrInvalidResponse):
		return DownloadFailureInvalidResponse
	case errors.Is(err, syndication.ErrCDNStream):
		return DownloadFailureStream
	default:
		return DownloadFailureUnknown
	}
}

// classifyProbe retains ffmpeg's existing typed taxonomy without changing its
// current activity retry policy. FF-060 is diagnostic, not a retry-policy
// change.
func classifyProbe(err error) DownloadFailureClass {
	switch {
	case errors.Is(err, ffmpeg.ErrExtractionTimeout):
		return DownloadFailureTimeout
	case errors.Is(err, ffmpeg.ErrBinaryNotFound):
		return DownloadFailureBinaryMissing
	case errors.Is(err, ffmpeg.ErrInputNotFound):
		return DownloadFailureInputMissing
	case errors.Is(err, ffmpeg.ErrOutputWriteFailed):
		return DownloadFailureFilesystem
	case errors.Is(err, ffmpeg.ErrConcurrencyExhausted):
		return DownloadFailureConcurrency
	case errors.Is(err, ffmpeg.ErrProbeFailed):
		return DownloadFailureProbeFailed
	default:
		return DownloadFailureUnknown
	}
}

// downloadFailure carries a bounded class through Temporal's retry chain.
// Cause remains in Temporal history and logs; only Detail is later persisted.
func downloadFailure(stage DownloadFailureStage, class DownloadFailureClass, cause error) error {
	detail := DownloadFailureDetail{Stage: stage, Class: class}
	return temporal.NewApplicationErrorWithOptions(
		"video download stage failed",
		DownloadFailureErrorType,
		temporal.ApplicationErrorOptions{Cause: cause, Details: []any{detail}},
	)
}
