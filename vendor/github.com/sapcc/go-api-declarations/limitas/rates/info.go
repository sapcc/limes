// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package ratesv2

import (
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// InfoReport is the response type for GET /v2/rates/info.
// It contains metadata for all services and rates
// (that the requester's token has access to, and which are not excluded by requested filters).
type InfoReport struct {
	// All AZs known to Limes (excluding pseudo-AZs like "any").
	AllAZs []limitas.AvailabilityZone          `json:"allAZs"`
	Areas  map[limitas.AreaName]AreaInfoReport `json:"areas"`
}

// AreaInfoReport contains metadata for all services and rates within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
type AreaInfoReport struct {
	DisplayName string                                    `json:"displayName"`
	Services    map[limitas.ServiceName]ServiceInfoReport `json:"services"`
}

// ServiceInfoReport contains metadata for a single service and all rates within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [AreaInfoReport].
type ServiceInfoReport struct {
	DisplayName string                                      `json:"displayName"`
	Categories  map[limitas.CategoryName]CategoryInfoReport `json:"categories"`
}

// CategoryInfoReport contains metadata for all rates within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ServiceInfoReport].
type CategoryInfoReport struct {
	DisplayName string                              `json:"displayName"`
	Rates       map[limitas.RateName]RateInfoReport `json:"rates"`
}

// RateInfoReport contains metadata for a single rate.
// It appears in [CategoryInfoReport].
//
// The set of keys in the AZs field depends on the rate's topology, as described in the documentation for type [limitas.Topology].
type RateInfoReport struct {
	DisplayName string           `json:"displayName"`
	Unit        limitas.Unit     `json:"unit,omitzero"`
	Topology    limitas.Topology `json:"topology"`
	HasUsage    bool             `json:"hasUsage"`

	AZs map[limitas.AvailabilityZone]AZInfoReport `json:"azs"`
}

// RateInfoReport contains metadata for a single rate in a single availability zone.
// It appears in [RateInfoReport].
type AZInfoReport struct {
	// The default rate limit per project.
	// Omitted if no default rate limit has been configured.
	ProjectDefaultLimit  uint64                 `json:"projectDefaultLimit,omitempty"`
	ProjectDefaultWindow Option[limitas.Window] `json:"projectDefaultWindow,omitzero"`
}
