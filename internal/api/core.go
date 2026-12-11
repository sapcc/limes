// SPDX-FileCopyrightText: 2017 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gophercloud/gophercloud/v2"
	"github.com/gophercloud/gophercloud/v2/openstack"
	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	limesrates "github.com/sapcc/go-api-declarations/limes/rates"
	limesresources "github.com/sapcc/go-api-declarations/limes/resources"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/audittools"
	"github.com/sapcc/go-bits/gopherpolicy"
	"github.com/sapcc/go-bits/httpapi"
	"github.com/sapcc/go-bits/osext"
	"github.com/sapcc/go-bits/respondwith"
	"go.xyrillian.de/gg/gsql"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/api/api_v2"
	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/db"
	"github.com/sapcc/limes/internal/reports"
)

type v1Provider struct {
	Cluster        *core.Cluster
	DB             *gsql.DB
	DomainNames    Option[api_v2.DomainNames]
	tokenValidator gopherpolicy.Validator
	auditor        audittools.Auditor
	// see comment in ListProjects() for details
	listProjectsMutex sync.Mutex
	// slots for test doubles
	timeNow                       func() time.Time
	generateTransferToken         func() string
	generateProjectCommitmentUUID func() liquid.CommitmentUUID

	reportSpecificityCounter *prometheus.CounterVec
}

// NewV1API creates an httpapi.API that serves the Limes v1 API.
// It also returns the VersionData for this API version which is needed for the
// version advertisement on "GET /".
func NewV1API(cluster *core.Cluster, domainNames Option[api_v2.DomainNames], tokenValidator gopherpolicy.Validator, auditor audittools.Auditor, timeNow func() time.Time, generateTransferToken func() string, generateProjectCommitmentUUID func() liquid.CommitmentUUID, registerer prometheus.Registerer) httpapi.API {
	p := &v1Provider{
		Cluster:                       cluster,
		DB:                            cluster.DB,
		DomainNames:                   domainNames,
		tokenValidator:                tokenValidator,
		auditor:                       auditor,
		timeNow:                       timeNow,
		generateTransferToken:         generateTransferToken,
		generateProjectCommitmentUUID: generateProjectCommitmentUUID,
		reportSpecificityCounter: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Name: "limes_report_specificity",
				Help: "Number of API requests by endpoint type and number of services and resources that appear in the requested report.",
			},
			[]string{"type", "services", "resources"},
		),
	}
	if registerer == nil {
		registerer = prometheus.DefaultRegisterer
	}
	registerer.MustRegister(p.reportSpecificityCounter)

	return p
}

// NewTokenValidator constructs a gopherpolicy.TokenValidator instance.
func NewTokenValidator(provider *gophercloud.ProviderClient, eo gophercloud.EndpointOpts) (gopherpolicy.Validator, error) {
	identityV3, err := openstack.NewIdentityV3(provider, eo)
	if err != nil {
		return nil, fmt.Errorf("cannot initialize Keystone v3 client: %w", err)
	}
	tv := gopherpolicy.TokenValidator{
		IdentityV3: identityV3,
		Cacher:     gopherpolicy.InMemoryCacher(),
	}
	err = tv.LoadPolicyFile(osext.GetenvOrDefault("LIMES_API_POLICY_PATH", "/etc/limes/policy.json"), nil)
	return &tv, err
}

// AddTo implements the httpapi.API interface.
func (p *v1Provider) AddTo(c *httpapi.Composer) {
	r := c.Router()
	resRouter := r.PathPrefix("/v1/").Subrouter()
	ratesRouter := r.PathPrefix("/rates/v1/").Subrouter()
	adminRouter := r.PathPrefix("/admin/").Subrouter()

	if apiDomainNames, ok := p.DomainNames.Unpack(); ok {
		mw := api_v2.EnforceDomainName(apiDomainNames.V1)
		resRouter.Use(mw)
		ratesRouter.Use(mw)
		adminRouter.Use(mw)
	}

	resRouter.Methods("GET").Path("/clusters/current").HandlerFunc(p.GetCluster)
	ratesRouter.Methods("GET").Path("/clusters/current").HandlerFunc(p.GetClusterRates)

	resRouter.Methods("GET").Path("/name-mapping").HandlerFunc(p.GetResourceNameMapping)
	ratesRouter.Methods("GET").Path("/name-mapping").HandlerFunc(p.GetRateNameMapping)

	resRouter.Methods("GET").Path("/inconsistencies").HandlerFunc(p.ListInconsistencies)
	resRouter.Methods("GET").Path("/admin/scrape-errors").HandlerFunc(p.ListScrapeErrors)
	ratesRouter.Methods("GET").Path("/admin/scrape-errors").HandlerFunc(p.ListRateScrapeErrors)

	resRouter.Methods("GET").Path("/domains").HandlerFunc(p.ListDomains)
	resRouter.Methods("GET").Path("/domains/{domain_id}").HandlerFunc(p.GetDomain)
	resRouter.Methods("POST").Path("/domains/discover").HandlerFunc(p.DiscoverDomains)
	resRouter.Methods("POST").Path("/domains/{domain_id}/simulate-put").HandlerFunc(p.SimulatePutDomain)
	resRouter.Methods("PUT").Path("/domains/{domain_id}").HandlerFunc(p.PutDomain)

	resRouter.Methods("GET").Path("/domains/{domain_id}/projects").HandlerFunc(p.ListProjects)
	resRouter.Methods("GET").Path("/domains/{domain_id}/projects/{project_id}").HandlerFunc(p.GetProject)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/discover").HandlerFunc(p.DiscoverProjects)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/sync").HandlerFunc(p.SyncProject)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/simulate-put").HandlerFunc(p.SimulatePutProject)
	resRouter.Methods("PUT").Path("/domains/{domain_id}/projects/{project_id}").HandlerFunc(p.PutProject)
	resRouter.Methods("PUT").Path("/domains/{domain_id}/projects/{project_id}/max-quota").HandlerFunc(p.PutProjectMaxQuota)
	resRouter.Methods("PUT").Path("/domains/{domain_id}/projects/{project_id}/forbid-autogrowth").HandlerFunc(p.PutQuotaAutogrowth)
	ratesRouter.Methods("GET").Path("/domains/{domain_id}/projects").HandlerFunc(p.ListProjectRates)
	ratesRouter.Methods("GET").Path("/domains/{domain_id}/projects/{project_id}").HandlerFunc(p.GetProjectRates)
	ratesRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/sync").HandlerFunc(p.SyncProjectRates)
	ratesRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/simulate-put").HandlerFunc(p.SimulatePutProjectRates)
	ratesRouter.Methods("PUT").Path("/domains/{domain_id}/projects/{project_id}").HandlerFunc(p.PutProjectRates)

	resRouter.Methods("GET").Path("/public-commitments").HandlerFunc(p.GetPublicCommitments)
	resRouter.Methods("GET").Path("/domains/{domain_id}/projects/{project_id}/commitments").HandlerFunc(p.GetProjectCommitments)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/new").HandlerFunc(p.CreateProjectCommitment)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/merge").HandlerFunc(p.MergeProjectCommitments)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/can-confirm").HandlerFunc(p.CanConfirmNewProjectCommitment)
	resRouter.Methods("DELETE").Path("/domains/{domain_id}/projects/{project_id}/commitments/{id}").HandlerFunc(p.DeleteProjectCommitment)
	resRouter.Methods("DELETE").Path("/commitments/{id}").HandlerFunc(p.DeleteProjectCommitmentAsCloudAdmin)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/{id}/renew").HandlerFunc(p.RenewProjectCommitments)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/{id}/start-transfer").HandlerFunc(p.StartCommitmentTransfer)
	resRouter.Methods("POST").Path("/commitments/{id}/start-transfer").HandlerFunc(p.StartCommitmentTransferAsCloudAdmin)
	resRouter.Methods("GET").Path("/commitments/{token}").HandlerFunc(p.GetCommitmentByTransferToken)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/transfer-commitment/{id}").HandlerFunc(p.TransferCommitment)
	resRouter.Methods("GET").Path("/commitment-conversion/{service_type}/{resource_name}").HandlerFunc(p.GetCommitmentConversions)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/{commitment_id}/convert").HandlerFunc(p.ConvertCommitment)
	resRouter.Methods("POST").Path("/domains/{domain_id}/projects/{project_id}/commitments/{commitment_id}/update-duration").HandlerFunc(p.UpdateCommitmentDuration)

	adminRouter.Methods("GET").Path("/liquid/service-capacity-request").HandlerFunc(p.GetServiceCapacityRequest)
	adminRouter.Methods("GET").Path("/liquid/service-usage-request").HandlerFunc(p.GetServiceUsageRequest)
	adminRouter.Methods("GET").Path("/mail/render").HandlerFunc(p.RenderMailTemplate)
}

// RequireJSON will parse the request body into the given data structure, or
// write an error response if that fails.
func RequireJSON(w http.ResponseWriter, r *http.Request, data any) bool {
	err := json.NewDecoder(r.Body).Decode(data)
	if err != nil {
		http.Error(w, "request body is not valid JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// CheckToken checks the validity of the request's X-Auth-Token in Keystone, and
// returns a Token instance for checking authorization. Any errors that occur
// during this function are deferred until Require() is called.
func (p *v1Provider) CheckToken(r *http.Request) *gopherpolicy.Token {
	t := p.tokenValidator.CheckToken(r)
	t.Context.Request = mux.Vars(r)
	return t
}

// FindDomainFromRequest loads the db.Domain referenced by the :domain_id path
// parameter. Any errors will be written into the response immediately and cause
// a nil return value.
func (p *v1Provider) FindDomainFromRequest(w http.ResponseWriter, r *http.Request) *db.Domain {
	domainUUID := mux.Vars(r)["domain_id"]
	if domainUUID == "" {
		http.Error(w, "domain ID missing", http.StatusBadRequest)
		return nil
	}

	ctx := r.Context()
	domain, err := db.DomainStore.SelectOneWhere(ctx, p.DB, `uuid = $1`, domainUUID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, "no such domain (if it was just created, try to POST /domains/discover)", http.StatusNotFound)
		return nil
	case respondwith.ObfuscatedErrorText(w, err):
		return nil
	default:
		return &domain
	}
}

// FindProjectFromRequest loads the db.Project referenced by the :project_id
// path parameter, and verifies that it is located within the given domain.
func (p *v1Provider) FindProjectFromRequest(w http.ResponseWriter, r *http.Request, domain *db.Domain) *db.Project {
	project, ok := p.FindProjectFromRequestIfExists(w, r, domain)
	if ok && project == nil {
		msg := fmt.Sprintf(
			"no such project (if it was just created, try to POST /domains/%s/projects/discover)",
			html.EscapeString(mux.Vars(r)["domain_id"]),
		)
		http.Error(w, msg, http.StatusNotFound)
		return nil
	}
	return project
}

// FindProjectFromRequestIfExists works like FindProjectFromRequest, but returns
// a nil project instead of producing an error if the project does not exist in
// the local DB yet.
func (p *v1Provider) FindProjectFromRequestIfExists(w http.ResponseWriter, r *http.Request, domain *db.Domain) (_ *db.Project, ok bool) {
	projectUUID := mux.Vars(r)["project_id"]
	if projectUUID == "" {
		http.Error(w, "project ID missing", http.StatusBadRequest)
		return nil, false
	}

	ctx := r.Context()
	project, err := db.ProjectStore.SelectOneWhere(ctx, p.DB, `uuid = $1`, projectUUID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, true
	case err == nil && domain.ID != project.DomainID:
		http.Error(w, "no such project", http.StatusNotFound)
		return nil, false
	case respondwith.ObfuscatedErrorText(w, err):
		return nil, false
	default:
		return &project, true
	}
}

// GetDomainReport is a convenience wrapper around reports.GetDomains() for getting a single domain report.
func GetDomainReport(ctx context.Context, cluster *core.Cluster, dbDomain db.Domain, now time.Time, dbi db.Interface, filter reports.Filter, sis core.ServiceInfoSnapshot) (*limesresources.DomainReport, error) {
	domainReports, err := reports.GetDomains(ctx, cluster, &dbDomain.ID, now, dbi, filter, sis)
	if err != nil {
		return nil, err
	}
	if len(domainReports) == 0 {
		return nil, errors.New("no resource data found for domain")
	}
	return domainReports[0], nil
}

// GetProjectResourceReport is a convenience wrapper around reports.GetProjectResources() for getting a single project resource report.
func GetProjectResourceReport(ctx context.Context, cluster *core.Cluster, dbDomain db.Domain, dbProject db.Project, now time.Time, dbi db.Interface, filter reports.Filter, sis core.ServiceInfoSnapshot) (*limesresources.ProjectReport, error) {
	var result *limesresources.ProjectReport
	err := reports.GetProjectResources(ctx, cluster, dbDomain, &dbProject, now, dbi, filter, sis, func(r *limesresources.ProjectReport) error {
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("no resource data found for project")
	}
	return result, nil
}

// GetProjectRateReport is a convenience wrapper around reports.GetProjectRates() for getting a single project rate report.
func GetProjectRateReport(ctx context.Context, cluster *core.Cluster, dbDomain db.Domain, dbProject db.Project, dbi db.Interface, filter reports.Filter, sis core.ServiceInfoSnapshot) (*limesrates.ProjectReport, error) {
	var result *limesrates.ProjectReport
	err := reports.GetProjectRates(ctx, cluster, dbDomain, &dbProject, dbi, filter, sis, func(r *limesrates.ProjectReport) error {
		result = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, errors.New("no resource data found for project")
	}
	return result, nil
}

// RecordReportSpecificity records a report request with the number of included services and resources.
func (p *v1Provider) recordReportSpecificity(reportType string, filter reports.Filter) {
	serviceCount := len(filter.Includes)

	resourceCount := 0
	for _, resourcesInService := range filter.Includes {
		for _, included := range resourcesInService {
			if included {
				resourceCount++
			}
		}
	}

	p.reportSpecificityCounter.WithLabelValues(
		reportType,
		strconv.Itoa(serviceCount),
		strconv.Itoa(resourceCount),
	).Inc()
}
