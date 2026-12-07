// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

// Package resourcesv2 contains the resource API portion of the [Limes v2 API].
// Please refer to the documentation there for foundational definitions, how the API works in general, and how this specification is structured.
//
// # Endpoint: GET /v2/resources/info
//
// Returns information about the cluster's resources.
// Without a cloud-admin token, the result is limited to those resources that are accessible in projects at or below the authenticated token scope.
//   - Accepts query parameter options as described by the type [limitas.InfoReportOptions].
//   - On success, the response body payload will be of type [InfoReport].
//
// # Endpoint: GET /v2/resources/cluster
//
// Returns a report with all dynamic resource data for the whole cluster.
// Requires a cloud-admin token.
//   - Accepts query parameter options as described by the type [ClusterReportOptions].
//   - On success, the response body payload will be of type [ClusterGetResponse].
//
// # Endpoint: GET /v2/resources/domains
//
// Returns a report with all dynamic resource data for all domains.
// Requires a cloud-admin token.
//   - Accepts query parameter options as described by the type [DomainReportOptions].
//   - On success, the response body payload will be of type [DomainGetResponse].
//
// # Endpoint: GET /v2/resources/domains/:domain_uuid // TODO: camelCase for all URL path parameters
//
// Returns a report with all dynamic resource data for the specific domain.
// Requires a cloud-admin token, or a domain-scoped token for the requested domain.
//   - Accepts query parameter options as described by the type [DomainReportOptions].
//   - On success, the response body payload will be of type [DomainGetResponse].
//
// # Endpoint: GET /v2/resources/projects
//
// Returns a report with all dynamic resource data for all projects.
// Requires a cloud-admin token, or a domain-scoped token if the request is limited to that domain via query parameter options.
//   - Accepts query parameter options as described by the type [ProjectReportOptions].
//   - On success, the response body payload will be of type [ProjectGetResponse].
//
// # Endpoint: GET /v2/resources/projects/:project_uuid
//
// Returns a report with all dynamic resource data for one project.
// Requires a project-scoped token for the requested project, or a token of any scope that includes this project.
//   - Accepts query parameter options as described by the type [ProjectReportOptions].
//   - On success, the response body payload will be of type [ProjectGetResponse].
//
// # Endpoint: PATCH /v2/resources/:service_name/:resource_name/projects/:project_uuid
//
// Updates user-specified constraints for a single resource within a single project.
// Requires a project-scoped token for the requested project, or a token of any scope that includes this project.
//   - The request body payload must be of type [ProjectResourcePatchRequest].
//   - On success, status code 204 (No Content) will be returned.
//
// # Endpoint: GET /v2/resources/availability
//
// Returns a report with how much free capacity is available to be consumed (that is, not used or covered by a commitment yet) in the whole cluster.
// Without a cloud-admin token, the result is limited to those resources that are accessible in projects at or below the authenticated token scope.
//   - On success, the response body payload will be of type [AvailabilityReport].
//
// # Endpoint: GET /v2/resources/commitments
//
// Returns a list of all commitments matching the query.
// Without a cloud-admin token, access is limited as described in the documentation for [CommitmentListOptions].
//   - Accepts query parameter options as described by the type [CommitmentListOptions].
//   - On success, the response body payload will be of type [CommitmentList].
//
// # Endpoint: GET /v2/resources/commitments/:uuid
//
// Returns a single commitment.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: POST /v2/resources/commitments/new
//
// Creates a new commitment (or performs a dry run of a commitment creation request).
//   - The request body payload must be of type [CommitmentRequest].
//   - On success, status code 201 (Created) will be returned, including for dry runs.
//   - On success, the response body payload will be of type [Commitment].
//   - Errors caused by insufficient committable capacity will be marked with status code 409 (Conflict) and might have a Retry-After header [RFC 9110, section 10.2.3].
//
// # Endpoint: PATCH /v2/resources/commitments/:uuid
//
// Updates properties of an existing commitment.
//   - The request body payload must be of type [CommitmentPatchRequest].
//   - On success, status code 202 (Accepted) will be returned.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/split
//
// Splits an existing commitment into two or more commitments.
//   - The request body payload must be of type [CommitmentSplitRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [CommitmentList].
//
// # Endpoint: POST /v2/resources/commitments/merge
//
// Merges two or more existing commitments into a single commitment.
//   - The request body payload must be of type [CommitmentMergeRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/convert
//
// Converts a commitment from one resource to another resource within the same availability zone.
// Permitted conversions are enumerated in [ResourceInfoReport.CommitmentConversionTargets].
//   - The request body payload must be of type [CommitmentConvertRequest].
//   - On success, status code 202 (Accepted) will be returned.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/renew
//
// Creates a new commitment that is set to be confirmed once the existing one expires.
//   - The request body payload must be of type [CommitmentRenewRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/receive
//
// Transfers a commitment or a part of it into another project.
//   - The request body payload must be of type [CommitmentReceiveRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [Commitment].
//
// # Endpoint: DELETE /v2/resources/commitments/:uuid
//
// Deletes the specified commitment.
// Without a cloud-admin token, only those commitments may be deleted whose [Commitment.CanBeDeleted] flag is set.
//   - On success, status code 204 (No Content) will be returned.
//
// [Limes v2 API]: https://pkg.go.dev/github.com/sapcc/go-api-declarations/limitas
package resourcesv2

import "github.com/sapcc/go-api-declarations/liquid"

// CommitmentUUID identifies a commitment.
// This type is used to distinguish commitment UUIDs from other types of string values in structs and function signatures.
type CommitmentUUID = liquid.CommitmentUUID
