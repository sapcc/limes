// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	"time"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// InfoReportOptions contains query parameter options for GET /v2/resources/info.
type InfoReportOptions struct {
	limitas.GenericInfoReportOptions
}

// ReportOptions contains query parameter options for resource reports.
// It appears in types [ClusterReportOptions], [DomainReportOptions] and [ProjectReportOptions].
type ReportOptions struct {
	limitas.GenericReportOptions
	// If set, report only on resources with this name (in all matching services and categories in which such a resource exists).
	ResourceName Option[limitas.ResourceName] `q:"resource"`
	// If set, populate Committed/UsageUncommitted/CommittedConfirmedUnutilized fields in the response.
	WithCommitmentStats bool `q:"with,value:commitmentStats"`
}

// ClusterReportOptions contains query parameter options for cluster resource reports.
type ClusterReportOptions struct {
	ReportOptions

	// If set, populate Subcapacities fields in the response.
	WithSubcapacities bool `q:"with,value:subcapacities"`
	// If set, populate ScrapedAt fields in the response.
	WithTiming bool `q:"with,value:timing"`
}

// DomainReportOptions contains query parameter options for domain resource reports.
type DomainReportOptions struct {
	ReportOptions
}

// ProjectReportOptions contains query parameter options for project resource reports.
type ProjectReportOptions struct {
	ReportOptions

	// If set, report only on projects within this domain.
	// Not allowed when a specific project is requested in the URL path.
	DomainUUID Option[limitas.DomainUUID] `q:"domainUUID"`

	// If set, populate HistoricalUsage fields in the response.
	// May require additional permissions.
	WithHistoricalUsage bool `q:"with,value:historicalUsage"`
	// If set, populate Subresources fields in the response.
	// May require additional permissions.
	WithSubresources bool `q:"with,value:subresources"`
	// If set, populate ScrapedAt fields in the response.
	// May require additional permissions.
	WithTiming bool `q:"with,value:timing"`
	// If set, populate MaxQuota and ForbidAutogrowth fields in the response.
	WithConstraints bool `q:"with,value:constraints"`
}

// CommitmentListOptions contains query parameter options for GET /v2/resources/commitments.
//
// Fields identified as "Scope filter" or "Type filter" follow the following rules:
//   - With a cloud-admin token, at most one scope filter may be set. If no scope filter is given, at least one type filter must be set.
//   - With any lesser token, exactly one scope filter must be set, regardless of whether type filters are set.
type CommitmentListOptions struct {
	// Scope filter: If set, only list commitments within this project (which the requesting token must have access to).
	ProjectUUID Option[limitas.ProjectUUID] `q:"projectUUID"`
	// Scope filter: If set, only list commitments within this domain (which the requesting token must have access to).
	DomainUUID Option[string] `q:"domainUUID"`
	// Scope filter: If set, list commitments across all projects that are in [TransferStatusPublic].
	OnlyPublic bool `q:"public"`

	// Type filter: If set, only list commitments for resources within this service.
	// Must be given if CategoryName or ResourceName is given below.
	ServiceName Option[limitas.ServiceName] `q:"service"`
	// Type filter: If set, only list commitments for resources within this category,
	// within the service identified by the ServiceName field.
	CategoryName Option[limitas.CategoryName] `q:"category"`
	// Type filter: If set, only list commitments for this resource,
	// within the service identified by the ServiceName field.
	ResourceName Option[limitas.ResourceName] `q:"resource"`

	// If set, only list commitments that have been changed in any way at or after the given timestamp.
	// For incremental updates, fill this field with the highest value of UpdatedAt observed
	// on a previous commitment list with all other options identical.
	UpdatedAtOrAfter Option[time.Time] `q:"updatedAtOrAfter,format:RFC3339"`
	// If set, include commitments in obsolete statuses (see documentation on CommitmentStatus enum for details).
	// May require additional permissions.
	WithObsolete bool `q:"with,value:obsolete"`
}
