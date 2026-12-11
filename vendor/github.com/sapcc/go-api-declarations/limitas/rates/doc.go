// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

// Package ratesv2 contains the rate API portion of the [Limes v2 API].
// Please refer to the documentation there for foundational definitions, how the API works in general, and how this specification is structured.
//
// # Endpoint: GET /v2/rates/info
//
// Returns information about the cluster's rates.
// Without a cloud-admin token, the result is limited to those rates that are accessible in projects at or below the authenticated token scope.
//   - Accepts query parameter options as described by the type [InfoReportOptions].
//   - On success, the response body payload will be of type [InfoReport].
//
// # Endpoint: GET /v2/rates/cluster
//
// Returns a report with all dynamic rate data for the whole cluster.
// Requires a cloud-admin token.
//   - Accepts query parameter options as described by the type [ClusterReportOptions].
//   - On success, the response body payload will be of type [ClusterGetResponse].
//
// # Endpoint: GET /v2/rates/domains
//
// Returns a report with all dynamic rate data for all domains.
// Requires a cloud-admin token.
//   - Accepts query parameter options as described by the type [DomainReportOptions].
//   - On success, the response body payload will be of type [DomainGetResponse].
//
// # Endpoint: GET /v2/rates/domains/:domainUUID
//
// Returns a report with all dynamic rate data for the specific domain.
// Requires a cloud-admin token, or a domain-scoped token for the requested domain.
//   - Accepts query parameter options as described by the type [DomainReportOptions].
//   - On success, the response body payload will be of type [DomainGetResponse].
//
// # Endpoint: GET /v2/rates/projects
//
// Returns a report with all dynamic rate data for all projects.
// Requires a cloud-admin token, or a domain-scoped token if the request is limited to that domain via query parameter options.
//   - Accepts query parameter options as described by the type [ProjectReportOptions].
//   - On success, the response body payload will be of type [ProjectGetResponse].
//
// # Endpoint: GET /v2/rates/projects/:projectUUID
//
// Returns a report with all dynamic rate data for one project.
// Requires a project-scoped token for the requested project, or a token of any scope that includes this project.
//   - Accepts query parameter options as described by the type [ProjectReportOptions].
//   - On success, the response body payload will be of type [ProjectGetResponse].
//
// # Endpoint: PATCH /v2/rates/:serviceName/:rateName/projects/:projectUUID
//
// Updates rate limit(s) for a single rate within a single project.
// Requires a project-scoped token for the requested project, or a token of any scope that includes this project.
//   - The request body payload must be of type [ProjectRatePatchRequest].
//   - On success, status code 204 (No Content) will be returned.
//
// [Limes v2 API]: https://pkg.go.dev/github.com/sapcc/go-api-declarations/limitas
package ratesv2
