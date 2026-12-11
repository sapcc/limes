// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api_v2_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sapcc/go-bits/httptest"

	"github.com/sapcc/limes/internal/api/api_v2"
	"github.com/sapcc/limes/internal/test"
)

func TestRequestBodyParsing(t *testing.T) {
	// the actual test setup is kind of irrelevant; we just do a minimal setup based
	// on the commitment-create tests since we are using that endpoint for this test
	ctx := t.Context()
	s := test.NewSetup(t,
		test.WithConfig(commitmentCreateConfigJSON),
		test.WithPersistedServiceInfo("first", test.DefaultLiquidServiceInfo("First")),
		test.WithInitialDiscovery,
		test.WithEmptyResourceRecordsAsNeeded,
	)

	// overlong request body
	s.Handler.RespondTo(ctx, "POST /v2/resources/commitments/new",
		httptest.WithHeader("Content-Type", "application/json"),
		httptest.WithBody(strings.NewReader(
			fmt.Sprintf(`{"service_type":"%s"}`, strings.Repeat("a", 10000)),
		)),
	).ExpectText(t, http.StatusRequestEntityTooLarge, "request body too large\n")

	// request body that is not a JSON payload
	s.Handler.RespondTo(ctx, "POST /v2/resources/commitments/new",
		httptest.WithHeader("Content-Type", "application/json"),
		httptest.WithBody(strings.NewReader("I need more quota kthxbye")),
	).ExpectText(t, http.StatusBadRequest, "request body is not valid JSON: jsontext: invalid character 'I' at start of value\n")

	// multiple JSON payloads in request body
	s.Handler.RespondTo(ctx, "POST /v2/resources/commitments/new",
		httptest.WithHeader("Content-Type", "application/json"),
		httptest.WithBody(strings.NewReader(`{"service":"first"}{"resource":"second"}`)),
	).ExpectText(t, http.StatusBadRequest, "request body is not valid JSON: jsontext: invalid character '{' after top-level value after offset 19\n")
}

func TestDomainNameSeparation(t *testing.T) {
	ctx := t.Context()
	s := test.NewSetup(t,
		test.WithConfig(commitmentCreateConfigJSON),
		test.WithAPIDomainNames(api_v2.DomainNames{
			// This test simulates both a public endpoint that differs by API
			// version, and an internal endpoint that is always the same
			// (e.g. derived from a Kubernetes service name).
			V1: []string{"limes.example.com", "limes-api.limes.svc.example.com"},
			V2: []string{"limitas.example.com", "limes-api.limes.svc.example.com"},
		}),
		test.WithPersistedServiceInfo("first", test.DefaultLiquidServiceInfo("First")),
		test.WithInitialDiscovery,
		test.WithEmptyResourceRecordsAsNeeded,
	)

	for _, format := range []string{"http://%s", "http://%s:8080", "https://%s", "https://%s:4443"} {
		t.Run("format="+format, func(t *testing.T) {
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/v2/resources/info`, fmt.Sprintf(format, "limes.example.com"))).
				ExpectText(t, http.StatusBadRequest, "endpoint /v2/resources/info cannot be accessed on limes.example.com\n")
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/v2/resources/info`, fmt.Sprintf(format, "limitas.example.com"))).
				ExpectStatus(t, http.StatusOK)
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/v2/resources/info`, fmt.Sprintf(format, "limes-api.limes.svc.example.com"))).
				ExpectStatus(t, http.StatusOK)

			// version discovery on GET / must work for both V1 and V2 domain names
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/`, fmt.Sprintf(format, "limes.example.com"))).
				ExpectStatus(t, http.StatusSeeOther)
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/`, fmt.Sprintf(format, "limitas.example.com"))).
				ExpectStatus(t, http.StatusSeeOther)
			s.Handler.RespondTo(ctx, fmt.Sprintf(`GET %s/`, fmt.Sprintf(format, "limes-api.limes.svc.example.com"))).
				ExpectStatus(t, http.StatusSeeOther)
		})
	}
}
