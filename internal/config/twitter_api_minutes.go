// Elapsed-minute parsing keeps worker-owned search schedules strict without changing unrelated slice settings.
package config

import (
	"fmt"
	"strconv"
	"strings"
)

// MinuteOffsets represents whole elapsed minutes; an absent list retains the fixed-cadence policy.
type MinuteOffsets []int

// UnmarshalText accepts spaced unsigned integer CSV and changes the value only after complete parsing.
func (m *MinuteOffsets) UnmarshalText(text []byte) error {
	if strings.TrimSpace(string(text)) == "" {
		*m = nil
		return nil
	}
	parts := strings.Split(string(text), ",")
	minutes := make(MinuteOffsets, len(parts))
	for i, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return fmt.Errorf("TWITTERAPI_IO_LIVE_SEARCH_MINUTES contains an empty entry")
		}
		for _, digit := range token {
			if digit < '0' || digit > '9' {
				return fmt.Errorf("TWITTERAPI_IO_LIVE_SEARCH_MINUTES entries must be unsigned whole integers")
			}
		}
		value, err := strconv.Atoi(token)
		if err != nil {
			return fmt.Errorf("TWITTERAPI_IO_LIVE_SEARCH_MINUTES entry exceeds integer range")
		}
		minutes[i] = value
	}
	*m = minutes
	return nil
}
