// Durable candidate bindings preserve their own media, staging and evaluation context across failed runs.
package vision

import (
	"fmt"
	"math"
	"reflect"
	"strings"

	"github.com/google/uuid"
)

// MaxObservationBindingBytes bounds a candidate's policy and dense-hash recovery receipt.
const MaxObservationBindingBytes = 512 * 1024

// ObservationClip retains primitive video evidence without importing the video package that owns accepted evidence.
type ObservationClip struct {
	MD5              string   `json:"md5"`
	MediaFingerprint string   `json:"media_fingerprint"`
	StagingKey       string   `json:"staging_key"`
	HashVersion      string   `json:"hash_version"`
	FrameHashes      []uint64 `json:"frame_hashes"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	DurationMS       int      `json:"duration_ms"`
	SizeBytes        int64    `json:"size_bytes"`
	Bitrate          *int     `json:"bitrate"`
	FrameRate        *float64 `json:"frame_rate"`
}

// Validate permits only complete post-filter clips and relative, non-locator staging keys.
func (c ObservationClip) Validate() error {
	if !observationHex(c.MD5, 16) || !safeObservationStagingKey(c.StagingKey) || !observationText(c.HashVersion, 256, false) ||
		len(c.FrameHashes) == 0 || len(c.FrameHashes) > 20000 || c.Width <= 0 || c.Height <= 0 || c.DurationMS <= 0 || c.SizeBytes <= 0 {
		return fmt.Errorf("invalid observation clip evidence")
	}
	if _, err := ObservationMediaIdentity(c.MD5, c.MediaFingerprint); err != nil {
		return err
	}
	if c.Bitrate != nil && *c.Bitrate < 0 || c.FrameRate != nil &&
		(math.IsNaN(*c.FrameRate) || math.IsInf(*c.FrameRate, 0) || *c.FrameRate <= 0) {
		return fmt.Errorf("invalid observation clip rate evidence")
	}
	return nil
}

// ObservationBinding associates generic observations with one caller's exact, immutable processing receipt.
type ObservationBinding struct {
	Version        int                 `json:"version"`
	EventID        uuid.UUID           `json:"event_id"`
	FixtureID      int64               `json:"fixture_id"`
	TweetURL       string              `json:"tweet_url"`
	ObservationID  uuid.UUID           `json:"observation_id"`
	Key            string              `json:"key"`
	Policy         ObservationPolicy   `json:"policy"`
	Manifest       ObservationManifest `json:"manifest"`
	Clip           ObservationClip     `json:"clip"`
	FramePositions []float64           `json:"frame_positions_seconds"`
	Expected       Expected            `json:"expected"`
}

// Validate requires a generation after its atomic candidate/observation binding commits.
func (b ObservationBinding) Validate() error {
	if b.ObservationID == uuid.Nil {
		return fmt.Errorf("missing observation generation")
	}
	return b.ValidatePrepared()
}

// ValidatePrepared validates inputs before PostgreSQL assigns or joins a generation atomically.
func (b ObservationBinding) ValidatePrepared() error {
	if b.Version != ObservationVersion || b.EventID == uuid.Nil || b.FixtureID <= 0 ||
		!observationText(b.TweetURL, 8192, false) || !b.Policy.Enabled || b.Expected.Elapsed < 0 || b.Expected.Extra < 0 {
		return fmt.Errorf("invalid observation candidate or evaluation binding")
	}
	if err := b.Policy.Validate(); err != nil {
		return err
	}
	if err := b.Clip.Validate(); err != nil {
		return err
	}
	key, err := b.Manifest.Key()
	if err != nil || b.Key != key {
		return fmt.Errorf("observation binding does not match its exact input key")
	}
	identity, err := ObservationMediaIdentity(b.Clip.MD5, b.Clip.MediaFingerprint)
	if err != nil || identity != b.Manifest.MediaIdentity {
		return fmt.Errorf("observation binding describes different exact media")
	}
	contract, err := b.Policy.Contract()
	if err != nil || !reflect.DeepEqual(contract, b.Manifest.Contract) {
		return fmt.Errorf("observation binding does not match its pinned contract")
	}
	if err := validateObservationPositions(b.FramePositions); err != nil {
		return err
	}
	// Duration is stored at millisecond precision; the original probe can have
	// sub-millisecond precision. Preserve caller positions rather than derive
	// another video's timing from a shared result.
	if b.FramePositions[2] > float64(b.Clip.DurationMS)/1000+0.001 {
		return fmt.Errorf("observation samples exceed the caller's duration")
	}
	return observationJSONBound(b, MaxObservationBindingBytes)
}

// validateObservationPositions checks chronological caller-owned timestamps without recomputing sampling.
func validateObservationPositions(positions []float64) error {
	if len(positions) != 3 {
		return fmt.Errorf("observation requires three sampling positions")
	}
	for i, position := range positions {
		if math.IsNaN(position) || math.IsInf(position, 0) || position < 0 || i > 0 && position <= positions[i-1] {
			return fmt.Errorf("invalid observation sampling positions")
		}
	}
	return nil
}

// safeObservationStagingKey refuses signed locators and traversal while retaining existing relative object keys.
func safeObservationStagingKey(key string) bool {
	if !observationText(key, 4096, false) || strings.HasPrefix(key, "/") || strings.ContainsAny(key, "\\?#") || strings.Contains(key, "://") {
		return false
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
