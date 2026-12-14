// SPDX-FileCopyrightText: 2017 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package test

import (
	"strings"

	policy "github.com/databus23/goslo.policy"
)

// PolicyEnforcer is a gopherpolicy.Enforcer implementation for API tests.
type PolicyEnforcer struct {
	// flags by scope
	AllowCluster bool
	AllowDomain  bool
	AllowProject bool
	// flags by v1 action
	AllowView         bool
	AllowEdit         bool
	AllowEditMaxQuota bool
	AllowUncommit     bool
	// flags by v2 action
	AllowReportSingle          bool
	AllowReportMultiple        bool
	AllowReportAvailability    bool
	AllowCommitmentCreate      bool
	AllowCommitmentDelete      bool
	AllowCommitmentDeleteAdmin bool
	AllowCommitmentGet         bool
	AllowCommitmentGetPublic   bool
	AllowCommitmentGetUnscoped bool
	AllowCommitmentUpdate      bool
	AllowResourceUpdate        bool
	AllowResourceUpdateAdmin   bool
	AllowRateUpdate            bool
	AllowScrapeErrors          bool
	// flags for v2 project-level ?with= permissions (default: true via fallthrough)
	ForbidWithHistoricalUsage bool
	ForbidWithObsolete        bool
	ForbidWithSubresources    bool
	ForbidWithTiming          bool
	// match by request attribute
	RejectServiceType string
}

// Enforce implements the gopherpolicy.Enforcer interface.
func (e *PolicyEnforcer) Enforce(rule string, ctx policy.Context) bool {
	if e.RejectServiceType != "" && ctx.Request["service_type"] == e.RejectServiceType {
		return false
	}
	fields := strings.Split(rule, ":")
	// for the v2 api we are introducing a new scheme of v2:scope:endpoint
	// so we don't check any action for this case
	if len(fields) == 3 && fields[0] == "v2" {
		return e.allowScope(fields[1]) && e.allowAction(fields[2])
	}
	// v1 API
	if len(fields) != 2 {
		return false
	}
	return e.allowScope(fields[0]) && e.allowAction(fields[1])
}

func (e *PolicyEnforcer) allowScope(scope string) bool {
	switch scope {
	case "project":
		return e.AllowProject
	case "domain":
		return e.AllowDomain
	case "cluster":
		return e.AllowCluster
	default:
		return false
	}
}

func (e *PolicyEnforcer) allowAction(action string) bool {
	switch action {
	case "list", "show":
		return e.AllowView
	case "edit":
		return e.AllowEdit
	case "edit_as_outside_admin":
		return e.AllowEditMaxQuota
	case "uncommit":
		return e.AllowUncommit
	case "report_single":
		return e.AllowReportSingle
	case "report_multiple":
		return e.AllowReportMultiple
	case "report_availability":
		return e.AllowReportAvailability
	case "commitment_create":
		return e.AllowCommitmentCreate
	case "commitment_delete":
		return e.AllowCommitmentDelete
	case "commitment_delete_admin":
		return e.AllowCommitmentDeleteAdmin
	case "commitment_get":
		return e.AllowCommitmentGet
	case "commitment_get_public":
		return e.AllowCommitmentGetPublic
	case "commitment_get_unscoped":
		return e.AllowCommitmentGetUnscoped
	case "commitment_update":
		return e.AllowCommitmentUpdate
	case "resource_update":
		return e.AllowResourceUpdate
	case "resource_update_admin":
		return e.AllowResourceUpdateAdmin
	case "rate_update":
		return e.AllowRateUpdate
	case "with_historical_usage":
		return !e.ForbidWithHistoricalUsage
	case "with_obsolete":
		return !e.ForbidWithObsolete
	case "with_subresources":
		return !e.ForbidWithSubresources
	case "with_timing":
		return !e.ForbidWithTiming
	case "block_commitments":
		return false
	default:
		return true
	}
}
