// Decode only top-level timeline attachments; nested posts are not candidates.
package twitter

import (
	"encoding/json"
	"strings"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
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
func (matches attachmentMatches) readPage(body []byte, videos []VideoRef) bool {
	var page attachmentEnvelope
	if json.Unmarshal(body, &page) != nil || len(page.Errors) != 0 {
		return false
	}
	instructions := page.Data.Search.Timeline.Page.Instructions
	for _, instruction := range instructions {
		for _, entry := range instruction.Entries {
			id, root := strings.CutPrefix(entry.ID, "tweet-")
			match := matches[id]
			if !root || match == nil {
				continue
			}
			if match.seen {
				match.url = ""
				continue
			}
			match.seen = true
			item := entry.Content.Item
			if len(item.Promoted) == 0 {
				match.url, match.duration = item.Results.Result.rendition(id, videos[match.index].TweetURL)
			}
		}
	}
	return instructions != nil
}

// rendition binds the duration to the same video as the highest-bitrate
// allowed file. Never infer dimensions, identity or a URL from a player.
func (p *attachmentPost) rendition(id, permalink string) (string, float64) {
	media := p.Legacy.Entities.Media
	if p.ID != id || (p.Legacy.ID != "" && p.Legacy.ID != id) ||
		(p.Kind != "" && p.Kind != "Tweet") || p.Legacy.IsQuote ||
		len(p.Quote) != 0 || len(p.Legacy.Retweet) != 0 || len(media) != 1 {
		return "", 0
	}
	m := media[0]
	if m.Type != "video" || (m.Owner != "" && m.Owner != id) ||
		(m.OwnerNumber != "" && m.OwnerNumber.String() != id) || m.Video.DurationMS < 0 {
		return "", 0
	}
	var best string
	var bitrate int64
	for _, v := range m.Video.Variants {
		if v.Type != "video/mp4" || v.Bitrate < 0 || (best != "" && v.Bitrate <= bitrate) {
			continue
		}
		if key, _, _, ok := discovery.TwitterRendition(permalink, v.URL); ok && key == id {
			best, bitrate = v.URL, v.Bitrate
		}
	}
	return best, float64(m.Video.DurationMS) / 1000
}
