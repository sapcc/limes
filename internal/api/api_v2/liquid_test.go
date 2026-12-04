// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2_test

import (
	"net/http"
	"testing"

	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/httptest"
	"github.com/sapcc/go-bits/must"
	"go.xyrillian.de/gg/jsonmatch"

	"github.com/sapcc/limes/internal/test"
	"github.com/sapcc/limes/internal/test/common_fixtures"
)

var liquidCapacityTestConfigJSON = string(must.Return(httptest.NewJQModifiableJSONString(`
	{
		"resource_behavior": [
			{"resource": "first/capacity", "overcommit_factor": 1.5}
		]
	}`, "liquidCapacityTestConfigJSON").
	ModifyWithVariable(".availability_zones = $ref", common_fixtures.AZsOneTwo).
	ModifyWithVariable(". * $ref", common_fixtures.AreaLiquidFirstSecond).
	ModifyWithVariable(".discovery = $ref", common_fixtures.DiscoveryBerlinDresdenParis).
	MarshalJSON()))

func commonLiquidTestSetup(t *testing.T, srvInfo liquid.ServiceInfo) (s test.Setup) {
	t.Helper()
	s = test.NewSetup(t,
		test.WithConfig(liquidCapacityTestConfigJSON),
		test.WithInitialDiscovery,
		test.WithEmptyResourceRecordsAsNeeded,
		test.WithPersistedServiceInfo("first", srvInfo),
		test.WithPersistedServiceInfo("second", srvInfo),
		test.WithMockLiquidClient("first", srvInfo),
		test.WithMockLiquidClient("second", srvInfo),
	)
	return
}

func TestGetServiceCapacityRequest(t *testing.T) {
	srvInfo := test.DefaultLiquidServiceInfo("")
	resInfo := srvInfo.Resources["capacity"]
	resInfo.NeedsResourceDemand = true
	srvInfo.Resources["capacity"] = resInfo

	s := commonLiquidTestSetup(t, srvInfo)

	// modify the first Resource that the Setup creates
	s.MustDBExec(
		`UPDATE project_az_resources SET usage = 10 WHERE az_resource_id = $1`,
		s.GetAZResourceID("first", "capacity", "az-one"),
	)

	// permission check
	s.TokenValidator.Enforcer.AllowCluster = false
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-capacity-request?service_type=first").
		ExpectText(t, http.StatusForbidden, "Forbidden\n")
	s.TokenValidator.Enforcer.AllowCluster = true

	// expect error when service type is missing
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-capacity-request").
		ExpectText(t, http.StatusBadRequest, "missing required parameter: service_type\n")

	// expect error for invalid service type
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-capacity-request?service_type=invalid_service_type").
		ExpectText(t, http.StatusBadRequest, "unknown service type\n")

	// happy path
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-capacity-request?service_type=first").
		ExpectJSON(t, http.StatusOK, jsonmatch.Object{
			"allAZs": jsonmatch.Array{"az-one", "az-two"},
			"demandByResource": jsonmatch.Object{
				"capacity": jsonmatch.Object{
					"overcommitFactor": 1.5,
					"perAZ": jsonmatch.Object{
						"az-one": jsonmatch.Object{
							"usage":              30,
							"unusedCommitments":  0,
							"pendingCommitments": 0,
						},
						"az-two": jsonmatch.Object{
							"usage":              0,
							"unusedCommitments":  0,
							"pendingCommitments": 0,
						},
					},
				},
			},
		})
}

func TestGetServiceUsageRequest(t *testing.T) {
	srvInfo := test.DefaultLiquidServiceInfo("")
	srvInfo.UsageReportNeedsProjectMetadata = true

	s := commonLiquidTestSetup(t, srvInfo)

	// permission check
	s.TokenValidator.Enforcer.AllowCluster = false
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?service_type=first&project_id=uuid-for-paris").
		ExpectText(t, http.StatusForbidden, "Forbidden\n")
	s.TokenValidator.Enforcer.AllowCluster = true

	// expect error when service type is missing
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?project_id=uuid-for-paris").
		ExpectText(t, http.StatusBadRequest, "missing required parameter: service_type\n")

	// expect error when project_id is missing
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?service_type=first").
		ExpectText(t, http.StatusBadRequest, "missing required parameter: project_id\n")

	// expect error for invalid service type
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?service_type=invalid_service_type&project_id=uuid-for-paris").
		ExpectText(t, http.StatusBadRequest, "unknown service type\n")

	// expect error for invalid project_id
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?service_type=first&project_id=-1").
		ExpectText(t, http.StatusNotFound, "project not found\n")

	// happy path
	s.Handler.RespondTo(s.Ctx, "GET /v2/liquid/service-usage-request?service_type=first&project_id=uuid-for-paris").
		ExpectJSON(t, http.StatusOK, jsonmatch.Object{
			"allAZs": jsonmatch.Array{"az-one", "az-two"},
			"projectMetadata": jsonmatch.Object{
				"uuid": "uuid-for-paris",
				"name": "paris",
				"domain": jsonmatch.Object{
					"uuid": "uuid-for-france",
					"name": "france",
				},
			},
		})
}
