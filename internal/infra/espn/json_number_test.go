// Exact numeric regressions retain integral JSON spellings without rounding fractions or losing unknown values.
package espn

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

// TestNumberAcceptsExactJSONIntegers treats decimal/exponent spelling as wire
// syntax, while the normalized value remains an exact nonnegative Go integer.
func TestNumberAcceptsExactJSONIntegers(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"0", 0}, {"-0", 0}, {"0.0", 0}, {"-0.000", 0},
		{"2.0", 2}, {"4.000", 4}, {"2e0", 2}, {"20E-1", 2},
		{"0.2e1", 2}, {"200.00e-2", 2}, {"2e+2", 200},
		{"0e99999999999999999999999999999999", 0},
		{strconv.Itoa(maxInt), maxInt}, {strconv.Itoa(maxInt) + ".0", maxInt},
		{"1." + strings.Repeat("0", 1024), 1},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			got, err := number(json.RawMessage(tc.raw), false)
			if err != nil || got == nil || *got != tc.want {
				t.Fatalf("number(%q) = %v, %v; want %d", tc.raw, got, err, tc.want)
			}
		})
	}
	if strconv.IntSize == 64 {
		got, err := number(json.RawMessage("9007199254740993.0"), false)
		if err != nil || got == nil || int64(*got) != 9007199254740993 {
			t.Fatal("integer above float64's exact range was rounded or rejected")
		}
		got, err = number(json.RawMessage("9.223372036854775807e18"), false)
		if err != nil || got == nil || *got != maxInt {
			t.Fatal("exact maximum exponent-form integer was rounded or rejected")
		}
	}
}

// TestNumberRejectsFractionsOverflowAndOtherJSONTypes prevents rounded values,
// excessive exponent allocation and nonnumeric JSON from becoming football facts.
func TestNumberRejectsFractionsOverflowAndOtherJSONTypes(t *testing.T) {
	for _, raw := range []string{
		"-1", "-1.0", "2.1", "1e-1", "1.0000000000000000000000000001",
		"9007199254740993.1", "9223372036854775808", "9223372036854775808.0",
		"1e99999999999999999999999999999999", "1e-99999999999999999999999999999999",
		"1e9223372036854775807", "1e-9223372036854775808", "100.0e-3",
		"true", "[]", "{}", "+1", "01", "2.", ".2", "2e", "1/2", "0x2", " ", "\t",
	} {
		t.Run(raw, func(t *testing.T) {
			if got, err := number(json.RawMessage(raw), true); err == nil || got != nil {
				t.Fatalf("invalid number(%q) accepted: %v, %v", raw, got, err)
			}
		})
	}
}

// TestNumberPreservesOptionalAndScoreStringContracts keeps absent/null separate
// from zero and does not broaden explicitly permitted quoted integer syntax.
func TestNumberPreservesOptionalAndScoreStringContracts(t *testing.T) {
	for _, raw := range []json.RawMessage{nil, json.RawMessage("null"), json.RawMessage(" null ")} {
		if got, err := number(raw, false); err != nil || got != nil {
			t.Fatalf("unknown numeric value became known: %v, %v", got, err)
		}
	}
	got, err := number(json.RawMessage(`"2"`), true)
	if err != nil || got == nil || *got != 2 {
		t.Fatal("permitted quoted integer rejected")
	}
	for _, tc := range []struct {
		raw            string
		stringsAllowed bool
	}{
		{`"2"`, false}, {`"2.0"`, true}, {`"2e0"`, true}, {`" 2"`, true}, {`""`, true},
	} {
		if got, err := number(json.RawMessage(tc.raw), tc.stringsAllowed); err == nil || got != nil {
			t.Fatalf("quoted contract broadened for %q: %v, %v", tc.raw, got, err)
		}
	}
}
