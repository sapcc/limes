// SPDX-FileCopyrightText: 2020 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limesrates

import (
	"github.com/sapcc/go-api-declarations/limitas"
)

// Window is the size (in nanoseconds) of the time window that is considered
// when enforcing a rate limit. For example, a rate limit of "10 per second" has
// a limit of 10 and a window of 1 second.
//
// This type is very similar to time.Duration, but does not allow negative
// values and uses a different parsing logic that does not allow phrases with
// multiple units like time.Duration does (e.g. "2h30m").
type Window = limitas.Window

const (
	// WindowMilliseconds is a Window unit.
	WindowMilliseconds = limitas.WindowMilliseconds
	// WindowSeconds is a Window unit.
	WindowSeconds = limitas.WindowSeconds
	// WindowMinutes is a Window unit.
	WindowMinutes = limitas.WindowMinutes
	// WindowHours is a Window unit.
	WindowHours = limitas.WindowHours
)

// MustParseWindow is like [ParseWindow], but panics on error. This should only be used for compile-time constants.
func MustParseWindow(input string) Window {
	return limitas.MustParseWindow(input)
}

// ParseWindow parses a string representation like "1s" or "5m".
func ParseWindow(input string) (Window, error) {
	return limitas.ParseWindow(input)
}
