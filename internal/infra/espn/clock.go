// Display-clock decoding preserves explicit source minutes without borrowing numeric clocks or OCR conventions.
package espn

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

const maxDisplayClockBytes = 64

// errInvalidDisplayClock deliberately excludes the source text from diagnostics.
var errInvalidDisplayClock = errors.New("espn: invalid display clock")

// displayClockPattern accepts only contiguous ordinal digits and optional added-time tokens.
var displayClockPattern = regexp.MustCompile(`^([0-9]{1,3})[ \t]*['′]?(?:[ \t]*\+[ \t]*([0-9]{1,3})[ \t]*['′]?)?$`)

// decodeDisplayClock parses a bounded display minute using only its explicit
// period. A running ordinal beyond a known period end becomes base plus added
// time; an unknown period stays unknown. Small later-period ordinals remain
// literal: this helper never guesses a half-relative offset or subtracts the
// OCR evaluator's minute. Blank text retains the supplied period without a
// minute. Seconds precision and other unsupported nonempty forms fail closed.
func decodeDisplayClock(display string, period football.Period) (football.Clock, error) {
	boundary := 0
	switch period {
	case football.PeriodUnknown, football.PeriodShootout:
	case football.PeriodFirstHalf:
		boundary = 45
	case football.PeriodSecondHalf:
		boundary = 90
	case football.PeriodExtraFirst:
		boundary = 105
	case football.PeriodExtraSecond:
		boundary = 120
	default:
		return football.Clock{}, errInvalidDisplayClock
	}
	if len(display) > maxDisplayClockBytes {
		return football.Clock{}, errInvalidDisplayClock
	}
	display = strings.TrimSpace(display)
	if display == "" {
		return football.Clock{Period: period}, nil
	}
	parts := displayClockPattern.FindStringSubmatch(display)
	if parts == nil {
		return football.Clock{}, errInvalidDisplayClock
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil {
		return football.Clock{}, errInvalidDisplayClock
	}
	clock := football.Clock{Minute: &minute, Period: period}
	if parts[2] != "" {
		if period != football.PeriodUnknown && (boundary == 0 || minute != boundary) {
			return football.Clock{}, errInvalidDisplayClock
		}
		extra, err := strconv.Atoi(parts[2])
		if err != nil {
			return football.Clock{}, errInvalidDisplayClock
		}
		clock.Extra = &extra
	} else if boundary != 0 && minute > boundary {
		extra := minute - boundary
		minute = boundary
		clock.Extra = &extra
	}
	return clock, nil
}
