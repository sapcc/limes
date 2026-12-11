// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package resourcesv2

import (
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/go-api-declarations/limitas"
)

// InfoReport is the response type for GET /v2/resources/info.
// It contains metadata for all services and resources
// (that the requester's token has access to, and which are not excluded by requested filters).
type InfoReport struct {
	// All AZs known to Limes (excluding pseudo-AZs like "any").
	AllAZs []limitas.AvailabilityZone          `json:"allAZs"`
	Areas  map[limitas.AreaName]AreaInfoReport `json:"areas"`
}

// AreaInfoReport contains metadata for all services and resources within one area
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [InfoReport].
type AreaInfoReport struct {
	DisplayName string                                    `json:"displayName"`
	Services    map[limitas.ServiceName]ServiceInfoReport `json:"services"`
}

// ServiceInfoReport contains metadata for a single service and all resources within it
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [AreaInfoReport].
type ServiceInfoReport struct {
	DisplayName string                                      `json:"displayName"`
	Categories  map[limitas.CategoryName]CategoryInfoReport `json:"categories"`
}

// CategoryInfoReport contains metadata for all resources within one category of a particular service
// (that the requester's token has access to, and which are not excluded by requested filters).
// It appears in [ServiceInfoReport].
type CategoryInfoReport struct {
	DisplayName string                                      `json:"displayName"`
	Resources   map[limitas.ResourceName]ResourceInfoReport `json:"resources"`
}

// ResourceInfoReport contains metadata for a single resource.
// It appears in [CategoryInfoReport].
type ResourceInfoReport struct {
	DisplayName string           `json:"displayName"`
	Unit        limitas.Unit     `json:"unit,omitzero"`
	Topology    limitas.Topology `json:"topology"`
	HasQuota    bool             `json:"hasQuota"`

	// Omitted if the resource does not allow creating commitments.
	CommitmentCreationRuleset Option[CommitmentCreationRuleset] `json:"commitmentCreationRuleset,omitzero"`

	// Omitted if conversions are not allowed for commitments in this resource.
	CommitmentConversionRules []CommitmentConversionRule `json:"commitmentConversionRules,omitempty"`
}
