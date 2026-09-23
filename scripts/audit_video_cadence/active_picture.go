// active_picture.go — Conservative persistent black-padding evidence from sampled decoded frames.
package main

import (
	"math"
	"sort"
)

const (
	activePictureSamples       = 9
	blackLumaThreshold         = byte(24)
	blackLineRequiredFraction  = 0.98
	minimumPersistentBandPixel = 2
	minimumUsableSamples       = 3
)

type activePictureStatus string

const (
	activePictureFullFrame    activePictureStatus = "measured_full_frame"
	activePictureBlackPadding activePictureStatus = "measured_persistent_black_padding"
	activePictureInconclusive activePictureStatus = "inconclusive_samples"
)

// paddingSample exposes the bounded evidence behind one aggregate crop.
type paddingSample struct {
	FrameIndex int  `json:"frame_index"`
	Usable     bool `json:"usable"`
	Left       int  `json:"left"`
	Top        int  `json:"top"`
	Right      int  `json:"right"`
	Bottom     int  `json:"bottom"`
}

// activePictureReport estimates only persistent black padding. It does not
// classify graphical frames, masks, watermarks, or semantic picture quality.
type activePictureReport struct {
	Status                    activePictureStatus `json:"status"`
	SampledFrames             int                 `json:"sampled_frames"`
	UsableSamples             int                 `json:"usable_samples"`
	BlackLumaThreshold        int                 `json:"black_luma_threshold"`
	BlackLineRequiredFraction float64             `json:"black_line_required_fraction"`
	ScaledWidth               int                 `json:"scaled_width"`
	ScaledHeight              int                 `json:"scaled_height"`
	ScaledLeft                int                 `json:"scaled_left"`
	ScaledTop                 int                 `json:"scaled_top"`
	ScaledRight               int                 `json:"scaled_right"`
	ScaledBottom              int                 `json:"scaled_bottom"`
	EstimatedActiveWidth      int                 `json:"estimated_active_width"`
	EstimatedActiveHeight     int                 `json:"estimated_active_height"`
	Samples                   []paddingSample     `json:"samples"`
}

type activePictureAccumulator struct {
	targets       map[int]bool
	encodedWidth  int
	encodedHeight int
	samples       []paddingSample
}

func newActivePictureAccumulator(frameCount, encodedWidth, encodedHeight int) *activePictureAccumulator {
	return &activePictureAccumulator{
		targets: sampleFrameIndexes(frameCount), encodedWidth: encodedWidth, encodedHeight: encodedHeight,
	}
}

func sampleFrameIndexes(frameCount int) map[int]bool {
	targets := make(map[int]bool)
	count := min(activePictureSamples, frameCount)
	for position := 1; position <= count; position++ {
		index := int(math.Round(float64(position) * float64(frameCount-1) / float64(count+1)))
		targets[index] = true
	}
	return targets
}

func (a *activePictureAccumulator) add(frameIndex int, frame []byte) {
	if a.targets[frameIndex] {
		a.samples = append(a.samples, measurePaddingSample(frameIndex, frame))
	}
}

func (a *activePictureAccumulator) report() activePictureReport {
	result := activePictureReport{
		Status: activePictureInconclusive, SampledFrames: len(a.samples),
		BlackLumaThreshold: int(blackLumaThreshold), BlackLineRequiredFraction: blackLineRequiredFraction,
		ScaledWidth: frameWidth, ScaledHeight: frameHeight, Samples: a.samples,
	}
	var usable []paddingSample
	for _, sample := range a.samples {
		if sample.Usable {
			usable = append(usable, sample)
		}
	}
	result.UsableSamples = len(usable)
	if len(usable) < minimumUsableSamples {
		return result
	}
	result.ScaledLeft, result.ScaledTop = frameWidth, frameHeight
	result.ScaledRight, result.ScaledBottom = frameWidth, frameHeight
	for _, sample := range usable {
		result.ScaledLeft = min(result.ScaledLeft, sample.Left)
		result.ScaledTop = min(result.ScaledTop, sample.Top)
		result.ScaledRight = min(result.ScaledRight, sample.Right)
		result.ScaledBottom = min(result.ScaledBottom, sample.Bottom)
	}
	result.ScaledLeft = significantBand(result.ScaledLeft)
	result.ScaledTop = significantBand(result.ScaledTop)
	result.ScaledRight = significantBand(result.ScaledRight)
	result.ScaledBottom = significantBand(result.ScaledBottom)
	result.Status = activePictureFullFrame
	if result.ScaledLeft+result.ScaledTop+result.ScaledRight+result.ScaledBottom > 0 {
		result.Status = activePictureBlackPadding
	}
	left := scaleBand(result.ScaledLeft, frameWidth, a.encodedWidth)
	right := scaleBand(result.ScaledRight, frameWidth, a.encodedWidth)
	top := scaleBand(result.ScaledTop, frameHeight, a.encodedHeight)
	bottom := scaleBand(result.ScaledBottom, frameHeight, a.encodedHeight)
	result.EstimatedActiveWidth = max(0, a.encodedWidth-left-right)
	result.EstimatedActiveHeight = max(0, a.encodedHeight-top-bottom)
	return result
}

func significantBand(value int) int {
	if value < minimumPersistentBandPixel {
		return 0
	}
	return value
}

func scaleBand(value, scaled, encoded int) int {
	if scaled <= 0 || encoded <= 0 {
		return 0
	}
	return int(math.Round(float64(value) * float64(encoded) / float64(scaled)))
}

func measurePaddingSample(frameIndex int, frame []byte) paddingSample {
	result := paddingSample{FrameIndex: frameIndex}
	if len(frame) != frameBytes {
		return result
	}
	for result.Top < frameHeight && blackRow(frame, result.Top) {
		result.Top++
	}
	for result.Bottom < frameHeight && blackRow(frame, frameHeight-1-result.Bottom) {
		result.Bottom++
	}
	for result.Left < frameWidth && blackColumn(frame, result.Left) {
		result.Left++
	}
	for result.Right < frameWidth && blackColumn(frame, frameWidth-1-result.Right) {
		result.Right++
	}
	result.Usable = result.Top+result.Bottom < frameHeight*3/4 && result.Left+result.Right < frameWidth*3/4
	return result
}

func blackRow(frame []byte, row int) bool {
	black := 0
	for _, pixel := range frame[row*frameWidth : (row+1)*frameWidth] {
		if pixel <= blackLumaThreshold {
			black++
		}
	}
	return float64(black)/frameWidth >= blackLineRequiredFraction
}

func blackColumn(frame []byte, column int) bool {
	black := 0
	for row := 0; row < frameHeight; row++ {
		if frame[row*frameWidth+column] <= blackLumaThreshold {
			black++
		}
	}
	return float64(black)/frameHeight >= blackLineRequiredFraction
}

// sortedSampleIndexes makes deterministic target selection directly testable.
func sortedSampleIndexes(frameCount int) []int {
	indexes := make([]int, 0, activePictureSamples)
	for index := range sampleFrameIndexes(frameCount) {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	return indexes
}
