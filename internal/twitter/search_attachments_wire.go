// Decode only top-level timeline attachments; nested posts are not candidates.
package twitter

import (
	"encoding/json"
	"strings"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// Keep wire failures separate from a well-formed page with no matching post.
const (
	attachmentDecodeError         = "decode_error"
	attachmentResponseErrors      = "response_errors"
	attachmentMissingInstructions = "missing_instructions"
	attachmentDuplicate           = "duplicate"
	attachmentPromoted            = "promoted"
	attachmentPostMismatch        = "post_mismatch"
	attachmentUnsupportedPost     = "unsupported_post"
	attachmentQuote               = "quote"
	attachmentRepost              = "repost"
	attachmentNoMedia             = "no_media"
	attachmentMultipleMedia       = "multiple_media"
	attachmentNotVideo            = "not_video"
	attachmentForeignOwner        = "foreign_owner"
	attachmentInvalidDuration     = "invalid_duration"
	attachmentNoMP4               = "no_mp4"
	attachmentUnsupportedURL      = "unsupported_url"
	attachmentMatched             = "matched"
)

// Keep the wire path explicit. A recursive media search would attribute
// quoted, promoted or unrelated media to the surrounding result.
type attachmentEnvelope struct {
	Errors []json.RawMessage `json:"errors"`
	Data   struct {
		Search struct {
			Timeline struct {
				Page struct {
					Instructions []struct {
						Entries []attachmentEntry `json:"entries"`
					} `json:"instructions"`
				} `json:"timeline"`
			} `json:"search_timeline"`
		} `json:"search_by_raw_query"`
	} `json:"data"`
}

type attachmentEntry struct {
	ID      string `json:"entryId"`
	Content struct {
		Item struct {
			Promoted json.RawMessage `json:"promotedMetadata"`
			Results  struct {
				Result attachmentPost `json:"result"`
			} `json:"tweet_results"`
		} `json:"itemContent"`
	} `json:"content"`
}

type attachmentPost struct {
	ID     string          `json:"rest_id"`
	Kind   string          `json:"__typename"`
	Quote  json.RawMessage `json:"quoted_status_result"`
	Legacy struct {
		ID       string          `json:"id_str"`
		IsQuote  bool            `json:"is_quote_status"`
		Retweet  json.RawMessage `json:"retweeted_status_result"`
		Entities struct {
			Media []attachmentMedia `json:"media"`
		} `json:"extended_entities"`
	} `json:"legacy"`
}

type attachmentMedia struct {
	Type        string      `json:"type"`
	Owner       string      `json:"source_status_id_str"`
	OwnerNumber json.Number `json:"source_status_id"`
	Video       struct {
		DurationMS int64 `json:"duration_millis"`
		Variants   []struct {
			Type    string `json:"content_type"`
			URL     string `json:"url"`
			Bitrate int64  `json:"bitrate"`
		} `json:"variants"`
	} `json:"video_info"`
}

// readPage treats shape drift as missing optional evidence, not an empty
// search. Never log decoder errors, which can contain raw page values.
func (matches attachmentMatches) readPage(body []byte, videos []VideoRef) string {
	var page attachmentEnvelope
	if json.Unmarshal(body, &page) != nil {
		return attachmentDecodeError
	}
	if len(page.Errors) != 0 {
		return attachmentResponseErrors
	}
	instructions := page.Data.Search.Timeline.Page.Instructions
	if instructions == nil {
		return attachmentMissingInstructions
	}
	for _, instruction := range instructions {
		for _, entry := range instruction.Entries {
			id, root := strings.CutPrefix(entry.ID, "tweet-")
			match := matches[id]
			if !root || match == nil {
				continue
			}
			if match.seen {
				match.url = ""
				match.outcome = attachmentDuplicate
				continue
			}
			match.seen = true
			item := entry.Content.Item
			if len(item.Promoted) != 0 {
				match.outcome = attachmentPromoted
				continue
			}
			match.url, match.duration, match.outcome = item.Results.Result.rendition(id, videos[match.index].TweetURL)
		}
	}
	return ""
}

// rendition binds the duration to the same video as the highest-bitrate
// allowed file. Never infer dimensions, identity or a URL from a player.
func (p *attachmentPost) rendition(id, permalink string) (string, float64, string) {
	media := p.Legacy.Entities.Media
	switch {
	case p.Kind != "" && p.Kind != "Tweet":
		return "", 0, attachmentUnsupportedPost
	case p.ID != id || (p.Legacy.ID != "" && p.Legacy.ID != id):
		return "", 0, attachmentPostMismatch
	case p.Legacy.IsQuote || len(p.Quote) != 0:
		return "", 0, attachmentQuote
	case len(p.Legacy.Retweet) != 0:
		return "", 0, attachmentRepost
	case len(media) == 0:
		return "", 0, attachmentNoMedia
	case len(media) != 1:
		return "", 0, attachmentMultipleMedia
	}
	m := media[0]
	switch {
	case m.Type != "video":
		return "", 0, attachmentNotVideo
	case (m.Owner != "" && m.Owner != id) || (m.OwnerNumber != "" && m.OwnerNumber.String() != id):
		return "", 0, attachmentForeignOwner
	case m.Video.DurationMS < 0:
		return "", 0, attachmentInvalidDuration
	}
	var best string
	var bitrate int64
	miss := attachmentNoMP4
	for _, v := range m.Video.Variants {
		if v.Type != "video/mp4" || v.Bitrate < 0 || (best != "" && v.Bitrate <= bitrate) {
			continue
		}
		miss = attachmentUnsupportedURL
		if key, _, _, ok := discovery.TwitterRendition(permalink, v.URL); ok && key == id {
			best, bitrate = v.URL, v.Bitrate
		}
	}
	if best == "" {
		return "", 0, miss
	}
	return best, float64(m.Video.DurationMS) / 1000, attachmentMatched
}
