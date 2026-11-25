// Strict reusable-response tests distinguish absent fields from explicit negative or unknown observations.
package vision

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// observationWireFrame produces all six fields, including explicit unknown clocks.
func observationWireFrame() map[string]any {
	return map[string]any{"soccer": true, "screen": false, "clock": nil,
		"period_label": nil, "added": nil, "stoppage_clock": nil}
}

// TestDecodeObservationResponseRequiresCompleteWireShape rejects data a legacy decoder permissively accepts.
func TestDecodeObservationResponseRequiresCompleteWireShape(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"missing soccer":   func(frame map[string]any) { delete(frame, "soccer") },
		"missing screen":   func(frame map[string]any) { delete(frame, "screen") },
		"missing clock":    func(frame map[string]any) { delete(frame, "clock") },
		"missing period":   func(frame map[string]any) { delete(frame, "period_label") },
		"missing added":    func(frame map[string]any) { delete(frame, "added") },
		"missing subclock": func(frame map[string]any) { delete(frame, "stoppage_clock") },
		"null soccer":      func(frame map[string]any) { frame["soccer"] = nil },
		"null screen":      func(frame map[string]any) { frame["screen"] = nil },
		"number soccer":    func(frame map[string]any) { frame["soccer"] = 1 },
		"numeric clock":    func(frame map[string]any) { frame["clock"] = 23 },
		"legacy period":    func(frame map[string]any) { frame["period"] = "1H" },
		"unknown field":    func(frame map[string]any) { frame["accepted"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			frame := observationWireFrame()
			mutate(frame)
			raw, err := json.Marshal(map[string]any{"frames": []any{frame, observationWireFrame(), observationWireFrame()}})
			require.NoError(t, err)
			_, err = DecodeObservationResponse(raw)
			require.Error(t, err)
		})
	}
	for _, raw := range []string{
		`null`, `{}`, `{"frames":null}`, `{"frames":[]}`, `{"frames":[null,null,null]}`,
		`{"frames":[],"frames":[]}`, `{"frames":[],"extra":true}`, `{"frames":[]} {}`,
		`{"frames":[{"soccer":true,"soccer":false,"screen":false,"clock":null,"period_label":null,"added":null,"stoppage_clock":null}]}`,
		strings.Repeat(" ", MaxObservationFramesBytes+1),
	} {
		_, err := DecodeObservationResponse([]byte(raw))
		require.Error(t, err)
	}
	// Historical DecodeResponse intentionally accepts a partial one-frame payload.
	_, err := DecodeResponse([]byte(`{"frames":[{"soccer":true,"screen":false,"clock":null}]}`))
	require.NoError(t, err)
	ordinary, err := json.Marshal(observationWireFrame())
	require.NoError(t, err)
	duplicate := `{"soccer":true,"soccer":false,"screen":false,"clock":null,"period_label":null,"added":null,"stoppage_clock":null}`
	_, err = DecodeObservationResponse([]byte(`{"frames":[` + duplicate + `,` + string(ordinary) + `,` + string(ordinary) + `]}`))
	require.Error(t, err, "duplicate field control must have an otherwise valid three-frame shape")
}

// TestDecodeObservationResponseRetainsLiteralRawObservations keeps false booleans and explicit null honest.
func TestDecodeObservationResponseRetainsLiteralRawObservations(t *testing.T) {
	frames := []map[string]any{observationWireFrame(), observationWireFrame(), observationWireFrame()}
	frames[0]["soccer"], frames[0]["screen"] = false, true
	frames[1]["clock"], frames[1]["period_label"], frames[1]["added"] = "45:00", "1re", "+2"
	frames[1]["stoppage_clock"] = "01:48"
	raw, err := json.Marshal(map[string]any{"frames": frames})
	require.NoError(t, err)
	response, err := DecodeObservationResponse(raw)
	require.NoError(t, err)
	require.Len(t, response.Frames, 3)
	require.False(t, response.Frames[0].Soccer)
	require.True(t, response.Frames[0].Screen)
	require.Nil(t, response.Frames[0].Clock)
	require.Nil(t, response.Frames[1].Period)
	require.Equal(t, "1re", *response.Frames[1].PeriodLabel)
	require.Equal(t, "01:48", *response.Frames[1].StoppageClock)
	for _, count := range []int{1, 2, 4} {
		rows := make([]map[string]any, count)
		for i := range rows {
			rows[i] = observationWireFrame()
		}
		raw, err := json.Marshal(map[string]any{"frames": rows})
		require.NoError(t, err)
		_, err = DecodeObservationResponse(raw)
		require.Error(t, err)
	}
}
