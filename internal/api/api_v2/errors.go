// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2

import (
	"net/http"

	"github.com/sapcc/go-bits/gopherpolicy"
	"github.com/sapcc/go-bits/httpapi"

	"github.com/sapcc/limes/internal/api/reports_v2"
	"github.com/sapcc/limes/internal/apideclarations/apiv2/common"
)

// handleGetScrapeErrors handles GET /v2/scrape-errors.
func (p *v2Provider) handleGetScrapeErrors(r *http.Request, token *gopherpolicy.Token) (common.ScrapeErrorsResponse, error) {
	httpapi.IdentifyEndpoint(r, "/v2/scrape-errors")
	err := token.Enforce("v2:cluster:report_single")
	if err != nil {
		return common.ScrapeErrorsResponse{}, err
	}
	return reports_v2.GetScrapeErrors(r.Context(), p.DB)
}
