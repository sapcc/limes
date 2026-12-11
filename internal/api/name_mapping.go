// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/sapcc/go-bits/httpapi"
	"github.com/sapcc/go-bits/respondwith"

	"github.com/sapcc/limes/internal/core"
)

// GetResourceNameMapping handles GET /v1/name-mapping.
func (p *v1Provider) GetResourceNameMapping(w http.ResponseWriter, r *http.Request) {
	httpapi.IdentifyEndpoint(r, "/v1/name-mapping")
	token := p.CheckToken(r)
	if !token.Require(w, "cluster:show_basic") {
		return
	}

	sis := p.Cluster.SIC.GetSnapshot()
	nm := core.BuildResourceNameMapping(p.Cluster, sis)
	respondwith.JSON(w, http.StatusOK, map[string]any{"resources": nm.Entries()})
}

// GetRateNameMapping handles GET /rates/v1/name-mapping.
func (p *v1Provider) GetRateNameMapping(w http.ResponseWriter, r *http.Request) {
	httpapi.IdentifyEndpoint(r, "/rates/v1/name-mapping")
	token := p.CheckToken(r)
	if !token.Require(w, "cluster:show_basic") {
		return
	}

	sis := p.Cluster.SIC.GetSnapshot()
	nm := core.BuildRateNameMapping(p.Cluster, sis)

	// start with all entries from the core mapping (covers snapshot services)
	seen := make(map[core.RateNameMappingEntry]struct{})
	var entries []core.RateNameMappingEntry
	for _, e := range nm.Entries() {
		seen[e] = struct{}{}
		entries = append(entries, e)
	}

	// supplement with rates from config for services not yet in the snapshot
	// (rate limits may define rates for services that have not reported yet)
	for dbServiceType, l := range p.Cluster.Config.Liquids {
		for _, rateLimit := range l.RateLimits.Global {
			apiIdentity := p.Cluster.BehaviorForRate(dbServiceType, rateLimit.Name).IdentityInV1API
			entry := core.RateNameMappingEntry{
				V1ServiceName: string(apiIdentity.ServiceType),
				V1RateName:    string(apiIdentity.Name),
				V2ServiceName: string(dbServiceType),
				V2RateName:    string(rateLimit.Name),
			}
			if _, ok := seen[entry]; !ok {
				seen[entry] = struct{}{}
				entries = append(entries, entry)
			}
		}
		for _, rateLimit := range l.RateLimits.ProjectDefault {
			apiIdentity := p.Cluster.BehaviorForRate(dbServiceType, rateLimit.Name).IdentityInV1API
			entry := core.RateNameMappingEntry{
				V1ServiceName: string(apiIdentity.ServiceType),
				V1RateName:    string(apiIdentity.Name),
				V2ServiceName: string(dbServiceType),
				V2RateName:    string(rateLimit.Name),
			}
			if _, ok := seen[entry]; !ok {
				seen[entry] = struct{}{}
				entries = append(entries, entry)
			}
		}
	}

	slices.SortFunc(entries, func(a, b core.RateNameMappingEntry) int {
		if c := cmp.Compare(a.V1ServiceName, b.V1ServiceName); c != 0 {
			return c
		}
		return cmp.Compare(a.V1RateName, b.V1RateName)
	})

	respondwith.JSON(w, http.StatusOK, map[string]any{"rates": entries})
}
