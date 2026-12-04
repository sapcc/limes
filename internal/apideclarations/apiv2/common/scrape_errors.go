// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package common

import (
	"github.com/sapcc/go-api-declarations/limes"
)

// ScrapeErrorsResponse is the response type for GET /v2/scrape-errors.
type ScrapeErrorsResponse struct {
	ScrapeErrors []ScrapeError `json:"scrape_errors"`
}

// ScrapeError represents a single scrape error entry.
type ScrapeError struct {
	Project          ProjectMetadata   `json:"project"`
	AffectedProjects int               `json:"affected_projects,omitempty"`
	ServiceType      limes.ServiceType `json:"service_type"`
	CheckedAt        *int64            `json:"checked_at"`
	Message          string            `json:"message"`
}
