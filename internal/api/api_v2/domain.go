// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2

import (
	"net/http"

	ratesv2 "github.com/sapcc/go-api-declarations/limitas/rates"
	resourcesv2 "github.com/sapcc/go-api-declarations/limitas/resources"
	"github.com/sapcc/go-api-declarations/opts"
	"github.com/sapcc/go-bits/gopherpolicy"
	"github.com/sapcc/go-bits/httpapi"
	"github.com/sapcc/go-bits/respondwith"

	"github.com/sapcc/limes/internal/api/reports_v2"
)

// handleGetResourcesDomains handles GET /v2/resources/domains.
func (p *v2Provider) handleGetResourcesDomains(r *http.Request, token *gopherpolicy.Token) (_ resourcesv2.DomainGetResponse, err error) {
	httpapi.IdentifyEndpoint(r, "/v2/resources/domains")
	err = token.Enforce("v2:domain:report_multiple")
	if err != nil {
		return
	}
	return p.commonHandleGetResourcesDomain(r, reports_v2.ClusterScope{})
}

// handleGetResourcesDomain handles GET /v2/resources/domains/:domainUUID.
func (p *v2Provider) handleGetResourcesDomain(r *http.Request, token *gopherpolicy.Token) (_ resourcesv2.DomainGetResponse, err error) {
	httpapi.IdentifyEndpoint(r, "/v2/resources/domains/:domainUUID")
	scope, err := p.checkDomainAccess(r.Context(), token, token.Context.Request["domainUUID"], "v2:domain:report_single")
	if err != nil {
		return
	}
	return p.commonHandleGetResourcesDomain(r, scope)
}

// commonHandleGetResourcesDomain handles single- and multi-domain resource calls.
func (p *v2Provider) commonHandleGetResourcesDomain(r *http.Request, scope reports_v2.Scope) (_ resourcesv2.DomainGetResponse, err error) {
	none := resourcesv2.DomainGetResponse{}
	ctx := r.Context()

	options, err := opts.ParseQueryString[resourcesv2.DomainReportOptions](r.URL.Query())
	if err != nil {
		return none, respondwith.CustomStatus(http.StatusBadRequest, err)
	}
	filter, err := reports_v2.FilterFromResourceOpts(p.Cluster, options.ReportOptions)
	if err != nil {
		return none, respondwith.CustomStatus(http.StatusBadRequest, err)
	}
	return reports_v2.GetDomainResources(ctx, p.Cluster, filter, options, scope, p.timeNow())
}

// handleGetRatesDomains handles GET /v2/rates/domains.
func (p *v2Provider) handleGetRatesDomains(r *http.Request, token *gopherpolicy.Token) (_ ratesv2.DomainGetResponse, err error) {
	httpapi.IdentifyEndpoint(r, "/v2/rates/domains")
	err = token.Enforce("v2:domain:report_multiple")
	if err != nil {
		return
	}
	return p.commonHandleGetRatesDomain(r, reports_v2.ClusterScope{})
}

// handleGetRatesDomain handles GET /v2/rates/domains/:domainUUID.
func (p *v2Provider) handleGetRatesDomain(r *http.Request, token *gopherpolicy.Token) (_ ratesv2.DomainGetResponse, err error) {
	httpapi.IdentifyEndpoint(r, "/v2/rates/domains/:domainUUID")
	scope, err := p.checkDomainAccess(r.Context(), token, token.Context.Request["domainUUID"], "v2:domain:report_single")
	if err != nil {
		return
	}
	return p.commonHandleGetRatesDomain(r, scope)
}

// commonHandleGetRatesDomain handles single- and multi-domain rate calls.
func (p *v2Provider) commonHandleGetRatesDomain(r *http.Request, scope reports_v2.Scope) (_ ratesv2.DomainGetResponse, err error) {
	none := ratesv2.DomainGetResponse{}
	ctx := r.Context()

	options, err := opts.ParseQueryString[ratesv2.DomainReportOptions](r.URL.Query())
	if err != nil {
		return none, err
	}
	filter, err := reports_v2.FilterFromRateOpts(p.Cluster, options.ReportOptions)
	if err != nil {
		return none, err
	}
	result, err := reports_v2.GetDomainRates(ctx, p.Cluster, filter, options, scope)
	if err != nil {
		return none, err
	}
	return result, nil
}
