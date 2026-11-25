// Reusable response decoding requires every current wire field instead of trusting constrained-output promises.
package vision

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// DecodeObservationResponse validates complete three-frame observations without changing legacy DecodeResponse.
func DecodeObservationResponse(data []byte) (VisionResponse, error) {
	if len(data) > MaxObservationFramesBytes {
		return VisionResponse{}, fmt.Errorf("observation response exceeds its bounded shape")
	}
	root, err := decodeObservationObject(data, []string{"frames"})
	if err != nil {
		return VisionResponse{}, err
	}
	var frames []json.RawMessage
	if err := json.Unmarshal(root["frames"], &frames); err != nil || len(frames) != 3 {
		return VisionResponse{}, fmt.Errorf("observation response requires three frames")
	}
	response := VisionResponse{Frames: make([]FrameObservation, 0, len(frames))}
	for _, raw := range frames {
		fields, err := decodeObservationObject(raw, []string{"soccer", "screen", "clock", "period_label", "added", "stoppage_clock"})
		if err != nil {
			return VisionResponse{}, err
		}
		frame := FrameObservation{}
		for key, target := range map[string]*bool{"soccer": &frame.Soccer, "screen": &frame.Screen} {
			value := bytes.TrimSpace(fields[key])
			if !bytes.Equal(value, []byte("true")) && !bytes.Equal(value, []byte("false")) {
				return VisionResponse{}, fmt.Errorf("observation boolean is missing or not a boolean")
			}
			if err := json.Unmarshal(value, target); err != nil {
				return VisionResponse{}, fmt.Errorf("invalid observation boolean")
			}
		}
		for key, target := range map[string]**string{
			"clock": &frame.Clock, "period_label": &frame.PeriodLabel,
			"added": &frame.Added, "stoppage_clock": &frame.StoppageClock,
		} {
			if err := json.Unmarshal(fields[key], target); err != nil {
				return VisionResponse{}, fmt.Errorf("observation timing field must be string or null")
			}
		}
		response.Frames = append(response.Frames, frame)
	}
	if err := ValidateObservationFrames(response.Frames); err != nil {
		return VisionResponse{}, err
	}
	return response, nil
}

// decodeObservationObject enforces one exact object, including required-field presence and duplicate-key refusal.
func decodeObservationObject(raw []byte, required []string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return nil, fmt.Errorf("observation response requires an object")
	}
	allowed := make(map[string]bool, len(required))
	for _, key := range required {
		allowed[key] = true
	}
	fields := make(map[string]json.RawMessage, len(required))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("invalid observation response object")
		}
		key, ok := token.(string)
		if !ok || !allowed[key] || fields[key] != nil {
			return nil, fmt.Errorf("unknown or repeated observation response field")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid observation response value")
		}
		fields[key] = value
	}
	end, err := decoder.Token()
	if err != nil || end != json.Delim('}') || len(fields) != len(required) {
		return nil, fmt.Errorf("incomplete observation response object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("observation response contains trailing data")
	}
	return fields, nil
}
