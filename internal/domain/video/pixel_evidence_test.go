// Pixel-evidence tests pin persistent padding and conservative cadence interpretation.
package video

import (
	"math"
	"testing"
)

func TestPixelAnalyzerFindsPersistentPadding(t *testing.T) {
	timestamps := make([]float64, 90)
	for index := range timestamps {
		timestamps[index] = float64(index) / 30
	}
	analyzer, err := NewPixelAnalyzer(1920, 1080, 30, timestamps)
	if err != nil {
		t.Fatal(err)
	}
	for range timestamps {
		frame := make([]byte, PixelFrameBytes)
		for y := 15; y < PixelWorkingHeight-15; y++ {
			for x := 20; x < PixelWorkingWidth-20; x++ {
				frame[y*PixelWorkingWidth+x] = 128
			}
		}
		if err := analyzer.AddFrame(frame); err != nil {
			t.Fatal(err)
		}
	}
	evidence, err := analyzer.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if evidence.ActivePicture.Status != ActivePictureBlackPadding ||
		evidence.ActivePicture.EstimatedActiveWidth != 1680 ||
		evidence.ActivePicture.EstimatedActiveHeight != 900 {
		t.Fatalf("active picture = %+v", evidence.ActivePicture)
	}
}

func TestInterpretEffectiveCadenceRequiresDominantRepeat(t *testing.T) {
	evidence := PixelEvidence{
		ReportedFPS: 60,
		WindowCounts: map[string]int{
			string(CadencePeriodicRepeat): 3,
			string(CadenceNoRepeat):       1,
		},
		RepeatFactors: map[int]int{2: 3},
	}
	got, err := InterpretEffectiveCadence(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if got.Basis != CadenceBasisDominant || math.Abs(got.EffectiveFPS-30) > 0.001 {
		t.Fatalf("effective cadence = %+v", got)
	}
	evidence.WindowCounts[string(CadenceNoRepeat)] = 2
	got, err = InterpretEffectiveCadence(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if got.Basis != CadenceBasisReported || got.EffectiveFPS != 60 {
		t.Fatalf("non-dominant cadence = %+v", got)
	}
}

func TestNewPixelAnalyzerPreservesDuplicateTimestampsAsInconclusiveEvidence(t *testing.T) {
	analyzer, err := NewPixelAnalyzer(1280, 720, 30, []float64{0, 0, 1.0 / 30})
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := analyzer.AddFrame(make([]byte, PixelFrameBytes)); err != nil {
			t.Fatal(err)
		}
	}
	evidence, err := analyzer.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if evidence.WindowCounts[string(CadenceIrregular)] != 1 {
		t.Fatalf("window counts = %+v", evidence.WindowCounts)
	}
}
