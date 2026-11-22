// Media decoding bounds untrusted optional metadata and never promotes URLs into acquisition authority.
package espn

import (
	"bytes"
	"encoding/json"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const (
	mediaClipLimit        = 128
	mediaPolicyEntryLimit = 256
	mediaTextLimit        = 8192
	mediaURLLimit         = 8192
)

// decodeMedia checks the match envelope before considering its optional videos.
func decodeMedia(raw []byte, matchID football.MatchID) ([]MediaClip, error) {
	failure := func(reason ScheduleFailure) ([]MediaClip, error) {
		return nil, &ScheduleError{Reason: reason, Stage: "media"}
	}
	root, err := asObject(raw)
	if err != nil {
		return failure(ScheduleDocument)
	}
	header, err := asObject(root["header"])
	if err != nil {
		return failure(ScheduleDocument)
	}
	id, err := text(header["id"])
	if err != nil || !readerMatchPattern.MatchString(id) {
		return failure(ScheduleDocument)
	}
	if id != string(matchID) {
		return failure(ScheduleConflict)
	}
	if absent(root["videos"]) {
		return failure(ScheduleInventory)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(root["videos"], &rows); err != nil || rows == nil {
		return failure(ScheduleDocument)
	}
	if len(rows) > mediaClipLimit {
		return failure(ScheduleLimit)
	}
	clips := make([]MediaClip, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, rawClip := range rows {
		clip, err := decodeMediaClip(rawClip, matchID)
		if err != nil {
			return nil, err
		}
		if seen[clip.ID] {
			return failure(ScheduleConflict)
		}
		seen[clip.ID] = true
		clips = append(clips, clip)
	}
	return clips, nil
}

// decodeMediaClip preserves absent metadata while rejecting contradictory types.
func decodeMediaClip(raw json.RawMessage, matchID football.MatchID) (MediaClip, error) {
	failure := func() (MediaClip, error) {
		return MediaClip{}, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	o, err := asObject(raw)
	if err != nil {
		return failure()
	}
	id, err := mediaNativeID(o["id"])
	if err != nil {
		return failure()
	}
	c := MediaClip{ID: id, MatchID: matchID, Variants: []MediaVariant{}}
	if c.PlayIDs, err = mediaPlays(o["plays"]); err != nil {
		return MediaClip{}, err
	}
	if c.Premium, err = boolean(o["premium"]); err != nil {
		return failure()
	}
	if c.Title, err = mediaText(o["headline"]); err != nil {
		return failure()
	}
	if c.Description, err = mediaText(o["description"]); err != nil {
		return failure()
	}
	if value, err := mediaDate(o["originalPublishDate"]); err != nil {
		return failure()
	} else if value != nil {
		c.PublishedAt = *value
	}
	if value, err := mediaDate(o["lastModified"]); err != nil {
		return failure()
	} else if value != nil {
		c.UpdatedAt = *value
	}
	if !absent(o["duration"]) {
		if err := json.Unmarshal(o["duration"], &c.DurationSeconds); err != nil || math.IsNaN(c.DurationSeconds) || math.IsInf(c.DurationSeconds, 0) || c.DurationSeconds < 0 || c.DurationSeconds > 24*60*60 {
			return failure()
		}
	}
	if !absent(o["geoRestrictions"]) {
		kind, entries, err := mediaPolicy(o["geoRestrictions"], "countries", true)
		if err != nil {
			return failure()
		}
		c.GeoRestrictions = &MediaGeoRestrictions{Type: kind, Countries: entries}
	}
	if !absent(o["deviceRestrictions"]) {
		kind, entries, err := mediaPolicy(o["deviceRestrictions"], "devices", false)
		if err != nil {
			return failure()
		}
		c.DeviceRestrictions = &MediaDeviceRestrictions{Type: kind, Devices: entries}
	}
	if !absent(o["timeRestrictions"]) {
		window, err := asObject(o["timeRestrictions"])
		if err != nil {
			return failure()
		}
		if c.Embargo, err = mediaDate(window["embargoDate"]); err != nil {
			return failure()
		}
		if c.Expiry, err = mediaDate(window["expirationDate"]); err != nil {
			return failure()
		}
		if c.Embargo != nil && c.Expiry != nil && !c.Expiry.After(*c.Embargo) {
			return failure()
		}
	}
	if !absent(o["links"]) {
		links, err := asObject(o["links"])
		if err != nil {
			return failure()
		}
		if c.PageURL, err = mediaPage(links["web"], c.ID); err != nil {
			return failure()
		}
		if c.Variants, err = mediaVariants(links["source"]); err != nil {
			return failure()
		}
	}
	return c, nil
}

// mediaNativeID accepts numeric/string source identities without accepting
// string aliases with leading zeros, URL syntax, signs or excessive length.
func mediaNativeID(raw json.RawMessage) (string, error) {
	invalid := &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	if absent(raw) {
		return "", invalid
	}
	raw = bytes.TrimSpace(raw)
	var id string
	if raw[0] == '"' {
		var err error
		id, err = text(raw)
		if err != nil {
			return "", invalid
		}
	} else {
		value, err := number(raw, false)
		if err != nil || value == nil {
			return "", invalid
		}
		id = strconv.Itoa(*value)
	}
	if !readerMatchPattern.MatchString(id) {
		return "", invalid
	}
	return id, nil
}

// mediaText bounds source prose without synthesizing or logging its contents.
func mediaText(raw json.RawMessage) (string, error) {
	value, err := text(raw)
	if err != nil || len(value) > mediaTextLimit || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' }) {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	return value, nil
}

// mediaDate keeps absence distinct from a real UTC timestamp.
func mediaDate(raw json.RawMessage) (*time.Time, error) {
	if absent(raw) {
		return nil, nil
	}
	value, err := text(raw)
	if err != nil || len(value) > 64 {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil || parsed.IsZero() {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

// mediaPolicy decodes the observed list/type object; unknown policy types are
// retained as unknown and later denied instead of interpreted as unrestricted.
func mediaPolicy(raw json.RawMessage, field string, countries bool) (string, []string, error) {
	invalid := &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	o, err := asObject(raw)
	if err != nil {
		return "", nil, invalid
	}
	kind, err := text(o["type"])
	if err != nil || !mediaToken(kind) || absent(o[field]) {
		return "", nil, invalid
	}
	var entries []string
	if err := json.Unmarshal(o[field], &entries); err != nil || entries == nil || len(entries) > mediaPolicyEntryLimit {
		return "", nil, invalid
	}
	for _, value := range entries {
		if (countries && !mediaCountry(value)) || (!countries && !mediaToken(value)) {
			return "", nil, invalid
		}
	}
	return kind, entries, nil
}

// mediaHref reads only an inline href; $ref and unrelated nested links confer no authority.
func mediaHref(raw json.RawMessage) (string, error) {
	if absent(raw) {
		return "", nil
	}
	o, err := asObject(raw)
	if err != nil {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	value, err := text(o["href"])
	if err != nil || len(value) > mediaURLLimit {
		return "", &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	return value, nil
}

// mediaURL requires literal HTTPS origin/path boundaries and preserves query
// values only in the private returned locator, never in diagnostics.
func mediaURL(value string) (*url.URL, bool) {
	u, err := url.Parse(value)
	if err != nil || len(value) > mediaURLLimit || u.Scheme != "https" || u.User != nil || u.Port() != "" || u.Fragment != "" || u.RawPath != "" ||
		strings.ContainsRune(value, '\\') || strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) || strings.Contains(u.Path, "//") {
		return nil, false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, false
		}
	}
	return u, true
}

// mediaPage accepts only the official page for this exact clip; it never follows it.
func mediaPage(raw json.RawMessage, id string) (string, error) {
	value, err := mediaHref(raw)
	if err != nil || value == "" {
		return value, err
	}
	u, ok := mediaURL(value)
	prefix := "/video/clip/_/id/" + id
	if !ok || (u.Host != "www.espn.com" && u.Host != "espn.com") || (u.Path != prefix && !strings.HasPrefix(u.Path, prefix+"/")) {
		return "", nil
	}
	return value, nil
}

// mediaVariants selects encoded MP4 delivery slots only, not mezzanine, HLS,
// mobile-auth or network-reference entries, and collapses identical locators.
func mediaVariants(raw json.RawMessage) ([]MediaVariant, error) {
	variants := []MediaVariant{}
	if absent(raw) {
		return variants, nil
	}
	o, err := asObject(raw)
	if err != nil {
		return nil, &ScheduleError{Reason: ScheduleDocument, Stage: "media"}
	}
	seen := make(map[string]bool, 3)
	for _, label := range []string{"default", "HD", "full"} {
		item := raw
		if label != "default" {
			item = o[label]
		}
		value, err := mediaHref(item)
		if err != nil {
			return nil, err
		}
		u, ok := mediaURL(value)
		if !ok || u.Host != "espnmedia-cdn.akamaized.net" || !strings.HasPrefix(u.Path, "/espn/media/") || !strings.HasSuffix(u.Path, ".mp4") || seen[value] {
			continue
		}
		seen[value] = true
		variants = append(variants, MediaVariant{URL: value, Label: label})
	}
	return variants, nil
}
