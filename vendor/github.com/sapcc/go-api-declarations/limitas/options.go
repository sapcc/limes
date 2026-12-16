// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

import . "go.xyrillian.de/gg/option"

// GenericReportOptions contains query parameter options that are shared between resources and rates reports.
// It appears in the ReportOptions types of the subpackages.
type GenericReportOptions struct {
	// If set, report only on this area and all services within it.
	AreaName Option[AreaName] `q:"area"`
	// If set, report only on this service and everything within it.
	ServiceName Option[ServiceName] `q:"service"`
	// If set, report only on this category (in all matching services in which it exists) and all resources/rates within it.
	CategoryName Option[CategoryName] `q:"category"`
	// If set, populate the InfoReport field in the response.
	WithInfo bool `q:"with,value:info"`
}

// InfoReportOptions contains query parameter options that are shared between the GET /info endpoints of the resources and rates API.
type InfoReportOptions struct { // TODO: do we want to instantiate {resourcesv2,ratesv2}.InfoReportOptions for futureproofing? -> yes
	// If set, process the request as though the requester's token was scoped to this domain.
	// This typically requires elevated privilege, i.e. a cloud-admin token.
	// May not be set if ProjectUUID is also set.
	DomainUUID Option[DomainUUID] `q:"domain_uuid"`

	// If set, process the request as though the requester's token was scoped to this project.
	// This typically requires elevated privilege, i.e. a cloud-admin token or one scoped to the project's domain.
	// May not be set if DomainUUID is also set.
	ProjectUUID Option[ProjectUUID] `q:"project_uuid"`
}
