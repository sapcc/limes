// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	"math/big"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// DomainGetResponse is the response type for GET /v2/rates/domains and GET /v2/rates/domains/:domain_uuid.
// It contains the latest state of all dynamic rate data for one or many domains.
// This can only contain summed data from project level.
type DomainGetResponse struct {
	// InfoReport is what GET /v2/rates/info would report.
	// It is only returned when the respective query option with=info is set.
	InfoReport    Option[InfoReport]                  `json:"info,omitzero"`
	DomainReports map[limitas.DomainUUID]DomainReport `json:"domains"`
}

// DomainReport contains domain-wide dynamic rate data for all services and rates
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainGetResponse].
type DomainReport struct {
	limitas.DomainMetadata
	Areas map[limitas.AreaName]DomainAreaReport `json:"areas"`
}

// DomainAreaReport contains domain-wide dynamic rate data for all services and rates within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainReport].
type DomainAreaReport struct {
	Services map[limitas.ServiceName]DomainServiceReport `json:"services"`
}

// DomainServiceReport contains domain-wide dynamic rate data for a single service and all rates within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainAreaReport].
type DomainServiceReport struct {
	Categories map[limitas.CategoryName]DomainCategoryReport `json:"categories"`
}

// DomainCategoryReport contains domain-wide dynamic rate data for all rates within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [DomainServiceReport].
type DomainCategoryReport struct {
	Rates map[limitas.RateName]DomainRateReport `json:"rates"`
}

// DomainRateReport contains domain-wide dynamic rate data for a single rate.
// It appears in [DomainCategoryReport].
//
// The set of keys in the AvailabilityZones field depends on the rate's topology, as described in the documentation for type [Topology].
type DomainRateReport struct {
	AvailabilityZones map[limitas.AvailabilityZone]DomainAvailabilityZoneReport `json:"availabilityZones"`
}

// DomainAvailabilityZoneReport contains domain-wide dynamic rate data for a single rate in a single availability zone.
// It appears in [DomainRateReport].
type DomainAvailabilityZoneReport struct {
	// If the rate does not report usage, this field will contain None.
	Usage Option[*big.Int] `json:"usage,omitzero"`
}
