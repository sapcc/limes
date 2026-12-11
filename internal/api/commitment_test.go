// SPDX-FileCopyrightText: 2023 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/sapcc/go-api-declarations/cadf"
	limesresources "github.com/sapcc/go-api-declarations/limes/resources"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/easypg"
	"github.com/sapcc/go-bits/httptest"
	"github.com/sapcc/go-bits/must"
	"go.xyrillian.de/gg/assert"

	"github.com/sapcc/limes/internal/datamodel"
	"github.com/sapcc/limes/internal/db"
	"github.com/sapcc/limes/internal/test"
	"github.com/sapcc/limes/internal/test/common_fixtures"
	"github.com/sapcc/limes/internal/test/oldassert"
	"github.com/sapcc/limes/internal/util"

	. "go.xyrillian.de/gg/option"
)

const day = 24 * time.Hour

var testCommitmentsJSON = httptest.NewJQModifiableJSONString(test.RemoveCommentsFromJSON(`
	{
		"liquids": {
			"first": {
				"area": "first",
				"commitment_behavior_per_resource": [
					{
						"key": ".*",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"min_confirm_date": "1970-01-08T00:00:00Z" // one week after start of mock.Clock
						}
					}
				]
			},
			"second": {
				"area": "second",
				"commitment_behavior_per_resource": []
			}
		}
	}`), "testCommitmentsJSON").
	ModifyWithVariable(".discovery = $ref", common_fixtures.DiscoveryBerlinDresdenParis).
	ModifyWithVariable(".areas = $ref", common_fixtures.AreasFirstSecond).
	ModifyWithVariable(".availability_zones = $ref", common_fixtures.AZsOneTwo)
var testCommitmentsJSONWithoutMinConfirmDate = testCommitmentsJSON.
	Modify(".liquids.second.commitment_behavior_per_resource = .liquids.first.commitment_behavior_per_resource").
	Modify("del(.liquids.first.commitment_behavior_per_resource)").
	Modify(`.liquids.second.commitment_behavior_per_resource[0].value.durations_per_domain[0].value += ["3 hours"]`).
	Modify("del(.liquids.second.commitment_behavior_per_resource[0].value.min_confirm_date)")
var testConvertCommitmentsJSON = httptest.NewJQModifiableJSONString(`
	{
		"areas": { "third": { "display_name": "Third" }, "fourth": { "display_name": "Fourth" }},
		"liquids": {
			"third": {
				"area": "third",
				"commitment_behavior_per_resource": [
					{
						"key": "capacity_c32",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "32 GiB", "only_source": true }}
						}
					},
					{
						"key": "capacity_c48",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "48 GiB" }}
						}
					},
					{
						"key": "capacity_c96",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "96 GiB" }}
						}
					},
					{
						"key": "capacity_c120",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "120 piece" }}
						}
					},
					{
						"key": "capacity2_c144",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor2": { "weight": "144 piece" }}
						}
					},
					{
						"key": "capacity_fits",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "1 piece" }}
						}
					},
					{
						"key": "capacity_does_not_fit",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor1": { "weight": "1 piece", "allow_rounding": true }}
						}
					},
					{
						"key": ".*",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}]
						}
					}
				]
			},
			"fourth": {
				"area": "fourth",
				"commitment_behavior_per_resource": [
					{
						"key": "capacity_a",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor3": { "weight": "48 piece" }}
						}
					},
					{
						"key": "capacity_b",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}],
							"conversion_rules": {"flavor3": { "weight": "32 piece" }}
						}
					},
					{
						"key": ".*",
						"value": {
							"durations_per_domain": [{"key": ".*", "value": ["1 hour", "2 hours"]}]
						}
					}
				]
			}
		}
	}`, "testConvertCommitmentsJSON").
	ModifyWithVariable(".discovery = $ref", common_fixtures.DiscoveryBerlinDresdenParis).
	ModifyWithVariable(".availability_zones = $ref", common_fixtures.AZsOneTwo)

func setupCommitmentTest(t *testing.T, configJSON string) test.Setup {
	// setup ServiceInfo to mimic the old `fixtures/start-data-commitments.sql`
	// as closely as possible
	resInfoLikeCapacity := test.DefaultLiquidServiceInfo("").Resources["capacity"]
	resInfoLikeCapacity.HandlesCommitments = true
	resInfoLikeCapacity.Category = None[liquid.CategoryName]()
	resInfoLikeThings := test.DefaultLiquidServiceInfo("").Resources["things"]
	resInfoLikeThings.HandlesCommitments = true
	resInfoConvertible := liquid.ResourceInfo{
		Unit:               liquid.UnitPiece,
		Topology:           liquid.FlatTopology,
		HandlesCommitments: true,
	}
	resInfoConvertibleFits := liquid.ResourceInfo{
		Unit:               must.Return(liquid.UnitGibibytes.MultiplyBy(36)),
		Topology:           liquid.FlatTopology,
		HandlesCommitments: true,
	}
	resInfoConvertibleDoesNotFit := liquid.ResourceInfo{
		Unit:               must.Return(liquid.UnitGibibytes.MultiplyBy(80)),
		Topology:           liquid.FlatTopology,
		HandlesCommitments: true,
	}

	srvInfoFirst := liquid.ServiceInfo{
		Version:     1,
		DisplayName: "First",
		Resources: map[liquid.ResourceName]liquid.ResourceInfo{
			"capacity": resInfoLikeCapacity,
			"things":   resInfoLikeThings,
			"other":    resInfoLikeCapacity,
		},
	}
	srvInfoSecond := liquid.ServiceInfo{
		Version:     1,
		DisplayName: "Second",
		Resources: map[liquid.ResourceName]liquid.ResourceInfo{
			"capacity": resInfoLikeCapacity,
			"things":   resInfoLikeThings,
			"other":    resInfoLikeCapacity,
		},
	}
	srvInfoThird := liquid.ServiceInfo{
		Version:     1,
		DisplayName: "Third",
		Resources: map[liquid.ResourceName]liquid.ResourceInfo{
			"capacity_c32":          resInfoConvertible,
			"capacity_c48":          resInfoConvertible,
			"capacity_c96":          resInfoConvertible,
			"capacity_c120":         resInfoLikeThings,
			"capacity2_c144":        resInfoLikeThings,
			"capacity_fits":         resInfoConvertibleFits,
			"capacity_does_not_fit": resInfoConvertibleDoesNotFit,
		},
	}
	srvInfoFourth := liquid.ServiceInfo{
		Version:     1,
		DisplayName: "Fourth",
		Resources: map[liquid.ResourceName]liquid.ResourceInfo{
			"capacity_a": resInfoLikeCapacity,
			"capacity_b": resInfoLikeCapacity,
		},
	}

	s := test.NewSetup(t,
		test.WithConfig(configJSON),
		test.WithMockLiquidClient("first", srvInfoFirst),
		test.WithPersistedServiceInfo("first", srvInfoFirst),
		test.WithMockLiquidClient("second", srvInfoSecond),
		test.WithPersistedServiceInfo("second", srvInfoSecond),
		test.WithMockLiquidClient("third", srvInfoThird),
		test.WithPersistedServiceInfo("third", srvInfoThird),
		test.WithMockLiquidClient("fourth", srvInfoFourth),
		test.WithPersistedServiceInfo("fourth", srvInfoFourth),
		test.WithInitialDiscovery,
		test.WithEmptyResourceRecordsAsNeeded,
	)

	// fill `az_resources`
	query := `UPDATE az_resources SET raw_capacity = $1, last_nonzero_raw_capacity = $1, usage = $2 WHERE path = $3`
	s.MustDBExec(query, 10, 6, `first/capacity/az-one`)
	s.MustDBExec(query, 20, 6, `first/capacity/az-two`)
	s.MustDBExec(query, 30, 6, `second/capacity/az-one`)
	s.MustDBExec(query, 40, 6, `second/capacity/az-two`)
	s.MustDBExec(query, 10, 6, `fourth/capacity_a/az-one`)
	s.MustDBExec(query, 20, 6, `fourth/capacity_a/az-two`)
	s.MustDBExec(query, 30, 6, `fourth/capacity_b/az-one`)
	s.MustDBExec(query, 40, 6, `fourth/capacity_b/az-two`)

	// fill `project_resources`: only boring placeholder values
	query = `UPDATE project_az_resources SET quota = $1, backend_quota = $1 WHERE az_resource_id = $2`
	s.MustDBExec(query, 10, s.GetAZResourceID("first", "capacity", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 10, s.GetAZResourceID("first", "things", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 10, s.GetAZResourceID("second", "capacity", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 10, s.GetAZResourceID("second", "things", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 10, s.GetAZResourceID("fourth", "capacity_a", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 10, s.GetAZResourceID("fourth", "capacity_b", liquid.AvailabilityZoneTotal))

	// fill `project_az_resources`
	query = `UPDATE project_az_resources SET usage = $1 WHERE az_resource_id = $2`
	s.MustDBExec(query, 2, s.GetAZResourceID("first", "capacity", "az-one"))
	s.MustDBExec(query, 2, s.GetAZResourceID("first", "capacity", "az-two"))
	s.MustDBExec(query, 4, s.GetAZResourceID("first", "capacity", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 2, s.GetAZResourceID("first", "things", liquid.AvailabilityZoneAny))
	s.MustDBExec(query, 2, s.GetAZResourceID("first", "things", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 1, s.GetAZResourceID("first", "other", "az-one"))
	s.MustDBExec(query, 1, s.GetAZResourceID("first", "other", "az-two"))
	s.MustDBExec(query, 2, s.GetAZResourceID("first", "other", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 2, s.GetAZResourceID("second", "capacity", "az-one"))
	s.MustDBExec(query, 2, s.GetAZResourceID("second", "capacity", "az-two"))
	s.MustDBExec(query, 4, s.GetAZResourceID("second", "capacity", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 2, s.GetAZResourceID("second", "things", liquid.AvailabilityZoneAny))
	s.MustDBExec(query, 1, s.GetAZResourceID("second", "other", "az-one"))
	s.MustDBExec(query, 1, s.GetAZResourceID("second", "other", "az-two"))
	s.MustDBExec(query, 2, s.GetAZResourceID("second", "other", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 2, s.GetAZResourceID("fourth", "capacity_a", "az-one"))
	s.MustDBExec(query, 2, s.GetAZResourceID("fourth", "capacity_a", "az-two"))
	s.MustDBExec(query, 4, s.GetAZResourceID("fourth", "capacity_a", liquid.AvailabilityZoneTotal))
	s.MustDBExec(query, 2, s.GetAZResourceID("fourth", "capacity_b", "az-one"))
	s.MustDBExec(query, 2, s.GetAZResourceID("fourth", "capacity_b", "az-two"))
	s.MustDBExec(query, 4, s.GetAZResourceID("fourth", "capacity_b", liquid.AvailabilityZoneTotal))

	// update ServiceInfoCache (used by az_allocation_stats file)
	must.ReturnT(t, s.Cluster.SIC.InvalidateService(s.Ctx, None[db.ServiceType]()))

	return s
}

func TestCommitmentLifecycleWithDelayedConfirmation(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	// GET returns an empty list if there are no commitments
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{}},
	}.Check(t, s.Handler)

	// create a commitment
	s.Clock.StepBy(1 * time.Hour)
	req1 := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"duration":          "1 hour",
		"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
		"notify_on_confirm": true,
	}
	resp1 := oldassert.JSONObject{
		"id":                1,
		"uuid":              "00000000-0000-0000-0000-000000000001",
		"service_type":      "first",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"unit":              "B",
		"duration":          "1 hour",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirm_by":        req1["confirm_by"],
		"expires_at":        s.Clock.Now().Add(14*day + 1*time.Hour).Unix(),
		"notify_on_confirm": true,
		"status":            "planned",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								NewStatus: Some(liquid.CommitmentStatusPlanned),
								Amount:    10,
								ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
								ExpiresAt: s.Clock.Now().Add(14 * day).Add(1 * time.Hour),
							},
						},
					},
				},
			},
		},
	})

	// create another commitment
	s.Clock.StepBy(1 * time.Hour)
	req2 := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "things",
		"availability_zone": "any",
		"amount":            20,
		"duration":          "2 hours",
		"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
	}
	resp2 := oldassert.JSONObject{
		"id":                2,
		"uuid":              "00000000-0000-0000-0000-000000000002",
		"service_type":      "first",
		"resource_name":     "things",
		"availability_zone": "any",
		"amount":            20,
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirm_by":        req2["confirm_by"],
		"expires_at":        s.Clock.Now().Add(14*day + 2*time.Hour).Unix(),
		"status":            "planned",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req2},
		ExpectStatus: http.StatusCreated,
		ExpectBody:   oldassert.JSONObject{"commitment": resp2},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "any",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"things": {
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								NewStatus: Some(liquid.CommitmentStatusPlanned),
								Amount:    20,
								ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
								ExpiresAt: s.Clock.Now().Add(14 * day).Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})

	// GET now returns something
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1, resp2}},
	}.Check(t, s.Handler)

	// after 24 hours have passed, `can_be_deleted` is still true if the user has the "uncommit" permission...
	s.Clock.StepBy(48 * time.Hour)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1, resp2}},
	}.Check(t, s.Handler)
	// ...but otherwise flips to false
	s.TokenValidator.Enforcer.AllowUncommit = false
	delete(resp1, "can_be_deleted")
	delete(resp2, "can_be_deleted")
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1, resp2}},
	}.Check(t, s.Handler)

	// check filters on GET
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments?service=first",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1, resp2}},
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments?service=third",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{}},
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments?resource=capacity",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1}},
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments?resource=blobs",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{}},
	}.Check(t, s.Handler)

	// commitments can be soft-deleted with sufficient privilege
	s.TokenValidator.Enforcer.AllowUncommit = true
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2",
		ExpectStatus: http.StatusNoContent,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "any",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"things": {
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								OldStatus: Some(liquid.CommitmentStatusPlanned),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    20,
								ConfirmBy: Some(s.Clock.Now().Add(12 * day)),
								ExpiresAt: s.Clock.Now().Add(12 * day).Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	deletedCommitment := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 2`))(t)
	assert.Equal(t, deletedCommitment.Status, util.CommitmentStatusDeleted)
	assert.Equal(t, deletedCommitment.DeletedAt.IsSome(), true)
	// a delete on the soft-deleted commitment returns 404
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	must.SucceedT(t, db.ProjectCommitmentStore.Delete(s.Ctx, s.DB, deletedCommitment))

	s.TokenValidator.Enforcer.AllowUncommit = false
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1}},
	}.Check(t, s.Handler)

	// fresh commitments can also be deleted without privilege
	s.Clock.StepBy(1 * time.Hour)
	req3 := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "things",
		"availability_zone": "any",
		"amount":            30,
		"duration":          "2 hours",
		"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
	}
	resp3 := oldassert.JSONObject{
		"id":                3,
		"uuid":              test.GenerateDummyCommitmentUUID(3),
		"service_type":      "first",
		"resource_name":     "things",
		"availability_zone": "any",
		"amount":            30,
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirm_by":        req3["confirm_by"],
		"expires_at":        s.Clock.Now().Add(14*day + 2*time.Hour).Unix(),
		"status":            "planned",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req3},
		ExpectStatus: http.StatusCreated,
		ExpectBody:   oldassert.JSONObject{"commitment": resp3},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "any",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"things": {
						Commitments: []liquid.Commitment{
							{
								UUID:      test.GenerateDummyCommitmentUUID(3),
								NewStatus: Some(liquid.CommitmentStatusPlanned),
								Amount:    30,
								ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
								ExpiresAt: s.Clock.Now().Add(14 * day).Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/3",
		ExpectStatus: http.StatusNoContent,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "any",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"things": {
						Commitments: []liquid.Commitment{
							{
								UUID:      test.GenerateDummyCommitmentUUID(3),
								OldStatus: Some(liquid.CommitmentStatusPlanned),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    30,
								ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
								ExpiresAt: s.Clock.Now().Add(14 * day).Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	s.MustDBExec(`DELETE FROM project_commitments WHERE ID = $1`, 3)

	// confirm the remaining commitment
	s.Clock.StepBy(1 * time.Hour)
	s.MustDBExec("UPDATE project_commitments SET confirmed_at = $1, expires_at = $2, status = $3",
		s.Clock.Now(), s.Clock.Now().Add(2*time.Hour), liquid.CommitmentStatusConfirmed,
	)

	// check that the confirmation shows up on GET
	resp1["confirmed_at"] = s.Clock.Now().Unix()
	resp1["expires_at"] = s.Clock.Now().Add(2 * time.Hour).Unix()
	resp1["status"] = "confirmed"
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp1}},
	}.Check(t, s.Handler)

	// confirmed deletions can be deleted by cluster admins
	s.TokenValidator.Enforcer.AllowUncommit = true
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1",
		ExpectStatus: http.StatusNoContent,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    10,
								ConfirmBy: Some(s.Clock.Now().Add(11 * day).Add(21 * time.Hour)),
								ExpiresAt: s.Clock.Now().Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{}},
	}.Check(t, s.Handler)
}

func TestCommitmentLifecycleWithImmediateConfirmation(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	// We will try to create requests for resource "first/capacity" in "az-one" in project "berlin".
	request := func(amount uint64) oldassert.JSONObject {
		return oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "first",
				"resource_name":     "capacity",
				"availability_zone": "az-one",
				"amount":            amount,
				"duration":          "1 hour",
			},
		}
	}
	// This AZ resource has 10 capacity, of which 2 are used in "berlin" and 4 are used in other projects.
	// Therefore, "berlin" can commit up to 10-4 = 6 amount.
	maxCommittableCapacity := uint64(6)
	// We will later test with this amount of capacity already committed.
	committedCapacity := uint64(4)

	// requests with confirm_by are not accepted
	requestInFuture := request(1)
	requestInFuture["commitment"].(oldassert.JSONObject)["confirm_by"] = s.Clock.Now().Add(7 * day).Unix()
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         requestInFuture,
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("this API can only check whether a commitment can be confirmed immediately\n"),
	}.Check(t, s.Handler)

	// the capacity resources have min_confirm_date in the future, which blocks immediate confirmation
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(1),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": false},
	}.Check(t, s.Handler)
	// no request was done
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{})
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         request(1),
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("this commitment needs a `confirm_by` timestamp at or after 1970-01-08T00:00:00Z\n"),
	}.Check(t, s.Handler)

	// move clock forward past the min_confirm_date
	s.Clock.StepBy(14 * day)

	// immediate confirmation for this small commitment request is now possible
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(1),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)

	// check that we cannot immediately commit to more capacity than available
	capacityResourceCommitmentChangeset := liquid.ResourceCommitmentChangeset{
		TotalConfirmedAfter: maxCommittableCapacity,
		Commitments: []liquid.Commitment{
			{
				UUID:      "00000000-0000-0000-0000-000000000002",
				NewStatus: Some(liquid.CommitmentStatusConfirmed),
				Amount:    maxCommittableCapacity,
				ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
			},
		},
	}
	commitmentChangeRequest := liquid.CommitmentChangeRequest{
		DryRun:      true,
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": capacityResourceCommitmentChangeset,
				},
			},
		},
	}
	dbResult := must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(maxCommittableCapacity),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// this won't work because we request too much
	capacityResourceCommitmentChangeset.Commitments[0].Amount = maxCommittableCapacity + 1
	capacityResourceCommitmentChangeset.Commitments[0].UUID = test.GenerateDummyCommitmentUUID(3)
	capacityResourceCommitmentChangeset.TotalConfirmedAfter = maxCommittableCapacity + 1
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity"] = capacityResourceCommitmentChangeset
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, false)
	s.LiquidClients["first"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{RejectionReason: "not enough capacity available"})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(maxCommittableCapacity + 1),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": false},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// create a commitment for some of that capacity
	capacityResourceCommitmentChangeset.Commitments[0].Amount = committedCapacity
	capacityResourceCommitmentChangeset.Commitments[0].UUID = "00000000-0000-0000-0000-000000000004"
	capacityResourceCommitmentChangeset.TotalConfirmedAfter = committedCapacity
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity"] = capacityResourceCommitmentChangeset
	commitmentChangeRequest.DryRun = false
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)
	s.LiquidClients["first"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         request(committedCapacity),
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// check that can-confirm can only confirm the remainder of the available capacity, not more
	remainingCommittableCapacity := maxCommittableCapacity - committedCapacity
	capacityResourceCommitmentChangeset.Commitments[0].Amount = remainingCommittableCapacity
	capacityResourceCommitmentChangeset.Commitments[0].UUID = "00000000-0000-0000-0000-000000000005"
	capacityResourceCommitmentChangeset.TotalConfirmedBefore = committedCapacity
	capacityResourceCommitmentChangeset.TotalConfirmedAfter = maxCommittableCapacity
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity"] = capacityResourceCommitmentChangeset
	commitmentChangeRequest.DryRun = true
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(remainingCommittableCapacity),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	capacityResourceCommitmentChangeset.Commitments[0].Amount = remainingCommittableCapacity + 1
	capacityResourceCommitmentChangeset.Commitments[0].UUID = "00000000-0000-0000-0000-000000000006"
	capacityResourceCommitmentChangeset.TotalConfirmedAfter = maxCommittableCapacity + 1
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity"] = capacityResourceCommitmentChangeset
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, false)
	s.LiquidClients["first"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{RejectionReason: "not enough capacity available"})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(remainingCommittableCapacity + 1),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": false},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// check that can-confirm ignores expired commitments
	s.MustDBExec(`UPDATE project_commitments SET expires_at = $1, status = $2`,
		s.Clock.Now(), liquid.CommitmentStatusExpired)

	capacityResourceCommitmentChangeset.Commitments[0].Amount = maxCommittableCapacity
	capacityResourceCommitmentChangeset.Commitments[0].UUID = "00000000-0000-0000-0000-000000000007"
	capacityResourceCommitmentChangeset.TotalConfirmedBefore = 0
	capacityResourceCommitmentChangeset.TotalConfirmedAfter = maxCommittableCapacity
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity"] = capacityResourceCommitmentChangeset
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "first", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)
	s.LiquidClients["first"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         request(maxCommittableCapacity),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["first"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// try to create a commitment with a mail notification flag (only possible to set for planned commitments)
	notificationReq := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            1,
		"duration":          "1 hour",
		"notify_on_confirm": true,
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": notificationReq},
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
}

// We only test a very basic case. The same code of the TransferableCommitmentCache
// is used by ScrapeCapacity, so the extensive testing of all the different edge cases
// happens there. This is only to prevent that we unintentionally break the API integration.
func TestAutomaticCommitmentTransfer(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))
	// We modify the database so that the commitments for "first/capacity" go to the database for approval.
	s.MustDBExec(`UPDATE resources SET handles_commitments = FALSE;`)
	must.SucceedT(t, s.Cluster.SIC.InvalidateService(s.Ctx, None[db.ServiceType]()))
	// move clock forward past the min_confirm_date
	s.Clock.StepBy(14 * day)

	// We create 2 commitments, one confirmed and one planned, to check that we calculate the missing amount correctly.
	// The capacity is 10, overall confirmed is 3, other projects have a use of 4 and the commitment project has usage 2.
	// If the commitment was not transferred, we would allocate 3 + 4 + 6 = 13 > 10.
	// With the transfer, it works out as 4 + 6 = 10.
	dresden := s.GetProjectID("dresden")
	firstCapacityAZOne := s.GetAZResourceID("first", "capacity", "az-one")
	c := &db.ProjectCommitment{
		CreatorUUID:         "dummy",
		CreatorName:         "dummy",
		CreationContextJSON: json.RawMessage(`{}`),
		ExpiresAt:           s.Clock.Now().Add(time.Hour),
		Status:              liquid.CommitmentStatusPlanned,
		UUID:                s.Collector.GenerateProjectCommitmentUUID(),
		ProjectID:           dresden,
		AZResourceID:        firstCapacityAZOne,
		Amount:              3,
		CreatedAt:           s.Clock.Now(),
		Duration:            must.Return(limesresources.ParseCommitmentDuration("1 hour")),
		TransferToken:       Some(s.Collector.GenerateTransferToken()),
		TransferStatus:      limesresources.CommitmentTransferStatusPublic,
		TransferStartedAt:   Some(s.Clock.Now()),
	}
	s.MustDBInsert(c)

	c.ID = 0
	c.UUID = s.Collector.GenerateProjectCommitmentUUID()
	c.Status = liquid.CommitmentStatusConfirmed
	c.ConfirmedAt = Some(s.Clock.Now())
	c.TransferToken = Some(s.Collector.GenerateTransferToken())
	s.MustDBInsert(c)

	tr, _ := easypg.NewTracker(t, s.DB.DB)
	tr.DBChanges().Ignore()

	// We will try to create requests for resource "first/capacity" in "az-one" in project "berlin".
	request := func(amount uint64) oldassert.JSONObject {
		return oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "first",
				"resource_name":     "capacity",
				"availability_zone": "az-one",
				"amount":            amount,
				"duration":          "2 hours",
			},
		}
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         request(6),
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	events := s.Auditor.RecordedEvents()
	assert.Equal(t, len(events), 2)
	// first project: commitment creation POV
	assert.Equal(t, events[0].Action, cadf.CreateAction)
	assert.Equal(t, len(events[0].Target.Attachments), 2) // changeRequest + transfer_status change
	assert.Equal(t, events[0].Target.Attachments[1].Content, any(`{"00000000-0000-0000-0000-000000000001":{"OldTransferStatus":"public","NewTransferStatus":""},"00000000-0000-0000-0000-000000000002":{"OldTransferStatus":"public","NewTransferStatus":""}}`))
	// important: the ReasonCode of the creation event should be 201
	assert.Equal(t, events[0].Reason.ReasonCode, "201")
	// second project: commitment consumption POV
	assert.Equal(t, events[1].Action, datamodel.ConsumeAction)
	assert.Equal(t, len(events[1].Target.Attachments), 2) // changeRequest + transfer_status change
	assert.Equal(t, events[1].Target.Attachments[1].Content, any(`{"00000000-0000-0000-0000-000000000001":{"OldTransferStatus":"public","NewTransferStatus":""},"00000000-0000-0000-0000-000000000002":{"OldTransferStatus":"public","NewTransferStatus":""}}`))
	// important: the ReasonCode of the consume event should be 200
	assert.Equal(t, events[1].Reason.ReasonCode, "200")

	tr.DBChanges().AssertEqualf(`
		DELETE FROM project_commitments WHERE id = 1 AND uuid = '00000000-0000-0000-0000-000000000001' AND transfer_token = 'dummyToken-1';
		INSERT INTO project_commitments (id, uuid, project_id, az_resource_id, status, amount, duration, created_at, creator_uuid, creator_name, expires_at, superseded_at, creation_context_json, supersede_context_json, updated_at) VALUES (1, '00000000-0000-0000-0000-000000000001', 2, 2, 'superseded', 3, '1 hour', %[1]d, 'dummy', 'dummy', %[2]d, %[1]d, '{}', '{"reason": "consume", "related_ids": [3], "related_uuids": ["00000000-0000-0000-0000-000000000003"]}', %[1]d);
		DELETE FROM project_commitments WHERE id = 2 AND uuid = '00000000-0000-0000-0000-000000000002' AND transfer_token = 'dummyToken-2';
		INSERT INTO project_commitments (id, uuid, project_id, az_resource_id, status, amount, duration, created_at, creator_uuid, creator_name, confirmed_at, expires_at, superseded_at, creation_context_json, supersede_context_json, updated_at) VALUES (2, '00000000-0000-0000-0000-000000000002', 2, 2, 'superseded', 3, '1 hour', %[1]d, 'dummy', 'dummy', %[1]d, %[2]d, %[1]d, '{}', '{"reason": "consume", "related_ids": [3], "related_uuids": ["00000000-0000-0000-0000-000000000003"]}', %[1]d);
		INSERT INTO project_commitments (id, uuid, project_id, az_resource_id, status, amount, duration, created_at, creator_uuid, creator_name, confirmed_at, expires_at, creation_context_json, updated_at) VALUES (3, '00000000-0000-0000-0000-000000000003', 1, 2, 'confirmed', 6, '2 hours', %[1]d, 'uuid-for-alice', 'alice@Default', %[1]d, %[3]d, '{"reason": "create"}', %[1]d);
		UPDATE services SET next_scrape_at = %[1]d WHERE id = 1 AND type = 'first' AND liquid_version = 1;
	`, s.Clock.Now().Unix(), s.Clock.Now().Add(time.Hour).Unix(), s.Clock.Now().Add(2*time.Hour).Unix())

	// we are now at sum(max(committed, usage)) = 10 and capacity for this resource is 10
	// all projects have a usage of 2
	// if we check whether we can confirm 2 in dresden (which is the usage), this would work
	// if we check whether we can confirm 1 more, we get rejected
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/can-confirm",
		Body:         request(2),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/can-confirm",
		Body:         request(3),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": false},
	}.Check(t, s.Handler)

	// now we set the only confirmed commitment of 6 to be transferable
	s.MustDBExec(`UPDATE project_commitments SET transfer_token = $1, transfer_status = 'public', transfer_started_at = $2, creator_uuid = 'someone-else' WHERE id = 3`, s.Collector.GenerateTransferToken(), s.Clock.Now())

	// now, we can confirm up to 4 more than before, because a usage of 2 remains for berlin, but not 5 more
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/can-confirm",
		Body:         request(6),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/can-confirm",
		Body:         request(7),
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": false},
	}.Check(t, s.Handler)
}

func TestCommitmentDelegationToDB(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	// We modify the database so that the commitments for "first/capacity" go to the database for approval.
	s.MustDBExec(`UPDATE resources SET handles_commitments = FALSE;`)
	must.SucceedT(t, s.Cluster.SIC.InvalidateService(s.Ctx, None[db.ServiceType]()))
	s.Clock.StepBy(10 * 24 * time.Hour)
	req := oldassert.JSONObject{
		"commitment": oldassert.JSONObject{
			"service_type":      "first",
			"resource_name":     "capacity",
			"availability_zone": "az-one",
			"amount":            1,
			"duration":          "1 hour",
		},
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/can-confirm",
		Body:         req,
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"result": true},
	}.Check(t, s.Handler)
	if s.LiquidClients["first"].LastCommitmentChangeRequest.InfoVersion != 0 {
		t.Fatal("expected no commitment change request to be sent to Liquid")
	}
}

func TestGetCommitmentsErrorCases(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	// no authentication
	s.TokenValidator.Enforcer.AllowView = false
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowView = true

	// unknown objects along the path
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/unknown/projects/uuid-for-berlin/commitments",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/unknown/commitments",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
}

func TestGetPublicCommitments(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	// GET returns an empty list when there are no commitments at all
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments?service=second&resource=capacity",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{}},
	}.Check(t, s.Handler)

	// create a commitment
	s.Clock.StepBy(1 * time.Hour)
	req1 := oldassert.JSONObject{
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"duration":          "2 hours",
	}
	resp1 := oldassert.JSONObject{
		"id":                1,
		"uuid":              "00000000-0000-0000-0000-000000000001",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"unit":              "B",
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"confirmed_at":      s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"status":            "confirmed",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
	}.Check(t, s.Handler)

	// foreach transfer status...
	allStatuses := []limesresources.CommitmentTransferStatus{
		limesresources.CommitmentTransferStatusUnlisted,
		limesresources.CommitmentTransferStatusPublic,
		limesresources.CommitmentTransferStatusNone,
	}
	for _, status := range allStatuses {
		// set the commitment into that status
		if status == limesresources.CommitmentTransferStatusNone {
			delete(resp1, "transfer_status")
			delete(resp1, "transfer_token")
			delete(resp1, "transfer_started_at")
		} else {
			resp1["transfer_status"] = status
			resp1["transfer_token"] = test.GenerateDummyTransferToken(*s.CurrentTransferTokenNumber + 1)
			resp1["transfer_started_at"] = s.Clock.Now().Unix()
		}
		oldassert.HTTPRequest{
			Method:       "POST",
			Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
			ExpectStatus: http.StatusAccepted,
			ExpectBody:   oldassert.JSONObject{"commitment": resp1},
			Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": status}},
		}.Check(t, s.Handler)

		// check that it only shows up in the public commitments list for CommitmentTransferStatusPublic
		resp := oldassert.JSONObject{}
		if status == limesresources.CommitmentTransferStatusPublic {
			// when shown as a public commitment, some attributes are missing
			cloned := maps.Clone(resp1)
			delete(cloned, "can_be_deleted")
			delete(cloned, "creator_uuid")
			delete(cloned, "creator_name")
			resp["commitments"] = []oldassert.JSONObject{cloned}
		} else {
			resp["commitments"] = []oldassert.JSONObject{}
		}
		oldassert.HTTPRequest{
			Method:       http.MethodGet,
			Path:         "/v1/public-commitments?service=second&resource=capacity",
			ExpectStatus: http.StatusOK,
			ExpectBody:   resp,
		}.Check(t, s.Handler)
	}
}

func TestGetPublicCommitmentsErrorCases(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	// invalid service/resource selection
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("missing required query parameter: service\n"),
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments?service=first",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("missing required query parameter: resource\n"),
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments?service=unknown&resource=capacity",
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("no such service and/or resource: \"unknown/capacity\"\n"),
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments?service=first&resource=unknown",
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("no such service and/or resource: \"first/unknown\"\n"),
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/public-commitments?service=first&resource=capacity",
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("commitments are not enabled for this resource\n"),
	}.Check(t, s.Handler)
}

func TestPutCommitmentErrorCases(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	request := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"duration":          "1 hour",
		"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
	}

	// no authentication
	s.TokenValidator.Enforcer.AllowEdit = false
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": request},
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowEdit = true

	// unknown objects along the path
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/unknown/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": request},
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/unknown/commitments/new",
		Body:         oldassert.JSONObject{"commitment": request},
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)

	// invalid request field: service_type does not exist
	cloned := maps.Clone(request)
	cloned["service_type"] = "unknown"
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("no such service and/or resource: unknown/capacity\n"),
	}.Check(t, s.Handler)

	// invalid request field: resource_name does not exist
	cloned = maps.Clone(request)
	cloned["resource_name"] = "unknown"
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("no such service and/or resource: first/unknown\n"),
	}.Check(t, s.Handler)

	// invalid request field: service_type/resource_name does not accept commitments
	cloned = maps.Clone(request)
	cloned["service_type"] = "second"
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("commitments are not enabled for this resource\n"),
	}.Check(t, s.Handler)

	// invalid request field: service_type/resource_name accepts commitments, but is forbidden in this project
	s.MustDBExec(`UPDATE project_resources SET forbidden = TRUE`)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": request},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("resource first/capacity is not enabled in this project\n"),
	}.Check(t, s.Handler)
	s.MustDBExec(`UPDATE project_resources SET forbidden = FALSE`)

	// invalid request field: AZ given, but resource does not accept AZ-aware commitments
	cloned = maps.Clone(request)
	cloned["resource_name"] = "things"
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("resource does not accept AZ-aware commitments, so the AZ must be set to \"any\"\n"),
	}.Check(t, s.Handler)

	// invalid request field: resource wants an AZ-aware commitment, but a malformed AZ or pseudo-AZ is given
	for _, az := range []string{"any", "unknown", "something-else", ""} {
		cloned = maps.Clone(request)
		cloned["availability_zone"] = az
		oldassert.HTTPRequest{
			Method:       http.MethodPost,
			Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
			Body:         oldassert.JSONObject{"commitment": cloned},
			ExpectStatus: http.StatusUnprocessableEntity,
			ExpectBody:   oldassert.StringData("no such availability zone\n"),
		}.Check(t, s.Handler)
	}

	// invalid request field: duration is not one of the configured values
	cloned = maps.Clone(request)
	cloned["duration"] = "3 hours"
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("unacceptable commitment duration for this resource, acceptable values: [\"1 hour\",\"2 hours\"]\n"),
	}.Check(t, s.Handler)

	// invalid request field: amount may not be negative (this is caught by the JSON parser)
	cloned = maps.Clone(request)
	cloned["amount"] = -42
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("request body is not valid JSON: json: cannot unmarshal number -42 into Go struct field .commitment.amount of type uint64\n"),
	}.Check(t, s.Handler)

	// invalid request field: amount may not be zero (this is caught by our logic)
	cloned = maps.Clone(request)
	cloned["amount"] = 0
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("amount of committed resource must be greater than zero\n"),
	}.Check(t, s.Handler)

	// invalid request field: confirm_by may not be in the past
	cloned = maps.Clone(request)
	cloned["confirm_by"] = s.Clock.Now().Add(-1 * time.Hour).Unix()
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": cloned},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("confirm_by must not be set in the past\n"),
	}.Check(t, s.Handler)
}

func TestDeleteCommitmentErrorCases(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSON.MarshalJSON())))

	// we need a commitment in the DB to test deletion
	request := oldassert.JSONObject{
		"service_type":      "first",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"duration":          "1 hour",
		"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": request},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// no authentication
	s.TokenValidator.Enforcer.AllowUncommit = false
	s.Clock.StepBy(48 * time.Hour) // skip over the phase where fresh commitments can be deleted by their creators
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1",
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowUncommit = true

	// unknown objects along the path
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/unknown/projects/uuid-for-berlin/commitments/1",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/unknown/commitments/1",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2",
		ExpectStatus: http.StatusNotFound,
		ExpectBody:   oldassert.StringData("no such commitment\n"),
	}.Check(t, s.Handler)
}

func Test_StartCommitmentTransfer(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	var transferToken = test.GenerateDummyTransferToken(1)

	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            10,
		"duration":          "1 hour",
		"transfer_status":   "",
		"transfer_token":    "",
	}

	resp1 := oldassert.JSONObject{
		"id":                  1,
		"uuid":                "00000000-0000-0000-0000-000000000001",
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              10,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "public",
		"transfer_token":      transferToken,
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	// unknown transfer status
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusBadRequest,
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "asdf"}},
	}.Check(t, s.Handler)

	// Test on confirmed commitment should succeed.
	// TransferAmount >= CommitmentAmount
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "public"}},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{})

	// try to set the same status again, should complain
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("transfer_status is already set to desired value\n"),
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "public"}},
	}.Check(t, s.Handler)

	// withdraw
	delete(resp1, "transfer_status")
	delete(resp1, "transfer_token")
	delete(resp1, "transfer_started_at")

	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": ""}},
	}.Check(t, s.Handler)

	// try to transfer an expired commitment
	s.MustDBExec("UPDATE project_commitments SET status = $1 WHERE id = 1", liquid.CommitmentStatusExpired)
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusBadRequest,
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": ""}},
	}.Check(t, s.Handler)

	// an expired commitment cannot be deleted
	oldassert.HTTPRequest{
		Method:       http.MethodDelete,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1",
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	// cleanup
	s.MustDBExec(`DELETE FROM project_commitments WHERE id = 1`)

	// TransferAmount < CommitmentAmount
	resp2 := oldassert.JSONObject{
		"id":                  3,
		"uuid":                test.GenerateDummyCommitmentUUID(3),
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              9,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "public",
		"transfer_token":      test.GenerateDummyTransferToken(2),
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp2},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 9, "transfer_status": "public"}},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-two",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  10,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusSuperseded),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
							{
								UUID:      test.GenerateDummyCommitmentUUID(3),
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    9,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
							{
								UUID:      "00000000-0000-0000-0000-000000000004",
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    1,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	// test resetting a commitment to CommitmentTransferStatusNone (this will also clear out its transfer token)
	delete(resp2, "transfer_status")
	delete(resp2, "transfer_token")
	delete(resp2, "transfer_started_at")
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/3/start-transfer",
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 9, "transfer_status": ""}},
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp2},
	}.Check(t, s.Handler)

	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{})

	// Negative Test, amount = 0.
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("delivered amount needs to be a positive value.\n"),
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 0, "transfer_status": "public"}},
	}.Check(t, s.Handler)

	// Negative Test, delivered amount > commitment amount
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/3/start-transfer",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("delivered amount exceeds the commitment amount.\n"),
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 11, "transfer_status": "public"}},
	}.Check(t, s.Handler)
}

func Test_GetCommitmentByToken(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	var transferToken = test.GenerateDummyTransferToken(1)
	// Prepare a commitment to test against in transfer mode.
	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            10,
		"duration":          "1 hour",
	}
	resp1 := oldassert.JSONObject{
		"id":                  1,
		"uuid":                "00000000-0000-0000-0000-000000000001",
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              10,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "unlisted",
		"transfer_token":      transferToken,
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "unlisted"}},
	}.Check(t, s.Handler)

	// Get commitment by token.
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/commitments/" + transferToken,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)

	// Now check a token that does not exist.
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/commitments/" + "notExistingToken",
		ExpectStatus: http.StatusNotFound,
		ExpectBody:   oldassert.StringData("no matching commitment found.\n"),
	}.Check(t, s.Handler)
}

func Test_TransferCommitment(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	var transferToken = test.GenerateDummyTransferToken(1)
	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            10,
		"duration":          "1 hour",
		"transfer_status":   "",
	}

	resp1 := oldassert.JSONObject{
		"id":                  1,
		"uuid":                "00000000-0000-0000-0000-000000000001",
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              10,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "unlisted",
		"transfer_token":      transferToken,
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}

	resp2 := oldassert.JSONObject{
		"id":                1,
		"uuid":              "00000000-0000-0000-0000-000000000001",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            10,
		"unit":              "B",
		"duration":          "1 hour",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirmed_at":      0,
		"expires_at":        3600,
		"status":            "confirmed",
	}

	// Split commitment
	transferToken2 := test.GenerateDummyTransferToken(2)
	resp3 := oldassert.JSONObject{
		"id":                  2,
		"uuid":                "00000000-0000-0000-0000-000000000002",
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              9,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "unlisted",
		"transfer_token":      transferToken2,
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}
	resp4 := oldassert.JSONObject{
		"id":                2,
		"uuid":              "00000000-0000-0000-0000-000000000002",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            9,
		"unit":              "B",
		"duration":          "1 hour",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirmed_at":      0,
		"expires_at":        3600,
		"status":            "confirmed",
	}

	// Transfer Commitment to target AZ_RESOURCE_ID (SOURCE_ID=3 TARGET_ID=17)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// Transfer full amount
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "unlisted"}},
	}.Check(t, s.Handler)
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	s.Auditor.IgnoreEventsUntilNow()
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/transfer-commitment/1",
		Header:       map[string]string{"Transfer-Token": transferToken},
		ExpectBody:   oldassert.JSONObject{"commitment": resp2},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-two",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  0,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
			"uuid-for-dresden": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 0,
						TotalConfirmedAfter:  10,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
		},
	})
	events := s.Auditor.RecordedEvents()
	assert.Equal(t, len(events), 2)
	assert.Equal(t, events[0].Action, cadf.UpdateAction)
	assert.Equal(t, events[1].Action, cadf.UpdateAction)
	assert.Equal(t, events[0].Target.ProjectID, "uuid-for-berlin")  // from-project
	assert.Equal(t, events[1].Target.ProjectID, "uuid-for-dresden") // to-project
	assert.Equal(t, len(events[0].Target.Attachments), 2)           // changeRequest + transfer_status change
	assert.Equal(t, len(events[1].Target.Attachments), 2)           // changeRequest + transfer_status change
	// because this is a transfer between two projects, we exemplary check that the project names are redacted, because its important here
	var payload liquid.CommitmentChangeRequest
	switch v := events[0].Target.Attachments[0].Content.(type) {
	case string:
		must.SucceedT(t, json.Unmarshal([]byte(v), &payload))
	default:
		t.Fatal("audit event attachment should be string")
	}
	assert.Equal(t, payload.ByProject["uuid-for-berlin"].ProjectMetadata.IsNone(), true)

	// Split and transfer commitment.
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp3},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 9, "transfer_status": "unlisted"}},
	}.Check(t, s.Handler)
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/transfer-commitment/2",
		Header:       map[string]string{"Transfer-Token": transferToken2},
		ExpectBody:   oldassert.JSONObject{"commitment": resp4},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-two",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-dresden": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  1,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    9,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 0,
						TotalConfirmedAfter:  9,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    9,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
		},
	})

	supersededCommitment := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 1`))(t)
	assert.Equal(t, supersededCommitment.Status, liquid.CommitmentStatusSuperseded)

	splitCommitment := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 2`))(t)
	assert.Equal(t, splitCommitment.Status, liquid.CommitmentStatusConfirmed)

	// wrong token
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/transfer-commitment/1",
		Header:       map[string]string{"Transfer-Token": "wrongToken"},
		ExpectStatus: http.StatusNotFound,
		ExpectBody:   oldassert.StringData("no matching commitment found\n"),
	}.Check(t, s.Handler)

	// No token provided
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/transfer-commitment/1",
		ExpectStatus: http.StatusBadRequest,
		ExpectBody:   oldassert.StringData("no transfer token provided\n"),
	}.Check(t, s.Handler)
}

func Test_TransferCommitmentForbiddenByCapacityCheck(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	// create commitments for resource "second/capacity" in AZ "az-one"
	// for all projects, so that all existing capacity is covered
	// (capacity = 30, and each project has usage = 1)
	req := oldassert.JSONObject{
		"commitment": oldassert.JSONObject{
			"service_type":      "second",
			"resource_name":     "capacity",
			"availability_zone": "az-one",
			"amount":            10,
			"duration":          "1 hour",
		},
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         req,
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/new",
		Body:         req,
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-france/projects/uuid-for-paris/commitments/new",
		Body:         req,
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// test that this situation makes it impossible to move commitments between projects (without splitting them)
	//
	// The reason for that is that we need to enforce `sum_over_projects(max(committed, usage)) <= capacity`.
	// In other words, all existing commitments and usage must be covered by capacity. Since we already have
	// `sum_over_projects(committed) == capacity`, i.e. all capacity is committed somewhere, usage must stay
	// within these commitments in each project. Otherwise, the total amount of capacity allocated to usage
	// and/or commitments would exceed the available capacity.
	_, respBodyBytes := oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"amount":          10,
				"transfer_status": "unlisted",
			},
		},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	var resp struct {
		Commitment struct {
			TransferToken string `json:"transfer_token"`
		} `json:"commitment"`
	}
	must.SucceedT(t, json.Unmarshal(respBodyBytes, &resp))

	// check that the datamodel logic is correct
	commitmentChangeRequest := liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusDeleted),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
			"uuid-for-dresden": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  20,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
						},
					},
				},
			},
		},
	}
	dbResult := must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "second", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, false)
	s.LiquidClients["second"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{RejectionReason: "not enough committable capacity on the receiving side"})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/transfer-commitment/1",
		Header:       map[string]string{"Transfer-Token": resp.Commitment.TransferToken},
		ExpectBody:   oldassert.StringData("not enough committable capacity on the receiving side\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, commitmentChangeRequest)
}

func TestTransferCommitmentForbiddenResource(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"service_type": "second", "resource_name": "capacity", "availability_zone": "az-one", "amount": 5, "duration": "1 hour"}},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/start-transfer",
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 5, "transfer_status": "unlisted"}},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)

	s.MustDBExec(`UPDATE project_resources SET forbidden = TRUE WHERE project_id = $1 AND resource_id = $2`, s.GetProjectID("dresden"), s.GetResourceID("second", "capacity"))

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/transfer-commitment/1",
		Header:       map[string]string{"Transfer-Token": test.GenerateDummyTransferToken(1)},
		ExpectStatus: http.StatusUnprocessableEntity,
		ExpectBody:   oldassert.StringData("resource second/capacity is not enabled in the target project\n"),
	}.Check(t, s.Handler)
}

func Test_GetCommitmentConversion(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testConvertCommitmentsJSON.MarshalJSON())))

	// c32 has only_source=true so it does not appear as a target.
	// capacity_c120 uses "piece" weight but its resource unit is also "piece" (resInfoLikeThings),
	// so it's a pure piece-to-piece conversion which only works between same-unit resources;
	// however c48 has GiB weight with piece unit, so no match.
	// capacity_fits (weight=1 piece, unit=36 GiB): 48 GiB / 36 GiB = 4/3 → from=3, to=4
	// capacity_does_not_fit (weight=1 piece, unit=80 GiB): 48 GiB / 80 GiB = 3/5 → from=5, to=3
	resp1 := []oldassert.JSONObject{
		{
			"from":            2,
			"to":              1,
			"target_service":  "third",
			"target_resource": "capacity_c96",
		},
		{
			"from":            5, // 48 GiB / 80 GiB = 3/5 → reduced to 5:3
			"to":              3,
			"target_service":  "third",
			"target_resource": "capacity_does_not_fit",
		},
		{
			"from":            3, // 48 GiB / 36 GiB = 4/3 → reduced to 3:4
			"to":              4,
			"target_service":  "third",
			"target_resource": "capacity_fits",
		},
	}

	resp2 := []oldassert.JSONObject{}

	resp3 := []oldassert.JSONObject{
		{
			"from":            2,
			"to":              3,
			"target_service":  "fourth",
			"target_resource": "capacity_b",
		},
	}

	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/commitment-conversion/third/capacity_c48",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"conversions": resp1},
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/commitment-conversion/third/capacity2_c144",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"conversions": resp2},
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/commitment-conversion/fourth/capacity_a",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONObject{"conversions": resp3},
	}.Check(t, s.Handler)
}

func Test_ConvertCommitments(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testConvertCommitmentsJSON.MarshalJSON())))

	req := func(targetService, targetResource string, sourceAmount, TargetAmount uint64) oldassert.JSONObject {
		return oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"target_service":  targetService,
				"target_resource": targetResource,
				"source_amount":   sourceAmount,
				"target_amount":   TargetAmount,
			},
		}
	}

	resp := func(id, amount uint64, targetService, targetResource string) oldassert.JSONObject {
		return oldassert.JSONObject{
			"id":                id,
			"uuid":              test.GenerateDummyCommitmentUUID(id),
			"service_type":      targetService,
			"resource_name":     targetResource,
			"availability_zone": "az-one",
			"amount":            amount,
			"unit":              "B",
			"duration":          "1 hour",
			"created_at":        s.Clock.Now().Unix(),
			"creator_uuid":      "uuid-for-alice",
			"creator_name":      "alice@Default",
			"can_be_deleted":    true,
			"confirmed_at":      s.Clock.Now().Unix(),
			"expires_at":        s.Clock.Now().Add(1 * time.Hour).Unix(),
			"status":            "confirmed",
		}
	}
	respWithConfirmBy := func(id, amount uint64, targetService, targetResource string) oldassert.JSONObject {
		return oldassert.JSONObject{
			"id":                id,
			"uuid":              test.GenerateDummyCommitmentUUID(id),
			"service_type":      targetService,
			"resource_name":     targetResource,
			"availability_zone": "az-one",
			"amount":            amount,
			"unit":              "B",
			"duration":          "1 hour",
			"created_at":        s.Clock.Now().Unix(),
			"creator_uuid":      "uuid-for-alice",
			"creator_name":      "alice@Default",
			"can_be_deleted":    true,
			"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
			"expires_at":        s.Clock.Now().Add(14*day + 1*time.Hour).Unix(),
			"status":            "planned",
		}
	}

	// conversion rate is (capacity_b: 3 to capacity_a: 2)
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "fourth",
				"resource_name":     "capacity_b",
				"availability_zone": "az-one",
				"amount":            21,
				"duration":          "1 hour",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// Converted commitment does not fit into the capacity (amount: 12, capacity: 10)

	capacityBCommitmentChangeset := liquid.ResourceCommitmentChangeset{
		TotalConfirmedBefore: 21,
		Commitments: []liquid.Commitment{
			{
				UUID:      "00000000-0000-0000-0000-000000000001",
				OldStatus: Some(liquid.CommitmentStatusConfirmed),
				NewStatus: Some(liquid.CommitmentStatusSuperseded),
				Amount:    21,
				ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
			},
		},
	}
	capacityACommitmentChangeset := liquid.ResourceCommitmentChangeset{
		TotalConfirmedAfter: 14,
		Commitments: []liquid.Commitment{
			{
				UUID:      "00000000-0000-0000-0000-000000000002",
				NewStatus: Some(liquid.CommitmentStatusConfirmed),
				Amount:    14,
				ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
			},
		},
	}
	commitmentChangeRequest := liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity_b": capacityBCommitmentChangeset,
					"capacity_a": capacityACommitmentChangeset,
				},
			},
		},
	}
	dbResult := must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "fourth", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, false)
	s.LiquidClients["fourth"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{RejectionReason: "liquid says: not enough capacity!"})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/convert",
		Body:         req("fourth", "capacity_a", 21, 14),
		ExpectBody:   oldassert.StringData("liquid says: not enough capacity!\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["fourth"].LastCommitmentChangeRequest, commitmentChangeRequest)
	*s.CurrentProjectCommitmentID-- // request was unsuccessful

	// Conversion with remainder should be rejected.
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/convert",
		Body:         req("fourth", "capacity_a", 10, 6),
		ExpectBody:   oldassert.StringData("amount: 10 does not fit into conversion rate of: 3\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Conversion without remainder
	capacityBCommitmentChangeset.TotalConfirmedBefore = 21
	capacityBCommitmentChangeset.TotalConfirmedAfter = 18
	capacityBCommitmentChangeset.Commitments = append(capacityBCommitmentChangeset.Commitments, liquid.Commitment{
		UUID:      "00000000-0000-0000-0000-000000000002",
		NewStatus: Some(liquid.CommitmentStatusConfirmed),
		Amount:    18,
		ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
	})
	capacityACommitmentChangeset.TotalConfirmedAfter = 2
	capacityACommitmentChangeset.Commitments[0].Amount = 2
	capacityACommitmentChangeset.Commitments[0].UUID = test.GenerateDummyCommitmentUUID(3)
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity_b"] = capacityBCommitmentChangeset
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity_a"] = capacityACommitmentChangeset
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "fourth", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)
	s.LiquidClients["fourth"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{})

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/convert",
		Body:         req("fourth", "capacity_a", 3, 2),
		ExpectBody:   oldassert.JSONObject{"commitment": resp(3, 2, "fourth", "capacity_a")},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["fourth"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// original
	commitmentToCheck := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 1`))(t)
	assert.Equal(t, commitmentToCheck.Status, liquid.CommitmentStatusSuperseded)
	// remainder
	commitmentToCheck = must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 2`))(t)
	assert.Equal(t, commitmentToCheck.Amount, 18)

	// Reject conversion attempt to a different project.
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-dresden/commitments/2/convert",
		Body:         req("fourth", "capacity_a", 6, 4),
		ExpectBody:   oldassert.StringData("no such commitment\n"),
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)

	// Reject conversion at the same project to the same resource.
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/convert",
		Body:         req("fourth", "capacity_b", 6, 6),
		ExpectBody:   oldassert.StringData("conversion attempt to the same resource.\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Mismatching target amount
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/convert",
		Body:         req("fourth", "capacity_a", 6, 3),
		ExpectBody:   oldassert.StringData("conversion mismatch. provided: 3, calculated: 4\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Reject an amount that doesn't fit into the conversion rate (remainder > 0).
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/convert",
		Body:         req("fourth", "capacity_a", 1, 3),
		ExpectBody:   oldassert.StringData("amount: 1 does not fit into conversion rate of: 3\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Check conversion to a different identifier which should be rejected
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/convert",
		Body:         req("third", "capacity2_c144", 1, 3),
		ExpectBody:   oldassert.StringData("commitment is not convertible into resource third/capacity2_c144\n"),
		ExpectStatus: http.StatusUnprocessableEntity,
	}.Check(t, s.Handler)

	// test commitment conversion with confirmBy field (unconfirmed commitment)
	capacityACommitmentChangeset.TotalConfirmedBefore = 2
	capacityACommitmentChangeset.TotalConfirmedAfter = 2
	capacityACommitmentChangeset.Commitments[0] = liquid.Commitment{
		UUID:      "00000000-0000-0000-0000-000000000005",
		NewStatus: Some(liquid.CommitmentStatusPlanned),
		Amount:    2,
		ExpiresAt: s.Clock.Now().Add(14 * day).Add(1 * time.Hour),
		ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
	}
	capacityBCommitmentChangeset.TotalConfirmedBefore = 18
	capacityBCommitmentChangeset.Commitments = []liquid.Commitment{
		{
			UUID:      "00000000-0000-0000-0000-000000000004",
			OldStatus: Some(liquid.CommitmentStatusPlanned),
			NewStatus: Some(liquid.CommitmentStatusSuperseded),
			Amount:    3,
			ExpiresAt: s.Clock.Now().Add(14 * day).Add(1 * time.Hour),
			ConfirmBy: Some(s.Clock.Now().Add(14 * day)),
		},
	}
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity_a"] = capacityACommitmentChangeset
	commitmentChangeRequest.ByProject["uuid-for-berlin"].ByResource["capacity_b"] = capacityBCommitmentChangeset
	dbResult = must.ReturnT(datamodel.CanAcceptCommitmentChangeRequest(s.Ctx, commitmentChangeRequest, s.Cluster.SIC.GetSnapshot(), "fourth", s.Cluster, s.DB))(t)
	assert.Equal(t, dbResult, true)

	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "fourth",
				"resource_name":     "capacity_b",
				"availability_zone": "az-one",
				"amount":            3,
				"duration":          "1 hour",
				"confirm_by":        s.Clock.Now().Add(14 * day).Unix(),
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/4/convert",
		Body:         req("fourth", "capacity_a", 3, 2),
		ExpectBody:   oldassert.JSONObject{"commitment": respWithConfirmBy(5, 2, "fourth", "capacity_a")},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["fourth"].LastCommitmentChangeRequest, commitmentChangeRequest)

	// test conversion from capacity_c48 (piece, weight=48 GiB) to capacity_fits (36 GiB, weight=1 piece)
	// conversion rate: from=3, to=4  (3 piece × 48 GiB = 144 GiB = 4 × 36 GiB)
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "third",
				"resource_name":     "capacity_c48",
				"availability_zone": "any",
				"amount":            10,
				"duration":          "1 hour",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/6/convert",
		Body:         req("third", "capacity_fits", 3, 4),
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)

	// check remaining amount and new commitment
	commitmentToCheck = must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 7`))(t)
	assert.Equal(t, commitmentToCheck.Amount, uint64(7)) // 10 - 3 = 7 remainder
	convertedCommitment := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 8`))(t)
	assert.Equal(t, convertedCommitment.Amount, uint64(4)) // 3 * 4 / 3 = 4

	// test conversion from capacity_c48 to capacity_does_not_fit with rounding (80 GiB, weight=1 piece, allow_rounding=true)
	// conversion rate: from=5, to=3  (5 piece × 48 GiB = 240 GiB = 3 × 80 GiB)
	// with sourceAmount=3: (3 * 3) / 5 = 9 / 5 = 1 (rounded down from 1.8)
	// lost value: 3 × 48 GiB - 1 × 80 GiB = 144 - 80 = 64 GiB > 48 GiB (more than 1 source unit!)
	// no leftover commitment is created for the rounded-down amount
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/7/convert",
		Body:         req("third", "capacity_does_not_fit", 3, 1),
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)

	convertedCommitment = must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 10`))(t)
	assert.Equal(t, convertedCommitment.Amount, uint64(1))
	_, err := db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 11`)
	assert.ErrEqual(t, err, sql.ErrNoRows)

	// test that non-fitting conversions are rejected when target has allow_rounding=false
	// We convert capacity_does_not_fit → capacity_fits (target has allow_rounding=false)
	// rate = from=9, to=20 (80 GiB source / gcd(36,80)=4 : 36 GiB target / gcd(36,80)=4 → 20:9)
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "third",
				"resource_name":     "capacity_does_not_fit",
				"availability_zone": "any",
				"amount":            10,
				"duration":          "1 hour",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	// commitment 11 = capacity_does_not_fit, amount 10
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/11/convert",
		Body:         req("third", "capacity_fits", 3, 3),
		ExpectBody:   oldassert.StringData("amount: 3 does not fit into conversion rate of: 9\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// test that rounding to 0 is rejected even with allow_rounding=true
	// capacity_fits → capacity_does_not_fit: rate = from=20, to=9, allow_rounding=true on target
	// sourceAmount=1: (1 * 9) / 20 = 0 → rejected
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "third",
				"resource_name":     "capacity_fits",
				"availability_zone": "any",
				"amount":            10,
				"duration":          "1 hour",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	// commitment 12 = capacity_fits, amount 10
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/12/convert",
		Body:         req("third", "capacity_does_not_fit", 1, 0),
		ExpectBody:   oldassert.StringData("converted amount would be zero\n"),
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
}

func Test_UpdateCommitmentDuration(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	// Positive: confirmed commitment
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "second",
				"resource_name":     "capacity",
				"availability_zone": "az-one",
				"amount":            10,
				"duration":          "2 hours",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// Fast forward by 1 hour. Creation_time = 0; Now = 1; (Expire = Creation_time + 2 hours)
	s.Clock.StepBy(1 * time.Hour)

	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/update-duration",
		Body:   oldassert.JSONObject{"duration": "3 hours"},
		ExpectBody: oldassert.JSONObject{"commitment": oldassert.JSONObject{
			"id":                1,
			"uuid":              "00000000-0000-0000-0000-000000000001",
			"service_type":      "second",
			"resource_name":     "capacity",
			"availability_zone": "az-one",
			"amount":            10,
			"unit":              "B",
			"duration":          "3 hours",
			"created_at":        s.Clock.Now().Add(-1 * time.Hour).Unix(),
			"creator_uuid":      "uuid-for-alice",
			"creator_name":      "alice@Default",
			"can_be_deleted":    true,
			"confirmed_at":      s.Clock.Now().Add(-1 * time.Hour).Unix(),
			"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
			"status":            "confirmed",
		}},
		ExpectStatus: http.StatusOK,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  10,
						Commitments: []liquid.Commitment{
							{
								UUID:         "00000000-0000-0000-0000-000000000001",
								OldStatus:    Some(liquid.CommitmentStatusConfirmed),
								NewStatus:    Some(liquid.CommitmentStatusConfirmed),
								Amount:       10,
								ExpiresAt:    s.Clock.Now().Add(2 * time.Hour),
								OldExpiresAt: Some(s.Clock.Now().Add(1 * time.Hour)),
							},
						},
					},
				},
			},
		},
	})

	// Positive: Pending commitment
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "second",
				"resource_name":     "capacity",
				"availability_zone": "az-one",
				"amount":            10,
				"confirm_by":        s.Clock.Now().Add(1 * day).Unix(),
				"duration":          "1 hours",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/update-duration",
		Body:   oldassert.JSONObject{"duration": "3 hours"},
		ExpectBody: oldassert.JSONObject{"commitment": oldassert.JSONObject{
			"id":                2,
			"uuid":              "00000000-0000-0000-0000-000000000002",
			"service_type":      "second",
			"resource_name":     "capacity",
			"availability_zone": "az-one",
			"amount":            10,
			"unit":              "B",
			"duration":          "3 hours",
			"created_at":        s.Clock.Now().Unix(),
			"creator_uuid":      "uuid-for-alice",
			"creator_name":      "alice@Default",
			"can_be_deleted":    true,
			"confirm_by":        s.Clock.Now().Add(1 * day).Unix(),
			"expires_at":        s.Clock.Now().Add(3*time.Hour + 1*day).Unix(),
			"status":            "planned",
		}},
		ExpectStatus: http.StatusOK,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 10,
						TotalConfirmedAfter:  10,
						Commitments: []liquid.Commitment{
							{
								UUID:         "00000000-0000-0000-0000-000000000002",
								OldStatus:    Some(liquid.CommitmentStatusPlanned),
								NewStatus:    Some(liquid.CommitmentStatusPlanned),
								Amount:       10,
								ExpiresAt:    s.Clock.Now().Add(3*time.Hour + 1*day),
								OldExpiresAt: Some(s.Clock.Now().Add(1*time.Hour + 1*day)),
								ConfirmBy:    Some(s.Clock.Now().Add(1 * day)),
							},
						},
					},
				},
			},
		},
	})

	// check that rejections from the liquid are honored
	s.LiquidClients["second"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{RejectionReason: "not enough committable capacity on the receiving side"})
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/update-duration",
		Body:         oldassert.JSONObject{"duration": "3 hours"},
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
	s.LiquidClients["second"].CommitmentChangeResponse.Set(liquid.CommitmentChangeResponse{})

	// Negative: Provided duration is invalid
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/update-duration",
		Body:         oldassert.JSONObject{"duration": "99 hours"},
		ExpectBody:   oldassert.StringData("provided duration: 99 hours does not match the config [1 hour 2 hours 3 hours]\n"),
		ExpectStatus: http.StatusUnprocessableEntity,
	}.Check(t, s.Handler)

	// Negative: Provided duration < Commitment Duration
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/update-duration",
		Body:         oldassert.JSONObject{"duration": "1 hour"},
		ExpectBody:   oldassert.StringData("duration change from 3 hours to 1 hour forbidden\n"),
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)

	// Negative: Expired commitment.
	s.Clock.StepBy(-1 * time.Hour)
	oldassert.HTTPRequest{
		Method: http.MethodPost,
		Path:   "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body: oldassert.JSONObject{
			"commitment": oldassert.JSONObject{
				"service_type":      "second",
				"resource_name":     "capacity",
				"availability_zone": "az-one",
				"amount":            10,
				"duration":          "1 hours",
			},
		},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	s.Clock.StepBy(1 * time.Hour)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/3/update-duration",
		Body:         oldassert.JSONObject{"duration": "2 hours"},
		ExpectBody:   oldassert.StringData("unable to process expired commitment\n"),
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)

	// Negative: Superseded commitment
	s.Clock.StepBy(-1 * time.Hour)
	s.MustDBExec("UPDATE project_commitments SET status = $1 WHERE id = 3", liquid.CommitmentStatusSuperseded)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/3/update-duration",
		Body:         oldassert.JSONObject{"duration": "2 hours"},
		ExpectBody:   oldassert.StringData("unable to operate on commitment with a status of superseded\n"),
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
}

func Test_MergeCommitments(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	// Create two confirmed commitments on the same resource
	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            10,
		"duration":          "1 hour",
	}
	req2 := oldassert.JSONObject{
		"id":                2,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            5,
		"duration":          "2 hours",
	}
	// Create confirmed commitment in different AZ
	req3 := oldassert.JSONObject{
		"id":                3,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            1,
		"duration":          "2 hours",
	}
	// Create confirmed commitment on different resource
	req4 := oldassert.JSONObject{
		"id":                4,
		"service_type":      "second",
		"resource_name":     "other",
		"availability_zone": "az-one",
		"amount":            1,
		"duration":          "2 hours",
	}
	resp3 := oldassert.JSONObject{
		"id":                3,
		"uuid":              test.GenerateDummyCommitmentUUID(3),
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            1,
		"unit":              "B",
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirmed_at":      0,
		"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"status":            "confirmed",
	}
	resp4 := oldassert.JSONObject{
		"id":                4,
		"uuid":              "00000000-0000-0000-0000-000000000004",
		"service_type":      "second",
		"resource_name":     "other",
		"availability_zone": "az-one",
		"amount":            1,
		"unit":              "B",
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirmed_at":      0,
		"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"status":            "confirmed",
	}
	// Merged commitment
	resp5 := oldassert.JSONObject{
		"id":                5,
		"uuid":              "00000000-0000-0000-0000-000000000005",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            15,
		"unit":              "B",
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirmed_at":      0,
		"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"status":            "confirmed",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req2},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req3},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req4},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	// No authentication
	// Missing edit permissions
	s.TokenValidator.Enforcer.AllowEdit = false
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowEdit = true

	// Unknown domain, project and commitment
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/unknown/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/unknown/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2000}},
		ExpectStatus: http.StatusNotFound,
	}.Check(t, s.Handler)

	// Check that there are at least 2 commits to merge
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1}},
		ExpectStatus: http.StatusBadRequest,
	}.Check(t, s.Handler)

	// Do not merge commitments in different AZs
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 3}},
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
	// Do not merge commitments on different resources
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 4}},
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Do not merge commitments in transfer
	s.MustDBExec("UPDATE project_commitments SET transfer_status = $1, transfer_started_at = $2 WHERE id = 2", limesresources.CommitmentTransferStatusPublic, s.Clock.Now())
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
		ExpectStatus: http.StatusUnprocessableEntity,
	}.Check(t, s.Handler)
	s.MustDBExec("UPDATE project_commitments SET transfer_status = $1, transfer_started_at = NULL WHERE id = 2", limesresources.CommitmentTransferStatusNone)

	// Do not merge commitments with statuses other than "active"
	unmergeableStatuses := []liquid.CommitmentStatus{liquid.CommitmentStatusPlanned, liquid.CommitmentStatusPending, liquid.CommitmentStatusSuperseded, liquid.CommitmentStatusExpired, util.CommitmentStatusDeleted}
	for _, status := range unmergeableStatuses {
		s.MustDBExec("UPDATE project_commitments SET status = $1 WHERE id = 2", status)
		oldassert.HTTPRequest{
			Method:       http.MethodPost,
			Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
			Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
			ExpectStatus: http.StatusConflict,
		}.Check(t, s.Handler)
	}
	s.MustDBExec("UPDATE project_commitments SET status = $1 WHERE id = 2", liquid.CommitmentStatusConfirmed)

	// Happy path
	// New merged commitment should be returned with latest expiration date of all commitments
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/merge",
		Body:         oldassert.JSONObject{"commitment_ids": []int{1, 2}},
		ExpectBody:   oldassert.JSONObject{"commitment": resp5},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 15,
						TotalConfirmedAfter:  15,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000005",
								NewStatus: Some(liquid.CommitmentStatusConfirmed),
								Amount:    15,
								ExpiresAt: s.Clock.Now().Add(2 * time.Hour),
							},
							{
								UUID:      "00000000-0000-0000-0000-000000000001",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusSuperseded),
								Amount:    10,
								ExpiresAt: s.Clock.Now().Add(1 * time.Hour),
							},
							{
								UUID:      "00000000-0000-0000-0000-000000000002",
								OldStatus: Some(liquid.CommitmentStatusConfirmed),
								NewStatus: Some(liquid.CommitmentStatusSuperseded),
								Amount:    5,
								ExpiresAt: s.Clock.Now().Add(2 * time.Hour),
							},
						},
					},
				},
			},
		},
	})

	// Check that commitments not involved in the merge remained the same
	// Check that new merged commitment is present and that superseded commitments are not reported anymore
	oldassert.HTTPRequest{
		Method:       http.MethodGet,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments",
		ExpectBody:   oldassert.JSONObject{"commitments": []oldassert.JSONObject{resp3, resp4, resp5}},
		ExpectStatus: http.StatusOK,
	}.Check(t, s.Handler)
	// Validate that commitments that were merged are now superseded and have the correct context
	supersededCommitment := must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 1`))(t)
	assert.Equal(t, supersededCommitment.Status, liquid.CommitmentStatusSuperseded)
	expectedContext := db.CommitmentWorkflowContext{
		Reason:                 db.CommitmentReasonMerge,
		RelatedCommitmentIDs:   []db.ProjectCommitmentID{5},
		RelatedCommitmentUUIDs: []liquid.CommitmentUUID{"00000000-0000-0000-0000-000000000005"},
	}
	var supersedeContext db.CommitmentWorkflowContext
	must.SucceedT(t, json.Unmarshal(supersededCommitment.SupersedeContextJSON.UnwrapOr(nil), &supersedeContext))
	assert.Equal(t, supersedeContext, expectedContext)
	supersededCommitment = must.ReturnT(db.ProjectCommitmentStore.SelectOneWhere(s.Ctx, s.DB, `id = 2`))(t)
	assert.Equal(t, supersededCommitment.Status, liquid.CommitmentStatusSuperseded)
	must.SucceedT(t, json.Unmarshal(supersededCommitment.SupersedeContextJSON.UnwrapOr(nil), &supersedeContext))
	assert.Equal(t, supersedeContext, expectedContext)
}

func Test_RenewCommitments(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))

	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            2,
		"duration":          "1 hour",
	}
	req2 := oldassert.JSONObject{
		"id":                2,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            1,
		"duration":          "2 hours",
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req2},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	resp1 := oldassert.JSONObject{
		"id":                3,
		"uuid":              "00000000-0000-0000-0000-000000000003",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            2,
		"unit":              "B",
		"duration":          "1 hour",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirm_by":        s.Clock.Now().Add(1 * time.Hour).Unix(),
		"expires_at":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"status":            "planned",
	}
	resp2 := oldassert.JSONObject{
		"id":                4,
		"uuid":              "00000000-0000-0000-0000-000000000004",
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            1,
		"unit":              "B",
		"duration":          "2 hours",
		"created_at":        s.Clock.Now().Unix(),
		"creator_uuid":      "uuid-for-alice",
		"creator_name":      "alice@Default",
		"can_be_deleted":    true,
		"confirm_by":        s.Clock.Now().Add(2 * time.Hour).Unix(),
		"expires_at":        s.Clock.Now().Add(4 * time.Hour).Unix(),
		"status":            "planned",
	}

	// Renew applicable commitments successfully
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/renew",
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-one",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 2,
						TotalConfirmedAfter:  2,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000003",
								NewStatus: Some(liquid.CommitmentStatusPlanned),
								Amount:    2,
								ExpiresAt: s.Clock.Now().Add(2 * time.Hour),
								ConfirmBy: Some(s.Clock.Now().Add(1 * time.Hour)),
							},
						},
					},
				},
			},
		},
	})
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/2/renew",
		ExpectBody:   oldassert.JSONObject{"commitment": resp2},
		ExpectStatus: http.StatusAccepted,
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{
		AZ:          "az-two",
		InfoVersion: 1,
		ByProject: map[liquid.ProjectUUID]liquid.ProjectCommitmentChangeset{
			"uuid-for-berlin": {
				ByResource: map[liquid.ResourceName]liquid.ResourceCommitmentChangeset{
					"capacity": {
						TotalConfirmedBefore: 1,
						TotalConfirmedAfter:  1,
						Commitments: []liquid.Commitment{
							{
								UUID:      "00000000-0000-0000-0000-000000000004",
								NewStatus: Some(liquid.CommitmentStatusPlanned),
								Amount:    1,
								ExpiresAt: s.Clock.Now().Add(4 * time.Hour),
								ConfirmBy: Some(s.Clock.Now().Add(2 * time.Hour)),
							},
						},
					},
				},
			},
		},
	})

	// Ensure that already renewed commitments can't be renewed again
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/1/renew",
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Do not allow to renew already expired commitments (that are not tagged as ones yet)
	req3 := oldassert.JSONObject{
		"id":                5,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-one",
		"amount":            1,
		"duration":          "1 hour",
	}
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req3},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)

	s.Clock.StepBy(2 * time.Hour)

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/5/renew",
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	s.Clock.StepBy(-2 * time.Hour)
	// Do not allow to renew explicit expired commitments
	s.MustDBExec("UPDATE project_commitments SET status = $1 WHERE id = 5", liquid.CommitmentStatusExpired)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/5/renew",
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)

	// Reject requests that try to renew commitments too early (more than 3 month before expiring date)
	s.MustDBExec("UPDATE project_commitments SET duration = $1, expires_at = $2, status = $3 WHERE id = 5",
		"4 months", s.Clock.Now().Add(4*30*24*time.Hour), liquid.CommitmentStatusConfirmed,
	)
	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/5/renew",
		ExpectStatus: http.StatusConflict,
	}.Check(t, s.Handler)
}

func Test_PublicCommitmentCloudAdminActions(t *testing.T) {
	s := setupCommitmentTest(t, string(must.Return(testCommitmentsJSONWithoutMinConfirmDate.MarshalJSON())))
	var transferToken = test.GenerateDummyTransferToken(1)

	req1 := oldassert.JSONObject{
		"id":                1,
		"service_type":      "second",
		"resource_name":     "capacity",
		"availability_zone": "az-two",
		"amount":            10,
		"duration":          "1 hour",
		"transfer_status":   "",
		"transfer_token":    "",
	}

	resp1 := oldassert.JSONObject{
		"id":                  1,
		"uuid":                "00000000-0000-0000-0000-000000000001",
		"service_type":        "second",
		"resource_name":       "capacity",
		"availability_zone":   "az-two",
		"amount":              10,
		"unit":                "B",
		"duration":            "1 hour",
		"created_at":          s.Clock.Now().Unix(),
		"creator_uuid":        "uuid-for-alice",
		"creator_name":        "alice@Default",
		"can_be_deleted":      true,
		"confirmed_at":        0,
		"expires_at":          3600,
		"transfer_status":     "unlisted",
		"transfer_token":      transferToken,
		"transfer_started_at": s.Clock.Now().Unix(),
		"status":              "confirmed",
	}

	oldassert.HTTPRequest{
		Method:       http.MethodPost,
		Path:         "/v1/domains/uuid-for-germany/projects/uuid-for-berlin/commitments/new",
		Body:         oldassert.JSONObject{"commitment": req1},
		ExpectStatus: http.StatusCreated,
	}.Check(t, s.Handler)
	s.LiquidClients["second"].LastCommitmentChangeRequest = liquid.CommitmentChangeRequest{}

	// Happy path
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/commitments/1/start-transfer",
		ExpectStatus: http.StatusAccepted,
		ExpectBody:   oldassert.JSONObject{"commitment": resp1},
		Body:         oldassert.JSONObject{"commitment": oldassert.JSONObject{"amount": 10, "transfer_status": "unlisted"}},
	}.Check(t, s.Handler)
	assert.Equal(t, s.LiquidClients["second"].LastCommitmentChangeRequest, liquid.CommitmentChangeRequest{})

	// Access forbidden
	s.TokenValidator.Enforcer.AllowEdit = false
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/commitments/1/start-transfer",
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowEdit = true

	// Commitment does not exist
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/commitments/99/start-transfer",
		ExpectBody:   oldassert.StringData("unable to resolve the requested commitment\n"),
		ExpectStatus: http.StatusBadRequest,
	}.Check(t, s.Handler)

	// Delete a non existing commitment
	oldassert.HTTPRequest{
		Method:       "DELETE",
		Path:         "/v1/commitments/99",
		ExpectBody:   oldassert.StringData("unable to resolve the requested commitment\n"),
		ExpectStatus: http.StatusBadRequest,
	}.Check(t, s.Handler)

	// access forbidden
	s.TokenValidator.Enforcer.AllowEdit = false
	oldassert.HTTPRequest{
		Method:       "POST",
		Path:         "/v1/commitments/1/start-transfer",
		ExpectStatus: http.StatusForbidden,
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowEdit = true

	// Successfully delete the commitment
	oldassert.HTTPRequest{
		Method:       "DELETE",
		Path:         "/v1/commitments/1",
		ExpectBody:   oldassert.StringData(""),
		ExpectStatus: http.StatusNoContent,
	}.Check(t, s.Handler)
}
