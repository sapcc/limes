// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	"encoding/json"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// ProjectGetResponse is the response type for GET /v2/resources/projects and GET /v2/resources/projects/:project_uuid.
// It contains the latest state of all project-level dynamic resource data for one or many projects.
type ProjectGetResponse struct {
	// InfoReport is what GET /v2/resources/info would report.
	// Omitted unless the query option with=info is set.
	InfoReport    Option[InfoReport]                            `json:"info,omitzero"`
	DomainReports map[limitas.DomainUUID]ProjectsByDomainReport `json:"domains"`
}

// ProjectsByDomainReport groups [ProjectReport] instances for projects in the same domain.
// It appears in [ProjectGetResponse].
type ProjectsByDomainReport struct {
	ProjectReports map[limitas.ProjectUUID]ProjectReport `json:"projects"`
}

// ProjectReport contains project-level dynamic resource data for all services and resources
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectGetResponse].
type ProjectReport struct {
	limitas.ProjectMetadata
	Areas map[limitas.AreaName]ProjectAreaReport `json:"areas"`
}

// ProjectAreaReport contains project-wide dynamic resource data for all services and resources within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectReport].
type ProjectAreaReport struct {
	Services map[limitas.ServiceName]ProjectServiceReport `json:"services"`
}

// ProjectServiceReport contains project-wide dynamic resource data for a single service and all resources within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectAreaReport].
type ProjectServiceReport struct {
	Categories map[limitas.CategoryName]ProjectCategoryReport `json:"categories"`

	// When the data in this report was collected from the backend, or None if no usage data has been collected yet.
	// Omitted unless the query option with=timing is set.
	ScrapedAt Option[limitas.RFC3339EncodedTime] `json:"scrapedAt,omitzero"`
}

// ProjectCategoryReport contains project-wide dynamic resource data for all resources within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectServiceReport].
type ProjectCategoryReport struct {
	Resources map[limitas.ResourceName]ProjectResourceReport `json:"resources"`
}

// ProjectResourceReport contains project-wide dynamic resource data for a single resource.
// It appears in [ProjectCategoryReport].
//
// The set of keys in the AZs field depends on the resource's topology, as described in the documentation for type [limitas.Topology].
type ProjectResourceReport struct {
	AZs map[limitas.AvailabilityZone]ProjectAZReport `json:"azs"`

	// An upper limit for how much quota will be assigned to this project (as a sum over all AZs).
	// Omitted unless the query option with=constraints is set.
	MaxQuota Option[uint64] `json:"maxQuota,omitzero"`

	// If true, automatic quota distribution will never assign more quota than the total amount of all confirmed commitments.
	// Omitted unless the query option with=constraints is set. With the option, either true or false will be shown explicitly.
	ForbidAutogrowth Option[bool] `json:"forbidAutogrowth,omitzero"`
}

// ProjectAZReport contains project-wide dynamic resource data for a single resource in a single availability zone.
// It appears in [ProjectResourceReport].
type ProjectAZReport struct {
	Usage uint64 `json:"usage"`
	// Historical usage data that is used as the basis for automatic quota distribution.
	// Omitted unless the query option with=historicalUsage is set, or if quota distribution for this resource does not require it.
	HistoricalUsage Option[HistoricalUsage] `json:"historicalUsage,omitzero"`
	// Omitted if the resource does not report physical usage.
	PhysicalUsage Option[uint64] `json:"physicalUsage,omitzero"`
	// A JSON-encoded list of [liquid.Subresource] instances describing distinct chunks of usage.
	// Omitted unless the query option with=subresources is set, or if the resource does not report subresources.
	Subresources json.RawMessage `json:"subresources,omitempty"`

	// Sum of all commitment amounts, grouped by status and duration.
	// It is populated sparsely, so that only status and durations which exist will appear.
	// Omitted unless the query option with=commitmentStats is set, and the resource has commitments.
	Committed map[CommitmentStatus]map[CommitmentDuration]uint64 `json:"committed,omitempty"`

	// The quota value assigned by Limes.
	// It might differ from what is being enforced in the service, if a new value computed by Limes has not been applied yet.
	// Omitted if the resource does not report quota.
	Quota Option[uint64] `json:"quota,omitzero"`
}

// HistoricalUsage contains historical project-level usage data for a single resource in a single availability zone.
// It appears in [ProjectAZReport], but only if quota distribution for this resource requires this data.
type HistoricalUsage struct {
	MinUsage uint64         `json:"minUsage"`
	MaxUsage uint64         `json:"maxUsage"`
	Duration limitas.Window `json:"duration"`
}

// ProjectResourcePatchRequest is the request payload format for PATCH /v2/resources/:service_name/:resource_name/projects/:project_uuid.
type ProjectResourcePatchRequest struct {
	// Omit this field to leave the limit unchanged, or set it to infinite ("-1") to remove the limit.
	MaxQuota Option[limitas.Uint64OrNegativeOne] `json:"maxQuota,omitzero"`

	// Omit this field to leave the flag unchanged.
	ForbidAutogrowth Option[bool] `json:"forbidAutogrowth,omitzero"`
}
