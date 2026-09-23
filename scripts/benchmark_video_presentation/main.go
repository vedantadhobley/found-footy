// Command benchmark_video_presentation screens Gemma 4 12B on fixed local presentation evidence without production access.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

const requiredModel = "gemma-4-12b"

const prompt = `The three images are chronological stills from ONE video clip. Report visible presentation evidence only. Do not rate overall quality, choose a preferred clip, identify the football event, or infer who created an ambiguous graphic.

Persistence is strict cross-frame evidence: call an element persistent only when the SAME SPATIAL ELEMENT is visible in ALL THREE images. Text or numbers inside one scorebug may change while the element persists. An element visible in only one or two images is transient. Never copy an absent element into another image.

A structural presentation frame is a SUBSTANTIAL graphical region that permanently surrounds, reduces, masks, or insets the playing picture. The structural_frame field describes a PERSISTENT frame only: use structural_frame only when the same structural element exists in all three images; otherwise use none. A normal full-screen broadcast with a scorebug or small logo has no structural frame. Plain black padding alone is not a graphical frame. Classify a persistent structural frame's origin as native_broadcast, third_party_editorial, or unknown; use not_applicable when there is no persistent structural frame.

List persistent marks separately. A scorebug displays score/time. A broadcaster_brand is a native channel or rights-holder logo. A third_party_watermark is stable attribution or branding added outside the native broadcast; attribution such as an account name, site name, or "follow me" remains a watermark even when it has several words or lines. An editorial_overlay is a stable added graphic whose primary purpose is not attribution or branding, and which is not a structural frame. Use unknown when the kind or origin is ambiguous. Preserve only clearly readable visible text; otherwise use null.

Capture type describes the video source visible in the images. Use camera_filming_display only for evidence such as a visible display boundary, reflections, perspective distortion, moire, or surrounding physical scene. Use software_player_capture only for visible player or device UI. Large dimensions alone are not evidence. Return direct_broadcast when the images show ordinary broadcast footage without those capture cues; otherwise unknown.

Set transient_graphics_present only when a PRESENTATION GRAPHIC layered over the footage appears in fewer than all three images. Changing time, score, or other content inside one persistent scorebug does not make that scorebug transient. Stadium advertising, field markings, players, crowd, and other content inside the underlying video scene are not presentation graphics. Describe only the entering or disappearing overlay element. Return every required field and no extra fields.`

var responseSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["capture_type", "capture_evidence", "structural_frame", "persistent_marks", "transient_graphics_present", "transient_graphics"],
  "properties": {
    "capture_type": {"type": "string", "enum": ["direct_broadcast", "camera_filming_display", "software_player_capture", "stadium_or_fan_camera", "unknown"]},
    "capture_evidence": {"type": "array", "maxItems": 5, "items": {"type": "string"}},
    "structural_frame": {
      "type": "object",
      "additionalProperties": false,
      "required": ["kind", "origin", "locations", "evidence"],
      "properties": {
        "kind": {"type": "string", "enum": ["none", "structural_frame"]},
        "origin": {"type": "string", "enum": ["native_broadcast", "third_party_editorial", "unknown", "not_applicable"]},
        "locations": {"type": "array", "uniqueItems": true, "items": {"type": "string", "enum": ["top", "bottom", "left", "right", "multiple"]}},
        "evidence": {"type": "array", "maxItems": 5, "items": {"type": "string"}}
      }
    },
    "persistent_marks": {
      "type": "array",
      "maxItems": 12,
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["kind", "location", "visible_text", "evidence"],
        "properties": {
          "kind": {"type": "string", "enum": ["scorebug", "broadcaster_brand", "third_party_watermark", "editorial_overlay", "unknown"]},
          "location": {"type": "string", "enum": ["top_left", "top_center", "top_right", "center", "bottom_left", "bottom_center", "bottom_right", "multiple"]},
          "visible_text": {"type": ["string", "null"]},
          "evidence": {"type": "string"}
        }
      }
    },
    "transient_graphics_present": {"type": "boolean"},
    "transient_graphics": {"type": "array", "maxItems": 8, "items": {"type": "string"}}
  }
}`)

// persistentMark is one cross-frame presentation element retained by the model.
type persistentMark struct {
	Kind        string  `json:"kind"`
	Location    string  `json:"location"`
	VisibleText *string `json:"visible_text"`
	Evidence    string  `json:"evidence"`
}

// observation is the model-owned structured presentation evidence.
type observation struct {
	CaptureType     string   `json:"capture_type"`
	CaptureEvidence []string `json:"capture_evidence"`
	StructuralFrame struct {
		Kind      string   `json:"kind"`
		Origin    string   `json:"origin"`
		Locations []string `json:"locations"`
		Evidence  []string `json:"evidence"`
	} `json:"structural_frame"`
	PersistentMarks          []persistentMark `json:"persistent_marks"`
	TransientGraphicsPresent bool             `json:"transient_graphics_present"`
	TransientGraphics        []string         `json:"transient_graphics"`
}

// markExpectation checks one required persistent classification and optional literal text fragment.
type markExpectation struct {
	Kind         string `json:"kind"`
	TextContains string `json:"text_contains"`
}

// expectations are held out of the request and scored only after inference.
type expectations struct {
	CaptureType             string            `json:"capture_type"`
	StructuralFrame         string            `json:"structural_frame"`
	TransientGraphics       *bool             `json:"transient_graphics"`
	RequiredMarks           []markExpectation `json:"required_marks"`
	ForbiddenPersistentText []string          `json:"forbidden_persistent_text"`
}

// sample fixes input bytes and review provenance before the first request.
type sample struct {
	Name       string       `json:"name"`
	Provenance string       `json:"provenance"`
	Images     []string     `json:"images"`
	Gold       expectations `json:"gold"`
}

// result preserves every success or failure without retrying for another answer.
type result struct {
	Name            string              `json:"name"`
	Provenance      string              `json:"provenance"`
	ReasoningEffort llm.ReasoningEffort `json:"reasoning_effort"`
	PromptSHA256    string              `json:"prompt_sha256"`
	SchemaSHA256    string              `json:"schema_sha256"`
	ImageSHA256     []string            `json:"image_sha256"`
	Model           string              `json:"model,omitempty"`
	ElapsedMS       int64               `json:"elapsed_ms"`
	Usage           llm.Usage           `json:"usage"`
	Error           string              `json:"error,omitempty"`
	Observation     observation         `json:"observation"`
	Differences     []string            `json:"differences,omitempty"`
}

// digest binds a report record to literal prompt, schema, manifest and image bytes.
func digest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

// reasoningModes expands the explicit comparison without adding concurrency.
func reasoningModes(value string) ([]llm.ReasoningEffort, error) {
	switch value {
	case "none":
		return []llm.ReasoningEffort{llm.ReasoningEffortNone}, nil
	case "high":
		return []llm.ReasoningEffort{llm.ReasoningEffortHigh}, nil
	case "both":
		return []llm.ReasoningEffort{llm.ReasoningEffortNone, llm.ReasoningEffortHigh}, nil
	default:
		return nil, fmt.Errorf("reasoning must be none, high, or both")
	}
}

// differences reports only explicitly annotated expectations.
func differences(gold expectations, got observation) []string {
	var out []string
	if gold.CaptureType != "" && gold.CaptureType != got.CaptureType {
		out = append(out, fmt.Sprintf("capture_type: want %s, got %s", gold.CaptureType, got.CaptureType))
	}
	if gold.StructuralFrame != "" && gold.StructuralFrame != got.StructuralFrame.Kind {
		out = append(out, fmt.Sprintf("structural_frame: want %s, got %s", gold.StructuralFrame, got.StructuralFrame.Kind))
	}
	if gold.TransientGraphics != nil && *gold.TransientGraphics != got.TransientGraphicsPresent {
		out = append(out, fmt.Sprintf("transient_graphics: want %t, got %t", *gold.TransientGraphics, got.TransientGraphicsPresent))
	}
	for _, required := range gold.RequiredMarks {
		found := false
		for _, mark := range got.PersistentMarks {
			text := ""
			if mark.VisibleText != nil {
				text = *mark.VisibleText
			}
			if mark.Kind == required.Kind && (required.TextContains == "" || strings.Contains(strings.ToLower(text), strings.ToLower(required.TextContains))) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, fmt.Sprintf("missing persistent mark %s containing %q", required.Kind, required.TextContains))
		}
	}
	for _, forbidden := range gold.ForbiddenPersistentText {
		for _, mark := range got.PersistentMarks {
			if mark.VisibleText != nil && strings.Contains(strings.ToLower(*mark.VisibleText), strings.ToLower(forbidden)) {
				out = append(out, fmt.Sprintf("transient text %q reported persistent", forbidden))
			}
		}
	}
	return out
}

// validateObservation defends against adapters that do not enforce the supplied schema.
func validateObservation(got observation) error {
	allowedCapture := map[string]bool{"direct_broadcast": true, "camera_filming_display": true, "software_player_capture": true, "stadium_or_fan_camera": true, "unknown": true}
	allowedFrames := map[string]bool{"none": true, "structural_frame": true}
	if !allowedCapture[got.CaptureType] || !allowedFrames[got.StructuralFrame.Kind] {
		return fmt.Errorf("response contains an unknown enum")
	}
	return nil
}

// run preloads every image and opens the output before making bounded sequential calls.
func run() error {
	manifestPath := flag.String("manifest", "", "local JSON sample manifest")
	outputPath := flag.String("output", "", "new NDJSON report path")
	endpoint := flag.String("endpoint", "", "explicit published model gateway")
	model := flag.String("model", "", "must be gemma-4-12b")
	reasoning := flag.String("reasoning", "both", "none, high, or both")
	runModel := flag.Bool("run-model", false, "make bounded sequential inference requests")
	flag.Parse()
	if !*runModel || *manifestPath == "" || *outputPath == "" || *endpoint == "" || *model == "" {
		return fmt.Errorf("require --run-model, --manifest, --output, --endpoint and --model")
	}
	if *model != requiredModel {
		return fmt.Errorf("this benchmark is pinned to %s", requiredModel)
	}
	modes, err := reasoningModes(*reasoning)
	if err != nil {
		return err
	}
	manifest, err := os.ReadFile(*manifestPath)
	if err != nil {
		return err
	}
	if len(manifest) > 64<<10 {
		return fmt.Errorf("manifest exceeds 64 KiB")
	}
	var samples []sample
	if err := json.Unmarshal(manifest, &samples); err != nil {
		return err
	}
	if len(samples) == 0 || len(samples) > 12 {
		return fmt.Errorf("require 1-12 samples")
	}
	images := make([][]llm.ChatImage, len(samples))
	hashes := make([][]string, len(samples))
	names := make(map[string]bool, len(samples))
	for i, sample := range samples {
		if sample.Name == "" || sample.Provenance == "" || names[sample.Name] || len(sample.Images) != 3 {
			return fmt.Errorf("invalid or duplicate sample %q", sample.Name)
		}
		names[sample.Name] = true
		for _, path := range sample.Images {
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			mime := http.DetectContentType(body)
			if len(body) > 16<<20 || (mime != "image/jpeg" && mime != "image/png") {
				return fmt.Errorf("invalid or oversized image %s", path)
			}
			images[i] = append(images[i], llm.ChatImage{Data: body, MimeType: mime})
			hashes[i] = append(hashes[i], digest(body))
		}
	}
	file, err := os.OpenFile(*outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	registry := metrics.New()
	log := logging.New(config.ObservabilityConfig{LogLevel: "ERROR"}, registry)
	client, err := llm.NewClient(context.Background(), config.LLMConfig{
		Endpoint: *endpoint, APIVersionPath: "/v1", APIKey: "not-required", ChatModel: *model,
		ChatConcurrencyCap: 1, ConnectTimeout: 10 * time.Second, RequestTimeout: 60 * time.Second,
	}, llm.RegisterMetrics(registry, log))
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	if err := encoder.Encode(map[string]any{
		"manifest_sha256": digest(manifest), "prompt_sha256": digest([]byte(prompt)), "schema_sha256": digest(responseSchema),
		"requested_model": *model, "reasoning": *reasoning, "temperature": 0, "request_timeout_seconds": 60,
		"planned_calls": len(samples) * len(modes),
	}); err != nil {
		return err
	}
	temperature := float32(0)
	for i, sample := range samples {
		for _, effort := range modes {
			record := result{Name: sample.Name, Provenance: sample.Provenance, ReasoningEffort: effort,
				PromptSHA256: digest([]byte(prompt)), SchemaSHA256: digest(responseSchema), ImageSHA256: hashes[i]}
			request := llm.ChatRequest{
				Messages:    []llm.ChatMessage{{Role: llm.RoleUser, Content: prompt, Images: images[i]}},
				Temperature: &temperature, ReasoningEffort: effort,
				ResponseFormat: &llm.ResponseFormat{JSONSchema: &llm.JSONSchema{Name: "video_presentation", Schema: responseSchema, Strict: true}},
			}
			started := time.Now()
			response, requestErr := client.Chat(context.Background(), request)
			record.ElapsedMS = time.Since(started).Milliseconds()
			if requestErr != nil {
				record.Error = requestErr.Error()
			} else {
				record.Model = response.Model
				record.Usage = response.Usage
				if err := json.Unmarshal([]byte(response.Content), &record.Observation); err != nil {
					record.Error = "invalid JSON response"
				} else if err := validateObservation(record.Observation); err != nil {
					record.Error = err.Error()
				} else {
					record.Differences = differences(sample.Gold, record.Observation)
				}
			}
			if err := encoder.Encode(record); err != nil {
				return err
			}
			if err := file.Sync(); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "%s reasoning=%s completed; error=%t differences=%d\n", sample.Name, effort, record.Error != "", len(record.Differences))
		}
	}
	return encoder.Encode(map[string]any{"complete": true, "calls": len(samples) * len(modes)})
}

// main exits nonzero unless the bounded run reaches an explicit completion record.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
