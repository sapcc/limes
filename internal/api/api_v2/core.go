// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/audittools"
	"github.com/sapcc/go-bits/gopherpolicy"
	"github.com/sapcc/go-bits/httpapi"
	"github.com/sapcc/go-bits/respondwith"
	"go.xyrillian.de/gg/gsql"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/api/reports_v2"
	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/db"
)

type v2Provider struct {
	Cluster        *core.Cluster
	DB             *gsql.DB
	DomainNames    Option[DomainNames]
	tokenValidator gopherpolicy.Validator
	auditor        audittools.Auditor

	// slots for test doubles
	timeNow func() time.Time
}

// NewV2API creates an httpapi.API that serves the Limes v2 API.
// It also returns the VersionData for this API version which is needed for the
// version advertisement on "GET /".
func NewV2API(cluster *core.Cluster, domainNames Option[DomainNames], tokenValidator gopherpolicy.Validator, auditor audittools.Auditor, timeNow func() time.Time) httpapi.API {
	return &v2Provider{Cluster: cluster, DB: cluster.DB, DomainNames: domainNames, tokenValidator: tokenValidator, auditor: auditor, timeNow: timeNow}
}

// AddTo implements the httpapi.API interface.
func (p *v2Provider) AddTo(c *httpapi.Composer) {
	// using a subrouter to ensure that the EnforceDomainName middleware only attaches to the routes defined here
	r := c.Router().PathPrefix("/v2/").Subrouter()
	if apiDomainNames, ok := p.DomainNames.Unpack(); ok {
		r.Use(EnforceDomainName(apiDomainNames.V2))
	}

	tv := p.tokenValidator
	r.Methods("GET").Path("/resources/info").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesInfo))
	r.Methods("GET").Path("/resources/cluster").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesCluster))
	r.Methods("GET").Path("/resources/domains").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesDomains))
	r.Methods("GET").Path("/resources/domains/{domain_uuid}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesDomain))
	r.Methods("GET").Path("/resources/projects").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesProjects))
	r.Methods("GET").Path("/resources/projects/{project_uuid}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesProject))
	r.Methods("GET").Path("/resources/availability").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetResourcesAvailability))
	// TODO: when migrating to pathrouter, add a check to ensure that this cannot match endpoints of other options (i.e. service_type != ANY("info", "cluster", "domains", "projects", "commitments"))
	r.Methods("PATCH").Path("/resources/{service_type}/{resource_name}/projects/{project_uuid}").HandlerFunc(handlerFunc(http.StatusNoContent, tv, p.handlePatchResourcesProject))

	r.Methods("POST").Path("/resources/commitments/new").HandlerFunc(handlerFunc(http.StatusCreated, tv, p.handlePostNewCommitment))
	r.Methods("DELETE").Path("/resources/commitments/{commitment_uuid}").HandlerFunc(handlerFunc(http.StatusNoContent, tv, p.handleDeleteCommitment))
	r.Methods("PATCH").Path("/resources/commitments/{commitment_uuid}").HandlerFunc(handlerFunc(http.StatusAccepted, tv, p.handlePatchCommitment))
	r.Methods("POST").Path("/resources/commitments/{commitment_uuid}/split").HandlerFunc(handlerFunc(http.StatusCreated, tv, p.handleSplitCommitment))
	r.Methods("POST").Path("/resources/commitments/merge").HandlerFunc(handlerFunc(http.StatusCreated, tv, p.handleMergeCommitments))
	r.Methods("POST").Path("/resources/commitments/{commitment_uuid}/renew").HandlerFunc(handlerFunc(http.StatusAccepted, tv, p.handleRenewCommitment))
	r.Methods("POST").Path("/resources/commitments/{commitment_uuid}/receive").HandlerFunc(handlerFunc(http.StatusCreated, tv, p.handleReceiveCommitment))
	r.Methods("POST").Path("/resources/commitments/{commitment_uuid}/convert").HandlerFunc(handlerFunc(http.StatusAccepted, tv, p.handleConvertCommitment))
	r.Methods("GET").Path("/resources/commitments").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetCommitmentMultiple))
	r.Methods("GET").Path("/resources/commitments/{commitment_uuid}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetCommitmentSingle))

	r.Methods("GET").Path("/rates/info").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesInfo))
	r.Methods("GET").Path("/rates/cluster").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesCluster))
	r.Methods("GET").Path("/rates/domains").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesDomains))
	r.Methods("GET").Path("/rates/domains/{domain_uuid}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesDomain))
	r.Methods("GET").Path("/rates/projects").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesProjects))
	r.Methods("GET").Path("/rates/projects/{project_uuid}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetRatesProject))
	// TODO: when migrating to pathrouter, add a check to ensure that this cannot match endpoints of other options (i.e. service_type != ANY("info", "domains", "projects"))
	r.Methods("PATCH").Path("/rates/{service_type}/{rate_name}/projects/{project_uuid}").HandlerFunc(handlerFunc(http.StatusNoContent, tv, p.handlePatchRatesProject))

	r.Methods("GET").Path("/liquid/service-capacity-request/{serviceName}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetServiceCapacityRequest))
	r.Methods("GET").Path("/liquid/service-usage-request/{serviceName}/{projectUUID}").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetServiceUsageRequest))

	c.Router().Methods("GET").Path("/admin/mail/render").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetMailRender))
	c.Router().Methods("GET").Path("/admin/scrape-errors").HandlerFunc(handlerFunc(http.StatusOK, tv, p.handleGetScrapeErrors))
}

// Wrapper for request handlers that enforces a structure,
// where the request handler function has an error return
// instead of being able to randomly use `w` at any point.
//
// This wrapper also performs AuthN and provides a parsed token to the actual request handler.
// The wrapper needs the token to decide whether to use error obfuscation.
func handlerFunc[T any](successCode int, tv gopherpolicy.Validator, action func(*http.Request, *gopherpolicy.Token) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t := tv.CheckToken(r)
		t.Context.Request = mux.Vars(r)

		var (
			resp T
			err  error
		)
		if t.Err == nil {
			resp, err = action(r, t)
		} else {
			// fast exit for AuthN errors: `t.Enforce()` renders the 401 error in the standard way
			// (using a dummy policy rule; the specific value does not matter because AuthZ is not done when AuthN has already failed)
			err = t.Enforce("v2:unknown:unknown")
			// defense in depth: t.Enforce() should definitely return an error because `t.Err` is non-nil
			err = cmp.Or(err, t.Err)
		}

		if err != nil {
			// This is intentionally a double-negative: If the rule does not exist,
			// Check() returns false, and we get the safe behavior of obfuscating everything.
			if t.Check("v2:meta:no_error_obfuscation") {
				respondwith.ErrorText(w, err)
			} else {
				respondwith.ObfuscatedErrorText(w, err)
			}
			return
		}

		if successCode == http.StatusNoContent {
			w.WriteHeader(http.StatusNoContent)
		} else {
			respondwith.JSON(w, successCode, resp)
		}
	}
}

// parseRequestBodyAs unmarshals a JSON-encoded request body.
func parseRequestBodyAs[T any](r *http.Request) (T, error) {
	// TODO: With how clever this function is now, it probably should be in go-bits.
	var result T

	// To guard against complexity attacks using extremely large request bodies,
	// we never read more than 8 KiB. There are no request types in the v2 API
	// that could ever require more than that.
	const maxRequestSize = 8192
	buf, err := io.ReadAll(io.LimitReader(r.Body, maxRequestSize))
	if err != nil {
		return result, fmt.Errorf("while reading request body: %w", err)
	}
	if len(buf) == maxRequestSize {
		// looks like we could have read more if we wanted to
		err = errors.New("request body too large")
		return result, respondwith.CustomStatus(http.StatusRequestEntityTooLarge, err)
	}

	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.DisallowUnknownFields()
	err = dec.Decode(&result)
	if err != nil {
		return result, respondwith.CustomStatus(http.StatusBadRequest,
			fmt.Errorf("request body is not valid JSON: %w", err),
		)
	}

	// Decoder.Decode() only reads until the end of a JSON payload, which may be before the end of `buf`;
	// complain if there is anything of substance after the JSON payload (e.g. another JSON payload)
	remainder, err := io.ReadAll(dec.Buffered())
	if err != nil {
		// defense in depth: reading from a buffer should never fail
		return result, fmt.Errorf("unexpected error when checking buffer remains in parseRequestBodyAs: %w", err)
	}
	if len(bytes.TrimSpace(remainder)) > 0 {
		return result, respondwith.CustomStatus(http.StatusBadRequest,
			fmt.Errorf("request body contains %d unexpected bytes after the JSON payload", len(remainder)),
		)
	}

	return result, nil
}

// checkProjectAccess authenticates and authorizes a project-scoped request using the given policy rule.
// On success, returns the database records for the project scope, its containing domain and the authenticated token.
func (p *v2Provider) checkProjectAccess(ctx context.Context, t *gopherpolicy.Token, projectUUID liquid.ProjectUUID, policyRule string) (_ reports_v2.ProjectScope, err error) {
	// NOTE: This method is written in a way that obfuscates "domain not found"
	// errors to users without successful authorization (including by timing side-channel).

	// find the domain belonging to this project
	domain, err := db.DomainStore.SelectOne(ctx, p.DB,
		`SELECT d.* FROM domains d JOIN projects p ON d.id = p.domain_id WHERE p.uuid = $1`,
		projectUUID,
	)
	switch {
	case err == nil:
		t.Context.Request = map[string]string{
			"domain_uuid":  domain.UUID,
			"project_uuid": string(projectUUID),
		}
		err = t.Enforce(policyRule)
		if err != nil {
			return
		}
	case errors.Is(err, sql.ErrNoRows):
		t.Context.Request = map[string]string{
			"domain_uuid":  "unknown",
			"project_uuid": string(projectUUID),
		}
		err = t.Enforce(policyRule)
		if err == nil {
			err = fmt.Errorf("no such project (UUID = %s)", projectUUID)
			err = respondwith.CustomStatus(http.StatusNotFound, err)
		}
		return
	default:
		return
	}

	project, err := db.ProjectStore.SelectOneWhere(ctx, p.DB, `uuid = $1`, projectUUID)
	if errors.Is(err, sql.ErrNoRows) {
		// defense in depth: this branch should not be reachable if the first database query found a result
		err = fmt.Errorf("no such project (UUID = %s)", projectUUID)
		err = respondwith.CustomStatus(http.StatusNotFound, err)
	}
	return reports_v2.ProjectScope{Domain: domain, Project: project}, err
}

// checkProjectAccessByID is like [checkProjectAccess], but identifies the project by its internal database ID
// instead of by its UUID.
func (p *v2Provider) checkProjectAccessByID(ctx context.Context, t *gopherpolicy.Token, projectID db.ProjectID, policyRule string) (_ reports_v2.ProjectScope, err error) {
	// NOTE: This method is NOT written with resiliency against timing side-channel,
	// as someone already guessed a non-project/domain uuid correctly at this point.

	// find the project and its domain
	project, err := db.ProjectStore.SelectOneWhere(ctx, p.DB, `id = $1`, projectID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// defense in depth (should not happen except in case of dirty read)
		t.Context.Request = map[string]string{
			"domain_uuid":  "unknown",
			"project_uuid": "unknown",
		}
		err = t.Enforce(policyRule)
		if err == nil {
			err = fmt.Errorf("no such project (ID = %d)", projectID)
			err = respondwith.CustomStatus(http.StatusNotFound, err)
		}
		return
	case err != nil:
		return
	}

	domain, err := db.DomainStore.SelectOneWhere(ctx, p.DB, `id = $1`, project.DomainID)
	switch {
	case err == nil:
		t.Context.Request = map[string]string{
			"domain_uuid":  domain.UUID,
			"project_uuid": string(project.UUID),
		}
		err = t.Enforce(policyRule)
		if err != nil {
			return
		}
	case errors.Is(err, sql.ErrNoRows):
		// defense in depth (should not happen except in case of dirty read)
		t.Context.Request = map[string]string{
			"domain_uuid":  "unknown",
			"project_uuid": string(project.UUID),
		}
		err = t.Enforce(policyRule)
		if err == nil {
			err = fmt.Errorf("no such project (ID = %d)", projectID)
			err = respondwith.CustomStatus(http.StatusNotFound, err)
		}
		return
	default:
		return
	}

	return reports_v2.ProjectScope{Domain: domain, Project: project}, nil
}

// checkDomainAccess authenticates and authorizes a domain-scoped request using the given policy rule.
// On success, returns the database record for the domain scope and the authenticated token.
func (p *v2Provider) checkDomainAccess(ctx context.Context, t *gopherpolicy.Token, domainUUID, policyRule string) (_ reports_v2.DomainScope, err error) {
	// here, we can do auth first, as we don't need additional data for the check
	t.Context.Request = map[string]string{
		"domain_uuid": domainUUID,
	}
	err = t.Enforce(policyRule)
	if err != nil {
		return
	}

	// find the domain
	domain, err := db.DomainStore.SelectOneWhere(ctx, p.DB, `uuid = $1`, domainUUID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		err = respondwith.CustomStatus(http.StatusNotFound, fmt.Errorf("no such domain (UUID = %s)", domainUUID))
		return
	case err != nil:
		return
	}
	return reports_v2.DomainScope{Domain: domain}, nil
}

// AuthenticateInfoRequest determines the Scope, considering whether a specific domain or project have been requested.
// It checks authorization and returns the appropriate scope.
func (p *v2Provider) authenticateInfoRequest(r *http.Request, token *gopherpolicy.Token) (reports_v2.Scope, error) {
	// determine for which UUIDs we check
	requestDomainUUID := r.URL.Query().Get("domain_uuid")
	requestProjectUUID := r.URL.Query().Get("project_uuid")
	if requestDomainUUID != "" && requestProjectUUID != "" {
		return reports_v2.ClusterScope{}, respondwith.CustomStatus(http.StatusBadRequest, errors.New("domain_uuid and project_uuid may not be specified together"))
	}

	// case 1: requested domain
	if requestDomainUUID != "" {
		return p.checkDomainAccess(r.Context(), token, requestDomainUUID, "v2:domain:report_single")
	}
	// case 2: requested project
	if requestProjectUUID != "" {
		return p.checkProjectAccess(r.Context(), token, liquid.ProjectUUID(requestProjectUUID), "v2:project:report_single")
	}

	// check implicit scopes from broadest to narrowest
	// case 3: cloud admin
	err := token.Enforce("v2:cluster:report_single")
	if err == nil {
		return reports_v2.ClusterScope{}, nil
	}
	// case 4: implicit domain
	if implicitDomainUUID := token.DomainScopeUUID(); implicitDomainUUID != "" {
		return p.checkDomainAccess(r.Context(), token, implicitDomainUUID, "v2:domain:report_single")
	}
	// case 5: implicit project
	if implicitProjectUUID := token.ProjectScopeUUID(); implicitProjectUUID != "" {
		return p.checkProjectAccess(r.Context(), token, liquid.ProjectUUID(implicitProjectUUID), "v2:project:report_single")
	}

	return reports_v2.ClusterScope{}, err
}
