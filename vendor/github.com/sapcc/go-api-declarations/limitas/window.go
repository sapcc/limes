// SPDX-FileCopyrightText: 2020 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Window is the size of a time window, represented as a number of nanoseconds.
//
// When used with rate limits, e.g. a rate limit of "10 per second" has a limit of 10 and a window of 1 second.
// Note that this is not the same as "20 per 2 seconds":
// Even though the maximum steady-state throughput is the same, in the second case, the larger window allows for higher short-term bursts as long as enough time is allowed afterwards for the budget to replenish.
//
// This type is very similar to [time.Duration], but does not allow negative values and uses a different parsing logic that does not allow phrases with multiple units (e.g. "2h30m").
type Window uint64

const (
	// WindowMilliseconds is a Window unit.
	WindowMilliseconds Window = 1000 * 1000
	// WindowSeconds is a Window unit.
	WindowSeconds Window = 1000 * WindowMilliseconds
	// WindowMinutes is a Window unit.
	WindowMinutes Window = 60 * WindowSeconds
	// WindowHours is a Window unit.
	WindowHours Window = 60 * WindowMinutes
)

// force import to make docstring links work
var _ time.Duration = 0

var windowUnits = map[string]Window{
	"ms": WindowMilliseconds,
	"s":  WindowSeconds,
	"m":  WindowMinutes,
	"h":  WindowHours,
}

var windowFormatRx = regexp.MustCompile(`^\s*([0-9]+)\s*([A-Za-z]+)$`)

// MustParseWindow is like [ParseWindow], but panics on error.
// This should only be used for compile-time constants.
func MustParseWindow(input string) Window {
	w, err := ParseWindow(input)
	if err != nil {
		panic(err.Error())
	}
	return w
}

// ParseWindow parses a string representation like "1s" or "5m".
func ParseWindow(input string) (Window, error) {
	if input == "" {
		return Window(0), nil
	}

	match := windowFormatRx.FindStringSubmatch(input)
	if match == nil {
		return 0, fmt.Errorf("invalid value %q: does not match expected format \"<number> <unit>\"", input)
	}
	number, err := strconv.ParseUint(match[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid value %q: %s", input, err.Error())
	}
	multiplier, isValidUnit := windowUnits[match[2]]
	if !isValidUnit {
		return 0, fmt.Errorf("invalid value %q: unknown time unit %q", input, match[2])
	}
	return Window(number) * multiplier, nil
}

// String returns the optimal string representation for this window.
//
// If there is no unit which can represent this duration, the empty string is returned.
func (w Window) String() string {
	if w == 0 {
		// encode zero using the smallest admissible unit
		smallestUnit := ""
		for unit, multiplier := range windowUnits {
			if smallestUnit == "" || multiplier < windowUnits[smallestUnit] {
				smallestUnit = unit
			}
		}
		return "0" + smallestUnit
	}

	// find the unit that yields the shortest exact representation
	shortest := ""
	for unit, multiplier := range windowUnits {
		if w%multiplier == 0 {
			repr := fmt.Sprintf("%d%s", uint64(w/multiplier), unit)
			if shortest == "" || len(shortest) > len(repr) {
				shortest = repr
			}
		}
	}
	return shortest
}

// MarshalJSONTo implements the [json.MarshalerTo] interface.
func (w Window) MarshalJSONTo(enc *jsontext.Encoder) error {
	repr := w.String()
	if repr == "" {
		return fmt.Errorf("unrepresentable window size: %d ns", uint64(w))
	}
	return enc.WriteToken(jsontext.String(repr))
}

// UnmarshalJSONFrom implements the [json.UnmarshalerFrom] interface.
func (w *Window) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var s string
	err := json.UnmarshalDecode(dec, &s)
	if err != nil {
		return err
	}
	*w, err = ParseWindow(s)
	return err
}

var (
	// prove interface implementations
	_ json.MarshalerTo     = WindowSeconds
	_ json.UnmarshalerFrom = new(WindowSeconds)
)
