// Firefox attachment evidence is bounded before it enters durable history.
package discovery

import (
	"errors"
	"math"
)

// BrowserFileKey identifies one observed encoding, not every upload of a video.
type BrowserFileKey struct {
	MediaID, URL    string
	DurationSeconds float64
}

// BrowserFileKey requires proof on this very attachment before sharing work.
func (e CandidateEvidence) BrowserFileKey() (BrowserFileKey, bool) {
	m := e.BrowserMedia
	if m == nil || m.MediaID == "" || e.ValidateBrowserMedia() != nil ||
		(m.Decision != "direct" && m.Decision != "matched" && m.Decision != "shared") {
		return BrowserFileKey{}, false
	}
	return BrowserFileKey{MediaID: m.MediaID, URL: e.VideoPageURL, DurationSeconds: e.DurationSeconds}, true
}

// MaxBrowserVariants limits numeric hints, never the parser's choice of file.
const MaxBrowserVariants = 16

// BrowserVariant describes an allowed MP4 without storing additional URLs.
type BrowserVariant struct {
	Width   int   `json:"width"`
	Height  int   `json:"height"`
	Bitrate int64 `json:"bitrate"`
}

// BrowserMedia distinguishes a post, the post credited for the video and
// the video itself. A missing ID is unknown, never inferred from a CDN path.
type BrowserMedia struct {
	MediaID        string           `json:"media_id,omitempty"`
	SourceStatusID string           `json:"source_status_id,omitempty"`
	Decision       string           `json:"decision"`
	Variants       []BrowserVariant `json:"variants,omitempty"`
}

// ValidBrowserID accepts only the decimal identities supported by discovery.
func ValidBrowserID(id string) bool { return twitterIDPattern.MatchString(id) }

// ValidBrowserPermalink rejects alternate paths and private query strings on
// a new sighting, even when its status ID alone would be recognizable.
func ValidBrowserPermalink(raw string) bool { return twitterPermalink.MatchString(raw) }

// ValidBrowserDecision bounds both aggregate log keys and persisted decisions.
func ValidBrowserDecision(s string) bool {
	switch s {
	case "direct", "placeholder", "ambiguous_root", "unsupported_source",
		"interrupted", "page_limit", "no_completed_page", "invalid_length",
		"oversize", "read_error", "invalid_permalink", "no_entry",
		"decode_error", "response_errors", "missing_instructions",
		"duplicate", "promoted", "post_mismatch", "unsupported_post",
		"quote", "repost", "no_media", "multiple_media", "not_video",
		"foreign_owner", "invalid_duration", "no_mp4", "unsupported_url", "matched",
		"shared", "invalid_attribution", "conflicting_attribution", "missing_media_id":
		return true
	}
	return false
}

// ValidateBrowserMedia prevents arbitrary response fields from being recorded
// and prevents an attributed file from masquerading as an original upload.
func (e CandidateEvidence) ValidateBrowserMedia() error {
	m := e.BrowserMedia
	if m == nil {
		return nil
	}
	post := TwitterTweetID(e.TweetURL)
	if e.Reference != nil || !ValidBrowserPermalink(e.TweetURL) || post == "" || !ValidBrowserDecision(m.Decision) ||
		e.DurationSeconds < 0 || math.IsInf(e.DurationSeconds, 0) || math.IsNaN(e.DurationSeconds) ||
		(m.MediaID != "" && !ValidBrowserID(m.MediaID)) ||
		(m.SourceStatusID != "" && !ValidBrowserID(m.SourceStatusID)) ||
		len(m.Variants) > MaxBrowserVariants {
		return errors.New("invalid browser media evidence")
	}
	for _, v := range m.Variants {
		if v.Width < 1 || v.Width > 99999 || v.Height < 1 || v.Height > 99999 || v.Bitrate < 0 {
			return errors.New("invalid browser rendition summary")
		}
	}
	_, _, _, file := TwitterRendition(e.TweetURL, e.VideoPageURL)
	shared := m.SourceStatusID != "" && m.SourceStatusID != post
	switch m.Decision {
	case "shared":
		if !file || !shared || m.MediaID == "" {
			return errors.New("missing shared media identity")
		}
	case "direct", "matched":
		if !file || shared {
			return errors.New("invalid original media attribution")
		}
	default:
		if e.VideoPageURL != TwitterTweetURL(post) {
			return errors.New("unresolved media must retain only its permalink")
		}
	}
	return nil
}
