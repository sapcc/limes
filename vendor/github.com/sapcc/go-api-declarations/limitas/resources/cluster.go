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
	// Omitted unless the query option with=info is set.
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
	Categories map[limitas.CategoryName]ClusterCategoryReport `json:"categories"`

	// When the data in this report was collected from the backend, or None if no usage data has been collected yet.
	// This only applies to natively cluster-wide data (e.g. capacity), not to data aggregated across projects (e.g. usage).
	// Omitted unless the query option with=timing is set.
	ScrapedAt Option[limitas.RFC3339EncodedTime] `json:"scrapedAt,omitzero"`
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
// The set of keys in the AZs field depends on the resource's topology, as described in the documentation for type [limitas.Topology].
type ClusterResourceReport struct {
	AZs map[limitas.AvailabilityZone]ClusterAZReport `json:"azs"`
}

// ClusterAZReport contains cluster-wide dynamic resource data for a single resource in a single availability zone.
// It appears in [ClusterResourceReport].
type ClusterAZReport struct {
	Capacity    uint64 `json:"capacity"`
	RawCapacity uint64 `json:"rawCapacity"`
	// A JSON-encoded list of [liquid.Subcapacity] instances describing distinct chunks of capacity.
	// Omitted unless the query option with=subcapacities is set, or if the resource does not report subcapacities.
	Subcapacities json.RawMessage `json:"subcapacities,omitempty"` // TODO (for later): a concrete type that documents the unmarshaling semantics, e.g. limitas.JSONPayload[[]liquid.Subcapacity]; same for subresources

	// Sum over all projects.
	Usage uint64 `json:"usage"`
	// Sum over all projects. Omitted if the resource does not report physical usage.
	PhysicalUsage Option[uint64] `json:"physicalUsage,omitzero"`

	// Sum of all commitment amounts over all projects, grouped by status and duration.
	// It is populated sparsely, so that only status and durations which exist will appear.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	Committed map[CommitmentStatus]map[CommitmentDuration]uint64 `json:"committed,omitempty"`

	// The total amount of unutilized confirmed commitments, defined as the sum of max(0, sum(Committed[Confirmed]) - Usage) over all projects.
	// This is not the same as evaluating the same formula with cluster-level data, because commitments in one project cannot cover usage in another project.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	CommittedConfirmedUnutilized Option[uint64] `json:"committedConfirmedUnutilized,omitzero"`

	// The total amount of usage not covered by a commitment, defined as max(0, Usage - (sum(Committed[Confirmed]) - CommittedConfirmedUnutilized)).
	// This value can thus be derived from the other values and is only included for convenience.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	UsageUncommitted Option[uint64] `json:"usageUncommitted,omitzero"`
}
