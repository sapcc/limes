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

	"github.com/sapcc/limes/internal/api/reports_v2"
)

// handleGetResourcesInfo handles GET /v2/resources/info.
func (p *v2Provider) handleGetResourcesInfo(r *http.Request, token *gopherpolicy.Token) (resourcesv2.InfoReport, error) {
	httpapi.IdentifyEndpoint(r, "/v2/resources/info")
	none := resourcesv2.InfoReport{}
	options, err := opts.ParseQueryString[resourcesv2.InfoReportOptions](r.URL.Query())
	if err != nil {
		return none, err
	}
	scope, err := p.authenticateInfoRequest(r, token, options.DomainUUID, options.ProjectUUID)
	if err != nil {
		return none, err
	}
	return reports_v2.GetResourcesInfo(r.Context(), p.Cluster, scope, p.timeNow(), p.Cluster.SIC.GetSnapshot())
}

// handleGetRatesInfo handles GET /v2/rates/info.
func (p *v2Provider) handleGetRatesInfo(r *http.Request, token *gopherpolicy.Token) (ratesv2.InfoReport, error) {
	httpapi.IdentifyEndpoint(r, "/v2/rates/info")
	none := ratesv2.InfoReport{}
	options, err := opts.ParseQueryString[ratesv2.InfoReportOptions](r.URL.Query())
	if err != nil {
		return none, err
	}
	scope, err := p.authenticateInfoRequest(r, token, options.DomainUUID, options.ProjectUUID)
	if err != nil {
		return none, err
	}
	return reports_v2.GetRatesInfo(p.Cluster, scope, p.Cluster.SIC.GetSnapshot())
}
