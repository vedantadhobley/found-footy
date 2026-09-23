// Pixel evidence derives bounded active-picture and cadence facts from native decoded frames.
package video

import (
	"fmt"
	"math"
	"slices"
)

const (
	// PixelEvidenceVersion binds persisted facts to their decoding and
	// interpretation-free measurement contract.
	PixelEvidenceVersion = "video-pixel-features-v2"

	PixelWorkingWidth  = 320
	PixelWorkingHeight = 180
	PixelFrameBytes    = PixelWorkingWidth * PixelWorkingHeight
	PixelMaximumFrames = 12_000

	activePictureSamples       = 9
	blackLumaThreshold         = byte(24)
	blackLineRequiredFraction  = 0.98
	minimumPersistentBandPixel = 2
	minimumUsableSamples       = 3

	motionFloor     = 0.6
	weakStrongRatio = 0.20
	minimumCycles   = 12
	cycleAgreement  = 0.80
)

// CadenceClassification records what one bounded two-second window proves.
type CadenceClassification string

const (
	CadencePeriodicRepeat CadenceClassification = "periodic_repeat_evidence"
	CadenceNoRepeat       CadenceClassification = "no_repeat_pattern_detected"
	CadenceLowMotion      CadenceClassification = "inconclusive_low_motion"
	CadenceIrregular      CadenceClassification = "inconclusive_timing"
	CadenceShort          CadenceClassification = "inconclusive_short_window"
)

// ActivePictureStatus describes only persistent black-padding measurement.
type ActivePictureStatus string

const (
	ActivePictureFullFrame    ActivePictureStatus = "measured_full_frame"
	ActivePictureBlackPadding ActivePictureStatus = "measured_persistent_black_padding"
	ActivePictureInconclusive ActivePictureStatus = "inconclusive_samples"
)

// PaddingSample preserves the bounded evidence behind one active-picture crop.
type PaddingSample struct {
	FrameIndex int  `json:"frame_index"`
	Usable     bool `json:"usable"`
	Left       int  `json:"left"`
	Top        int  `json:"top"`
	Right      int  `json:"right"`
	Bottom     int  `json:"bottom"`
}

// ActivePictureEvidence estimates persistent black padding. It does not infer
// graphical frames, watermarks, screen recordings, or semantic quality.
type ActivePictureEvidence struct {
	Status                    ActivePictureStatus `json:"status"`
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
	Samples                   []PaddingSample     `json:"samples"`
}

// CadenceWindow is one bounded native-timestamp repeat observation.
type CadenceWindow struct {
	StartSeconds   float64               `json:"start_seconds"`
	EndSeconds     float64               `json:"end_seconds"`
	Transitions    int                   `json:"transitions"`
	Classification CadenceClassification `json:"classification"`
	CenterMedian   float64               `json:"center_mad_median"`
	CenterP90      float64               `json:"center_mad_p90"`
	FullMedian     float64               `json:"full_mad_median"`
	RepeatFactor   int                   `json:"repeat_factor,omitempty"`
	Agreement      float64               `json:"cycle_agreement,omitempty"`
}

// PixelEvidence is the immutable, versioned measurement for one retained MD5.
// Identity fields bind the JSON body to its relational owner.
type PixelEvidence struct {
	Version       string                `json:"version"`
	AssetID       string                `json:"asset_id"`
	EventID       string                `json:"event_id"`
	FixtureID     int64                 `json:"fixture_id"`
	ReportedFPS   float64               `json:"reported_fps"`
	DecodedFrames int                   `json:"decoded_frames"`
	WindowCounts  map[string]int        `json:"window_counts"`
	RepeatFactors map[int]int           `json:"repeat_factors,omitempty"`
	Windows       []CadenceWindow       `json:"windows"`
	ActivePicture ActivePictureEvidence `json:"active_picture"`
}

// EffectiveCadenceBasis records the conservative interpretation applied to
// repeat evidence. The stored window facts remain independently auditable.
type EffectiveCadenceBasis string

const (
	CadenceBasisReported     EffectiveCadenceBasis = "reported_no_dominant_repeat"
	CadenceBasisDominant     EffectiveCadenceBasis = "dominant_periodic_repeat"
	CadenceBasisInconclusive EffectiveCadenceBasis = "reported_inconclusive_evidence"
)

// EffectiveCadence is a policy projection, not an assertion of source FPS.
type EffectiveCadence struct {
	ReportedFPS       float64               `json:"reported_fps"`
	EffectiveFPS      float64               `json:"effective_fps"`
	Basis             EffectiveCadenceBasis `json:"basis"`
	RepeatFactor      int                   `json:"repeat_factor,omitempty"`
	RepeatWindows     int                   `json:"repeat_windows"`
	ConclusiveWindows int                   `json:"conclusive_windows"`
}

type pixelTransition struct {
	seconds float64
	delta   float64
	full    float64
	center  float64
}

// PixelAnalyzer consumes one scaled native frame at a time. It bounds memory
// to two frames, scalar transitions, and nine active-picture samples.
type PixelAnalyzer struct {
	encodedWidth, encodedHeight int
	reportedFPS                 float64
	timestamps                  []float64
	previous, current           []byte
	transitions                 []pixelTransition
	activeTargets               map[int]bool
	activeSamples               []PaddingSample
	count                       int
}

// NewPixelAnalyzer validates the complete native timestamp sequence before a
// decoder can supply pixels against it.
func NewPixelAnalyzer(encodedWidth, encodedHeight int, reportedFPS float64, timestamps []float64) (*PixelAnalyzer, error) {
	if encodedWidth < 16 || encodedWidth > 8192 || encodedHeight < 16 || encodedHeight > 8192 {
		return nil, fmt.Errorf("video.NewPixelAnalyzer: invalid encoded dimensions")
	}
	if !validPixelFPS(reportedFPS) || len(timestamps) < 2 || len(timestamps) > PixelMaximumFrames {
		return nil, fmt.Errorf("video.NewPixelAnalyzer: invalid cadence or frame count")
	}
	var previousTimestamp float64
	havePrevious := false
	for index, timestamp := range timestamps {
		invalidOrder := havePrevious && timestamp < previousTimestamp
		if math.IsNaN(timestamp) || math.IsInf(timestamp, 0) || invalidOrder {
			return nil, fmt.Errorf("video.NewPixelAnalyzer: invalid timestamp at frame %d", index)
		}
		previousTimestamp, havePrevious = timestamp, true
	}
	return &PixelAnalyzer{
		encodedWidth: encodedWidth, encodedHeight: encodedHeight,
		reportedFPS: reportedFPS, timestamps: slices.Clone(timestamps),
		previous: make([]byte, PixelFrameBytes), current: make([]byte, PixelFrameBytes),
		transitions:   make([]pixelTransition, 0, len(timestamps)-1),
		activeTargets: pixelSampleFrameIndexes(len(timestamps)),
	}, nil
}

// AddFrame consumes exactly one 320x180 grayscale native frame.
func (a *PixelAnalyzer) AddFrame(frame []byte) error {
	if a == nil || len(frame) != PixelFrameBytes || a.count >= len(a.timestamps) {
		return fmt.Errorf("video.PixelAnalyzer.AddFrame: frame shape or count mismatch")
	}
	copy(a.current, frame)
	if a.activeTargets[a.count] {
		a.activeSamples = append(a.activeSamples, measurePaddingSample(a.count, a.current))
	}
	if a.count > 0 {
		full, center := pixelFrameDifference(a.previous, a.current)
		a.transitions = append(a.transitions, pixelTransition{
			seconds: a.timestamps[a.count], delta: a.timestamps[a.count] - a.timestamps[a.count-1],
			full: full, center: center,
		})
	}
	a.previous, a.current = a.current, a.previous
	a.count++
	return nil
}

// Finish refuses a partial decode and returns interpretation-free facts.
func (a *PixelAnalyzer) Finish() (PixelEvidence, error) {
	if a == nil || a.count != len(a.timestamps) {
		return PixelEvidence{}, fmt.Errorf("video.PixelAnalyzer.Finish: decode/probe frame counts differ")
	}
	windows := analyzePixelCadence(a.transitions, a.reportedFPS)
	out := PixelEvidence{
		Version: PixelEvidenceVersion, ReportedFPS: a.reportedFPS, DecodedFrames: a.count,
		WindowCounts: make(map[string]int), RepeatFactors: make(map[int]int), Windows: windows,
		ActivePicture: aggregateActivePicture(a.encodedWidth, a.encodedHeight, a.activeSamples),
	}
	for _, window := range windows {
		out.WindowCounts[string(window.Classification)]++
		if window.RepeatFactor > 0 {
			out.RepeatFactors[window.RepeatFactor]++
		}
	}
	if len(out.RepeatFactors) == 0 {
		out.RepeatFactors = nil
	}
	return out, nil
}

// InterpretEffectiveCadence removes a reported-FPS bonus only when one repeat
// factor dominates at least three and two-thirds of conclusive windows.
func InterpretEffectiveCadence(e PixelEvidence) (EffectiveCadence, error) {
	result := EffectiveCadence{
		ReportedFPS: e.ReportedFPS, EffectiveFPS: e.ReportedFPS, Basis: CadenceBasisReported,
		RepeatWindows: e.WindowCounts[string(CadencePeriodicRepeat)],
	}
	if !validPixelFPS(e.ReportedFPS) {
		return result, fmt.Errorf("video.InterpretEffectiveCadence: invalid reported frame rate")
	}
	result.ConclusiveWindows = result.RepeatWindows + e.WindowCounts[string(CadenceNoRepeat)]
	factorWindows, dominantFactor := 0, 0
	for factor, count := range e.RepeatFactors {
		if factor < 2 || factor > 6 || count < 1 {
			return result, fmt.Errorf("video.InterpretEffectiveCadence: invalid repeat factor")
		}
		factorWindows += count
		dominantFactor = factor
	}
	if factorWindows != result.RepeatWindows {
		return result, fmt.Errorf("video.InterpretEffectiveCadence: repeat-factor counts disagree")
	}
	if result.ConclusiveWindows == 0 {
		result.Basis = CadenceBasisInconclusive
		return result, nil
	}
	if result.RepeatWindows >= 3 && len(e.RepeatFactors) == 1 &&
		result.RepeatWindows*3 >= result.ConclusiveWindows*2 {
		result.EffectiveFPS = e.ReportedFPS / float64(dominantFactor)
		result.Basis = CadenceBasisDominant
		result.RepeatFactor = dominantFactor
	}
	return result, nil
}

func validPixelFPS(value float64) bool {
	return value >= 1 && value <= 240 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func pixelFrameDifference(previous, current []byte) (full, center float64) {
	var wholeSum, centerSum, centerPixels int
	for y := 0; y < PixelWorkingHeight; y++ {
		for x := 0; x < PixelWorkingWidth; x++ {
			index := y*PixelWorkingWidth + x
			difference := int(current[index]) - int(previous[index])
			if difference < 0 {
				difference = -difference
			}
			wholeSum += difference
			if x >= 32 && x < 288 && y >= 36 && y < 153 {
				centerSum += difference
				centerPixels++
			}
		}
	}
	return float64(wholeSum) / PixelFrameBytes, float64(centerSum) / float64(centerPixels)
}

func analyzePixelCadence(samples []pixelTransition, reportedFPS float64) []CadenceWindow {
	windowFrames := max(1, int(math.Round(2*reportedFPS)))
	result := make([]CadenceWindow, 0, len(samples)/windowFrames+1)
	for start := 0; start < len(samples); start += windowFrames {
		result = append(result, measureCadenceWindow(samples[start:min(start+windowFrames, len(samples))], reportedFPS))
	}
	return result
}

func measureCadenceWindow(samples []pixelTransition, reportedFPS float64) CadenceWindow {
	result := CadenceWindow{Transitions: len(samples), Classification: CadenceShort}
	if len(samples) == 0 {
		return result
	}
	result.StartSeconds = samples[0].seconds - samples[0].delta
	result.EndSeconds = samples[len(samples)-1].seconds
	center, full := make([]float64, len(samples)), make([]float64, len(samples))
	for index, sample := range samples {
		center[index], full[index] = sample.center, sample.full
		if sample.delta < 0.5/reportedFPS || sample.delta > 1.5/reportedFPS {
			result.Classification = CadenceIrregular
		}
	}
	result.CenterMedian, result.CenterP90 = pixelQuantile(center, .5), pixelQuantile(center, .9)
	result.FullMedian = pixelQuantile(full, .5)
	if result.Classification == CadenceIrregular || len(samples) < 48 {
		return result
	}
	if result.CenterP90 < motionFloor {
		result.Classification = CadenceLowMotion
		return result
	}
	result.Classification = CadenceNoRepeat
	for factor := 2; factor <= 6; factor++ {
		if agreement := pixelRepeatAgreement(center, factor); agreement >= cycleAgreement {
			result.Classification, result.RepeatFactor, result.Agreement = CadencePeriodicRepeat, factor, agreement
			break
		}
	}
	return result
}

func pixelRepeatAgreement(changes []float64, factor int) float64 {
	cycles := len(changes) / factor
	if cycles < minimumCycles {
		return 0
	}
	best := 0.0
	for phase := 0; phase < factor; phase++ {
		accepted := 0
		for cycle := 0; cycle < cycles; cycle++ {
			strong, weak := changes[cycle*factor+phase], 0.0
			for offset := 0; offset < factor; offset++ {
				if offset != phase {
					weak = max(weak, changes[cycle*factor+offset])
				}
			}
			if strong >= motionFloor && weak <= strong*weakStrongRatio {
				accepted++
			}
		}
		best = max(best, float64(accepted)/float64(cycles))
	}
	return best
}

func pixelQuantile(values []float64, fraction float64) float64 {
	if len(values) == 0 {
		return 0
	}
	ordered := slices.Clone(values)
	slices.Sort(ordered)
	return ordered[min(len(ordered)-1, int(float64(len(ordered))*fraction))]
}

func pixelSampleFrameIndexes(frameCount int) map[int]bool {
	targets := make(map[int]bool)
	count := min(activePictureSamples, frameCount)
	for position := 1; position <= count; position++ {
		index := int(math.Round(float64(position) * float64(frameCount-1) / float64(count+1)))
		targets[index] = true
	}
	return targets
}

func measurePaddingSample(frameIndex int, frame []byte) PaddingSample {
	result := PaddingSample{FrameIndex: frameIndex}
	if len(frame) != PixelFrameBytes {
		return result
	}
	for result.Top < PixelWorkingHeight && blackPixelRow(frame, result.Top) {
		result.Top++
	}
	for result.Bottom < PixelWorkingHeight && blackPixelRow(frame, PixelWorkingHeight-1-result.Bottom) {
		result.Bottom++
	}
	for result.Left < PixelWorkingWidth && blackPixelColumn(frame, result.Left) {
		result.Left++
	}
	for result.Right < PixelWorkingWidth && blackPixelColumn(frame, PixelWorkingWidth-1-result.Right) {
		result.Right++
	}
	result.Usable = result.Top+result.Bottom < PixelWorkingHeight*3/4 && result.Left+result.Right < PixelWorkingWidth*3/4
	return result
}

func aggregateActivePicture(encodedWidth, encodedHeight int, samples []PaddingSample) ActivePictureEvidence {
	result := ActivePictureEvidence{
		Status: ActivePictureInconclusive, SampledFrames: len(samples),
		BlackLumaThreshold: int(blackLumaThreshold), BlackLineRequiredFraction: blackLineRequiredFraction,
		ScaledWidth: PixelWorkingWidth, ScaledHeight: PixelWorkingHeight,
		Samples: slices.Clone(samples),
	}
	usable := make([]PaddingSample, 0, len(samples))
	for _, sample := range samples {
		if sample.Usable {
			usable = append(usable, sample)
		}
	}
	result.UsableSamples = len(usable)
	if len(usable) < minimumUsableSamples {
		return result
	}
	result.ScaledLeft, result.ScaledTop = PixelWorkingWidth, PixelWorkingHeight
	result.ScaledRight, result.ScaledBottom = PixelWorkingWidth, PixelWorkingHeight
	for _, sample := range usable {
		result.ScaledLeft = min(result.ScaledLeft, sample.Left)
		result.ScaledTop = min(result.ScaledTop, sample.Top)
		result.ScaledRight = min(result.ScaledRight, sample.Right)
		result.ScaledBottom = min(result.ScaledBottom, sample.Bottom)
	}
	if result.ScaledLeft < minimumPersistentBandPixel {
		result.ScaledLeft = 0
	}
	if result.ScaledTop < minimumPersistentBandPixel {
		result.ScaledTop = 0
	}
	if result.ScaledRight < minimumPersistentBandPixel {
		result.ScaledRight = 0
	}
	if result.ScaledBottom < minimumPersistentBandPixel {
		result.ScaledBottom = 0
	}
	result.Status = ActivePictureFullFrame
	if result.ScaledLeft+result.ScaledTop+result.ScaledRight+result.ScaledBottom > 0 {
		result.Status = ActivePictureBlackPadding
	}
	result.EstimatedActiveWidth = max(0, encodedWidth-scalePixelBand(result.ScaledLeft, PixelWorkingWidth, encodedWidth)-scalePixelBand(result.ScaledRight, PixelWorkingWidth, encodedWidth))
	result.EstimatedActiveHeight = max(0, encodedHeight-scalePixelBand(result.ScaledTop, PixelWorkingHeight, encodedHeight)-scalePixelBand(result.ScaledBottom, PixelWorkingHeight, encodedHeight))
	return result
}

func scalePixelBand(value, scaled, encoded int) int {
	if scaled <= 0 || encoded <= 0 {
		return 0
	}
	return int(math.Round(float64(value) * float64(encoded) / float64(scaled)))
}

func blackPixelRow(frame []byte, row int) bool {
	black := 0
	for _, pixel := range frame[row*PixelWorkingWidth : (row+1)*PixelWorkingWidth] {
		if pixel <= blackLumaThreshold {
			black++
		}
	}
	return float64(black)/PixelWorkingWidth >= blackLineRequiredFraction
}

func blackPixelColumn(frame []byte, column int) bool {
	black := 0
	for row := 0; row < PixelWorkingHeight; row++ {
		if frame[row*PixelWorkingWidth+column] <= blackLumaThreshold {
			black++
		}
	}
	return float64(black)/PixelWorkingHeight >= blackLineRequiredFraction
}
