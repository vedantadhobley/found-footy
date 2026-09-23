// active_picture_test.go — Persistent padding requires bounded cross-frame evidence.
package main

import "testing"

func TestActivePictureFindsPersistentBlackPadding(t *testing.T) {
	accumulator := newActivePictureAccumulator(90, 1920, 1080)
	for _, index := range sortedSampleIndexes(90) {
		accumulator.add(index, paddedFrame(20, 15, 20, 15))
	}
	got := accumulator.report()
	if got.Status != activePictureBlackPadding || got.UsableSamples != 9 ||
		got.EstimatedActiveWidth != 1680 || got.EstimatedActiveHeight != 900 {
		t.Fatalf("active picture = %+v", got)
	}
}

func TestActivePictureRequiresPaddingAcrossEveryUsableSample(t *testing.T) {
	accumulator := newActivePictureAccumulator(90, 1920, 1080)
	indexes := sortedSampleIndexes(90)
	for position, index := range indexes {
		frame := paddedFrame(20, 15, 20, 15)
		if position == len(indexes)/2 {
			frame = paddedFrame(0, 0, 0, 0)
		}
		accumulator.add(index, frame)
	}
	got := accumulator.report()
	if got.Status != activePictureFullFrame || got.ScaledLeft != 0 || got.ScaledTop != 0 ||
		got.ScaledRight != 0 || got.ScaledBottom != 0 {
		t.Fatalf("transient padding became persistent: %+v", got)
	}
}

func TestActivePictureRejectsDarkFrames(t *testing.T) {
	accumulator := newActivePictureAccumulator(30, 1280, 720)
	for _, index := range sortedSampleIndexes(30) {
		accumulator.add(index, make([]byte, frameBytes))
	}
	got := accumulator.report()
	if got.Status != activePictureInconclusive || got.UsableSamples != 0 {
		t.Fatalf("dark frames became crop evidence: %+v", got)
	}
}

func TestActivePictureSamplingIsBoundedAndStable(t *testing.T) {
	first, second := sortedSampleIndexes(1_000), sortedSampleIndexes(1_000)
	if len(first) != activePictureSamples || len(second) != len(first) {
		t.Fatalf("sample count = %d/%d", len(first), len(second))
	}
	for index := range first {
		if first[index] != second[index] || index > 0 && first[index] <= first[index-1] {
			t.Fatalf("unstable sample indexes: %v / %v", first, second)
		}
	}
}

func paddedFrame(left, top, right, bottom int) []byte {
	frame := make([]byte, frameBytes)
	for y := top; y < frameHeight-bottom; y++ {
		for x := left; x < frameWidth-right; x++ {
			frame[y*frameWidth+x] = 128
		}
	}
	return frame
}
