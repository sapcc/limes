// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	"encoding/json"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// ClusterGetResponse is the response type for GET /v2/resources/cluster.
// It contains the latest state of all dynamic resource data for the whole cluster.
// This can contain summed data from project level or data only available on cluster level.
type ClusterGetResponse struct {
	// InfoReport is what GET /v2/resources/info would report.
	// It is only returned when the respective query option with=info is set.
	InfoReport    Option[InfoReport] `json:"info,omitzero"`
	ClusterReport ClusterReport      `json:"clusterReport"`
}

// ClusterReport contains cluster-wide dynamic resource data for all services and resources
// (that are not excluded by requested filters).
// It appears in [ClusterGetResponse].
type ClusterReport struct {
	Areas map[limitas.AreaName]ClusterAreaReport `json:"areas"`
}

// ClusterAreaReport contains cluster-wide dynamic resource data for all services and resources within one area
// (that are not excluded by requested filters).
// It appears in [ClusterReport].
type ClusterAreaReport struct {
	Services map[limitas.ServiceName]ClusterServiceReport `json:"services"`
}

// ClusterServiceReport contains cluster-wide dynamic resource data for a single service and all resources within it
// (that are not excluded by requested filters).
// It appears in [ClusterAreaReport].
type ClusterServiceReport struct {
	// ScrapedAt is the most recent time at which capacity and usage data for this service within this
	// cluster was successfully collected from the backend, or None if no usage data has been collected yet.
	// It is only returned when the respective query option with=timing is set.
	ScrapedAt  Option[limitas.RFC3339EncodedTime]             `json:"scrapedAt,omitzero"`
	Categories map[limitas.CategoryName]ClusterCategoryReport `json:"categories"`
}

// ClusterCategoryReport contains cluster-wide dynamic resource data for all resources within one category of a particular service
// (that are not excluded by requested filters).
// It appears in [ClusterServiceReport].
type ClusterCategoryReport struct {
	Resources map[limitas.ResourceName]ClusterResourceReport `json:"resources"`
}

// ClusterResourceReport contains cluster-wide dynamic resource data for a single resource.
// It appears in [ClusterCategoryReport].
//
// The set of keys in the AvailabilityZones field depends on the resource's topology, as described in the documentation for type [Topology].
type ClusterResourceReport struct {
	AvailabilityZones map[limitas.AvailabilityZone]ClusterAvailabilityZoneReport `json:"availabilityZones"`
}

// ClusterAvailabilityZoneReport contains cluster-wide dynamic resource data for a single resource in a single availability zone.
// It appears in [ClusterResourceReport].
type ClusterAvailabilityZoneReport struct {
	// Capacity is what Limes considers the usable amount of this resource.
	// It is calculated as RawCapacity*OvercommitFactor, where OvercommitFactor=1 when not configured.
	Capacity uint64 `json:"capacity"`
	// RawCapacity is what the service reports as capacity for this resource.
	RawCapacity uint64 `json:"rawCapacity"`
	// Usage is the sum of the usages across all projects as reported by the service.
	Usage uint64 `json:"usage"`
	// Committed is the sum of committed amounts across all projects grouped by their Status and then CommitmentDuration.
	// It is populated sparsely, so that only status and durations which exist will appear .
	// It is only returned when the resource supports commitments. (TODO: incorrect, also when there are existing commitments, even if no new allowed)
	// It is only returned when the respective query option with=commitmentStats is set.
	Committed map[CommitmentStatus]map[CommitmentDuration]uint64 `json:"committed,omitempty"`
	// CommittedConfirmedUnutilized is the sum of max(0, CommittedConfirmed - Usage) for each project in this cluster.
	// If computed as sum of CommittedConfirmed - sum of Usage, the result is semantically wrong (commitments cannot cover other projects).
	// It is only returned when the resource supports commitments.
	// It is only returned when the respective query option with=commitmentStats is set.
	CommittedConfirmedUnutilized Option[uint64] `json:"committedConfirmedUnutilized,omitzero"`
	// UsageUncommitted can also be derived as sum of max(0, Usage - (Committed.Values().Sum() - CommittedConfirmedUnutilized)).
	// so this is only reported for convenience purposes.
	// It is only returned when the resource supports commitments.
	// It is only returned when the respective query option with=commitmentStats is set.
	UsageUncommitted Option[uint64] `json:"usageUncommitted,omitzero"`
	// PhysicalUsage is collected per project and then summed, same as Usage.
	PhysicalUsage Option[uint64] `json:"physicalUsage,omitzero"`
	// Subcapacities is formatted as json.RawMessage for convenience for reading from the database.
	// The content will be a marshalled []liquid.Subcapacity.
	// It is only returned when the respective query option with=subcapacities is set.
	Subcapacities json.RawMessage `json:"subcapacities,omitempty"`
}
