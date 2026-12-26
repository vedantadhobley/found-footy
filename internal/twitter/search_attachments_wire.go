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
	attachmentShared              = "shared"
	attachmentInvalidIdentity     = "invalid_attribution"
	attachmentIdentityConflict    = "conflicting_attribution"
	attachmentMissingMediaID      = "missing_media_id"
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
	Type        string          `json:"type"`
	ID          json.RawMessage `json:"id_str"`
	IDNumber    json.RawMessage `json:"id"`
	Owner       json.RawMessage `json:"source_status_id_str"`
	OwnerNumber json.RawMessage `json:"source_status_id"`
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
				match.media = nil
				match.outcome = attachmentDuplicate
				continue
			}
			match.seen = true
			item := entry.Content.Item
			if len(item.Promoted) != 0 {
				match.outcome = attachmentPromoted
				continue
			}
			match.url, match.duration, match.outcome = item.Results.Result.rendition(id, videos[match.index].TweetURL, match.media)
		}
	}
	return ""
}

// rendition binds the duration to the same video as the highest-bitrate
// allowed file. Never infer dimensions, identity or a URL from a player.
func (p *attachmentPost) rendition(id, permalink string, evidence *discovery.BrowserMedia) (string, float64, string) {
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
	if m.Type != "video" {
		return "", 0, attachmentNotVideo
	}
	if reason := m.attribute(id, evidence); reason != "" {
		return "", 0, reason
	}
	if m.Video.DurationMS < 0 {
		return "", 0, attachmentInvalidDuration
	}
	var best string
	var bitrate int64
	miss := attachmentNoMP4
	for _, v := range m.Video.Variants {
		if v.Type != "video/mp4" || v.Bitrate < 0 {
			continue
		}
		miss = attachmentUnsupportedURL
		key, w, h, ok := discovery.TwitterRendition(permalink, v.URL)
		if !ok || key != id {
			continue
		}
		wins := best == "" || v.Bitrate > bitrate
		if evidence != nil {
			hint := discovery.BrowserVariant{Width: w, Height: h, Bitrate: v.Bitrate}
			if len(evidence.Variants) < discovery.MaxBrowserVariants {
				evidence.Variants = append(evidence.Variants, hint)
			} else if wins {
				// The evidence cap must not clip a better rendition later in the list.
				evidence.Variants[discovery.MaxBrowserVariants-1] = hint
			}
		}
		if wins {
			best, bitrate = v.URL, v.Bitrate
		}
	}
	if best == "" {
		return "", 0, miss
	}
	reason := attachmentMatched
	if evidence != nil && evidence.SourceStatusID != "" && evidence.SourceStatusID != id {
		reason = attachmentShared
	}
	return best, float64(m.Video.DurationMS) / 1000, reason
}

// attribute permits an attributed root video only when both provider IDs
// are explicit and unambiguous. Neither URL nor player position establishes one.
func (m *attachmentMedia) attribute(post string, evidence *discovery.BrowserMedia) string {
	if evidence == nil {
		// Legacy workflows have no attribution contract. Keep their owner check.
		var owner string
		var number json.Number
		if (len(m.Owner) > 0 && json.Unmarshal(m.Owner, &owner) != nil) ||
			(len(m.OwnerNumber) > 0 && json.Unmarshal(m.OwnerNumber, &number) != nil) ||
			(owner != "" && owner != post) || (number != "" && number.String() != post) {
			return attachmentForeignOwner
		}
		return ""
	}
	source, failure := attachmentIdentity(m.Owner, m.OwnerNumber)
	if failure != "" {
		return failure
	}
	id, failure := attachmentIdentity(m.ID, m.IDNumber)
	if failure != "" {
		return failure
	}
	evidence.MediaID, evidence.SourceStatusID = id, source
	if source != "" && source != post && id == "" {
		return attachmentMissingMediaID
	}
	return ""
}

// attachmentIdentity compares decimal tokens exactly, never via float64.
// Missing fields are optional; explicit null, fractions and exponents aren't IDs.
func attachmentIdentity(text, numeric json.RawMessage) (string, string) {
	var id string
	if len(text) > 0 && (json.Unmarshal(text, &id) != nil || !discovery.ValidBrowserID(id)) {
		return "", attachmentInvalidIdentity
	}
	if len(numeric) == 0 {
		return id, ""
	}
	var number json.Number
	if json.Unmarshal(numeric, &number) != nil || !discovery.ValidBrowserID(number.String()) {
		return "", attachmentInvalidIdentity
	}
	if id != "" && id != number.String() {
		return "", attachmentIdentityConflict
	}
	return number.String(), ""
}
