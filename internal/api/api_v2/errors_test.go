// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/sapcc/go-bits/httptest"
	"github.com/sapcc/go-bits/must"
	"go.xyrillian.de/gg/jsonmatch"

	"github.com/sapcc/limes/internal/test"
	"github.com/sapcc/limes/internal/test/common_fixtures"
)

func TestGetScrapeErrors(t *testing.T) {
	s := test.NewSetup(t,
		test.WithConfig(string(must.Return(httptest.NewJQModifiableJSONString(`{}`, "TestGetScrapeErrors").
			ModifyWithVariable(". * $ref", common_fixtures.AreaLiquidSharedUnshared).
			ModifyWithVariable(".availability_zones = $ref", common_fixtures.AZsOneTwo).
			ModifyWithVariable(".discovery = $ref", common_fixtures.DiscoveryBerlinDresdenParis).
			Modify("del(.discovery.static_config.domains[1])", `del(.discovery.static_config.projects["uuid-for-france"])`).
			MarshalJSON()))),
		test.WithPersistedServiceInfo("shared", test.DefaultLiquidServiceInfo("Shared")),
		test.WithPersistedServiceInfo("unshared", test.DefaultLiquidServiceInfo("Unshared")),
		test.WithInitialDiscovery,
		test.WithEmptyResourceRecordsAsNeeded,
	)

	s.MustDBExec(`UPDATE project_services SET scraped_at = $1, checked_at = $1`, time.Unix(11, 0))

	// permission check
	s.TokenValidator.Enforcer.AllowCluster = false
	s.Handler.RespondTo(s.Ctx, "GET /admin/scrape-errors").
		ExpectText(t, http.StatusForbidden, "Forbidden\n")
	s.TokenValidator.Enforcer.AllowCluster = true

	// by default, there are no scrape errors to report
	s.Handler.RespondTo(s.Ctx, "GET /admin/scrape-errors").
		ExpectJSON(t, http.StatusOK, jsonmatch.Object{"scrape_errors": jsonmatch.Array{}})

	// add a scrape error to one specific service with type 'unshared'
	s.MustDBExec(
		`UPDATE project_services SET scrape_error_message = $1 WHERE project_id = 1 AND service_id = $2`,
		"could not scrape this specific unshared service",
		s.GetServiceID("unshared"),
	)

	// add the same scrape error to all services with type 'shared' — this will ensure that
	// they get grouped under a dummy project
	s.MustDBExec(
		`UPDATE project_services SET scrape_error_message = $1 WHERE service_id = $2`,
		"could not scrape shared service",
		s.GetServiceID("shared"),
	)

	// check scrape errors
	s.Handler.RespondTo(s.Ctx, "GET /admin/scrape-errors").
		ExpectJSON(t, http.StatusOK, jsonmatch.Object{
			"scrape_errors": jsonmatch.Array{
				jsonmatch.Object{
					"project": jsonmatch.Object{
						"uuid":        "uuid-for-berlin",
						"name":        "berlin",
						"parent_uuid": "uuid-for-germany",
						"domain": jsonmatch.Object{
							"uuid": "uuid-for-germany",
							"name": "germany",
						},
					},
					"affected_projects": 2,
					"service_type":      "shared",
					"checked_at":        11,
					"message":           "could not scrape shared service",
				},
				jsonmatch.Object{
					"project": jsonmatch.Object{
						"uuid":        "uuid-for-berlin",
						"name":        "berlin",
						"parent_uuid": "uuid-for-germany",
						"domain": jsonmatch.Object{
							"uuid": "uuid-for-germany",
							"name": "germany",
						},
					},
					"service_type": "unshared",
					"checked_at":   11,
					"message":      "could not scrape this specific unshared service",
				},
			},
		})
}
