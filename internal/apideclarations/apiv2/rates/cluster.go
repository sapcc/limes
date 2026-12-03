// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	"github.com/sapcc/go-api-declarations/limes"
	"github.com/sapcc/go-api-declarations/liquid"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/db"
)

// ClusterGetResponse is the response type for GET /v2/rates/cluster.
// It contains the latest state of all dynamic rate data for the whole cluster.
// This can only contain summed data from project level.
type ClusterGetResponse struct {
	// InfoReport is what GET /v2/rates/info would report.
	// It is only returned when the respective query option with=info is set.
	InfoReport    Option[InfoReport] `json:"info,omitzero"`
	ClusterReport ClusterReport      `json:"cluster_report"`
}

// ClusterReport groups services of the whole cluster into areas,
// which are defined in the config.
// It appears in [ClusterGetResponse].
type ClusterReport struct {
	Areas map[string]ClusterAreaReport `json:"service_areas"`
}

// ClusterAreaReport contains data for one area.
// It appears in [ClusterReport].
type ClusterAreaReport struct {
	Services map[db.ServiceType]ClusterServiceReport `json:"services"`
}

// ClusterServiceReport contains data for one service.
// It appears in [ClusterAreaReport].
type ClusterServiceReport struct {
	Categories map[liquid.CategoryName]ClusterCategoryReport `json:"categories"`
}

// ClusterCategoryReport groups rates into categories, which are defined in the config.
// It appears in [ClusterServiceReport].
type ClusterCategoryReport struct {
	Rates map[liquid.RateName]ClusterRateReport `json:"rates"`
}

// ClusterRateReport contains data for one rate.
// It appears in [ClusterCategoryReport].
type ClusterRateReport struct {
	// TODO: note which AZs can surface here, depending on topology and various scenarios.
	AvailabilityZones map[limes.AvailabilityZone]ClusterAvailabilityZoneReport `json:"availability_zones"`
}

// ClusterAvailabilityZoneReport contains data for one availability zone.
// It appears in [ClusterRateReport].
type ClusterAvailabilityZoneReport struct {
	// UsageAsBigint is a big.Int that has to be serialized as string.
	// If the rate does not report usage, the rate is omitted from the ClusterCategoryReport.Rates map.
	UsageAsBigint string `json:"usage_as_bigint"`
}
