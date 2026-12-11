// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	"math/big"

	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// ClusterGetResponse is the response type for GET /v2/rates/cluster.
// It contains the latest state of all dynamic rate data for the whole cluster.
// This can contain summed data from project level or data only available on cluster level.
type ClusterGetResponse struct {
	// InfoReport is what GET /v2/rates/info would report.
	// Omitted unless the query option with=info is set.
	InfoReport    Option[InfoReport] `json:"info,omitzero"`
	ClusterReport ClusterReport      `json:"clusterReport"`
}

// ClusterReport contains cluster-wide dynamic rate data for all services and rates
// (that are not excluded by requested filters).
// It appears in [ClusterGetResponse].
type ClusterReport struct {
	Areas map[limitas.AreaName]ClusterAreaReport `json:"areas"`
}

// ClusterAreaReport contains cluster-wide dynamic rate data for all services and rates within one area
// (that are not excluded by requested filters).
// It appears in [ClusterReport].
type ClusterAreaReport struct {
	Services map[limitas.ServiceName]ClusterServiceReport `json:"services"`
}

// ClusterServiceReport contains cluster-wide dynamic rate data for a single service and all rates within it
// (that are not excluded by requested filters).
// It appears in [ClusterAreaReport].
type ClusterServiceReport struct {
	Categories map[limitas.CategoryName]ClusterCategoryReport `json:"categories"`
}

// ClusterCategoryReport contains cluster-wide dynamic rate data for all rates within one category of a particular service
// (that are not excluded by requested filters).
// It appears in [ClusterServiceReport].
type ClusterCategoryReport struct {
	Rates map[limitas.RateName]ClusterRateReport `json:"rates"`
}

// ClusterRateReport contains cluster-wide dynamic rate data for a single rate.
// It appears in [ClusterCategoryReport].
//
// The set of keys in the AZs field depends on the rate's topology, as described in the documentation for type [limitas.Topology].
type ClusterRateReport struct {
	AZs map[limitas.AvailabilityZone]ClusterAZReport `json:"azs"`
}

// ClusterAZReport contains cluster-wide dynamic rate data for a single rate in a single availability zone.
// It appears in [ClusterRateReport].
type ClusterAZReport struct {
	// Sum over all projects. Omitted if the rate does not report usage (see [RateInfoReport.HasUsage]).
	Usage Option[*big.Int] `json:"usage,omitzero"`

	// Omitted if the rate does not have a global rate limit.
	GlobalLimit  Option[uint64]         `json:"globalLimit,omitzero"`
	GlobalWindow Option[limitas.Window] `json:"globalWindow,omitzero"`
}
