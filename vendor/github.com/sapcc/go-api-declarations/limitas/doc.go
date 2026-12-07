// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

// Package limitas contains the specification for the v2 API of [Limes] (due to be renamed to Limitas),
// an OpenStack service for managing quotas, commitments as well as usage and capacity data.
//
// # Ontology
//
// Limes follows the Keystone model of projects grouped into domains.
// Please refer to the [Keystone documentation] for details.
// As an exception, Limes does not make use of the project hierarchy established by Keystone, specifically:
//
//   - Usage and commitments in a subproject have no bearing on the parent project.
//   - Quotas and rate limits assigned to a parent project are not usable within subprojects.
//
// Entities tracked by Limes are structured into areas, then services, then categories, then resources and rates as follows:
//
//   - A service is any backend service that can track resources and/or rates.
//     Examples include Nova (the OpenStack compute service) or Cinder (the OpenStack block storage service).
//   - Within a service, a resource is any countable or measurable kind of entity.
//   - Within a service, a rate is any countable or measurable series of events or transfers.
//   - Each service is grouped into an area, and each resource/rate within a service is grouped into a category.
//     These groupings are purely informational, and can be used to filter reports or to organize UIs displaying data from the Limes API.
//     Reports use all four levels of hierarchy, but requests identify a resource or rate only using its own name and that of its service.
//
// Area and service names are unique across all services; but the names of categories, resources and rates are only unique within their respective service.
// Thus, resources and rates are usually named in conjunction with their respective service name.
// For example, there may be multiple resources called "capacity", but "swift/capacity" refers specifically to the "capacity" resource in the "swift" service.
//
// # Inside a resource: Usage, quota, capacity, overcommit
//
// Resources describe objects that are provisioned at some point and then kept around until they are later deleted.
// Examples of resources include VMs in a compute service, volumes in a storage service, or floating IPs in a network service.
// (This does not mean that each individual floating IP is a resource. The entire concept of "floating IPs" is the resource.)
// Resource usage and capacity is always measured at a specific point in time, like for the Prometheus metric type "gauge".
//
// All resources report a usage value for each Keystone project.
// This describes how much of the resource is used by objects created within the project.
// For example, the usage for the resource "nova/cores" is the sum of all vCPUs allocated to each VM in that project.
//
// Some resources report a physical usage value for each Keystone project.
// This describes how much of the resource is physically used instead of just being allocated to a relevant virtual or logical unit.
// For example, an NFS share with a total size of 10 GiB containing 3 GiB worth of files would contribute 10 GiB of usage, but only 3 GiB of physical usage towards the resource "manila/share_capacity".
// As a rule of thumb, for resources that draw the distinction, usage can be overcommitted, but physical usage cannot.
//
// Some resources report a quota value for each Keystone project.
// If so, provisioning of new assets will be rejected with "quota exceeded" if and only if usage would exceed quota afterwards.
//
// All resources report a capacity value that applies to the entire OpenStack deployment.
// For example, the capacity for the resource "nova/cores" would be the total amount of CPU cores available across all Nova hypervisors.
//
// The capacity value that the service itself reports is also called "raw capacity".
// Limes may be configured to apply an "overcommit factor" to obtain the final capacity value, which may be called "effective capacity" if the distinction is necessary.
// For example, the resource "nova/cores" is often overcommitted because most users do not put 100% load on their VMs all the time.
// In this case, quota values are computed and usage values are reported relative to the effective capacity.
//
// Capacity and usage may be AZ-aware, in which case one value will be reported per availability zone (AZ).
// Quota is only optionally modelled as AZ-aware since most OpenStack services do not support AZ-aware quota at this time.
// Whether or not a resource is AZ-aware is indicated in its [Topology] setting.
//
// # Resource commitments
//
// Resources may be configured to allow for commitments to be created.
// A commitment represents a guarantee by the cloud platform that a specific project can provision a guaranteed minimum amount of a resource.
// For example, if a project currently has a usage of 8 for the resource "neutron/routers", taking out a commitment for 10 routers would mean that the cloud guarantees that this project can provision 10 - 8 = 2 additional routers in the future.
// Usage that is covered by a commitment turns back into a reservation when the corresponding objects are decommissioned.
// For example, continuing the previous scenario, if the project with a commitment for 10 routers deletes 2 of their 8 routers, then the cloud shall guarantee that this project can provision 10 - 6 = 4 additional routers in the future.
//
// Each commitment refers to some amount of a resource being reserved for a specific project in a certain AZ.
// Multiple commitments can be confirmed at the same time for the same project, resource and AZ, in which case the guaranteed-deployable amount of resource will be equal to the sum of all confirmed commitments.
//
// # Inside a rate: Usage, rate limits
//
// Rates are measurements that only ever increase over time, similar to the Prometheus metric type "counter".
// For example, if a compute service has the resource "VMs", it might have rates like "VM creations" or "VM deletions".
// Rates describe countable events like in this example, or measurable transfers like "bytes received" or "bytes transferred" on network links.
//
// Some rates report a usage value for each Keystone project.
// Usage for each project will increase monotonically over time.
//
// Some rates have a project-scoped rate limit value for each Keystone project.
// Rate limits consist of an amount and a window of time, such that, once that many operations have been observed within that window of time, further operations will be rejected with "rate limit exceeded" until the window elapses.
// Separately from project-scoped rate limits, rates may also have a global limit that applies across all domains and projects.
//
// Rate limits and usage may be AZ-aware, in which case one value will be reported per availability zone (AZ).
// Whether or not a rate is AZ-aware is indicated in its [Topology] setting.
//
// # API structure
//
// The Limes v2 API is a REST-like HTTP API akin to those of most other OpenStack services.
// Like with any other OpenStack API, the client authenticates to Limes by providing its [Keystone token] in the HTTP header "X-Auth-Token".
// Requests without a valid token will be rejected with status 401 (Unauthorized).
// Requests with a valid token that confers insufficient access will be rejected with status 403 (Forbidden).
//
// The actual endpoints of the API are split between those governing resources and those governing rates, and are documented in [subpackage resources] and [subpackage rates], respectively.
// Therein, each individual endpoint is documented in a section of the package docstring whose title starts with "Endpoint:".
// The full URL of the endpoint shall be obtained by appending the subpath from the section header to the base URL, which is stored in the Keystone service catalog under service type "limitas".
//
// The documentation for an endpoint may refer to a request body being expected or a response body being generated on success.
// In all such cases, the request or response body will be encoded as "Content-Type: application/json".
// The structure of the payload must conform to how the referenced Go type would be serialized by the Go standard library's "encoding/json" package. (TODO: specify encoding/json/v2 instead, also set RejectUnknownMembers)
// Specifically, omitting a field in a request type will use the [zero value] for that field, which will result in status 400 (Bad Request) for all fields not marked as omitempty or omitzero.
//
// The documentation for an endpoint may refer to a Go type that encodes acceptable query parameter options.
// In all such cases, Limes will parse the query part of the request URL into that type using [opts.ParseQueryString], following the rules documented there.
// When initiating a request, clients may generate suitable query strings using [opts.BuildQueryString].
//
// Some endpoints will behave differently based on the scope of the token, as documented in the section for the respective endpoint.
// In this context, a "cloud-admin token" refers to whatever scope the administrator of the respective OpenStack has designated as cloud-admin scope.
// This may either mean a system-scoped token, a token scoped to a certain well-known cloud-admin project or any token bearing certain restricted roles.
//
// When producing a successful response, the status code shall be 200 (OK) unless noted otherwise.
// When producing an error response (with a status code between 400 and 599), Limes will include a response body of "Content-Type: text/plain" to indicate the error.
//
// [Limes]: https://github.com/sapcc/limes
// [Keystone documentation]: https://docs.openstack.org/keystone/latest/admin/identity-concepts.html
// [Keystone token]: https://docs.openstack.org/api-ref/identity/v3/index.html#password-authentication-with-scoped-authorization
// [subpackage resources]: https://pkg.go.dev/github.com/sapcc/go-api-declarations/limitas/resources
// [subpackage rates]: https://pkg.go.dev/github.com/sapcc/go-api-declarations/limitas/rates
// [zero value]: https://go.dev/ref/spec#The_zero_value
package limitas

import (
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-api-declarations/opts"
)

// force import to make docstring links work
var _ = opts.BuildQueryString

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

// TODO: general reminder, docstrings for report structs and their contents not reviewed yet (except for the generic Area-Service-Category-Resource/Rate structure levels)
