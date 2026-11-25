// Exact-media observation contracts separate reusable model inputs from event evaluation.
package vision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// ObservationVersion identifies the first exact-media reuse contract.
	ObservationVersion = 1
	// ObservationSamplerVersion pins the unchanged three chronological JPEG samples.
	ObservationSamplerVersion = "vision-samples-v1"
	// ObservationDecoderVersion pins the complete current model response shape.
	ObservationDecoderVersion = "vision-observations-v1"
	// MaxObservationManifestBytes bounds durable request identity without retaining images.
	MaxObservationManifestBytes = 16 * 1024
	// MaxObservationPolicyBytes bounds reconstructible workflow policy independently of clips.
	MaxObservationPolicyBytes = 48 * 1024
)

// ObservationPolicy retains effective inputs so replacement runs never read new configuration.
// An explicitly disabled v1 policy needs no model contract and cannot authorize reuse.
type ObservationPolicy struct {
	Version          int           `json:"version"`
	Enabled          bool          `json:"enabled"`
	Namespace        string        `json:"namespace"`
	Model            string        `json:"model"`
	ModelRevision    string        `json:"model_revision"`
	Prompt           string        `json:"prompt"`
	Schema           string        `json:"schema"`
	SchemaName       string        `json:"schema_name"`
	SchemaStrict     bool          `json:"schema_strict"`
	Temperature      *float32      `json:"temperature"`
	ReasoningEffort  string        `json:"reasoning_effort"`
	MaxTokens        *int          `json:"max_tokens"`
	Stop             []string      `json:"stop"`
	SamplerVersion   string        `json:"sampler_version"`
	DecoderVersion   string        `json:"decoder_version"`
	FrameFractions   []float64     `json:"frame_fractions"`
	FrameQuality     int           `json:"frame_quality"`
	Evaluator        string        `json:"evaluator"`
	ToleranceMinutes int           `json:"tolerance_minutes"`
	RequestTimeout   time.Duration `json:"request_timeout"`
	ReuseTTL         time.Duration `json:"reuse_ttl"`
	LeaseDuration    time.Duration `json:"lease_duration"`
	RetryInitial     time.Duration `json:"retry_initial"`
	PollInterval     time.Duration `json:"poll_interval"`
	FailureCooldown  time.Duration `json:"failure_cooldown"`
	MaxModelAttempts int           `json:"max_model_attempts"`
}

// Validate rejects incomplete or unbounded enabled policy without quoting private prompt text.
func (p ObservationPolicy) Validate() error {
	if p.Version != ObservationVersion {
		return fmt.Errorf("invalid observation policy version")
	}
	if err := observationJSONBound(p, MaxObservationPolicyBytes); err != nil {
		return err
	}
	if !p.Enabled {
		return nil
	}
	if !observationText(p.Prompt, 16*1024, true) || !json.Valid([]byte(p.Schema)) || len(p.Schema) > 16*1024 ||
		len(strings.TrimSpace(p.Schema)) == 0 || strings.TrimSpace(p.Schema)[0] != '{' {
		return fmt.Errorf("invalid observation prompt or schema")
	}
	if _, err := p.Contract(); err != nil {
		return err
	}
	if !observationText(p.Evaluator, 128, false) || p.ToleranceMinutes < 0 || p.ToleranceMinutes > 10 ||
		p.RequestTimeout <= 0 || p.RequestTimeout > 2*time.Minute || p.ReuseTTL <= 0 || p.ReuseTTL > 24*time.Hour ||
		p.LeaseDuration < p.RequestTimeout+15*time.Second || p.LeaseDuration > 10*time.Minute ||
		p.RetryInitial <= 0 || p.RetryInitial > time.Minute || p.PollInterval <= 0 || p.PollInterval > time.Minute ||
		p.FailureCooldown <= 0 || p.FailureCooldown > 24*time.Hour || p.MaxModelAttempts < 1 || p.MaxModelAttempts > 3 {
		return fmt.Errorf("invalid observation evaluation or retry policy")
	}
	return nil
}

// Contract derives the event-neutral effective model input contract from retained policy.
func (p ObservationPolicy) Contract() (ObservationContract, error) {
	if p.Version != ObservationVersion || !p.Enabled || !json.Valid([]byte(p.Schema)) || p.Prompt == "" {
		return ObservationContract{}, fmt.Errorf("observation policy does not authorize inference")
	}
	c := ObservationContract{
		Namespace: p.Namespace, Model: p.Model, ModelRevision: p.ModelRevision,
		MessageRole: "user", PromptSHA256: observationDigest([]byte(p.Prompt)), SchemaSHA256: observationDigest([]byte(p.Schema)),
		SchemaName: p.SchemaName, SchemaStrict: p.SchemaStrict, Temperature: p.Temperature,
		ReasoningEffort: p.ReasoningEffort, MaxTokens: p.MaxTokens, Stop: p.Stop,
		SamplerVersion: p.SamplerVersion, DecoderVersion: p.DecoderVersion,
		FrameFractions: p.FrameFractions, FrameQuality: p.FrameQuality,
	}
	if err := c.Validate(); err != nil {
		return ObservationContract{}, err
	}
	return c, nil
}

// Fingerprint identifies the full pinned policy, including event evaluation and finite retries.
func (p ObservationPolicy) Fingerprint() (string, error) {
	if err := p.Validate(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("encode observation policy")
	}
	return observationDigest(raw), nil
}

// Equal compares immutable policies by value, including omitted versus explicit request controls.
func (p ObservationPolicy) Equal(other ObservationPolicy) bool {
	return reflect.DeepEqual(p, other)
}

// ObservationContract contains only controls that can affect generic model observations.
// Event clocks, tolerance, source IDs and graph decisions deliberately live elsewhere.
type ObservationContract struct {
	Namespace       string    `json:"namespace"`
	Model           string    `json:"model"`
	ModelRevision   string    `json:"model_revision"`
	MessageRole     string    `json:"message_role"`
	PromptSHA256    string    `json:"prompt_sha256"`
	SchemaSHA256    string    `json:"schema_sha256"`
	SchemaName      string    `json:"schema_name"`
	SchemaStrict    bool      `json:"schema_strict"`
	Temperature     *float32  `json:"temperature"`
	ReasoningEffort string    `json:"reasoning_effort"`
	MaxTokens       *int      `json:"max_tokens"`
	Stop            []string  `json:"stop"`
	SamplerVersion  string    `json:"sampler_version"`
	DecoderVersion  string    `json:"decoder_version"`
	FrameFractions  []float64 `json:"frame_fractions"`
	FrameQuality    int       `json:"frame_quality"`
}

// Validate keeps reusable request identities bounded without interpreting model-owned revisions.
func (c ObservationContract) Validate() error {
	if !observationText(c.Namespace, 512, false) || strings.IndexFunc(c.Namespace, unicode.IsSpace) >= 0 {
		return fmt.Errorf("invalid observation gateway namespace")
	}
	if strings.Contains(c.Namespace, "://") {
		gateway, err := url.Parse(c.Namespace)
		if err != nil || gateway.Host == "" || (gateway.Scheme != "http" && gateway.Scheme != "https") ||
			gateway.User != nil || gateway.RawQuery != "" || gateway.Fragment != "" {
			return fmt.Errorf("observation gateway identity must not contain credentials or locators")
		}
	}
	for _, value := range []string{c.Model, c.ModelRevision, c.SchemaName, c.SamplerVersion, c.DecoderVersion} {
		if !observationText(value, 256, false) {
			return fmt.Errorf("invalid observation contract identity")
		}
	}
	if c.MessageRole != "user" || !observationHex(c.PromptSHA256, 32) || !observationHex(c.SchemaSHA256, 32) ||
		c.FrameQuality < 1 || c.FrameQuality > 31 || len(c.FrameFractions) != 3 {
		return fmt.Errorf("invalid observation request or sampling contract")
	}
	for i, fraction := range c.FrameFractions {
		if math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction <= 0 || fraction >= 1 ||
			i > 0 && fraction <= c.FrameFractions[i-1] {
			return fmt.Errorf("invalid observation sample fractions")
		}
	}
	if c.Temperature != nil && (math.IsNaN(float64(*c.Temperature)) || math.IsInf(float64(*c.Temperature), 0) || *c.Temperature < 0 || *c.Temperature > 2) {
		return fmt.Errorf("invalid observation temperature")
	}
	switch c.ReasoningEffort {
	case "", "none", "low", "medium", "high":
	default:
		return fmt.Errorf("invalid observation reasoning control")
	}
	if c.MaxTokens != nil && (*c.MaxTokens < 1 || *c.MaxTokens > 1<<20) || len(c.Stop) > 16 {
		return fmt.Errorf("invalid observation output controls")
	}
	for _, stop := range c.Stop {
		if !observationText(stop, 256, true) {
			return fmt.Errorf("invalid observation stop control")
		}
	}
	return nil
}

// ObservationImage records the exact bytes and MIME type sent at one ordered sample position.
type ObservationImage struct {
	SHA256   string `json:"sha256"`
	MIMEType string `json:"mime_type"`
}

// ObservationManifest requires full-media identity even when another video's samples coincide.
type ObservationManifest struct {
	Version       int                 `json:"version"`
	MediaIdentity string              `json:"media_identity"`
	Contract      ObservationContract `json:"contract"`
	Images        []ObservationImage  `json:"images"`
}

// Validate rejects partial identities, unsupported media versions and non-JPEG current inputs.
func (m ObservationManifest) Validate() error {
	if m.Version != ObservationVersion || !validObservationMediaIdentity(m.MediaIdentity) || len(m.Images) != 3 {
		return fmt.Errorf("invalid observation media or image identity")
	}
	if err := m.Contract.Validate(); err != nil {
		return err
	}
	for _, image := range m.Images {
		if !observationHex(image.SHA256, 32) || image.MIMEType != "image/jpeg" {
			return fmt.Errorf("invalid observation image digest or media type")
		}
	}
	return observationJSONBound(m, MaxObservationManifestBytes)
}

// Key hashes a fixed struct encoding and namespace; no unordered map or ambiguous concatenation participates.
func (m ObservationManifest) Key() (string, error) {
	if err := m.Validate(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return "", fmt.Errorf("encode observation manifest")
	}
	return observationDigest(append([]byte("found-footy/vision-observation/v1\x00"), raw...)), nil
}

// ObservationMediaIdentity prefers the existing versioned encoded-media identity; only absence permits MD5 fallback.
func ObservationMediaIdentity(rawMD5, fingerprint string) (string, error) {
	if fingerprint != "" {
		identity := "encoded:" + fingerprint
		if !validObservationMediaIdentity(identity) {
			return "", fmt.Errorf("invalid versioned exact-media identity")
		}
		return identity, nil
	}
	if !observationHex(rawMD5, 16) {
		return "", fmt.Errorf("invalid raw media identity")
	}
	return "raw-md5:" + rawMD5, nil
}

// validObservationMediaIdentity mirrors the two existing media versions without introducing a video-package cycle.
func validObservationMediaIdentity(identity string) bool {
	if strings.HasPrefix(identity, "raw-md5:") {
		return observationHex(strings.TrimPrefix(identity, "raw-md5:"), 16)
	}
	for _, prefix := range []string{"encoded:media-v1:", "encoded:media-v2:"} {
		if strings.HasPrefix(identity, prefix) {
			return observationHex(strings.TrimPrefix(identity, prefix), 32)
		}
	}
	return false
}

// observationDigest is the lowercase representation used by every observation identity.
func observationDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

// observationHex rejects aliases so equal identities always have equal durable keys.
func observationHex(value string, bytes int) bool {
	if len(value) != bytes*2 || strings.ToLower(value) != value {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == bytes
}

// observationText permits prompt whitespace only when it is part of a bounded effective request.
func observationText(value string, limit int, multiline bool) bool {
	return value != "" && len(value) <= limit && utf8.ValidString(value) && strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsControl(r) && (!multiline || r != '\n' && r != '\t' && r != '\r')
	}) < 0
}

// observationJSONBound enforces the storage boundary with fixed diagnostics.
func observationJSONBound(value any, limit int) error {
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > limit {
		return fmt.Errorf("observation payload is not bounded JSON")
	}
	return nil
}
