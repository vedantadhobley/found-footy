// Command benchmark_vision_contract compares the current clock-only vision contract with a bounded combined clock/presentation candidate.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

const requiredModel = "gemma-4-12b"

// presentationPrompt adds only evidence needed by a later quality selector. It
// deliberately asks for no preference, score, prose evidence or event identity.
const presentationPrompt = `

Also report one presentation object for the clip as a whole. Use all three images only as visible cross-frame evidence. Do not rate quality, choose a preferred clip, identify the event, or infer who created an ambiguous graphic.

- capture_type: camera_filming_display only when a camera is visibly pointed at a TV/monitor (display boundary, reflection, perspective distortion, moire, or surrounding room); software_player_capture only when player/device UI is visible; stadium_or_fan_camera for a camera filming the real pitch directly; direct_broadcast for ordinary broadcast footage without those cues; otherwise unknown. Large dimensions alone prove nothing.
- structural_frame: a substantial PERSISTENT graphical region that surrounds, reduces, masks, or insets the playing picture. It is persistent only when the SAME SPATIAL ELEMENT exists in all three images. A scorebug, small logo, plain black padding, stadium advertising, replay wipe, or graphic visible in fewer than all three images is not a structural frame. Report its origin and occupied edges; use none/not_applicable/[] when absent.
- persistent_marks: stable elements visible in the same location in all three images. A scorebug shows score/time. broadcaster_brand is a native channel or rights-holder logo. third_party_watermark is stable attribution or branding added outside the native broadcast. A stable hashtag, account handle, site name, multi-line attribution, or "follow me" text is a third_party_watermark, not an editorial_overlay. editorial_overlay is another stable added graphic whose primary purpose is not attribution or branding. Use unknown when ambiguous. Changing text inside one stable scorebug does not make it transient. Return kind and location only; do not transcribe text or add explanations.

Finish the three frame transcriptions under the existing rules independently of this clip-wide task. period_label requires visible text inside the scorebug, adjacent to or grouped with the main timer, that explicitly denotes a half or period. Never put a score digit, team abbreviation, league name, pitch-side advertising, added-time allowance, watermark, branding, or other presentation text into period_label. Return the existing three frame objects plus the one presentation object. Return every required field and no extra fields.`

// mark is one persistent presentation element reduced to the two facts needed
// by selection policy.
type mark struct {
	Kind     string `json:"kind"`
	Location string `json:"location"`
}

// presentationObservation is clip-wide evidence derived from all three frames.
type presentationObservation struct {
	CaptureType     string `json:"capture_type"`
	StructuralFrame struct {
		Kind      string   `json:"kind"`
		Origin    string   `json:"origin"`
		Locations []string `json:"locations"`
	} `json:"structural_frame"`
	PersistentMarks []mark `json:"persistent_marks"`
}

// combinedResponse is the candidate wire shape. Frame decoding is still
// delegated to the production decoder after the presentation field is removed.
type combinedResponse struct {
	Frames       json.RawMessage         `json:"frames"`
	Presentation presentationObservation `json:"presentation"`
}

// presentationExpectation is held out of inference. Empty values are not scored.
type presentationExpectation struct {
	CaptureType     string `json:"capture_type"`
	StructuralFrame string `json:"structural_frame"`
	RequiredMarks   []mark `json:"required_marks"`
}

// sample binds local image bytes and optional post-inference gold.
type sample struct {
	Name         string                     `json:"name"`
	Provenance   string                     `json:"provenance"`
	Images       []string                   `json:"images"`
	Expected     *dvision.Expected          `json:"expected,omitempty"`
	TimingGold   []dvision.FrameObservation `json:"timing_gold,omitempty"`
	Presentation *presentationExpectation   `json:"presentation_gold,omitempty"`
}

// result retains failures and the evidence needed to compare candidate cost and behavior.
type result struct {
	Name                    string                     `json:"name"`
	Variant                 string                     `json:"variant"`
	Provenance              string                     `json:"provenance"`
	PromptSHA256            string                     `json:"prompt_sha256"`
	SchemaSHA256            string                     `json:"schema_sha256"`
	ImageSHA256             []string                   `json:"image_sha256"`
	Model                   string                     `json:"model,omitempty"`
	ElapsedMS               int64                      `json:"elapsed_ms"`
	Usage                   llm.Usage                  `json:"usage"`
	Error                   string                     `json:"error,omitempty"`
	RawResponse             json.RawMessage            `json:"raw_response,omitempty"`
	Frames                  []dvision.FrameObservation `json:"frames,omitempty"`
	Evaluation              *dvision.Evaluation        `json:"evaluation,omitempty"`
	TimingDifferences       []string                   `json:"timing_differences,omitempty"`
	Presentation            *presentationObservation   `json:"presentation,omitempty"`
	PresentationDifferences []string                   `json:"presentation_differences,omitempty"`
}

// digest binds reports to exact contracts and input bytes.
func digest(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

// candidateSchema extends the current production schema instead of copying it.
func candidateSchema() (json.RawMessage, error) {
	var schema map[string]any
	if err := json.Unmarshal(dvision.ResponseSchema, &schema); err != nil {
		return nil, err
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("production schema properties changed")
	}
	properties["presentation"] = map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"capture_type", "structural_frame", "persistent_marks"},
		"properties": map[string]any{
			"capture_type": map[string]any{"type": "string", "enum": []string{"direct_broadcast", "camera_filming_display", "software_player_capture", "stadium_or_fan_camera", "unknown"}},
			"structural_frame": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"kind", "origin", "locations"},
				"properties": map[string]any{
					"kind":      map[string]any{"type": "string", "enum": []string{"none", "structural_frame"}},
					"origin":    map[string]any{"type": "string", "enum": []string{"native_broadcast", "third_party_editorial", "unknown", "not_applicable"}},
					"locations": map[string]any{"type": "array", "maxItems": 5, "uniqueItems": true, "items": map[string]any{"type": "string", "enum": []string{"top", "bottom", "left", "right", "multiple"}}},
				},
			},
			"persistent_marks": map[string]any{
				"type": "array", "maxItems": 12,
				"items": map[string]any{
					"type":                 "object",
					"additionalProperties": false,
					"required":             []string{"kind", "location"},
					"properties": map[string]any{
						"kind":     map[string]any{"type": "string", "enum": []string{"scorebug", "broadcaster_brand", "third_party_watermark", "editorial_overlay", "unknown"}},
						"location": map[string]any{"type": "string", "enum": []string{"top_left", "top_center", "top_right", "center", "bottom_left", "bottom_center", "bottom_right", "multiple"}},
					},
				},
			},
		},
	}
	required, ok := schema["required"].([]any)
	if !ok {
		return nil, fmt.Errorf("production schema required list changed")
	}
	schema["required"] = append(required, "presentation")
	return json.Marshal(schema)
}

// decodeCombined rejects unknown top-level fields and passes the frame
// projection through the exact production decoder.
func decodeCombined(body []byte) (dvision.VisionResponse, presentationObservation, error) {
	var wire combinedResponse
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return dvision.VisionResponse{}, presentationObservation{}, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return dvision.VisionResponse{}, presentationObservation{}, fmt.Errorf("combined response contains multiple JSON values")
		}
		return dvision.VisionResponse{}, presentationObservation{}, err
	}
	frameEnvelope, err := json.Marshal(struct {
		Frames json.RawMessage `json:"frames"`
	}{Frames: wire.Frames})
	if err != nil {
		return dvision.VisionResponse{}, presentationObservation{}, err
	}
	frames, err := dvision.DecodeResponse(frameEnvelope)
	if err != nil {
		return dvision.VisionResponse{}, presentationObservation{}, err
	}
	if err := validatePresentation(wire.Presentation); err != nil {
		return dvision.VisionResponse{}, presentationObservation{}, err
	}
	return frames, wire.Presentation, nil
}

// validatePresentation defends against adapters that fail to enforce JSON Schema.
func validatePresentation(got presentationObservation) error {
	captures := map[string]bool{"direct_broadcast": true, "camera_filming_display": true, "software_player_capture": true, "stadium_or_fan_camera": true, "unknown": true}
	frames := map[string]bool{"none": true, "structural_frame": true}
	origins := map[string]bool{"native_broadcast": true, "third_party_editorial": true, "unknown": true, "not_applicable": true}
	if !captures[got.CaptureType] || !frames[got.StructuralFrame.Kind] || !origins[got.StructuralFrame.Origin] {
		return fmt.Errorf("presentation contains an unknown enum")
	}
	if got.StructuralFrame.Kind == "none" && (got.StructuralFrame.Origin != "not_applicable" || len(got.StructuralFrame.Locations) != 0) {
		return fmt.Errorf("absent structural frame has contradictory details")
	}
	return nil
}

// timingDifferences compares literal timing evidence without normalizing away text differences.
func timingDifferences(gold, actual []dvision.FrameObservation) []string {
	if len(gold) == 0 {
		return nil
	}
	if len(gold) != len(actual) {
		return []string{"frame count differs"}
	}
	var out []string
	for i, want := range gold {
		got := actual[i]
		gotPeriod := got.Period
		if gotPeriod == nil && got.PeriodLabel != nil {
			if period, ok := dvision.PeriodFromLabel(*got.PeriodLabel); ok {
				gotPeriod = &period
			}
		}
		fields := []struct {
			name      string
			want, got any
		}{
			{"clock", want.Clock, got.Clock}, {"period", want.Period, gotPeriod},
			{"added", want.Added, got.Added}, {"stoppage_clock", want.StoppageClock, got.StoppageClock},
		}
		for _, field := range fields {
			wantJSON, _ := json.Marshal(field.want)
			gotJSON, _ := json.Marshal(field.got)
			if string(wantJSON) != string(gotJSON) {
				out = append(out, fmt.Sprintf("frame %d %s: want %s, got %s", i+1, field.name, wantJSON, gotJSON))
			}
		}
	}
	return out
}

// presentationDifferences scores only explicit held-out expectations.
func presentationDifferences(gold *presentationExpectation, got presentationObservation) []string {
	if gold == nil {
		return nil
	}
	var out []string
	if gold.CaptureType != "" && gold.CaptureType != got.CaptureType {
		out = append(out, fmt.Sprintf("capture_type: want %s, got %s", gold.CaptureType, got.CaptureType))
	}
	if gold.StructuralFrame != "" && gold.StructuralFrame != got.StructuralFrame.Kind {
		out = append(out, fmt.Sprintf("structural_frame: want %s, got %s", gold.StructuralFrame, got.StructuralFrame.Kind))
	}
	for _, required := range gold.RequiredMarks {
		found := false
		for _, actual := range got.PersistentMarks {
			if required.Kind == actual.Kind && (required.Location == "" || required.Location == actual.Location) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, fmt.Sprintf("missing persistent mark %s at %s", required.Kind, required.Location))
		}
	}
	return out
}

// run preloads every local image, then makes paired sequential calls with no retries.
func run() error {
	manifestPath := flag.String("manifest", "", "local JSON sample manifest")
	outputPath := flag.String("output", "", "new NDJSON report path")
	endpoint := flag.String("endpoint", "", "explicit published model gateway")
	model := flag.String("model", "", "must be gemma-4-12b")
	runModel := flag.Bool("run-model", false, "make bounded sequential inference requests")
	flag.Parse()
	if !*runModel || *manifestPath == "" || *outputPath == "" || *endpoint == "" || *model == "" {
		return fmt.Errorf("require --run-model, --manifest, --output, --endpoint and --model")
	}
	if *model != requiredModel {
		return fmt.Errorf("this benchmark is pinned to %s", requiredModel)
	}
	candidate, err := candidateSchema()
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
		if sample.Name == "" || sample.Provenance == "" || names[sample.Name] || len(sample.Images) != 3 || (len(sample.TimingGold) != 0 && len(sample.TimingGold) != 3) {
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
	combinedPrompt := dvision.DefaultPrompt + presentationPrompt
	if err := encoder.Encode(map[string]any{
		"manifest_sha256": digest(manifest), "baseline_prompt_sha256": digest([]byte(dvision.DefaultPrompt)),
		"baseline_schema_sha256": digest(dvision.ResponseSchema), "candidate_prompt_sha256": digest([]byte(combinedPrompt)),
		"candidate_schema_sha256": digest(candidate), "requested_model": *model, "reasoning": "none",
		"temperature": nil, "request_timeout_seconds": 60, "planned_calls": len(samples) * 2,
	}); err != nil {
		return err
	}
	variants := []struct {
		name, prompt string
		schema       json.RawMessage
		combined     bool
	}{
		{name: "clock_only", prompt: dvision.DefaultPrompt, schema: dvision.ResponseSchema},
		{name: "clock_plus_presentation", prompt: combinedPrompt, schema: candidate, combined: true},
	}
	for i, sample := range samples {
		for _, variant := range variants {
			record := result{Name: sample.Name, Variant: variant.name, Provenance: sample.Provenance,
				PromptSHA256: digest([]byte(variant.prompt)), SchemaSHA256: digest(variant.schema), ImageSHA256: hashes[i]}
			request := llm.ChatRequest{
				Messages:        []llm.ChatMessage{{Role: llm.RoleUser, Content: variant.prompt, Images: images[i]}},
				ReasoningEffort: llm.ReasoningEffortNone,
				ResponseFormat:  &llm.ResponseFormat{JSONSchema: &llm.JSONSchema{Name: "frame_validation", Schema: variant.schema, Strict: true}},
			}
			started := time.Now()
			response, requestErr := client.Chat(context.Background(), request)
			record.ElapsedMS = time.Since(started).Milliseconds()
			if requestErr != nil {
				record.Error = requestErr.Error()
			} else {
				record.Model = response.Model
				record.Usage = response.Usage
				if json.Valid([]byte(response.Content)) {
					record.RawResponse = json.RawMessage(response.Content)
				}
				var decoded dvision.VisionResponse
				if variant.combined {
					var presentation presentationObservation
					decoded, presentation, err = decodeCombined([]byte(response.Content))
					record.Presentation = &presentation
					record.PresentationDifferences = presentationDifferences(sample.Presentation, presentation)
				} else {
					decoded, err = dvision.DecodeResponse([]byte(response.Content))
				}
				if err != nil {
					record.Error = "invalid response: " + err.Error()
				} else if len(decoded.Frames) != 3 {
					record.Error = "response did not contain three frames"
				} else {
					record.Frames = decoded.Frames
					record.TimingDifferences = timingDifferences(sample.TimingGold, decoded.Frames)
					if sample.Expected != nil {
						evaluation := dvision.Evaluate(decoded.Frames, *sample.Expected, 1)
						record.Evaluation = &evaluation
					}
				}
			}
			if err := encoder.Encode(record); err != nil {
				return err
			}
			if err := file.Sync(); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "%s/%s completed; error=%t timing_differences=%d presentation_differences=%d\n",
				sample.Name, variant.name, record.Error != "", len(record.TimingDifferences), len(record.PresentationDifferences))
		}
	}
	return encoder.Encode(map[string]any{"complete": true, "calls": len(samples) * 2})
}

// main exits nonzero unless the bounded comparison reaches its completion marker.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
