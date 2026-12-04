// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

// Package apiv2 contains the specification for the v2 API of [Limes], an OpenStack service for managing quotas as well as usage and capacity data.
//
// # Concepts
//
// TODO: copy this section from v1 API and/or the LIQUID API when the API is finished
//
// # API structure
//
// The Limes v2 API is structured as a REST-like HTTP API akin to those of the various OpenStack services.
// Like with any other OpenStack API, clients authenticate by providing their [Keystone token] in the HTTP header "X-Auth-Token".
// Requests without a valid token will be rejected with status 401 (Unauthorized).
// Requests with a valid token that confers insufficient access will be rejected with status 403 (Forbidden).
//
// Some endpoints will provide different information based on the scope of the token, as documented in the section for the respective endpoint.
// In this context, a "cloud-admin token" refers to whatever scope the administrator of the respective OpenStack has designated as cloud-admin scope.
// This may either mean a system-scoped token, or a token scoped to a certain well-known cloud-admin project.
//
// Each individual endpoint is documented in a section of this docstring whose title starts with "Endpoint:".
// Unless noted otherwise, a liquid must implement all documented endpoints.
// The full URL of the endpoint is obtained by appending the subpath from the section header to Limes's base URL from the Keystone service catalog.
//
// The documentation for an endpoint may refer to a request body being expected or a response body being generated on success.
// In all such cases, the request or response body will be encoded as "Content-Type: application/json".
// The structure of the payload must conform to how the referenced Go type would be serialized by the Go standard library's "encoding/json" package.
// All request body fields that are not tagged with omitempty or omitzero must be present in the JSON object;
// omitting a required field will result in a 400 (Bad Request) error.
//
// When producing a successful response, the status code shall be 200 (OK) unless noted otherwise.
// When producing an error response (with a status code between 400 and 599), the liquid shall include a response body of "Content-Type: text/plain" to indicate the error.
//
// # Common query arguments
//
// TODO: fill when implemented
//
// # Endpoint: GET /v2/resources/info
//
// Returns information about the cluster's resources, potentially limited to those resources that are accessible within the authenticated scope:
// A project-scoped token will receive information about all resources available in that project.
// A domain-scoped token will receive information about all resources available in at least one project of that domain.
// A cloud-admin token will receive information about all resources.
// A domain-scoped token can be reduced to the scope of a project by specifying a project_uuid query parameter.
// A cloud-admin token can be reduced to the scope of a domain or project by specifying a domain_uuid or project_uuid query parameter.
//   - On success, the response body payload will be of type [resourcesv2.InfoReport].
//
// # Endpoint: GET /v2/resources/cluster
//
// Returns the latest state of all dynamic resource data for the whole cluster.
// This path is only available to users with cloud-admin token.
//   - On success, the response body payload will be of type [resourcesv2.ClusterGetResponse].
//
// # Endpoint: GET /v2/resources/domains(/:domain_uuid)?
//
// Returns the latest state of all dynamic resource data for one or many domains.
// A project-scoped token cannot access this path.
// A domain-scoped token can only access this path, if its domain_uuid is set in the URL parameter.
// A cloud-admin token can receive data for requests with and without domain_uuid.
//   - On success, the response body payload will be of type [resourcesv2.DomainGetResponse].
//
// # Endpoint: GET /v2/resources/projects(/:project_uuid)?
//
// Returns the latest state of all dynamic resource data for one or many projects.
// A project-scoped token can only access this path, if its project_uuid is set in the URL parameter.
// A domain-scoped token can only access this path, if a project_uuid from its domain is set in the URL parameter or when a domain_uuid query parameter is set.
// A cloud-admin token can receive data for requests with and without project_uuid/ domain_uuid.
//   - On success, the response body payload will be of type [resourcesv2.ProjectGetResponse].
//
// # Endpoint: PATCH /v2/resources/:service_type/:resource_name/projects/:project_uuid
//
// Updates the user-specified resource values for a project, if permissions allow.
// A project-scoped token can only access this path, if its project_uuid is set in the URL parameter - but the max_quota parameter is unavailable.
// A domain-scoped token can only access this path, if a project_uuid from its domain is set in the URL parameter - with max_quota allowed.
// A cloud-admin token can always access this path.
//   - The request body payload must be of type [resourcesv2.ProjectResourcePatchRequest].
//   - On success, status code 204 (No Content) will be returned.
//
// # Endpoint: GET /v2/resources/availability
//
// Returns information about the cluster-wide capacities available to be consumed by resource and availability zone.
// Available capacity is defined as capacity minus allocation, where allocation is the sum of all usages plus unused committed capacity.
// The report will clamp the available capacity at 0, even when there is a reporting mismatch and allocation exceeds capacity.
// For resources with a flat topology, the report will contain a single entry with the pseudo-AZ "any".
// A project-scoped token will receive information about all resources available in that project.
// A domain-scoped token will receive information about all resources available in at least one project of that domain.
// A cloud-admin token will receive information about all resources.
//   - On success, the response body payload will be of type [resourcesv2.AvailabilityReport].
//
// # Endpoint: GET /v2/resources/commitments
//
// Returns information about multiple commitments.
// A project-scoped token can only access this path, if its project_uuid is set in the query parameter or when public=true.
// A domain-scoped token can only access this path, if a project_uuid from his domain or its domain_uuid is set in the query parameter or when public=true.
// A cloud-admin token can receive data for all filters.
//   - Takes query parameters as defined in [common.CommitmentListOpts].
//   - On success, the response body payload will be of type [resourcesv2.CommitmentList].
//
// # Endpoint: GET /v2/resources/commitments/:uuid
//
// Returns information about multiple commitments.
// A project-scoped token can only access this path, if a commitment_uuid from his project is set in the URL parameter.
// A domain-scoped token can only access this path, if a commitment_uuid from his domain is set in the URL parameter.
// A cloud-admin token can receive data for any commitment_uuid.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: POST /v2/resources/commitments/new
//
// Creates a new commitment (or performs a dry run of a commitment creation request).
//   - The request body payload must be of type [resourcesv2.CommitmentRequest].
//   - On success, status code 201 (Created) will be returned, including for dry runs.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//   - Errors caused by insufficient committable capacity will be marked with status code 409 (Conflict) and might have a Retry-After header.
//
// # Endpoint: PATCH /v2/resources/commitments/:uuid
//
// Alters properties of an existing commitment according to the given body, if permissions allow.
//   - The request body payload must be of type [resourcesv2.CommitmentPatchRequest].
//   - On success, status code 202 (Accepted) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/split
//
// Splits an existing commitment into two or more commitments according to the given body, if permissions allow.
//   - The request body payload must be of type [resourcesv2.CommitmentSplitRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.CommitmentList].
//
// # Endpoint: POST /v2/resources/commitments/merge
//
// Merges two or more existing commitments according to the given body, if permissions allow.
//   - The request body payload must be of type [resourcesv2.CommitmentMergeRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/convert
//
// Converts a commitment of one resource to another resource according to the given body, if permissions allow.
// The available conversions are retrievable via GET /v2/resources/info.
//   - The request body payload must be of type [resourcesv2.CommitmentConvertRequest].
//   - On success, status code 202 (Accepted) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/renew
//
// Creates a new commitment for the time when the old one will expire, if permissions allow.
//   - The request body payload must be of type [resourcesv2.CommitmentRenewRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: POST /v2/resources/commitments/:uuid/receive
//
// Receives a commitment or a part of it in the specified target project, if permissions allow.
//   - If the given token is a scoped to the source project, no transfer_token has to be supplied.
//   - The request body payload must be of type [resourcesv2.CommitmentReceiveRequest].
//   - On success, status code 201 (Created) will be returned.
//   - On success, the response body payload will be of type [resourcesv2.Commitment].
//
// # Endpoint: DELETE /v2/resources/commitments/:uuid
//
// Deletes the specified commitment.
// A project-scoped token can only access this path, if a commitment_uuid from his project is set in the URL parameter.
// A domain-scoped token can only access this path, if a commitment_uuid from his domain is set in the URL parameter.
// A cloud-admin token can delete any commitment_uuid.
// For project- and domain-scoped tokens, the commitment needs to be deletable - meaning maximum 24 hours old and not yet transferred.
//   - On success, status code 204 (No Content) will be returned.
//
// # Endpoint: GET /v2/rates/info
//
// Returns information about the cluster's rates, potentially limited to those rates that are accessible within the authenticated scope:
// A project-scoped token will receive information about all rates available in that project.
// A domain-scoped token will receive information about all rates available in at least one project of that domain.
// A cloud-admin token will receive information about all rates.
// A domain-scoped token can be reduced to the scope of a project by specifying a project_uuid query parameter.
// A cloud-admin token can be reduced to the scope of a domain or project by specifying a domain_uuid or project_uuid query parameter.
//   - On success, the response body payload will be of type [ratesv2.InfoReport].
//
// # Endpoint: GET /v2/rates/cluster
//
// Returns the latest state of all dynamic rate data for the whole cluster.
// This path is only available to users with cloud-admin token.
//   - On success, the response body payload will be of type [ratesv2.ClusterGetResponse].
//
// # Endpoint: GET /v2/rates/domains(/:domain_uuid)?
//
// Returns the latest state of all dynamic rate data for one or many domains.
// A project-scoped token cannot access this path.
// A domain-scoped token can only access this path, if its domain_uuid is set in the URL parameter.
// A cloud-admin token can receive data for requests with and without domain_uuid.
//   - On success, the response body payload will be of type [ratesv2.DomainGetResponse].
//
// # Endpoint: GET /v2/rates/projects(/:project_uuid)?
//
// Returns the latest state of all dynamic rate data for one or many projects.
// A project-scoped token can only access this path, if its project_uuid is set in the URL parameter.
// A domain-scoped token can only access this path, if a project_uuid from its domain is set in the URL parameter or when a domain_uuid query parameter is set.
// A cloud-admin token can receive data for requests with and without project_uuid/ domain_uuid.
//   - On success, the response body payload will be of type [ratesv2.ProjectGetResponse].
//
// # Endpoint: PATCH /v2/rates/:service_type/:rate_name/projects/:project_uuid
//
// Updates a project's rate limit for a single rate, if permissions allow.
//   - The request body payload must be of type [ratesv2.ProjectRatePatchRequest].
//   - On success, status code 204 (No Content) will be returned.
//
// # Endpoint: GET /v2/scrape-errors
//
// Returns a list of scrape errors.
// If the multiple projects errors are similar, they will be grouped on the first project.
// This API is only available to cloud-admin tokens.
//   - On success, the response body payload will be of type [common.ScrapeErrorsResponse].
//
// # Endpoint: GET /v2/liquid/service-capacity-request
//
// Returns the service capacity request that Limes would send to the liquid for the given service type.
// This is a debug/introspection endpoint useful for verifying the demand data that Limes passes to liquids during capacity scraping.
// This API is only available to cloud-admin tokens.
//   - Takes query parameter "service_type" (required).
//   - On success, the response body payload will be of type [liquid.ServiceCapacityRequest].
//
// # Endpoint: GET /v2/liquid/service-usage-request
//
// Returns the service usage request that Limes would send to the liquid for the given service type and project.
// This is a debug/introspection endpoint useful for verifying the request payload that Limes passes to liquids during usage scraping.
// This API is only available to cloud-admin tokens.
//   - Takes query parameters "service_type" (required) and "project_id" (required, the project UUID).
//   - On success, the response body payload will be of type [liquid.ServiceUsageRequest].
//
// # Endpoint: GET /v2/mail/render
//
// Renders all configured mail templates with dummy data and returns the resulting HTML bodies.
// This is a validation endpoint useful for verifying that mail templates produce valid HTML without triggering actual mail delivery.
// This API is only available to the validation service account.
//
// [Keystone token]: https://docs.openstack.org/api-ref/identity/v3/index.html#password-authentication-with-scoped-authorization
// [Limes]: https://github.com/sapcc/limes
package apiv2

import (
	"github.com/sapcc/go-api-declarations/liquid"

	"github.com/sapcc/limes/internal/apideclarations/apiv2/common"
	ratesv2 "github.com/sapcc/limes/internal/apideclarations/apiv2/rates"
	resourcesv2 "github.com/sapcc/limes/internal/apideclarations/apiv2/resources"
)

var (
	// need to make sure these packages are imported for docstring links to work
	_ = resourcesv2.InfoReport{}
	_ = ratesv2.InfoReport{}
	_ = common.ScrapeErrorsResponse{}
	_ = liquid.ServiceCapacityRequest{}
)

// TODO: switch all json:"..." tags from snake_case to camelCase for consistency with LIQUID
