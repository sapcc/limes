// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"

	. "go.xyrillian.de/gg/option"
)

// RFC3339EncodedTime is a [time.Time] that marshals into JSON as RFC3339 timestamp.
//
// Expect a backwards-incompatible change here in the future:
// Once [typed struct tags] have been added to the language and encoding/json has been [extended to support them],
// fields of this type will be retyped to [time.Time] plus the appropriate struct tags.
//
// [typed struct tags]: https://github.com/golang/go/issues/74472
// [extended to support them]: https://github.com/golang/go/issues/81013
type RFC3339EncodedTime struct {
	time.Time
}

// MarshalJSONTo implements the [json.MarshalerTo] interface.
func (t RFC3339EncodedTime) MarshalJSONTo(enc *jsontext.Encoder) error {
	return json.MarshalEncode(enc, t.UTC().Format(time.RFC3339))
}

// UnmarshalJSONFrom implements the [json.UnmarshalerFrom] interface.
func (t *RFC3339EncodedTime) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var s string
	err := json.UnmarshalDecode(dec, &s)
	if err != nil {
		return err
	}
	t.Time, err = time.Parse(time.RFC3339, s)
	return err
}

// IntoRFC3339EncodedTime converts from [time.Time] to [RFC3339EncodedTime].
func IntoRFC3339EncodedTime(t time.Time) RFC3339EncodedTime {
	return RFC3339EncodedTime{Time: t}
}

// FromRFC3339EncodedTime converts from [RFC3339EncodedTime] to [time.Time].
func FromRFC3339EncodedTime(t RFC3339EncodedTime) time.Time {
	return t.Time
}

// Uint64OrNegativeOne is like uint64, but allows -1 as a sentinel value to indicate an infinite value.
// Within the Limitas API, this type is used when setting properties, and always appears wrapped into an additional [Option], such that:
//
//   - An unsigned integer N, unmarshaling into Some(Some(N), means "set the value to N".
//   - The integer value -1, unmarshaling into Some(None()), means "set the value to infinity".
//   - The null value (or omission of the field), unmarshaling into None(), means "leave the value unchanged".
//
// When reading back the value of the property later, Option[uint64] is used instead, with null/None meaning "infinity".
//
// All integer values < -1 will fail parsing.
//
// [Option]: https://pkg.go.dev/go.xyrillian.de/gg/option#Option
type Uint64OrNegativeOne Option[uint64]

// TODO: spelling out the semantics in the docstring shows that this type is somewhat ugly, esp. the semantic difference for null/None between reading and writing -> change internal structure from Option[uint64] to explicit struct to reduce confusion

// UnmarshalJSONFrom implements the [json.UnmarshalerFrom] interface.
func (t *Uint64OrNegativeOne) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() != jsontext.KindNumber {
		return fmt.Errorf("expected a number token for Uint64OrNegativeOne, but got a %s token", dec.PeekKind())
	}
	token, err := dec.ReadToken()
	if err != nil {
		return err
	}

	// option 1: uint64
	positiveValue, err := token.Uint()
	if err == nil {
		*t = Uint64OrNegativeOne(Some(positiveValue))
		return nil
	}

	// option 2: -1 (and technically -0 is also allowed)
	negativeValue, err := token.Int()
	if err != nil {
		return err
	}
	if negativeValue == 0 {
		*t = Uint64OrNegativeOne(Some(uint64(negativeValue)))
		return nil
	}
	if negativeValue < -1 {
		return fmt.Errorf("Uint64OrNegativeOne must be >= -1 (was %d)", negativeValue)
	}
	*t = Uint64OrNegativeOne(None[uint64]())
	return nil
}

// MarshalJSONTo implements the [json.MarshalerTo] interface.
func (t Uint64OrNegativeOne) MarshalJSONTo(enc *jsontext.Encoder) error {
	if value, ok := t.AsOption().Unpack(); ok {
		return json.MarshalEncode(enc, value)
	}
	return enc.WriteToken(jsontext.Int(-1))
}

// AsOption converts the value to an Option[uint64]:
// None represents "infinite / no limit" (-1 on the wire).
func (t Uint64OrNegativeOne) AsOption() Option[uint64] {
	return Option[uint64](t)
}

var (
	_ json.MarshalerTo     = RFC3339EncodedTime{}
	_ json.UnmarshalerFrom = &RFC3339EncodedTime{}
	_ json.MarshalerTo     = Uint64OrNegativeOne{}
	_ json.UnmarshalerFrom = &Uint64OrNegativeOne{}
)
