//go:build live

// Opt-in media acceptance exercises the real adapter without production state or inference.
package espn_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	dvideo "github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// TestMediaLiveWrongPlay verifies a retained same-player pair using actual
// detail metadata. It deliberately makes no CDN request and downloads no bytes.
func TestMediaLiveWrongPlay(t *testing.T) {
	if os.Getenv("ESPN_MEDIA_LIVE_NEGATIVE") != "1" {
		t.Skip("set ESPN_MEDIA_LIVE_NEGATIVE=1 for the retained Valiente identity regression")
	}
	country := os.Getenv("ESPN_MEDIA_LIVE_COUNTRY")
	if country == "" {
		t.Fatal("explicit acquisition country is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	schedule, err := espn.NewScheduleClient(nil, espn.RegisterMetrics(metrics.New(), &logging.TestEmitter{}))
	if err != nil {
		t.Fatal(err)
	}
	defer schedule.Close()
	media, err := espn.NewMediaClient(schedule, country, "desktop", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer media.Close()
	_, err = media.ResolveMedia(ctx, "401933732", "50554785", "55509729")
	var rejection *espn.MediaError
	if !errors.As(err, &rejection) || rejection.Reason != espn.MediaFailureWrongPlay {
		t.Fatalf("expected wrong-play rejection, got %v", err)
	}
	t.Log("native clip50554785/play55509650 rejected for play55509729 before CDN bytes")
}

// TestMediaLiveAcceptance requires explicit native fixtures and acquisition
// country. It lists bounded metadata and optionally downloads one exact clip.
// Use a disposable worker-runtime image for ffprobe/ffmpeg, never docker exec
// inside production. No locator, cookie, token or provider body is printed.
func TestMediaLiveAcceptance(t *testing.T) {
	matches, country := os.Getenv("ESPN_MEDIA_LIVE_MATCHES"), os.Getenv("ESPN_MEDIA_LIVE_COUNTRY")
	if matches == "" || country == "" {
		t.Skip("set explicit ESPN_MEDIA_LIVE_MATCHES and ESPN_MEDIA_LIVE_COUNTRY")
	}
	ids := strings.Split(matches, ",")
	if len(ids) > 4 {
		t.Fatal("live acceptance is limited to four pinned fixtures")
	}
	downloadMatch, downloadClip, downloadPlay := os.Getenv("ESPN_MEDIA_LIVE_DOWNLOAD_MATCH"), os.Getenv("ESPN_MEDIA_LIVE_DOWNLOAD_CLIP"), os.Getenv("ESPN_MEDIA_LIVE_DOWNLOAD_PLAY")
	if (downloadMatch == "") != (downloadClip == "") || (downloadClip == "") != (downloadPlay == "") {
		t.Fatal("supply match, clip and native play identities together or none")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	registry, logger := metrics.New(), &logging.TestEmitter{}
	schedule, err := espn.NewScheduleClient(nil, espn.RegisterMetrics(registry, logger))
	if err != nil {
		t.Fatal(err)
	}
	defer schedule.Close()
	media, err := espn.NewMediaClient(schedule, country, "desktop", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer media.Close()
	found := downloadClip == ""
	for _, id := range ids {
		clips, err := schedule.Media(ctx, football.MatchID(id))
		if err != nil {
			t.Fatalf("match=%s metadata: %v", id, err)
		}
		t.Logf("match=%s clips=%d acquisition_country=%s device=desktop", id, len(clips), country)
		for _, clip := range clips {
			t.Logf("match=%s clip=%s title=%q published=%s eligibility=%s mp4_variants=%d",
				id, clip.ID, clip.Title, clip.PublishedAt.Format(time.RFC3339), clip.Eligibility(country, "desktop", time.Now()), len(clip.Variants))
			if id != downloadMatch || clip.ID != downloadClip {
				continue
			}
			if found {
				t.Fatal("download identity repeated")
			}
			found = true
			resolved, err := media.ResolveMedia(ctx, football.MatchID(id), clip.ID, football.PlayID(downloadPlay))
			if err != nil {
				t.Fatalf("clip=%s resolve: %v", clip.ID, err)
			}
			if resolved.MatchID != football.MatchID(id) || !resolved.HasPlay(football.PlayID(downloadPlay)) {
				t.Fatal("resolved native game/play binding differs from requested identity")
			}
			t.Logf("clip=%s native_match=%s native_play=%s bound_plays=%d eligibility=%s",
				resolved.ID, resolved.MatchID, downloadPlay, len(resolved.PlayIDs), resolved.Eligibility(country, "desktop", time.Now()))
			path := filepath.Join(t.TempDir(), "clip.mp4")
			file, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			size, downloadErr := media.DownloadMedia(ctx, resolved, file)
			closeErr := file.Close()
			if downloadErr != nil {
				t.Fatalf("clip=%s download: %v", clip.ID, downloadErr)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
			probe, err := ffmpeg.NewClient(config.FFmpegConfig{MaxProcesses: 1, ThreadsPerProc: 1}, ffmpeg.RegisterMetrics(registry, logger))
			if err != nil {
				t.Fatal(err)
			}
			meta, err := probe.ProbeMetadata(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			for _, position := range []float64{0, meta.DurationSecs / 2} {
				frame, err := probe.ExtractFrame(ctx, path, position, 3)
				if err != nil || len(frame) == 0 {
					t.Fatalf("clip=%s decode: %v", clip.ID, err)
				}
			}
			reason, passed := dvideo.HardFilter(meta.Width, meta.Height, meta.DurationSecs, meta.FrameRate, dvideo.FilterThresholds{
				MinDurationSecs: 5, MaxDurationSecs: 90, MinAspectRatio: 1.73, MaxAspectRatio: 1.82, MinShortEdge: 600, MinFrameRate: 20,
			})
			t.Logf("clip=%s bytes=%d dimensions=%dx%d fps=%.3f duration_seconds=%.3f bitrate=%d elapsed_ms=%d hard_filter=%t reason=%q decoded_frames=2",
				clip.ID, size, meta.Width, meta.Height, meta.FrameRate, meta.DurationSecs, meta.Bitrate, time.Since(started).Milliseconds(), passed, reason)
			if !passed {
				t.Fatalf("clip=%s failed existing hard filter: %s", clip.ID, reason)
			}
		}
	}
	if !found {
		t.Fatal("requested clip absent from the pinned fixture metadata")
	}
}
