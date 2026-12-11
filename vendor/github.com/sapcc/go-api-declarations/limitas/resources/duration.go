// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	"database/sql/driver"
	"encoding"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CommitmentDuration is the parsed representation of a commitment duration.
//
// The behavior of this type is similar to [time.Duration] or [limitas.Window] for short durations
// (which are commonly used in automated tests for convenience and clarity),
// but also allows large durations with calendar-compatible calculations
// (e.g. "1y" is actually one year and not just 365 days).
type CommitmentDuration struct {
	Years  uint
	Months uint
	Days   uint
	Short  time.Duration // represents durations of hours, minutes and seconds
}

var cdTokenRx = regexp.MustCompile(`^([0-9]*)\s*(second|minute|hour|day|month|year)s?$`)

// ParseCommitmentDuration parses the string representation of a CommitmentDuration, recognizing the following syntax:
//
//   - The input may consist of a comma-separated sequence of fields, using the minimum number of commas
//     (exactly one between fields, and none before the first or after the last field).
//   - Each field must contain an unsigned integer value (that must fit into uint64) followed by a unit string.
//   - The following words are acceptable unit strings: second, seconds, minute, minutes, hour, hours, day, days, month, months, year, years.
//   - Within each field, the value and unit may be surrounded by any amount of ASCII whitespace.
//
// Examples of acceptable inputs include "5 hours" and "1year,2 \t months,  3days".
func ParseCommitmentDuration(input string) (CommitmentDuration, error) {
	var result CommitmentDuration
	for field := range strings.SplitSeq(input, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		match := cdTokenRx.FindStringSubmatch(field)
		if match == nil {
			return CommitmentDuration{}, fmt.Errorf("could not parse CommitmentDuration %q: malformed field %q", input, field)
		}
		amount, err := strconv.ParseUint(match[1], 10, 16) // 65536 days/months/years ought to be enough for everybody :)
		if err != nil {
			return CommitmentDuration{}, fmt.Errorf("could not parse CommitmentDuration %q: integer value malformed or out of range in field %q", input, field)
		}
		switch match[2] {
		case "second":
			result.Short += time.Duration(amount) * time.Second
		case "minute":
			result.Short += time.Duration(amount) * time.Minute
		case "hour":
			result.Short += time.Duration(amount) * time.Hour
		case "day":
			result.Days += uint(amount)
		case "month":
			result.Months += uint(amount)
		case "year":
			result.Years += uint(amount)
		}
	}

	if result.Years == 0 && result.Months == 0 && result.Days == 0 && result.Short == 0 {
		return CommitmentDuration{}, fmt.Errorf("could not parse CommitmentDuration %q: empty duration", input)
	}
	return result, nil
}

// String returns the canonical string representation of this duration:
//
//   - Exactly one ASCII space is used to separate integer values and their units.
//   - Units with a value of 0 are omitted.
//   - Singular units are used for values of 1, plural units otherwise.
//   - Fractions of a day are serialized using the lowest total integer amount across all possible units.
//     For example, "2 hours, 30 minutes" is preferred over "150 minutes" because 2+30 < 150.
//
// If d holds a value that cannot be encoded in a way that [ParseCommitmentDuration] recognizes,
// the empty string is returned instead.
func (d CommitmentDuration) String() string {
	var fields []string
	format := func(amount uint, unit string) {
		switch amount {
		case 0:
			return
		case 1:
			fields = append(fields, "1 "+unit)
		default:
			fields = append(fields, fmt.Sprintf("%d %ss", amount, unit))
		}
	}

	if d.Years > math.MaxUint16 {
		return ""
	}
	format(d.Years, "year")
	if d.Months > math.MaxUint16 {
		return ""
	}
	format(d.Months, "month")
	if d.Days > math.MaxUint16 {
		return ""
	}
	format(d.Days, "day")

	duration := d.Short
	if duration < 0 || duration%time.Second != 0 {
		return ""
	}

	hours := duration / time.Hour
	if hours > math.MaxUint16 {
		return ""
	}
	duration -= hours * time.Hour //nolint:durationcheck // false positive
	format(uint(hours), "hour")

	minutes := duration / time.Minute
	if minutes > math.MaxUint16 {
		return ""
	}
	duration -= minutes * time.Minute //nolint:durationcheck // false positive
	format(uint(minutes), "minute")   //nolint:gosec // no integer overflow is possible because of all previous checks

	format(uint(duration/time.Second), "second") //nolint:gosec // no integer overflow is possible because of all previous checks
	return strings.Join(fields, ", ")
}

func (d CommitmentDuration) stringOrError() (string, error) {
	s := d.String()
	if s == "" {
		return "", fmt.Errorf("unrepresentable value for CommitmentDuration: %d years + %d months + %d days + %s",
			d.Years, d.Months, d.Days, d.Short.String(),
		)
	}
	return s, nil
}

// AddTo adds this duration to the given time.
func (d CommitmentDuration) AddTo(t time.Time) time.Time {
	if d.Years > math.MaxInt {
		panic(fmt.Sprintf("overflow on conversion from uint -> int for CommitmentDuration.Years = %d", d.Years))
	}
	if d.Months > math.MaxInt {
		panic(fmt.Sprintf("overflow on conversion from uint -> int for CommitmentDuration.Months = %d", d.Months))
	}
	if d.Days > math.MaxInt {
		panic(fmt.Sprintf("overflow on conversion from uint -> int for CommitmentDuration.Days = %d", d.Days))
	}
	return t.AddDate(int(d.Years), int(d.Months), int(d.Days)).Add(d.Short)
}

// MarshalJSONTo implements the [json.MarshalerTo] interface.
func (d CommitmentDuration) MarshalJSONTo(enc *jsontext.Encoder) error {
	s, err := d.stringOrError()
	if err == nil {
		err = enc.WriteToken(jsontext.String(s))
	}
	return err
}

// UnmarshalJSONFrom implements the [json.UnmarshalerFrom] interface.
func (d *CommitmentDuration) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var s string
	err := json.UnmarshalDecode(dec, &s)
	if err != nil {
		return err
	}
	*d, err = ParseCommitmentDuration(s)
	return err
}

var (
	// prove interface implementations
	_ json.MarshalerTo         = CommitmentDuration{}
	_ json.UnmarshalerFrom     = &CommitmentDuration{}
	_ encoding.TextMarshaler   = CommitmentDuration{}
	_ encoding.TextUnmarshaler = &CommitmentDuration{}
)

// MarshalText implements the [encoding.TextMarshaler] interface.
func (d CommitmentDuration) MarshalText() (text []byte, err error) {
	s, err := d.stringOrError()
	return []byte(s), err
}

// UnmarshalText implements the [encoding.TextUnmarshaler] interface.
func (d *CommitmentDuration) UnmarshalText(text []byte) (err error) {
	*d, err = ParseCommitmentDuration(string(text))
	return err
}

// Scan implements the sql.Scanner interface.
func (d *CommitmentDuration) Scan(src any) (err error) {
	var srcString string
	switch src := src.(type) {
	case string:
		srcString = src
	case []byte:
		srcString = string(src)
	case nil:
		srcString = ""
	default:
		return fmt.Errorf("cannot scan value of type %T into type CommitmentDuration", src)
	}

	*d, err = ParseCommitmentDuration(srcString)
	return err
}

// Value implements the sql/driver.Valuer interface.
func (d CommitmentDuration) Value() (driver.Value, error) {
	s, err := d.stringOrError()
	return driver.Value(s), err
}
