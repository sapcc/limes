// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// InfoReportOptions contains query parameter options for GET /v2/rates/info.
type InfoReportOptions struct {
	limitas.GenericInfoReportOptions
}

// ReportOptions contains query parameter options for rate reports.
// It appears in type [ClusterReportOptions], [DomainReportOptions] and [ProjectReportOptions].
type ReportOptions struct {
	limitas.GenericReportOptions
	// If set, report only on rates with this name (in all matching services and categories in which such a rate exists).
	RateName Option[limitas.RateName] `q:"rate"`
}

// ClusterReportOptions contains query parameter options for cluster rate reports.
type ClusterReportOptions struct {
	ReportOptions
}

// DomainReportOptions contains query parameter options for domain rate reports.
type DomainReportOptions struct {
	ReportOptions
}

// ProjectReportOptions contains query parameter options for project rate reports.
type ProjectReportOptions struct {
	ReportOptions

	// If set, report only on projects within this domain.
	// Not allowed when a specific project is requested in the URL path.
	DomainUUID Option[limitas.DomainUUID] `q:"domainUUID"`

	// If set, populate ScrapedAt fields in the response.
	// May require additional permissions.
	WithTiming bool `q:"with,value:timing"`
}
