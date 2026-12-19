// Candidate provenance selects resolution only; every source shares probe/hash/staging.
package video

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
)

var (
	errInvalidMediaReference  = errors.New("video: invalid media reference")
	errMediaSourceUnavailable = errors.New("video: source adapter unavailable")
)

// resolvedCandidate is worker-local: signed locators stay inside the bound downloader.
type resolvedCandidate struct {
	storageID     string
	width         int
	height        int
	durationMS    int
	uniqueScratch bool
	download      func(context.Context, io.Writer) (int64, error)
}

// resolveCandidate accepts a direct rendition only for canonical Twitter API
// evidence. Missing renditions retain the legacy metadata resolution path.
func (a *Activities) resolveCandidate(ctx context.Context, in DownloadAndStageInput) (resolvedCandidate, error) {
	if mp4 := in.TwitterMP4; mp4 != nil {
		id := discoverycontract.TwitterTweetID(in.TweetURL)
		width, height, ok := discoverycontract.TwitterMP4Dimensions(mp4.URL)
		if !ok || in.Reference != nil || id == "" || in.TweetURL != discoverycontract.TwitterTweetURL(id) {
			return resolvedCandidate{}, errInvalidMediaReference
		}
		if a.Syndication == nil {
			return resolvedCandidate{}, errMediaSourceUnavailable
		}
		url := mp4.URL
		return resolvedCandidate{
			storageID: id, width: width, height: height, durationMS: int(math.Round(mp4.DurationSeconds * 1000)),
			download: func(ctx context.Context, w io.Writer) (int64, error) {
				return a.Syndication.Download(ctx, url, w)
			},
		}, nil
	}
	if in.Reference != nil {
		if err := in.Reference.Validate(in.TweetURL); err != nil {
			return resolvedCandidate{}, errInvalidMediaReference
		}
		if in.Reference.Source == discoverycontract.CandidateSourceESPN {
			if a.ESPN == nil {
				return resolvedCandidate{}, errMediaSourceUnavailable
			}
			clip, err := a.ESPN.ResolveMedia(ctx, football.MatchID(in.Reference.MatchID), in.Reference.ID, football.PlayID(in.Reference.PlayID))
			if err != nil {
				return resolvedCandidate{}, safeESPNError(err)
			}
			if clip.ID != in.Reference.ID || string(clip.MatchID) != in.Reference.MatchID || !clip.HasPlay(football.PlayID(in.Reference.PlayID)) {
				return resolvedCandidate{}, errInvalidMediaReference
			}
			return resolvedCandidate{
				// ESPN's label/duration describe the source metadata, not measured
				// bytes. The shared probe is authoritative for every hard filter.
				storageID: "espn-" + clip.ID, uniqueScratch: true,
				download: func(ctx context.Context, w io.Writer) (int64, error) {
					n, err := a.ESPN.DownloadMedia(ctx, clip, w)
					return n, safeESPNError(err)
				},
			}, nil
		}
	}
	if a.Syndication == nil {
		return resolvedCandidate{}, errMediaSourceUnavailable
	}
	rv, err := a.Syndication.ResolveVideo(ctx, in.TweetURL)
	if err != nil {
		return resolvedCandidate{}, err
	}
	if rv == nil {
		return resolvedCandidate{}, errMediaSourceUnavailable
	}
	storageID := rv.TweetID
	if in.Reference != nil {
		if rv.TweetID != in.Reference.ID {
			return resolvedCandidate{}, errInvalidMediaReference
		}
		storageID = "twitter-" + rv.TweetID
	}
	return resolvedCandidate{
		storageID: storageID, width: rv.Width, height: rv.Height, durationMS: rv.DurationMS,
		download: func(ctx context.Context, w io.Writer) (int64, error) {
			return a.Syndication.Download(ctx, rv.VariantURL, w)
		},
	}, nil
}

// safeESPNError strips unknown/wrapped adapter diagnostics before Temporal sees them.
func safeESPNError(err error) error {
	if err == nil {
		return nil
	}
	var source *espn.MediaError
	if errors.As(err, &source) {
		return source
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(&espn.MediaError{Reason: espn.MediaFailureTimeout}, context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return errors.Join(&espn.MediaError{Reason: espn.MediaFailureTransport}, context.Canceled)
	}
	return &espn.MediaError{Reason: espn.MediaFailureTransport}
}

// candidateScratchDir keeps old paths for old histories; ESPN retries get isolated files.
func (a *Activities) candidateScratchDir(in DownloadAndStageInput, media resolvedCandidate) (string, error) {
	parent := filepath.Join(a.ScratchDir, fmt.Sprint(in.FixtureID), in.EventID.String())
	if media.uniqueScratch {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return "", err
		}
		return os.MkdirTemp(parent, media.storageID+"-")
	}
	dir := filepath.Join(parent, media.storageID)
	return dir, os.MkdirAll(dir, 0o755)
}

// classifyMediaSource keeps definitive policy outcomes separate from transient transport.
func classifyMediaSource(err error) (string, bool) {
	if errors.Is(err, errInvalidMediaReference) {
		return "invalid_media_reference", true
	}
	var source *espn.MediaError
	if errors.As(err, &source) {
		switch source.Reason {
		case espn.MediaFailureInvalidReference:
			return "invalid_media_reference", true
		case espn.MediaFailureNotAvailable:
			return "espn_not_available", true
		case espn.MediaFailureUnboundPlay:
			return "espn_unbound_play", true
		case espn.MediaFailureWrongPlay:
			return "espn_wrong_play", true
		case espn.MediaFailureTooLarge:
			return "espn_media_too_large", true
		case espn.MediaFailurePolicy:
			switch source.Eligibility {
			case espn.MediaUnknownContext, espn.MediaRegionRestricted, espn.MediaDeviceRestricted,
				espn.MediaEmbargoed, espn.MediaExpired, espn.MediaUnsupportedRestriction, espn.MediaNoDelivery, espn.MediaPremiumRestricted:
				return "espn_" + string(source.Eligibility), true
			}
		}
		return "", false
	}
	return classifySyndication(err)
}

// classifyMediaTransient maps safe ESPN evidence into the existing durable taxonomy.
func classifyMediaTransient(err error) (DownloadFailureClass, bool) {
	var source *espn.MediaError
	if !errors.As(err, &source) {
		return "", false
	}
	switch source.Reason {
	case espn.MediaFailureForbidden:
		return DownloadFailureForbidden, true
	case espn.MediaFailureRateLimited:
		return DownloadFailureRateLimited, true
	case espn.MediaFailureTimeout:
		return DownloadFailureTimeout, true
	case espn.MediaFailureTransport:
		return DownloadFailureTransport, true
	case espn.MediaFailureStream:
		return DownloadFailureStream, true
	default:
		return DownloadFailureInvalidResponse, true
	}
}
