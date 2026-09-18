// Duration decoding tests preserve candidates without concealing broken extraction payloads.
package twitter

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDecodeExtractDurationUsesUnknown keeps invalid optional numbers from poisoning a batch.
func TestDecodeExtractDurationUsesUnknown(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		want  float64
	}{
		{"infinity", math.Inf(1), 0}, {"negative_infinity", math.Inf(-1), 0},
		{"nan", math.NaN(), 0}, {"negative", -3.5, 0}, {"negative_integer", -3, 0},
		{"zero", float64(0), 0}, {"null", nil, 0}, {"fractional", 12.5, 12.5},
		{"integer", 12, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fields := map[string]any{"tweet_url": windowURL(1), "has_video": true, "duration_seconds": tc.value, "text": "goal"}
			raw := []any{fields, map[string]any{"tweet_url": windowURL(2), "has_video": true, "duration_seconds": 4.25}}
			got, err := decodeExtractResult(raw)
			require.NoError(t, err)
			require.Len(t, got, 2)
			require.Equal(t, tc.want, got[0].DurationSeconds)
			require.Equal(t, 4.25, got[1].DurationSeconds)
			require.Equal(t, "goal", got[0].Text)
			require.True(t, got[0].HasVideo)
			// Even exceptional values stay intact in the raw research observation.
			if value, ok := tc.value.(float64); ok && math.IsNaN(value) {
				require.True(t, math.IsNaN(fields["duration_seconds"].(float64)))
				require.True(t, math.IsNaN(raw[0].(map[string]any)["duration_seconds"].(float64)))
			} else {
				require.Equal(t, tc.value, fields["duration_seconds"])
				require.Equal(t, tc.value, raw[0].(map[string]any)["duration_seconds"])
			}
		})
	}
	got, err := decodeExtractResult([]any{map[string]any{"tweet_url": windowURL(1), "has_video": true}})
	require.NoError(t, err)
	require.Zero(t, got[0].DurationSeconds)
}

// TestDecodeExtractDurationDoesNotMaskMalformedData preserves errors beyond optional numeric normalization.
func TestDecodeExtractDurationDoesNotMaskMalformedData(t *testing.T) {
	for _, raw := range []any{
		map[string]any{"not": "an array"},
		[]any{map[string]any{"has_video": "yes", "duration_seconds": math.Inf(1)}},
		[]any{map[string]any{"duration_seconds": "not a number"}},
		[]any{map[string]any{"tweet_url": math.Inf(1), "duration_seconds": math.Inf(1)}},
	} {
		_, err := decodeExtractResult(raw)
		require.Error(t, err)
	}
}
