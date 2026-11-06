// Display-clock regressions separate retained ordinal forms from synthetic formatting and period cases.
package espn

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
)

// displayClockInt gives expected clocks explicit nullable minute values, including zero.
func displayClockInt(value int) *int { return &value }

// TestDecodeDisplayClockVerifiedOrdinals pins retained displays without using numeric clock.value.
func TestDecodeDisplayClockVerifiedOrdinals(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		period        football.Period
		minute        int
		extra         *int
	}{
		{"Demirovic ordinal", "83'", football.PeriodSecondHalf, 83, nil},
		{"Miller first-half added time", "45'+2'", football.PeriodFirstHalf, 45, displayClockInt(2)},
		{"Musa second-half added time", "90'+7'", football.PeriodSecondHalf, 90, displayClockInt(7)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDisplayClock(tc.display, tc.period)
			want := football.Clock{Minute: displayClockInt(tc.minute), Extra: tc.extra, Period: tc.period}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("decodeDisplayClock() = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

// TestDecodeDisplayClockSyntheticFormatting preserves unknown and explicit zero without inferring periods.
func TestDecodeDisplayClockSyntheticFormatting(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		period        football.Period
		minute, extra *int
	}{
		{"blank unknown period", "", football.PeriodUnknown, nil, nil},
		{"blank known period", " \t ", football.PeriodSecondHalf, nil, nil},
		{"blank shootout", "", football.PeriodShootout, nil, nil},
		{"known zero", "0'", football.PeriodFirstHalf, displayClockInt(0), nil},
		{"bare ordinal", "83", football.PeriodSecondHalf, displayClockInt(83), nil},
		{"Unicode prime and spaces", " \t90 ′ + 7 ′ ", football.PeriodSecondHalf, displayClockInt(90), displayClockInt(7)},
		{"Unicode outer space", "\u00a045′+2′\u00a0", football.PeriodFirstHalf, displayClockInt(45), displayClockInt(2)},
		{"mixed markers", "45' + 2′", football.PeriodFirstHalf, displayClockInt(45), displayClockInt(2)},
		{"explicit zero added time", "90'+0'", football.PeriodSecondHalf, displayClockInt(90), displayClockInt(0)},
		{"compact unknown period", "90'+7'", football.PeriodUnknown, displayClockInt(90), displayClockInt(7)},
		{"unknown running period", "97'", football.PeriodUnknown, displayClockInt(97), nil},
		{"no half-relative offset", "15'", football.PeriodSecondHalf, displayClockInt(15), nil},
		{"literal shootout ordinal", "120'", football.PeriodShootout, displayClockInt(120), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDisplayClock(tc.display, tc.period)
			want := football.Clock{Minute: tc.minute, Extra: tc.extra, Period: tc.period}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("decodeDisplayClock() = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

// TestDecodeDisplayClockSyntheticPeriodBoundaries exercises running and compact 105/120 cases, not native coverage.
func TestDecodeDisplayClockSyntheticPeriodBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		period        football.Period
		minute        int
		extra         *int
	}{
		{"first-half running added time", "47'", football.PeriodFirstHalf, 45, displayClockInt(2)},
		{"second-half running added time", "97'", football.PeriodSecondHalf, 90, displayClockInt(7)},
		{"first extra-half running", "107'", football.PeriodExtraFirst, 105, displayClockInt(2)},
		{"second extra-half running", "123'", football.PeriodExtraSecond, 120, displayClockInt(3)},
		{"first extra-half compact", "105'+2'", football.PeriodExtraFirst, 105, displayClockInt(2)},
		{"second extra-half compact", "120'+3'", football.PeriodExtraSecond, 120, displayClockInt(3)},
		{"exact boundary no invented extra", "90'", football.PeriodSecondHalf, 90, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDisplayClock(tc.display, tc.period)
			want := football.Clock{Minute: displayClockInt(tc.minute), Extra: tc.extra, Period: tc.period}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("decodeDisplayClock() = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

// TestDecodeDisplayClockRejectsMalformedOrConflictingText keeps errors fixed and returns no partially decoded facts.
func TestDecodeDisplayClockRejectsMalformedOrConflictingText(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		period        football.Period
	}{
		{"negative minute", "-1'", football.PeriodUnknown},
		{"negative added time", "90'+-2'", football.PeriodSecondHalf},
		{"seconds precision", "83:20", football.PeriodSecondHalf},
		{"decimal minute", "83.5'", football.PeriodSecondHalf},
		{"textual status", "HT", football.PeriodFirstHalf},
		{"split digits", "8 3'", football.PeriodSecondHalf},
		{"missing base", "+2'", football.PeriodFirstHalf},
		{"missing added time", "45'+", football.PeriodFirstHalf},
		{"repeated marker", "45''+2'", football.PeriodFirstHalf},
		{"multiple additions", "45'+2'+1'", football.PeriodFirstHalf},
		{"trailing text", "90'+7' raw-source-value", football.PeriodSecondHalf},
		{"oversize text", strings.Repeat("9", maxDisplayClockBytes+1), football.PeriodUnknown},
		{"oversize minute token", "1234'", football.PeriodUnknown},
		{"first-half base in second half", "45'+2'", football.PeriodSecondHalf},
		{"wrong first-half base", "46'+2'", football.PeriodFirstHalf},
		{"wrong extra-half base", "90'+2'", football.PeriodExtraFirst},
		{"wrong zero-addition base", "45'+0'", football.PeriodSecondHalf},
		{"shootout added time", "120'+2'", football.PeriodShootout},
		{"invalid period enum", "83'", "future-period"},
		{"blank invalid period enum", "", "future-period"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decodeDisplayClock(tc.display, tc.period)
			if err != errInvalidDisplayClock || err.Error() != "espn: invalid display clock" || !reflect.DeepEqual(got, football.Clock{}) {
				t.Fatalf("expected fixed safe error and empty clock; got %+v, %v", got, err)
			}
		})
	}
}
