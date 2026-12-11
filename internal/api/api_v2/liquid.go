// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/gopherpolicy"
	"github.com/sapcc/go-bits/httpapi"
	"github.com/sapcc/go-bits/respondwith"
	"github.com/sapcc/go-bits/sqlext"

	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/datamodel"
	"github.com/sapcc/limes/internal/db"
)

// handleGetServiceCapacityRequest handles GET /v2/liquid/service-capacity-request.
func (p *v2Provider) handleGetServiceCapacityRequest(r *http.Request, token *gopherpolicy.Token) (liquid.ServiceCapacityRequest, error) {
	httpapi.IdentifyEndpoint(r, "/v2/liquid/service-capacity-request")
	none := liquid.ServiceCapacityRequest{}

	err := token.Enforce("v2:cluster:report_single")
	if err != nil {
		return none, err
	}

	serviceType := db.ServiceType(r.URL.Query().Get("service_type"))
	if serviceType == "" {
		return none, respondwith.CustomStatus(http.StatusBadRequest, errors.New("missing required parameter: service_type"))
	}

	sis := p.Cluster.SIC.GetSnapshot()
	if _, ok := sis.GetServiceForType(serviceType); !ok {
		return none, respondwith.CustomStatus(http.StatusBadRequest, errors.New("unknown service type"))
	}

	backchannel := datamodel.NewCapacityScrapeBackchannel(p.Cluster, p.DB)
	return core.BuildServiceCapacityRequest(backchannel, p.Cluster.Config.AvailabilityZones, sis, serviceType)
}

var getServiceUsageRequestAttributesQuery = sqlext.SimplifyWhitespace(`
	SELECT s.usage_report_needs_project_metadata, ps.serialized_scrape_state
	  FROM project_services ps
	  JOIN services s ON ps.service_id = s.id
	  WHERE ps.project_id = $1 AND s.type = $2
`)

// handleGetServiceUsageRequest handles GET /v2/liquid/service-usage-request.
func (p *v2Provider) handleGetServiceUsageRequest(r *http.Request, token *gopherpolicy.Token) (liquid.ServiceUsageRequest, error) {
	httpapi.IdentifyEndpoint(r, "/v2/liquid/service-usage-request")
	none := liquid.ServiceUsageRequest{}
	ctx := r.Context()

	err := token.Enforce("v2:cluster:report_single")
	if err != nil {
		return none, err
	}

	projectUUID := r.URL.Query().Get("project_id")
	if projectUUID == "" {
		return none, respondwith.CustomStatus(http.StatusBadRequest, errors.New("missing required parameter: project_id"))
	}

	dbProject, err := db.ProjectStore.SelectOneWhere(ctx, p.DB, `uuid = $1`, projectUUID)
	if errors.Is(err, sql.ErrNoRows) {
		return none, respondwith.CustomStatus(http.StatusNotFound, errors.New("project not found"))
	} else if err != nil {
		return none, err
	}

	dbDomain, err := db.DomainStore.SelectOneWhere(ctx, p.DB, `id = $1`, dbProject.DomainID)
	if err != nil {
		return none, err
	}

	domain := core.KeystoneDomainFromDB(dbDomain)
	project := core.KeystoneProjectFromDB(dbProject, domain)

	serviceType := db.ServiceType(r.URL.Query().Get("service_type"))
	if serviceType == "" {
		return none, respondwith.CustomStatus(http.StatusBadRequest, errors.New("missing required parameter: service_type"))
	}

	var (
		usageReportNeedsProjectMetadata bool
		prevSerializedState             string
	)
	err = p.DB.QueryRow(getServiceUsageRequestAttributesQuery, dbProject.ID, serviceType).
		Scan(&usageReportNeedsProjectMetadata, &prevSerializedState)
	if errors.Is(err, sql.ErrNoRows) {
		return none, respondwith.CustomStatus(http.StatusBadRequest, errors.New("unknown service type"))
	} else if err != nil {
		return none, err
	}

	return core.BuildServiceUsageRequest(project, p.Cluster.Config.AvailabilityZones, usageReportNeedsProjectMetadata, prevSerializedState), nil
}
