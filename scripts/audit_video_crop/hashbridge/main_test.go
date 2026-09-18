// main_test preserves crop recovery separately from whole-video replaceability.
package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	video "github.com/vedantadhobley/found-footy/internal/domain/video"
)

// TestCropEvidence locks the measured positives and partial-composition warning.
func TestCropEvidence(t *testing.T) {
	raw, err := os.ReadFile("testdata/crop-evidence.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			ID               string `json:"id"`
			OriginalLeft     string `json:"original_left_hex"`
			OriginalRight    string `json:"original_right_hex"`
			TransformedLeft  string `json:"transformed_left_hex"`
			TransformedRight string `json:"transformed_right_hex"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 2 {
		t.Fatalf("expected two distinct evidence boundaries, got %d", len(fixture.Cases))
	}
	for _, c := range fixture.Cases {
		t.Run(c.ID, func(t *testing.T) {
			a, b := decode(t, c.OriginalLeft), decode(t, c.OriginalRight)
			if video.Match(a, b, 12, 30, 3) || video.Match(a, b, 16, 50, 5) {
				t.Fatal("original pair unexpectedly matches")
			}
			a, b = decode(t, c.TransformedLeft), decode(t, c.TransformedRight)
			if !video.Match(a, b, 12, 30, 3) || !video.Match(b, a, 12, 30, 3) {
				t.Fatal("measured crop should recover shared footage in either direction")
			}
			sustained := video.BestAlignment(a, b, 16, 5)
			switch c.ID {
			case "olise-83-natural-crop":
				if sustained.Frames != 106 || sustained.Gaps != 1 {
					t.Fatalf("lost whole-short-sequence evidence: %+v", sustained)
				}
			case "shared-4s-with-unrelated-tail":
				primary := video.BestAlignment(a, b, 12, 3)
				if sustained.Frames >= 50 || primary.Frames-primary.Gaps != 40 || len(b) != 100 {
					t.Fatalf("lost partial-composition boundary: primary=%+v sustained=%+v right=%d", primary, sustained, len(b))
				}
			default:
				t.Fatalf("unreviewed case %q", c.ID)
			}
		})
	}
}

// decode preserves exact uint64 hashes without floating-point JSON conversion.
func decode(t *testing.T, value string) []uint64 {
	t.Helper()
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) == 0 || len(raw)%8 != 0 {
		t.Fatalf("invalid hash fixture: %v", err)
	}
	out := make([]uint64, len(raw)/8)
	for i := range out {
		out[i] = binary.BigEndian.Uint64(raw[i*8:])
	}
	return out
}
