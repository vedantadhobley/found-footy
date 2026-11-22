// Media policy tests deny missing context and keep unsafe/raw delivery locators out of candidates.
package espn

import (
	"reflect"
	"testing"
	"time"
)

// TestMediaEligibilityHonorsCountryDeviceAndWindow exercises actual observed policy shapes.
func TestMediaEligibilityHonorsCountryDeviceAndWindow(t *testing.T) {
	clips, err := decodeMedia(nativeBytes(t, mediaDocument()), mediaTestMatch)
	if err != nil {
		t.Fatal(err)
	}
	clip := clips[0]
	start, end := *clip.Embargo, *clip.Expiry
	for _, tc := range []struct {
		name, country, device string
		now                   time.Time
		want                  MediaEligibility
	}{
		{"inside", "US", "desktop", start.Add(time.Second), MediaEligible},
		{"normalized_context", " us ", " Desktop ", start, MediaEligible},
		{"embargo_start_is_inclusive", "US", "desktop", start, MediaEligible},
		{"before_embargo", "US", "desktop", start.Add(-time.Nanosecond), MediaEmbargoed},
		{"expiry_is_exclusive", "US", "desktop", end, MediaExpired},
		{"after_expiry", "US", "desktop", end.Add(time.Second), MediaExpired},
		{"wrong_region", "GB", "desktop", start, MediaRegionRestricted},
		{"wrong_device", "US", "console", start, MediaDeviceRestricted},
		{"missing_region", "", "desktop", start, MediaUnknownContext},
		{"invalid_region", "USA", "desktop", start, MediaUnknownContext},
		{"missing_device", "US", "", start, MediaUnknownContext},
		{"invalid_device", "US", "desktop/private", start, MediaUnknownContext},
		{"missing_now", "US", "desktop", time.Time{}, MediaUnknownContext},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := clip.Eligibility(tc.country, tc.device, tc.now); got != tc.want {
				t.Fatalf("Eligibility=%s, want=%s", got, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		mutate func(*MediaClip)
		want   MediaEligibility
	}{
		{"missing_geo", func(c *MediaClip) { c.GeoRestrictions = nil }, MediaEligible},
		{"missing_device_policy", func(c *MediaClip) { c.DeviceRestrictions = nil }, MediaEligible},
		{"missing_both_policies", func(c *MediaClip) { c.GeoRestrictions, c.DeviceRestrictions = nil, nil }, MediaEligible},
		{"premium", func(c *MediaClip) { value := true; c.Premium = &value }, MediaPremiumRestricted},
		{"not_premium", func(c *MediaClip) { value := false; c.Premium = &value }, MediaEligible},
		{"unsupported_geo", func(c *MediaClip) {
			c.GeoRestrictions = &MediaGeoRestrictions{Type: "regional", Countries: []string{"US"}}
		}, MediaUnsupportedRestriction},
		{"unsupported_device", func(c *MediaClip) {
			c.DeviceRestrictions = &MediaDeviceRestrictions{Type: "regional", Devices: []string{"desktop"}}
		}, MediaUnsupportedRestriction},
		{"blocked_country", func(c *MediaClip) {
			c.GeoRestrictions = &MediaGeoRestrictions{Type: "blacklist", Countries: []string{"US"}}
		}, MediaRegionRestricted},
		{"unblocked_country", func(c *MediaClip) {
			c.GeoRestrictions = &MediaGeoRestrictions{Type: "blacklist", Countries: []string{"GB"}}
		}, MediaEligible},
		{"blocked_device", func(c *MediaClip) {
			c.DeviceRestrictions = &MediaDeviceRestrictions{Type: "blacklist", Devices: []string{"desktop"}}
		}, MediaDeviceRestricted},
		{"unblocked_device", func(c *MediaClip) {
			c.DeviceRestrictions = &MediaDeviceRestrictions{Type: "blacklist", Devices: []string{"handset"}}
		}, MediaEligible},
		{"empty_geo_whitelist", func(c *MediaClip) {
			c.GeoRestrictions = &MediaGeoRestrictions{Type: "whitelist", Countries: []string{}}
		}, MediaRegionRestricted},
		{"empty_device_whitelist", func(c *MediaClip) {
			c.DeviceRestrictions = &MediaDeviceRestrictions{Type: "whitelist", Devices: []string{}}
		}, MediaDeviceRestricted},
		{"no_delivery", func(c *MediaClip) { c.Variants = nil }, MediaNoDelivery},
		{"expiry_only", func(c *MediaClip) { c.Embargo = nil }, MediaEligible},
		{"embargo_only", func(c *MediaClip) { c.Expiry = nil }, MediaEligible},
		{"no_supplied_window", func(c *MediaClip) { c.Embargo, c.Expiry = nil, nil }, MediaEligible},
		{"invalid_window", func(c *MediaClip) { c.Expiry = c.Embargo }, MediaUnknownContext},
		{"zero_embargo", func(c *MediaClip) { c.Embargo = &time.Time{} }, MediaUnknownContext},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := clip
			tc.mutate(&copy)
			if got := copy.Eligibility("US", "desktop", start); got != tc.want {
				t.Fatalf("Eligibility=%s, want=%s", got, tc.want)
			}
		})
	}
}

// TestMediaOptionalPoliciesAndDatesAreNotSynthesized accepts absence but retains its meaning.
func TestMediaOptionalPoliciesAndDatesAreNotSynthesized(t *testing.T) {
	clip := mediaClipDocument()
	clip["geoRestrictions"] = map[string]any{"type": "future_policy", "countries": []string{"US"}}
	clip["deviceRestrictions"] = nil
	clip["timeRestrictions"] = map[string]any{"expirationDate": "2029-07-31T04:00:00Z"}
	got, err := decodeMediaClip(nativeBytes(t, clip), mediaTestMatch)
	if err != nil || got.Embargo != nil || got.Expiry == nil || got.DeviceRestrictions != nil || got.GeoRestrictions.Type != "future_policy" {
		t.Fatalf("optional restrictions changed: %+v, %v", got, err)
	}
	if got.Eligibility("US", "desktop", *got.Expiry) == MediaEligible {
		t.Fatal("unknown policies allowed")
	}
}

// TestMediaDeliverySlotsDoNotInventMeasuredQualityOrUseMezzanine verifies the bounded variant inventory.
func TestMediaDeliverySlotsDoNotInventMeasuredQualityOrUseMezzanine(t *testing.T) {
	defaultURL := "https://espnmedia-cdn.akamaized.net/espn/media/default.mp4?token=keep-this-private"
	hdURL := "https://espnmedia-cdn.akamaized.net/espn/media/hd.mp4"
	fullURL := "https://espnmedia-cdn.akamaized.net/espn/media/full.mp4"
	got, err := mediaVariants(nativeBytes(t, map[string]any{
		"href": defaultURL, "HD": map[string]any{"href": hdURL}, "full": map[string]any{"href": fullURL},
		"mezzanine": map[string]any{"href": "https://espnmedia-cdn.akamaized.net/espn/media/master.mp4"},
		"flash":     map[string]any{"href": "https://espnmedia-cdn.akamaized.net/espn/media/flash.mp4"},
	}))
	want := []MediaVariant{{URL: defaultURL, Label: "default"}, {URL: hdURL, Label: "HD"}, {URL: fullURL, Label: "full"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("variant labels/order/private locators changed or raw sources included")
	}
	for _, raw := range []map[string]any{
		{"$ref": "https://espnmedia-cdn.akamaized.net/espn/media/remote.mp4"},
		{"mezzanine": map[string]any{"href": defaultURL}},
		{"HLS": map[string]any{"href": "https://espnmedia-cdn.akamaized.net/espn/media/playlist.m3u8"}},
		{"HD": map[string]any{"$ref": defaultURL}},
	} {
		got, err := mediaVariants(nativeBytes(t, raw))
		if err != nil || len(got) != 0 {
			t.Fatal("network reference/raw-only document gained delivery authority")
		}
	}
}

// TestMediaRejectsUntrustedDeliveryAndPageURLs prevents source metadata from granting arbitrary network access.
func TestMediaRejectsUntrustedDeliveryAndPageURLs(t *testing.T) {
	for _, address := range []string{
		"http://espnmedia-cdn.akamaized.net/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net.evil.invalid/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net@evil.invalid/espn/media/a.mp4",
		"https://private@espnmedia-cdn.akamaized.net/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net:443/espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/a.mp4#private",
		"https://espnmedia-cdn.akamaized.net/espn/media/../a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/%2e%2e/a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media//a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/a b.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/a.mp4\n",
		"https://espnmedia-cdn.akamaized.net/not-espn/media/a.mp4",
		"https://espnmedia-cdn.akamaized.net/espn/media/a.m3u8",
		"https://watch.auth.api.espn.com/private/asset.mp4",
		"https://127.0.0.1/espn/media/a.mp4",
		"//espnmedia-cdn.akamaized.net/espn/media/a.mp4",
		"/espn/media/a.mp4",
	} {
		got, err := mediaVariants(nativeBytes(t, map[string]any{"href": address}))
		if err != nil || len(got) != 0 {
			t.Fatal("untrusted source gained delivery authority")
		}
	}
	for _, address := range []string{
		"https://www.espn.com/video/clip/_/id/500000010/not-this-clip",
		"https://www.espn.com/video/clip/_/id/50000002/not-this-clip",
		"https://www.espn.com.evil.invalid/video/clip/_/id/50000001",
		"https://www.espn.com/video/clip/_/id/50000001/../50000002",
		"https://watch.auth.api.espn.com/video/clip/_/id/50000001",
	} {
		got, err := mediaPage(nativeBytes(t, map[string]any{"href": address}), "50000001")
		if err != nil || got != "" {
			t.Fatal("unsafe or mismatched public page survived")
		}
	}
}
