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
	// It is only returned when the respective query option with=info is set.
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
	// ScrapedAt is the most recent time at which usage data for this service within this
	// project was successfully collected from the backend, or None if no usage data has been collected yet.
	// It is only returned when the respective query option with=timing is set.
	ScrapedAt  Option[limitas.RFC3339EncodedTime]             `json:"scrapedAt,omitzero"`
	Categories map[limitas.CategoryName]ProjectCategoryReport `json:"categories"`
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
// The set of keys in the AvailabilityZones field depends on the resource's topology, as described in the documentation for type [Topology].
type ProjectResourceReport struct {
	AvailabilityZones map[limitas.AvailabilityZone]ProjectAvailabilityZoneReport `json:"availabilityZones"`
	// MaxQuota and ForbidAutogrowth can be set by a project admin.
	// They are only returned when the respective query option with=constraints is set.
	MaxQuota         Option[uint64] `json:"maxQuota,omitzero"`
	ForbidAutogrowth Option[bool]   `json:"forbidAutogrowth,omitzero"`
}

// ProjectAvailabilityZoneReport contains project-wide dynamic resource data for a single resource in a single availability zone.
// It appears in [ProjectResourceReport].
type ProjectAvailabilityZoneReport struct {
	// Usage is the usage in this project as reported by the service.
	Usage uint64 `json:"usage"`
	// Quota is the quota value which was calculated in Limes for this availability zone.
	// It might differ to the value set in the service, when the backend of the service was not yet updated.
	// It is only returned when the resource has quota.
	Quota Option[uint64] `json:"quota,omitzero"`
	// Committed is the sum of committed amounts grouped by their Status and then CommitmentDuration.
	// It is populated sparsely, so that only status and durations which exist will appear.
	// It is only returned when the respective query option with=commitmentStats is set.
	Committed map[CommitmentStatus]map[CommitmentDuration]uint64 `json:"committed,omitempty"`
	// PhysicalUsage is usage of physical hardware resources which results from the Usage.
	// It is only returned when the service reports it.
	PhysicalUsage Option[uint64] `json:"physicalUsage,omitzero"`
	// HistoricalUsage are the statistics on which the automatic quota distribution is based on.
	// It is only returned when automatic quota distribution is configured for this resource.
	// It is only returned when the respective query option with=historicalUsage is set.
	HistoricalUsage Option[HistoricalUsage] `json:"historicalUsage,omitzero"`
	// Subresources is formatted as json.RawMessage for convenience for reading from the database.
	// The content will be a marshalled []liquid.Subresource.
	// It is only returned when the respective query option with=subresources is set.
	Subresources json.RawMessage `json:"subresources,omitempty"`
}

// HistoricalUsage contains historical summed data for an availability zone.
// It appears in [ProjectAvailabilityZoneReport].
type HistoricalUsage struct {
	MinUsage uint64         `json:"minUsage"`
	MaxUsage uint64         `json:"maxUsage"`
	Duration limitas.Window `json:"duration"`
}

// ProjectResourcePatchRequest is the request payload format for PATCH /v2/resources/:service_name/:resource_name/projects/:project_uuid.
type ProjectResourcePatchRequest struct {
	MaxQuota         Option[limitas.Uint64OrNegativeOne] `json:"maxQuota,omitzero"`         // None means no change, -1 means infinite (remove the MaxQuota)
	ForbidAutogrowth Option[bool]                        `json:"forbidAutogrowth,omitzero"` // None means no change
}
