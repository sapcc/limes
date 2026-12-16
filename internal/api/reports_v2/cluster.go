// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package reports_v2

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/sapcc/go-api-declarations/limes"
	limesresources "github.com/sapcc/go-api-declarations/limes/resources"
	"github.com/sapcc/go-api-declarations/limitas"
	ratesv2 "github.com/sapcc/go-api-declarations/limitas/rates"
	resourcesv2 "github.com/sapcc/go-api-declarations/limitas/resources"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/must"
	"github.com/sapcc/go-bits/sqlext"
	"go.xyrillian.de/gg/oblast"
	. "go.xyrillian.de/gg/option"
	"go.xyrillian.de/gg/options"

	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/db"
	"github.com/sapcc/limes/internal/util"
)

var clusterResourceReportQuery = sqlext.SimplifyWhitespace(db.ExpandEnumPlaceholders(`
	WITH
	$with_commitment_stats{{
		project_commitment_sums AS (
			SELECT az_resource_id,
			json_object_agg(status, by_status) AS committed
			FROM (
				SELECT az_resource_id, status,
				json_object_agg(duration, total_amount) AS by_status
				FROM (
					SELECT az_resource_id, status, duration, SUM(amount) AS total_amount
					FROM project_commitments
					WHERE {{az_resource_id = ANY($az_resource_id)}}
					AND status NOT IN ({{liquid.CommitmentStatusSuperseded}}, {{liquid.CommitmentStatusExpired}}, {{util.CommitmentStatusDeleted}})
					GROUP BY az_resource_id, status, duration
				) inner_agg
				GROUP BY az_resource_id, status
			) outer_agg
			GROUP BY az_resource_id
		),
		project_commitment_project_sums_confirmed AS (
			SELECT az_resource_id, project_id, SUM(amount) as amount
			FROM project_commitments
			WHERE {{az_resource_id = ANY($az_resource_id)}}
			AND status = {{liquid.CommitmentStatusConfirmed}}
			GROUP BY az_resource_id, project_id
		),
	}}
	project_sums AS (
		SELECT pazr.az_resource_id,
		$with_commitment_stats{{
			SUM(COALESCE(pcpsc.amount, 0)) as committed_confirmed,
			SUM(GREATEST(COALESCE(pcpsc.amount - pazr.usage, 0), 0)) AS committed_confirmed_unutilized,
		}}
		SUM(pazr.usage) as usage,
		SUM(pazr.physical_usage) as physical_usage
		FROM project_az_resources pazr
		$with_commitment_stats{{
			LEFT JOIN project_commitment_project_sums_confirmed pcpsc
			ON pcpsc.project_id = pazr.project_id AND pcpsc.az_resource_id = pazr.az_resource_id
		}}
		WHERE {{pazr.az_resource_id = ANY($az_resource_id)}}
		GROUP BY pazr.az_resource_id
	)
	SELECT
		azr.id, azr.raw_capacity, ps.usage,
		$with_timing{{s.scraped_at,}}
		$without_timing{{NULL AS scraped_at,}}
		$with_commitment_stats{{
			COALESCE(pcs.committed, '{}') AS committed,
			ps.committed_confirmed_unutilized,
			ps.usage - (ps.committed_confirmed - ps.committed_confirmed_unutilized) AS usage_uncommitted,
		}}
		$without_commitment_stats{{
			'' AS committed,
			NULL AS committed_confirmed_unutilized,
			NULL AS usage_uncommitted,
		}}
		$with_subcapacities{{azr.subcapacities,}}
		$without_subcapacities{{'' AS subcapacities,}}
		ps.physical_usage
	FROM services s
	JOIN resources r ON r.service_id = s.id
	JOIN az_resources azr ON azr.resource_id = r.id
	JOIN project_sums ps ON ps.az_resource_id = azr.id
	$with_commitment_stats{{
		LEFT JOIN project_commitment_sums pcs ON pcs.az_resource_id = azr.id
	}}
	WHERE azr.az != {{liquid.AvailabilityZoneTotal}}
`))

// GetClusterResources returns a resourcesv2.ClusterGetResponse.
func GetClusterResources(ctx context.Context, cluster *core.Cluster, filter PathFilter, opts resourcesv2.ClusterReportOptions, timeNow time.Time) (resourcesv2.ClusterGetResponse, error) {
	var result resourcesv2.ClusterGetResponse

	// fill info report
	if opts.WithInfo {
		infoReport, err := GetResourcesInfo(ctx, cluster, ClusterScope{}, timeNow, filter)
		if err != nil {
			return result, err
		}
		result.InfoReport = Some(infoReport)
	}

	type record struct {
		AZResourceID                 db.AZResourceID   `db:"id"`
		RawCapacity                  uint64            `db:"raw_capacity"`
		Usage                        uint64            `db:"usage"`
		ScrapedAt                    Option[time.Time] `db:"scraped_at"`
		CommittedJSON                string            `db:"committed"`
		CommittedConfirmedUnutilized Option[uint64]    `db:"committed_confirmed_unutilized"`
		UsageUncommitted             Option[uint64]    `db:"usage_uncommitted"`
		Subcapacities                string            `db:"subcapacities"`
		PhysicalUsage                Option[uint64]    `db:"physical_usage"`
	}
	query := EvalClusterResourceExtraProps(clusterResourceReportQuery, opts)
	query, args := filter.ExpandServiceFilters(query)
	err := oblast.MustNewStore[record](oblast.PostgresDialect()).Select(ctx, cluster.DB, query, args...).Foreach(func(r record) error {
		// do some computations on the resulting values
		azResource, aExists := filter.GetAZResourceForID(r.AZResourceID)
		if !aExists {
			// defense in depth: an az_resource was deleted in between, so we ignore the data
			return nil
		}
		overcommitFactor := cluster.BehaviorForResourcePath(azResource.Path.Resource()).OvercommitFactor
		capacity := overcommitFactor.ApplyTo(r.RawCapacity)
		var committed map[liquid.CommitmentStatus]map[limesresources.CommitmentDuration]uint64
		if opts.WithCommitmentStats {
			err := json.Unmarshal([]byte(r.CommittedJSON), &committed)
			if err != nil {
				return fmt.Errorf("while parsing DB commitment stats for %s: %w", azResource.Path, err)
			}

			// we leave it nil to be empty in the report
			if len(committed) == 0 {
				committed = nil
				r.CommittedConfirmedUnutilized = None[uint64]()
				r.UsageUncommitted = None[uint64]()
			}
		}

		scrapedAtRFC := options.Map(r.ScrapedAt, limitas.IntoRFC3339EncodedTime)

		setInClusterResourceReport(filter, cluster, &result, r.AZResourceID, scrapedAtRFC, resourcesv2.ClusterAZReport{
			Capacity:                     capacity,
			RawCapacity:                  r.RawCapacity,
			Usage:                        r.Usage,
			Committed:                    committed,
			CommittedConfirmedUnutilized: r.CommittedConfirmedUnutilized,
			UsageUncommitted:             r.UsageUncommitted,
			PhysicalUsage:                r.PhysicalUsage,
			Subcapacities:                util.StringToJSONRawMessage(r.Subcapacities),
		})
		return nil
	})

	return result, err
}

// setInClusterResourceReport creates or iterates higher level structs on the way to the nested
// location of the db.AZResourceID in the report and assigns the value for resourcesv2.ClusterAvailabilityZoneReport.
func setInClusterResourceReport(filter PathFilter, cluster *core.Cluster, report *resourcesv2.ClusterGetResponse, azResourceID db.AZResourceID, scrapedAt Option[limitas.RFC3339EncodedTime], value resourcesv2.ClusterAZReport) {
	azResource, aExists := filter.GetAZResourceForID(azResourceID)
	if !aExists {
		// defense in depth: an az_resource was deleted in between, so we ignore the data
		return
	}
	// cannot be missing due to referential integrity
	resource := must.BeOK(filter.GetResourceForID(azResource.ResourceID))
	service := must.BeOK(filter.GetServiceForID(resource.ServiceID))

	config := cluster.Config.Liquids[service.Type]
	area := config.Area
	// defense in depth: config should be in sync with serviceInfo
	if area == "" {
		return
	}

	// check area level (might be uninitialized)
	if report.ClusterReport.Areas == nil {
		report.ClusterReport.Areas = make(map[limitas.AreaName]resourcesv2.ClusterAreaReport)
	}
	if _, exists := report.ClusterReport.Areas[area]; !exists {
		report.ClusterReport.Areas[area] = resourcesv2.ClusterAreaReport{Services: make(map[db.ServiceType]resourcesv2.ClusterServiceReport)}
	}
	areaReport := report.ClusterReport.Areas[area]

	// check service level
	if _, exists := areaReport.Services[service.Type]; !exists {
		areaReport.Services[service.Type] = resourcesv2.ClusterServiceReport{
			ScrapedAt:  scrapedAt,
			Categories: make(map[liquid.CategoryName]resourcesv2.ClusterCategoryReport),
		}
	}
	serviceReport := areaReport.Services[service.Type]

	// check category level
	categoryName := must.BeOK(filter.GetCategoryForID(resource.CategoryID)).Name
	if _, exists := serviceReport.Categories[categoryName]; !exists {
		serviceReport.Categories[categoryName] = resourcesv2.ClusterCategoryReport{Resources: make(map[liquid.ResourceName]resourcesv2.ClusterResourceReport)}
	}
	categoryReport := serviceReport.Categories[categoryName]

	// check resource level
	if _, exists := categoryReport.Resources[resource.Name]; !exists {
		categoryReport.Resources[resource.Name] = resourcesv2.ClusterResourceReport{AZs: make(map[limes.AvailabilityZone]resourcesv2.ClusterAZReport)}
	}
	azReport := categoryReport.Resources[resource.Name]

	// check AZ level
	azReport.AZs[azResource.AvailabilityZone] = value
}

var clusterRateReportQuery = sqlext.SimplifyWhitespace(`
	SELECT pra.rate_id, SUM(pra.usage_as_bigint::BIGINT)::TEXT AS usage_as_bigint
	FROM project_rates pra
	WHERE {{pra.rate_id = ANY($rate_id)}}
	GROUP BY pra.rate_id
`)

// GetClusterRates returns a ratesv2.ClusterGetResponse.
func GetClusterRates(ctx context.Context, cluster *core.Cluster, filter PathFilter, opts ratesv2.ClusterReportOptions) (ratesv2.ClusterGetResponse, error) {
	var result ratesv2.ClusterGetResponse

	// fill info report
	if opts.WithInfo {
		infoReport, err := GetRatesInfo(cluster, ClusterScope{}, filter)
		if err != nil {
			return result, err
		}
		result.InfoReport = Some(infoReport)
	}

	// collect aggregated usage per rate from the database
	type record struct {
		RateID        db.RateID `db:"rate_id"`
		UsageAsBigint string    `db:"usage_as_bigint"`
	}
	usageByRateID := make(map[db.RateID]*big.Int)
	query, args := filter.ExpandServiceFilters(clusterRateReportQuery)
	err := oblast.MustNewStore[record](oblast.PostgresDialect()).Select(ctx, cluster.DB, query, args...).Foreach(func(r record) error {
		if r.UsageAsBigint != "" {
			v, ok := new(big.Int).SetString(r.UsageAsBigint, 10)
			if !ok {
				return fmt.Errorf("invalid usage value %q in database for rate_id = %d", r.UsageAsBigint, r.RateID)
			}
			usageByRateID[r.RateID] = v
		}
		return nil
	})
	if err != nil {
		return result, err
	}

	// build one ClusterAZReport per rate from both DB usage and configured global limits
	for serviceType := range filter.GetServices().Keys() {
		config := cluster.Config.Liquids[serviceType]
		for rate := range filter.GetRatesForType(serviceType).Values() {
			azr := ratesv2.ClusterAZReport{}
			hasData := false

			if rate.HasUsage {
				if usage, exists := usageByRateID[rate.ID]; exists {
					azr.Usage = Some(usage)
					hasData = true
				}
			}
			if globalLimit, ok := config.RateLimits.GetGlobalRateLimit(rate.Name).Unpack(); ok {
				azr.GlobalLimit = Some(globalLimit.Limit)
				azr.GlobalWindow = Some(globalLimit.Window)
				hasData = true
			}

			if hasData {
				setInClusterRateReport(filter, cluster, &result, rate, azr)
			}
		}
	}

	return result, nil
}

// setInClusterRateReport creates or iterates higher level structs on the way to the nested
// location of the db.Rate in the report and assigns the value for ratesv2.ClusterAZReport.
func setInClusterRateReport(filter PathFilter, cluster *core.Cluster, report *ratesv2.ClusterGetResponse, rate db.Rate, value ratesv2.ClusterAZReport) {
	// cannot be missing due to referential integrity
	service := must.BeOK(filter.GetServiceForID(rate.ServiceID))

	config := cluster.Config.Liquids[service.Type]
	area := config.Area
	// defense in depth: config should be in sync with serviceInfo
	if area == "" {
		return
	}

	// check area level (might be uninitialized)
	if report.ClusterReport.Areas == nil {
		report.ClusterReport.Areas = make(map[limitas.AreaName]ratesv2.ClusterAreaReport)
	}
	if _, exists := report.ClusterReport.Areas[area]; !exists {
		report.ClusterReport.Areas[area] = ratesv2.ClusterAreaReport{Services: make(map[db.ServiceType]ratesv2.ClusterServiceReport)}
	}
	areaReport := report.ClusterReport.Areas[area]

	// check service level
	if _, exists := areaReport.Services[service.Type]; !exists {
		areaReport.Services[service.Type] = ratesv2.ClusterServiceReport{Categories: make(map[liquid.CategoryName]ratesv2.ClusterCategoryReport)}
	}
	serviceReport := areaReport.Services[service.Type]

	// check category level
	categoryName := must.BeOK(filter.GetCategoryForID(rate.CategoryID)).Name
	if _, exists := serviceReport.Categories[categoryName]; !exists {
		serviceReport.Categories[categoryName] = ratesv2.ClusterCategoryReport{Rates: make(map[liquid.RateName]ratesv2.ClusterRateReport)}
	}
	categoryReport := serviceReport.Categories[categoryName]

	// check rate level
	categoryReport.Rates[rate.Name] = ratesv2.ClusterRateReport{
		AZs: map[limes.AvailabilityZone]ratesv2.ClusterAZReport{
			liquid.AvailabilityZoneAny: value,
		},
	}
}
