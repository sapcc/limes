// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	"math/big"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// ProjectGetResponse is the response type for GET /v2/rates/projects and GET /v2/rates/projects/:project_uuid.
// It contains the latest state of all project-level dynamic rate data for one or many projects.
type ProjectGetResponse struct {
	// InfoReport is what GET /v2/rates/info would report.
	// It is only returned when the respective query option with=info is set.
	InfoReport    Option[InfoReport]                            `json:"info,omitzero"`
	DomainReports map[limitas.DomainUUID]ProjectsByDomainReport `json:"domains"`
}

// ProjectsByDomainReport groups [ProjectReport] instances for projects in the same domain.
// It appears in [ProjectGetResponse].
type ProjectsByDomainReport struct {
	ProjectReports map[limitas.ProjectUUID]ProjectReport `json:"projects"`
}

// ProjectReport contains project-level dynamic rate data for all services and rates
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectGetResponse].
type ProjectReport struct {
	limitas.ProjectMetadata
	Areas map[limitas.AreaName]ProjectAreaReport `json:"areas"`
}

// ProjectAreaReport contains project-wide dynamic rate data for all services and rates within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectReport].
type ProjectAreaReport struct {
	Services map[limitas.ServiceName]ProjectServiceReport `json:"services"`
}

// ProjectServiceReport contains project-wide dynamic rate data for a single service and all rates within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectAreaReport].
type ProjectServiceReport struct {
	// ScrapedAt is the most recent time at which usage data for this service within this
	// project was successfully collected from the backend, or None if no usage data has been collected yet.
	// It is only returned when the respective query option with=timing is set.
	ScrapedAt  Option[limitas.RFC3339EncodedTime]             `json:"scrapedAt,omitzero"`
	Categories map[limitas.CategoryName]ProjectCategoryReport `json:"categories"`
}

// ProjectCategoryReport contains project-wide dynamic rate data for all rates within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ProjectServiceReport].
type ProjectCategoryReport struct {
	Rates map[limitas.RateName]ProjectRateReport `json:"rates"`
}

// ProjectRateReport contains project-wide dynamic rate data for a single rate.
// It appears in [ProjectCategoryReport].
//
// The set of keys in the AvailabilityZones field depends on the rate's topology, as described in the documentation for type [Topology].
type ProjectRateReport struct {
	AvailabilityZones map[limitas.AvailabilityZone]ProjectAvailabilityZoneReport `json:"availabilityZones"`
}

// ProjectAvailabilityZoneReport contains project-wide dynamic rate data for a single rate in a single availability zone.
// It appears in [ProjectRateReport].
type ProjectAvailabilityZoneReport struct {
	// If the rate does not report usage, this field will contain None.
	Usage Option[*big.Int] `json:"usage,omitzero"`
	// ProjectLimit and ProjectWindow can be set by a project admin.
	// If the rate does not have a local project rate limit, this will be None.
	ProjectLimit  Option[uint64]         `json:"projectLimit,omitzero"`
	ProjectWindow Option[limitas.Window] `json:"projectWindow,omitzero"`
}

// ProjectRatePatchRequest is the request payload format for PATCH /v2/rates/:service_name/:rate_name/projects/:project_uuid.
type ProjectRatePatchRequest struct {
	AvailabilityZones map[limitas.AvailabilityZone]ProjectAvailabilityZonePatchRequest `json:"availabilityZones"`
}

// ProjectAvailabilityZonePatchRequest is a request to change rate limits for a specific rate and AZ.
// It appears in [ProjectRatePatchRequest].
type ProjectAvailabilityZonePatchRequest struct {
	Limit  Option[limitas.Uint64OrNegativeOne] `json:"limit,omitzero"`  // -1 means infinite (remove the Limit)
	Window Option[limitas.Window]              `json:"window,omitzero"` // has to be Some() when Limit.IsSome() and value != -1
}
