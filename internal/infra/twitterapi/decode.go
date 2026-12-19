// Strict page decoding retains one approved public MP4 per root tweet.
package twitterapi

import (
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// errInvalidPage is deliberately fixed: parser diagnostics may quote provider
// data and must not leak into a caller's Temporal history or audit logs.
var errInvalidPage = errors.New("invalid Twitter search page")

// wirePage makes the array and flag mandatory while tolerating unrelated
// provider metadata. Semantic failure fields cannot masquerade as empty data.
type wirePage struct {
	Tweets      json.RawMessage `json:"tweets"`
	HasNextPage *bool           `json:"has_next_page"`
	NextCursor  *string         `json:"next_cursor"`
	Status      *string         `json:"status"`
	Success     *bool           `json:"success"`
	Error       json.RawMessage `json:"error"`
	Errors      json.RawMessage `json:"errors"`
}

// wireTweet deliberately excludes quoted and retweeted videos.
type wireTweet struct {
	ID        string        `json:"id"`
	Text      *string       `json:"text"`
	CreatedAt string        `json:"createdAt"`
	Extended  *wireEntities `json:"extendedEntities"`
}

// wireEntities is the common root attachment shape. Nested posts are not sources.
type wireEntities struct {
	Media []struct {
		Type      string `json:"type"`
		VideoInfo *struct {
			DurationMillis *float64 `json:"duration_millis"`
			Variants       []struct {
				ContentType string          `json:"content_type"`
				URL         json.RawMessage `json:"url"`
				Bitrate     json.RawMessage `json:"bitrate"`
			} `json:"variants"`
		} `json:"video_info"`
	} `json:"media"`
}

// decodePage rejects incomplete envelopes instead of inferring an empty
// search from an absent tweets property, empty video subset or semantic error.
func decodePage(body []byte, requestedCursor string) (Page, error) {
	var raw wirePage
	if err := json.Unmarshal(body, &raw); err != nil || raw.HasNextPage == nil ||
		len(raw.Tweets) == 0 || string(raw.Tweets) == "null" ||
		(raw.Status != nil && *raw.Status != "success" && *raw.Status != "ok") ||
		(raw.Success != nil && !*raw.Success) || semanticError(raw.Error) || semanticError(raw.Errors) {
		return Page{}, errInvalidPage
	}
	var tweets []wireTweet
	if err := json.Unmarshal(raw.Tweets, &tweets); err != nil || tweets == nil {
		return Page{}, errInvalidPage
	}
	var cursor string
	if raw.NextCursor != nil {
		cursor = *raw.NextCursor
	}
	return normalizePage(tweets, *raw.HasNextPage, cursor, requestedCursor)
}

// normalizePage applies the same identity, pagination and media checks to every vendor.
func normalizePage(tweets []wireTweet, hasNext bool, nextCursor, requestedCursor string) (Page, error) {
	if !validCursor(nextCursor, !hasNext) {
		return Page{}, errInvalidPage
	}
	page := Page{Tweets: make([]Tweet, 0, len(tweets)), HasNextPage: hasNext, NextCursor: nextCursor, RawReturnedCount: len(tweets)}
	if page.HasNextPage && (len(tweets) == 0 || page.NextCursor == "" || page.NextCursor == requestedCursor) {
		return Page{}, errInvalidPage
	}
	seen := make(map[string]int, len(tweets))
	for _, tweet := range tweets {
		if !validTweetID(tweet.ID) || tweet.Text == nil {
			return Page{}, errInvalidPage
		}
		created, err := parseCreatedAt(tweet.CreatedAt)
		if err != nil {
			return Page{}, errInvalidPage
		}
		out := Tweet{ID: tweet.ID, Text: *tweet.Text, CreatedAt: created}
		if tweet.Extended != nil {
			for _, media := range tweet.Extended.Media {
				if media.Type != "video" || media.VideoInfo == nil {
					continue
				}
				duration := 0.0
				if media.VideoInfo.DurationMillis != nil {
					duration = *media.VideoInfo.DurationMillis / 1000
					if duration < 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
						return Page{}, errInvalidPage
					}
				}
				for _, variant := range media.VideoInfo.Variants {
					if variant.ContentType != "video/mp4" {
						continue
					}
					var url string
					var bitrate int64
					if json.Unmarshal(variant.URL, &url) != nil || (len(variant.Bitrate) > 0 && json.Unmarshal(variant.Bitrate, &bitrate) != nil) {
						url = ""
					}
					out.considerMP4(url, bitrate, duration)
				}
			}
		}
		if index, duplicate := seen[out.ID]; duplicate {
			existing := &page.Tweets[index]
			if !existing.CreatedAt.Equal(out.CreatedAt) {
				return Page{}, errInvalidPage
			}
			if out.HasVideo {
				existing.considerMP4(out.MP4, out.bitrate, out.DurationSeconds)
			}
			if existing.Text == "" {
				existing.Text = out.Text
			}
			continue
		}
		seen[out.ID] = len(page.Tweets)
		page.Tweets = append(page.Tweets, out)
	}
	return page, nil
}

// considerMP4 keeps duration paired with the highest-bitrate safe rendition.
// Without one, preserve metadata-only nomination for the legacy resolver.
func (t *Tweet) considerMP4(url string, bitrate int64, duration float64) {
	t.HasVideo = true
	if _, _, ok := discovery.TwitterMP4Dimensions(url); ok && bitrate >= 0 {
		if t.MP4 == "" || bitrate > t.bitrate {
			t.MP4, t.bitrate, t.DurationSeconds = url, bitrate, duration
		}
	} else if t.MP4 == "" {
		t.DurationSeconds = max(t.DurationSeconds, duration)
	}
}

// semanticError recognizes the empty diagnostic forms without rendering them.
func semanticError(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return true
	}
	switch value := value.(type) {
	case nil:
		return false
	case string:
		return value != ""
	case []any:
		return len(value) != 0
	default:
		return true
	}
}

// validTweetID rejects numeric JSON corruption and shorthand/truncated IDs.
func validTweetID(id string) bool {
	if len(id) < 18 || len(id) > 22 || id[0] == '0' {
		return false
	}
	for _, digit := range id {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// parseCreatedAt accepts only the observed RubyDate and explicit RFC3339
// timestamp formats, normalizing instants before workflow cutoff comparisons.
func parseCreatedAt(raw string) (time.Time, error) {
	for _, layout := range []string{time.RubyDate, time.RFC3339Nano} {
		if parsed, err := time.Parse(layout, raw); err == nil && !parsed.IsZero() && parsed.Year() > 0 {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, errInvalidPage
}
