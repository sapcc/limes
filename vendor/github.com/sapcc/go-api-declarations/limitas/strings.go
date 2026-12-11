// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package limitas

import "github.com/sapcc/go-api-declarations/liquid"

// AreaName identifies an area, that is: a set of services.
// This grouping is purely informational, cf. the package-level documentation for details.
//
// This type is used to distinguish area names from other types of string values in structs and function signatures.
type AreaName string

// ServiceName identifies a backend service that can have resources or rates.
//
// This type is used to distinguish service names from other types of string values in structs and function signatures.
type ServiceName string

// CategoryName identifies a category, that is: a set of resources and rates within a service.
// This grouping is purely informational, cf. the package-level documentation for details.
//
// This type is used to distinguish category names from other types of string values in structs and function signatures.
type CategoryName = liquid.CategoryName

// ResourceName identifies a resource within a service.
//
// This type is used to distinguish resource names from other types of string values in structs and function signatures.
type ResourceName = liquid.ResourceName

// RateName identifies a rate within a service.
//
// This type is used to distinguish rate names from other types of string values in structs and function signatures.
type RateName = liquid.RateName

// DomainUUID identifies a Keystone domain.
// It appears in type [DomainMetadata].
// Values of this type are called "domain_id" in other OpenStack services, but we call it UUID instead to distinguish it from integer IDs that Limes uses internally.
//
// This type is used to distinguish domain UUIDs from other types of string values in structs and function signatures.
type DomainUUID string

// ProjectUUID identifies a project known to Keystone.
// It appears in type [ProjectMetadata].
// Values of this type are called "project_id" in other OpenStack services, but we call it UUID instead to distinguish it from integer IDs that Limes uses internally.
//
// This type is used to distinguish project UUIDs from other types of string values in structs and function signatures.
type ProjectUUID = liquid.ProjectUUID
