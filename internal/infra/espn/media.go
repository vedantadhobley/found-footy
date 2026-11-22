// Media acquisition isolates optional highlight metadata from authoritative football observations.
package espn

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// MediaClip is one ESPN video identity with source-reported match/play binding.
// It is not proof of an incident match, playable bytes, or permission to rehost.
type MediaClip struct {
	ID                 string
	MatchID            football.MatchID
	PlayIDs            []football.PlayID
	Title              string
	Description        string
	PageURL            string
	PublishedAt        time.Time
	UpdatedAt          time.Time
	DurationSeconds    float64
	Variants           []MediaVariant
	GeoRestrictions    *MediaGeoRestrictions
	DeviceRestrictions *MediaDeviceRestrictions
	Embargo            *time.Time
	Expiry             *time.Time
	Premium            *bool
}

// MediaVariant retains a private delivery locator. Label names the source slot;
// an HD/full label does not establish measured resolution, bitrate, or quality.
// URLs may contain signed query values and must not enter logs or error text.
type MediaVariant struct {
	URL   string
	Label string
}

// MediaGeoRestrictions preserves ESPN's whitelist/blacklist country policy.
type MediaGeoRestrictions struct {
	Type      string
	Countries []string
}

// MediaDeviceRestrictions preserves ESPN's whitelist/blacklist device policy.
type MediaDeviceRestrictions struct {
	Type    string
	Devices []string
}

// MediaEligibility is a bounded reason why metadata can or cannot be used now.
type MediaEligibility string

const (
	MediaEligible               MediaEligibility = "eligible"
	MediaUnknownContext         MediaEligibility = "unknown_context"
	MediaRegionRestricted       MediaEligibility = "region_restricted"
	MediaDeviceRestricted       MediaEligibility = "device_restricted"
	MediaEmbargoed              MediaEligibility = "embargoed"
	MediaExpired                MediaEligibility = "expired"
	MediaUnsupportedRestriction MediaEligibility = "unsupported_restriction"
	MediaNoDelivery             MediaEligibility = "no_delivery"
	MediaPremiumRestricted      MediaEligibility = "premium_restricted"
)

// HasPlay requires an explicit native play binding; titles never establish one.
func (c MediaClip) HasPlay(id football.PlayID) bool {
	if !readerMatchPattern.MatchString(string(id)) {
		return false
	}
	for _, play := range c.PlayIDs {
		if play == id {
			return true
		}
	}
	return false
}

// Media reads the fixed summary route once without following source-provided
// references, redirects, authentication endpoints, or the returned media URLs.
// A successful empty inventory differs from missing/malformed video metadata.
func (c *ScheduleClient) Media(ctx context.Context, matchID football.MatchID) ([]MediaClip, error) {
	if !readerMatchPattern.MatchString(string(matchID)) {
		return nil, &ScheduleError{Reason: ScheduleInvalidRequest, Stage: "media"}
	}
	query := url.Values{"event": {string(matchID)}}
	raw, err := c.get(ctx, scheduleSiteBase+"all/summary?"+query.Encode(), "media")
	if err != nil {
		return nil, err
	}
	return decodeMedia(raw, matchID)
}

// Eligibility applies explicit source restrictions to the operator-supplied
// location/device context. Absent policy fields remain absent; they do not prove
// worldwide rights or playback availability, but allow an ordinary unauthenticated
// attempt in the supplied context. Explicit policies and premium flags govern it.
// Each supplied time boundary is honored. This method does not fetch.
func (c MediaClip) Eligibility(country, device string, now time.Time) MediaEligibility {
	if now.IsZero() {
		return MediaUnknownContext
	}
	country, device = strings.ToUpper(strings.TrimSpace(country)), strings.ToLower(strings.TrimSpace(device))
	if !mediaCountry(country) || !mediaToken(device) {
		return MediaUnknownContext
	}
	if c.Premium != nil && *c.Premium {
		return MediaPremiumRestricted
	}
	if (c.GeoRestrictions != nil && !mediaRestrictionType(c.GeoRestrictions.Type)) ||
		(c.DeviceRestrictions != nil && !mediaRestrictionType(c.DeviceRestrictions.Type)) {
		return MediaUnsupportedRestriction
	}
	if (c.Embargo != nil && c.Embargo.IsZero()) || (c.Expiry != nil && c.Expiry.IsZero()) ||
		(c.Embargo != nil && c.Expiry != nil && !c.Expiry.After(*c.Embargo)) {
		return MediaUnknownContext
	}
	if c.Embargo != nil && now.Before(*c.Embargo) {
		return MediaEmbargoed
	}
	if c.Expiry != nil && !now.Before(*c.Expiry) {
		return MediaExpired
	}
	if c.GeoRestrictions != nil && !mediaPermitted(c.GeoRestrictions.Type, c.GeoRestrictions.Countries, country) {
		return MediaRegionRestricted
	}
	if c.DeviceRestrictions != nil && !mediaPermitted(c.DeviceRestrictions.Type, c.DeviceRestrictions.Devices, device) {
		return MediaDeviceRestricted
	}
	if len(c.Variants) == 0 {
		return MediaNoDelivery
	}
	return MediaEligible
}

// mediaRestrictionType recognizes only policy types verified in this adapter.
func mediaRestrictionType(value string) bool { return value == "whitelist" || value == "blacklist" }

// mediaPermitted evaluates exact source entries without inventing region aliases.
func mediaPermitted(kind string, entries []string, value string) bool {
	found := false
	for _, entry := range entries {
		if entry == value {
			found = true
			break
		}
	}
	return (kind == "whitelist" && found) || (kind == "blacklist" && !found)
}

// mediaCountry limits geography context to explicit two-letter country codes.
func mediaCountry(value string) bool {
	return len(value) == 2 && value[0] >= 'A' && value[0] <= 'Z' && value[1] >= 'A' && value[1] <= 'Z'
}

// mediaToken bounds source policy and device vocabulary without interpreting it.
func mediaToken(value string) bool {
	if len(value) == 0 || len(value) > 32 {
		return false
	}
	for _, char := range value {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '_' && char != '-' {
			return false
		}
	}
	return true
}
