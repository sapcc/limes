// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// DomainGetResponse is the response type for GET /v2/resources/domains and GET /v2/resources/domains/:domain_uuid.
// It contains the latest state of all dynamic resource data for one or many domains.
// This can only contain summed data from project level.
type DomainGetResponse struct {
	// InfoReport is what GET /v2/resources/info would report.
	// Omitted unless the query option with=info is set.
	InfoReport    Option[InfoReport]                  `json:"info,omitzero"`
	DomainReports map[limitas.DomainUUID]DomainReport `json:"domains"`
}

// DomainReport contains domain-wide dynamic resource data for all services and resources
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainGetResponse].
type DomainReport struct {
	limitas.DomainMetadata
	Areas map[limitas.AreaName]DomainAreaReport `json:"areas"`
}

// DomainAreaReport contains domain-wide dynamic resource data for all services and resources within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainReport].
type DomainAreaReport struct {
	Services map[limitas.ServiceName]DomainServiceReport `json:"services"`
}

// DomainServiceReport contains domain-wide dynamic resource data for a single service and all resources within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainAreaReport].
type DomainServiceReport struct {
	Categories map[limitas.CategoryName]DomainCategoryReport `json:"categories"`
}

// DomainCategoryReport contains domain-wide dynamic resource data for all resources within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainServiceReport].
type DomainCategoryReport struct {
	Resources map[limitas.ResourceName]DomainResourceReport `json:"resources"`
}

// DomainResourceReport contains domain-wide dynamic resource data for a single resource.
// It appears in [DomainCategoryReport].
//
// The set of keys in the AZs field depends on the resource's topology, as described in the documentation for type [limitas.Topology].
type DomainResourceReport struct {
	AZs map[limitas.AvailabilityZone]DomainAZReport `json:"azs"`
}

// DomainAZReport contains domain-wide dynamic resource data for a single resource in a single availability zone.
// It appears in [DomainResourceReport].
type DomainAZReport struct {
	// Sum over all projects in this domain.
	Usage uint64 `json:"usage"`
	// Sum over all projects in this domain. Omitted if the resource does not report physical usage.
	PhysicalUsage Option[uint64] `json:"physicalUsage,omitzero"`

	// Sum of all commitment amounts over all projects in this domain, grouped by status and duration.
	// It is populated sparsely, so that only status and durations which exist will appear.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	Committed map[CommitmentStatus]map[CommitmentDuration]uint64 `json:"committed,omitempty"`

	// The total amount of unutilized confirmed commitments, defined as the sum of max(0, sum(Committed[Confirmed]) - Usage) over all projects in this domain.
	// This is not the same as evaluating the same formula with cluster-level data, because commitments in one project cannot cover usage in another project.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	CommittedConfirmedUnutilized Option[uint64] `json:"committedConfirmedUnutilized,omitzero"`

	// The total amount of usage not covered by a commitment, defined as max(0, Usage - (sum(Committed[Confirmed]) - CommittedConfirmedUnutilized)).
	// This value can thus be derived from the other values and is only included for convenience.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	UsageUncommitted Option[uint64] `json:"usageUncommitted,omitzero"`
}
