// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package reports_v2

import (
	"context"
	"sort"
	"time"

	"github.com/sapcc/go-api-declarations/limes"
	"github.com/sapcc/go-bits/sqlext"
	"go.xyrillian.de/gg/oblast"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/apideclarations/apiv2/common"
	"github.com/sapcc/limes/internal/db"
)

// ScrapeErrorsResponse is the response type for GET /v2/admin/scrape-errors.
type ScrapeErrorsResponse struct {
	ScrapeErrors []ScrapeError `json:"scrape_errors"`
}

// ScrapeError represents a single scrape error entry.
type ScrapeError struct {
	Project          common.ProjectMetadata `json:"project"`
	AffectedProjects int                    `json:"affected_projects,omitempty"`
	ServiceType      limes.ServiceType      `json:"service_type"`
	CheckedAt        *int64                 `json:"checked_at"`
	Message          string                 `json:"message"`
}

var scrapeErrorsQuery = sqlext.SimplifyWhitespace(`
	SELECT d.uuid AS domain_uuid, d.name AS domain_name, p.uuid AS project_uuid, p.name AS project_name, p.parent_uuid AS project_parent_uuid, s.type, ps.checked_at, ps.scrape_error_message
	  FROM projects p
	  JOIN domains d ON d.id = p.domain_id
	  JOIN project_services ps ON ps.project_id = p.id
	  JOIN services s ON s.id = ps.service_id
	WHERE ps.scrape_error_message != ''
	ORDER BY d.name, p.name, s.type, ps.scrape_error_message
`)

type scrapeErrorRow struct {
	DomainUUID         string            `db:"domain_uuid"`
	DomainName         string            `db:"domain_name"`
	ProjectUUID        string            `db:"project_uuid"`
	ProjectName        string            `db:"project_name"`
	ProjectParentUUID  string            `db:"project_parent_uuid"`
	ServiceType        limes.ServiceType `db:"type"`
	CheckedAt          Option[time.Time] `db:"checked_at"`
	ScrapeErrorMessage string            `db:"scrape_error_message"`
}

// GetScrapeErrors retrieves scrape errors from the database.
func GetScrapeErrors(ctx context.Context, dbi db.Interface) (ScrapeErrorsResponse, error) {
	var rows []scrapeErrorRow
	err := oblast.MustNewStore[scrapeErrorRow](oblast.PostgresDialect()).Select(ctx, dbi, scrapeErrorsQuery).Foreach(func(r scrapeErrorRow) error {
		rows = append(rows, r)
		return nil
	})
	if err != nil {
		return ScrapeErrorsResponse{}, err
	}

	if len(rows) == 0 {
		return ScrapeErrorsResponse{ScrapeErrors: []ScrapeError{}}, nil
	}

	// To avoid excessively large responses, we group identical scrape errors for multiple
	// project services of the same type into one item.
	uniqueErrors := make(map[limes.ServiceType]map[string]ScrapeError) // second key is error message
	for _, row := range rows {
		entry := ScrapeError{
			Project: common.ProjectMetadata{
				UUID:       row.ProjectUUID,
				Name:       row.ProjectName,
				ParentUUID: row.ProjectParentUUID,
				DomainInfo: common.DomainMetadata{
					UUID: row.DomainUUID,
					Name: row.DomainName,
				},
			},
			ServiceType: row.ServiceType,
			Message:     row.ScrapeErrorMessage,
		}
		if t, ok := row.CheckedAt.Unpack(); ok {
			v := t.Unix()
			entry.CheckedAt = &v
		}

		if existing, found := uniqueErrors[row.ServiceType][row.ScrapeErrorMessage]; found {
			entry = existing
		}
		if _, ok := uniqueErrors[row.ServiceType]; !ok {
			uniqueErrors[row.ServiceType] = make(map[string]ScrapeError)
		}
		entry.AffectedProjects++
		uniqueErrors[row.ServiceType][row.ScrapeErrorMessage] = entry
	}

	var result []ScrapeError
	for _, errMsgs := range uniqueErrors {
		for _, sErr := range errMsgs {
			if sErr.AffectedProjects == 1 {
				// If only one project is affected then set to 0 so that this field can
				// be omitted in JSON response.
				sErr.AffectedProjects = 0
			}
			result = append(result, sErr)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].ServiceType != result[j].ServiceType {
			return result[i].ServiceType < result[j].ServiceType
		}
		return result[i].Project.UUID < result[j].Project.UUID
	})

	return ScrapeErrorsResponse{ScrapeErrors: result}, nil
}
