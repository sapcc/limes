// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	"github.com/sapcc/go-api-declarations/limitas"
)

// AvailabilityReport is the response type for GET /v2/resources/availability.
// It contains availability data for all services and resources
// (that the requester's token has access to, and which are not excluded by requested filters).
type AvailabilityReport struct {
	Areas map[limitas.AreaName]AreaAvailabilityReport `json:"areas"`
}

// AreaAvailabilityReport contains availability data for all services and resources within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [AvailabilityReport].
type AreaAvailabilityReport struct {
	Services map[limitas.ServiceName]ServiceAvailabilityReport `json:"services"`
}

// ServiceAvailabilityReport contains availability data for a single service and all resources within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [AreaAvailabilityReport].
type ServiceAvailabilityReport struct {
	Categories map[limitas.CategoryName]CategoryAvailabilityReport `json:"categories"`
}

// CategoryAvailabilityReport contains availability data for all resources within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ServiceAvailabilityReport].
type CategoryAvailabilityReport struct {
	Resources map[limitas.ResourceName]ResourceAvailabilityReport `json:"resources"`
}

// ResourceAvailabilityReport contains availability data for a single resource.
// It appears in [CategoryAvailabilityReport].
//
// The set of keys in the AvailabilityZones field depends on the resource's topology, as described in the documentation for type [Topology].
type ResourceAvailabilityReport struct {
	AvailabilityZones map[limitas.AvailabilityZone]AZResourceAvailabilityReport `json:"availabilityZones"`
}

// AZResourceAvailabilityReport contains availability data for a single resource in a single availability zone.
// It appears in [ResourceAvailabilityReport].
type AZResourceAvailabilityReport struct { // TODO: inconsistency, other AZ-resource-level reports are called `{Cluster,Domain,Project}AvailabilityZoneReport`, but I realize that `AvailabilityAvailabilityZoneReport` is a bad idea :); suggestion: rename this endpoint from .../availability to .../allocation and call it "allocation report" -> no on "allocation report" because it shows the opposite of allocation only (and intentionally so) -> rename to AZAvailabilityReport, also change all other AZ-level reports (e.g. ClusterAvailabilityZoneReport -> ClusterAZReport) for consistency
	// How much free capacity is available to be consumed in the whole cluster
	// (that is, not used or covered by a commitment yet).
	AvailableCapacity uint64 `json:"available"`
}
