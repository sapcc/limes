// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_test

import (
	"net/http"
	"testing"

	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/test/oldassert"
)

func Test_NameMapping(t *testing.T) {
	s := setupTest(t)

	// check resource name mapping without renames
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/v1/name-mapping",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONFixtureFile("fixtures/resource-name-mapping.json"),
	}.Check(t, s.Handler)

	// check rate name mapping without renames
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/rates/v1/name-mapping",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONFixtureFile("fixtures/rate-name-mapping.json"),
	}.Check(t, s.Handler)

	// check resource name mapping with renames (including cross-service)
	s.Cluster.Config.ResourceBehaviors = []core.ResourceBehavior{{
		FullResourceNameRx: "shared/things",
		IdentityInV1API:    core.ResourceRef{ServiceType: "object-store", Name: "items"},
	}}
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/v1/name-mapping",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONFixtureFile("fixtures/resource-name-mapping-renamed.json"),
	}.Check(t, s.Handler)
	s.Cluster.Config.ResourceBehaviors = nil

	// check rate name mapping with renames (including cross-service)
	s.Cluster.Config.RateBehaviors = []core.RateBehavior{{
		FullRateNameRx:  "unshared/instances:create",
		IdentityInV1API: core.RateRef{ServiceType: "compute", Name: "server:create"},
	}}
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/rates/v1/name-mapping",
		ExpectStatus: http.StatusOK,
		ExpectBody:   oldassert.JSONFixtureFile("fixtures/rate-name-mapping-renamed.json"),
	}.Check(t, s.Handler)
	s.Cluster.Config.RateBehaviors = nil

	// check authorization: cluster scope is required
	s.TokenValidator.Enforcer.AllowCluster = false
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/v1/name-mapping",
		ExpectStatus: http.StatusForbidden,
		ExpectBody:   oldassert.StringData("Forbidden\n"),
	}.Check(t, s.Handler)
	oldassert.HTTPRequest{
		Method:       "GET",
		Path:         "/rates/v1/name-mapping",
		ExpectStatus: http.StatusForbidden,
		ExpectBody:   oldassert.StringData("Forbidden\n"),
	}.Check(t, s.Handler)
	s.TokenValidator.Enforcer.AllowCluster = true
}
