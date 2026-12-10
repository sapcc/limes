// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

import (
	"github.com/sapcc/go-api-declarations/internal/units"
	"github.com/sapcc/go-api-declarations/liquid"
)

// AvailabilityZone is the name of an availability zone.
//
// Valid values for real AZs are specified in the Limes configuration and reported in the InfoReport types of the subpackages.
// Two special values are used by Limes depending on the [Topology] of the resource or rate in question (cf. documentation on [Topology]):
//
//   - [AvailabilityZoneAny] ("any") marks values that are not bound to a specific AZ.
//   - [AvailabilityZoneUnknown] ("unknown") marks values that are bound to an unknown AZ (e.g. usage by assets in error states that cannot be associated with any known AZ).
type AvailabilityZone = liquid.AvailabilityZone

const (
	AvailabilityZoneAny     AvailabilityZone = liquid.AvailabilityZoneAny
	AvailabilityZoneUnknown AvailabilityZone = liquid.AvailabilityZoneUnknown
)

// Topology is an enum describing how capacity and usage reported by a certain resource or rate is structured.
// Limes currently understands three values:
//
//   - [FlatTopology] ("flat") describes resources and rates that are not AZ-aware at all.
//     In reports for such resources and rates, the AvailabilityZones field will contain exactly one key, [AvailabilityZoneAny].
//     Commitments can only be created in [AvailabilityZoneAny].
//   - [AZAwareTopology] ("az-aware") describes resources that measure capacity and usage by AZ, but do not support AZ-aware quota enforcement.
//     Since Limes assigns quota based on capacity and usage (which are both AZ-aware), quota in Limes is also reported by AZ;
//     however, the service that defines the resource will only enforce the sum of all AZ quotas as a single project quota.
//     In reports for such resources, the AvailabilityZones field will contain one key for each AZ.
//     There may also be an entry for [AvailabilityZoneUnknown] if needed, containing only capacity and usage, but never quota.
//     There may also be an entry for [AvailabilityZoneAny] exclusively to hold quota that is not bound to a specific AZ.
//     Commitments can only be created in real AZs, not in [AvailabilityZoneAny].
//   - [AZSeparatedTopology] ("az-separated") describes resources that are strictly AZ-aware, including AZ-aware quota enforcement.
//     All considerations for [AZAwareTopology] apply in kind, except that reports will never include [AvailabilityZoneAny].
//
// Rates only support [FlatTopology] at this time, but AZ awareness for rates may be added at a later point.
type Topology = liquid.Topology

const (
	FlatTopology        Topology = liquid.FlatTopology
	AZAwareTopology     Topology = liquid.AZAwareTopology
	AZSeparatedTopology Topology = liquid.AZSeparatedTopology
)

// Unit represents the unit a resource or rate is measured in.
//
// [UnitPiece] ("piece") is used for counted (rather than measured) resources or rates.
// Measured resources or rates use [UnitBytes] ("B") or any of its multiples ("KiB", "MiB", "GiB", "TiB", "PiB", "EiB").
// Non-standard units can be instantiated with the MultiplyBy() method on this type:
//
//	limitas.UnitKibibytes.String()                  // "KiB"
//	limitas.UnitKibibytes.MultiplyBy(512).String()  // "512 KiB"
//	limitas.UnitKibibytes.MultiplyBy(1024).String() // "MiB"
type Unit = units.Unit

var (
	UnitPiece     Unit = units.UnitPiece //nolint:revive // why do you complain about this and not above?
	UnitBytes     Unit = units.UnitBytes //nolint:revive // also, why do you not complain below!?
	UnitKibibytes Unit = units.UnitKibibytes
	UnitMebibytes Unit = units.UnitMebibytes
	UnitGibibytes Unit = units.UnitGibibytes
	UnitTebibytes Unit = units.UnitTebibytes
	UnitPebibytes Unit = units.UnitPebibytes
	UnitExbibytes Unit = units.UnitExbibytes
)
