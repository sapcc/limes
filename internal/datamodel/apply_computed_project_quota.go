// SPDX-FileCopyrightText: 2024 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package datamodel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/sapcc/go-api-declarations/limes"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/liquidapi"
	"github.com/sapcc/go-bits/logg"
	"github.com/sapcc/go-bits/sqlext"
	"go.xyrillian.de/gg/gsql"
	"go.xyrillian.de/gg/oblast"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/db"
)

// NOTE: Most private functions in this file have the name prefix "acpq"
// since they represent individual steps of ApplyComputedProjectQuota.

var (
	acpqGetLocalQuotaConstraintsQuery = sqlext.SimplifyWhitespace(`
		SELECT project_id, forbidden, max_quota_from_outside_admin, forbid_autogrowth, override_quota_from_config
		  FROM project_resources
		 WHERE resource_id = $1 AND (forbidden IS NOT NULL
		                          OR max_quota_from_outside_admin IS NOT NULL
		                          OR forbid_autogrowth IS NOT NULL
		                          OR override_quota_from_config IS NOT NULL)
	`)

	// This does not need to create any entries in project_az_resources, because
	// Scrape() already created them for us.
	acpqUpdateAZQuotaQuery = sqlext.SimplifyWhitespace(`
		UPDATE project_az_resources
		SET quota = $1
		WHERE project_id = $2 AND az_resource_id = $3 AND quota IS DISTINCT FROM $1
	`)
	acpqUpdateQuotaOvercommitReductionPercentageQuery = sqlext.SimplifyWhitespace(`
		UPDATE az_resources
		SET quota_overcommit_reduction_percentage = $1
		WHERE id = $2 AND quota_overcommit_reduction_percentage IS DISTINCT FROM $1
	`)
	acpqUpdateProjectServicesQuery = sqlext.SimplifyWhitespace(`
		UPDATE project_services
		SET quota_desynced_at = $1
		WHERE project_id = $2 AND service_id = $3 AND quota_desynced_at IS NULL
	`)
)

type projectLocalQuotaConstraints struct {
	MinQuota Option[uint64]
	MaxQuota Option[uint64]
}

// AddMinQuota updates the minimum quota constraint by taking the maximum
// of the existing and the new value.
func (c *projectLocalQuotaConstraints) AddMinQuota(value Option[uint64]) {
	rhs, ok := value.Unpack()
	if !ok {
		return
	}
	lhs, ok := c.MinQuota.Unpack()
	if ok {
		c.MinQuota = Some(max(lhs, rhs))
	} else {
		c.MinQuota = Some(rhs)
	}
}

// AddMaxQuota updates the maximum quota constraint by taking the minimum
// of the existing and the new value.
func (c *projectLocalQuotaConstraints) AddMaxQuota(value Option[uint64]) {
	rhs, ok := value.Unpack()
	if !ok {
		return
	}
	lhs, ok := c.MaxQuota.Unpack()
	if ok {
		c.MaxQuota = Some(min(lhs, rhs))
	} else {
		c.MaxQuota = Some(rhs)
	}
}

// ApplyComputedProjectQuota reevaluates auto-computed project quotas for the
// given resource, if supported by its quota distribution model.
func ApplyComputedProjectQuota(ctx context.Context, sis core.ServiceInfoSnapshot, resource db.Resource, cluster *core.Cluster, now time.Time) error {
	// only run for resources with quota and autogrow QD model
	if !resource.HasQuota {
		return nil
	}
	cfg, ok := cluster.QuotaDistributionConfigForResource(resource.Path.ServiceType, resource.Name).Autogrow.Unpack()
	if !ok {
		return nil
	}

	return cluster.DB.WithinTransaction(ctx, nil, func(tx *gsql.Tx) error {
		// resolve service for convenience
		service, exists := sis.GetServiceForType(resource.Path.ServiceType)
		if !exists {
			return fmt.Errorf("no service entry for %s", resource.Path.ServiceType)
		}

		// collect required data
		stats, err := collectAZAllocationStats(ctx, sis, resource.Path, None[liquid.AvailabilityZone](), cluster, tx)
		if err != nil {
			return err
		}

		type acpqLocalQuotaConstraintsRow struct {
			ProjectID                 db.ProjectID   `db:"project_id"`
			Forbidden                 bool           `db:"forbidden"`
			MaxQuotaFromOutsideAdmin  Option[uint64] `db:"max_quota_from_outside_admin"`
			ForbidAutogrowthFromAdmin bool           `db:"forbid_autogrowth"`
			OverrideQuotaFromConfig   Option[uint64] `db:"override_quota_from_config"`
		}
		constraints := make(map[db.ProjectID]projectLocalQuotaConstraints)
		err = oblast.MustNewStore[acpqLocalQuotaConstraintsRow](oblast.PostgresDialect()).Select(ctx, tx, acpqGetLocalQuotaConstraintsQuery, resource.ID).Foreach(func(row acpqLocalQuotaConstraintsRow) error {
			var c projectLocalQuotaConstraints
			if row.Forbidden || row.ForbidAutogrowthFromAdmin {
				c.AddMaxQuota(Some(uint64(0)))
			}
			c.AddMaxQuota(row.MaxQuotaFromOutsideAdmin)
			c.AddMinQuota(row.OverrideQuotaFromConfig)
			c.AddMaxQuota(row.OverrideQuotaFromConfig)

			constraints[row.ProjectID] = c
			return nil
		})
		if err != nil {
			return err
		}

		// evaluate QD algorithm
		// AZ separated basequota will be assigned to all available AZs
		if logg.ShowDebug {
			// NOTE: The structs that contain pointers must be printed as JSON to actually show all values.
			logg.Debug("ACPQ for %s: statsByAZ = %#v", resource.Path, stats)
			logg.Debug("ACPQ for %s: cfg = %#v", resource.Path, cfg)
			buf, _ := json.Marshal(constraints) //nolint:errcheck
			logg.Debug("ACPQ for %s: constraints = %s", resource.Path, string(buf))
		}
		target, quotaOvercommitReductionPercentage := acpqComputeQuotas(stats, cfg, constraints, resource.Topology)
		if logg.ShowDebug {
			logg.Debug("ACPQ for %s: quotaOvercommitReductionPercentage = %#v", resource.Path, quotaOvercommitReductionPercentage)
			buf, _ := json.Marshal(target) //nolint:errcheck
			logg.Debug("ACPQ for %s: target = %s", resource.Path, string(buf))
		}

		// write new AZ quotas to database (this includes az=total)
		projectsWithUpdatedQuota := make(map[db.ProjectID]struct{})
		err = sqlext.WithPreparedStatement(tx, acpqUpdateAZQuotaQuery, func(stmt *sql.Stmt) error {
			for az, azTarget := range target {
				azRes, exists := sis.GetAZResourceForPath(resource.Path.InAZ(az))
				if !exists {
					return fmt.Errorf("no az_resources entry for %s/%s", resource.Path, az)
				}
				for projectID, projectTarget := range azTarget {
					result, err := stmt.Exec(projectTarget.Allocated, projectID, azRes.ID)
					if err != nil {
						return fmt.Errorf("in AZ %s in project %d: %w", az, projectID, err)
					}
					rowsAffected, err := result.RowsAffected()
					if err != nil {
						return fmt.Errorf("in AZ %s in project %d: %w", az, projectID, err)
					}

					if rowsAffected > 0 && AZHasBackendQuotaForTopology(resource.Topology, az) {
						projectsWithUpdatedQuota[projectID] = struct{}{}
					}
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("while writing updated %s AZ quotas to DB: %w", resource.Path, err)
		}

		// write quota_overcommit_reduction_percentage on az_resources (this is an AZ-level property, not per-project)
		err = sqlext.WithPreparedStatement(tx, acpqUpdateQuotaOvercommitReductionPercentageQuery, func(stmt *sql.Stmt) error {
			for az, percentage := range quotaOvercommitReductionPercentage {
				azRes, exists := sis.GetAZResourceForPath(resource.Path.InAZ(az))
				if !exists {
					return fmt.Errorf("no az_resources entry for %s/%s", resource.Path, az)
				}
				_, err := stmt.Exec(percentage, azRes.ID)
				if err != nil {
					return fmt.Errorf("while updating quota_overcommit_reduction_percentage for %s/%s: %w", resource.Path, az, err)
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("while writing quota_overcommit_reduction_percentage for %s: %w", resource.Path, err)
		}

		// mark project services with changed quota for SyncQuotaToBackendJob
		err = sqlext.WithPreparedStatement(tx, acpqUpdateProjectServicesQuery, func(stmt *sql.Stmt) error {
			for projectID := range projectsWithUpdatedQuota {
				_, err := stmt.Exec(now, projectID, service.ID)
				if err != nil {
					return fmt.Errorf("in project %d: %w", projectID, err)
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("while marking updated %s project quotas for sync in DB: %w", resource.Path, err)
		}
		return nil
	})
}

// Calculation space for a single project AZ resource.
type acpqProjectAZTarget struct {
	Allocated uint64
	Desired   uint64
}

// MarshalJSON implements the json.Marshaler interface.
// This is only used in tests to make error output more compact.
func (t acpqProjectAZTarget) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.Allocated)
}

// Requested returns how much is desired, but not allocated yet.
func (t acpqProjectAZTarget) Requested() uint64 {
	return liquidapi.SaturatingSub(t.Desired, t.Allocated)
}

// Calculation space for all project AZ resources in a single AZ.
type acpqAZTarget map[db.ProjectID]*acpqProjectAZTarget

// SumAllocated returns how much is allocated across all projects.
func (t acpqAZTarget) SumAllocated() (result uint64) {
	for _, pt := range t {
		result += pt.Allocated
	}
	return
}

// Requested returns how much is desired, but not allocated yet, for each project.
func (t acpqAZTarget) Requested() map[db.ProjectID]uint64 {
	result := make(map[db.ProjectID]uint64, len(t))
	for projectID, pt := range t {
		result[projectID] = pt.Requested()
	}
	return result
}

// AddGranted extends the allocations in this map by the granted values.
// If an overcommit reduction is indicated, it will choose the according rounded value between
// the overcommittedDesired and allocated + granted
func (t acpqAZTarget) AddGranted(granted, overcommittedDesired map[db.ProjectID]uint64, quotaOvercommitReduction uint8) {
	quotaOvercommitLeftoverFactor := float64(100-quotaOvercommitReduction) / 100
	for projectID, pt := range t {
		upper := overcommittedDesired[projectID]
		lower := pt.Allocated + granted[projectID]
		absoluteRange := upper - lower
		increase := uint64(math.Round(float64(absoluteRange) * quotaOvercommitLeftoverFactor))
		pt.Allocated = lower + increase
	}
}

// Calculation space for the entire quota algorithm.
type acpqGlobalTarget map[limes.AvailabilityZone]acpqAZTarget

// This function comprises the entirety of the actual quota distribution algorithm.
// It is called by ApplyComputedProjectQuota() which contains all the side
// effects (reading the DB, writing the DB, setting quota in the backend).
// This function is separate because most test cases work on this level.
// The full ApplyComputedProjectQuota() function is tested during capacity scraping.
func acpqComputeQuotas(stats map[limes.AvailabilityZone]clusterAZAllocationStats, cfg core.AutogrowQuotaDistributionConfiguration, constraints map[db.ProjectID]projectLocalQuotaConstraints, topology liquid.Topology) (target acpqGlobalTarget, quotaOvercommitReduction map[limes.AvailabilityZone]uint8) {
	// in order to be able to handle usage in az=unknown via constraint (see below), we always initialize the map
	if constraints == nil {
		constraints = make(map[db.ProjectID]projectLocalQuotaConstraints)
	}

	// enumerate which project IDs and AZs are relevant
	// ("Relevant" AZs are all that have allocation statsByAZ available.)
	// additionally, we prepare the special handling for projects which have usage in az=unknown
	isProjectID := make(map[db.ProjectID]struct{})
	isRelevantAZ := make(map[limes.AvailabilityZone]struct{}, len(stats))
	var allAZsInOrder []limes.AvailabilityZone
	usagePerProjectID := make(map[db.ProjectID]uint64)
	projectIDsWithAZUnknownUsage := make(map[db.ProjectID]struct{})
	for az, azStats := range stats {
		if az != limes.AvailabilityZoneUnknown {
			isRelevantAZ[az] = struct{}{}
			allAZsInOrder = append(allAZsInOrder, az)
		}
		for projectID, projectStats := range azStats.ProjectStats {
			isProjectID[projectID] = struct{}{}
			usagePerProjectID[projectID] += projectStats.Usage
			if az == limes.AvailabilityZoneUnknown && projectStats.Usage > 0 {
				projectIDsWithAZUnknownUsage[projectID] = struct{}{}
			}
		}
	}
	for projectID := range projectIDsWithAZUnknownUsage {
		// usage in az=unknown must be considered when distributing quota
		// (to ensure that quota >= usage), but we cannot give quota in az=unknown;
		// instead, we let EnforceConstraints() provide sufficient quota in relevant AZs
		if constraint, exists := constraints[projectID]; !exists {
			constraints[projectID] = projectLocalQuotaConstraints{MinQuota: Some(usagePerProjectID[projectID])}
		} else if usagePerProjectID[projectID] > constraint.MinQuota.UnwrapOr(0) {
			constraint.MinQuota = Some(usagePerProjectID[projectID])
			constraints[projectID] = constraint
		}
	}

	slices.Sort(allAZsInOrder)
	if cfg.ProjectBaseQuota > 0 && topology != liquid.AZSeparatedTopology {
		// base quota is given out in the pseudo-AZ "any", so we need to calculate quota for "any", too
		isRelevantAZ[limes.AvailabilityZoneAny] = struct{}{}
	}

	// enumerate which AZs allow quota overcommit
	quotaOvercommitReduction = make(map[limes.AvailabilityZone]uint8)
	isAZAware := false
	maxQuotaOvercommitReductionInAny := uint8(0)
	for az := range isRelevantAZ {
		reduction, reductionInAny := stats[az].computeQuotaOvercommitReduction(cfg)
		quotaOvercommitReduction[az] = reduction
		if az != limes.AvailabilityZoneAny && az != limes.AvailabilityZoneUnknown {
			isAZAware = true
			maxQuotaOvercommitReductionInAny = max(maxQuotaOvercommitReductionInAny, reductionInAny)
		}
	}

	// in AZ-aware resources, quota for the pseudo-AZ "any" is backed by capacity
	// in all the real AZs, so it can only allow quota overcommit if all AZs do
	if isAZAware && topology != liquid.AZSeparatedTopology {
		quotaOvercommitReduction[limes.AvailabilityZoneAny] = maxQuotaOvercommitReductionInAny
	}

	// initialize data structure where new quota will be computed (this uses eager
	// allocation of all required entries to simplify the following steps)
	//
	// Because we're looping through everything anyway, we're also doing the first
	// few steps of the algorithm itself that use the same looping pattern.
	target = make(acpqGlobalTarget, len(stats))
	for az := range isRelevantAZ {
		target[az] = make(acpqAZTarget, len(isProjectID))
		for projectID := range isProjectID {
			projectAZStats := stats[az].ProjectStats[projectID]
			target[az][projectID] = &acpqProjectAZTarget{
				// phase 1: always grant hard minimum quota
				Allocated: max(projectAZStats.Committed, projectAZStats.Usage),
				// phase 2: try granting soft minimum quota
				Desired: projectAZStats.MaxHistoricalUsage,
			}
		}
	}
	target.EnforceConstraints(stats, constraints, allAZsInOrder, isProjectID, isAZAware)
	target.TryFulfillDesired(stats, quotaOvercommitReduction)

	// phase 3: try granting desired_quota
	for az := range isRelevantAZ {
		for projectID := range isProjectID {
			projectAZStats := stats[az].ProjectStats[projectID]
			growthBaseline := max(projectAZStats.Committed, projectAZStats.MinHistoricalUsage)
			desiredQuota := uint64(float64(growthBaseline) * cfg.GrowthMultiplier)
			if cfg.GrowthMultiplier > 1.0 && growthBaseline > 0 {
				// fix nonzero growth factor rounding to zero
				// e.g. growthBaseline = 5 and GrowthMultiplier = 1.1 -> desiredQuota = uint64(5.0 * 1.1) = 5
				growthMinimum := max(cfg.GrowthMinimum, 1)
				desiredQuota = max(desiredQuota, growthBaseline+growthMinimum)
			}
			target[az][projectID].Desired = desiredQuota
		}
	}
	target.EnforceConstraints(stats, constraints, allAZsInOrder, isProjectID, isAZAware)
	target.TryFulfillDesired(stats, quotaOvercommitReduction)

	// phase 4: try granting the configured base quota.
	// AZ-separated resources target it independently in each AZ.
	// Other topologies receive additional "any" quota until the project's total quota reaches the base.
	if cfg.ProjectBaseQuota > 0 {
		for projectID := range isProjectID {
			sumOfLocalizedAllocations := uint64(0)
			sumOfCapacities := uint64(0)
			for az := range isRelevantAZ {
				if az != limes.AvailabilityZoneAny {
					sumOfLocalizedAllocations += target[az][projectID].Allocated
				}
				sumOfCapacities += stats[az].Capacity
			}

			// we don't hand out the base quota in full, if the total capacity is lower than it
			if topology == liquid.AZSeparatedTopology {
				for az := range isRelevantAZ {
					azRealisticBaseQuota := min(cfg.ProjectBaseQuota, stats[az].Capacity)
					if target[az][projectID].Allocated < azRealisticBaseQuota {
						target[az][projectID].Desired = azRealisticBaseQuota
					}
				}
			} else {
				realisticBaseQuota := min(cfg.ProjectBaseQuota, sumOfCapacities)
				if sumOfLocalizedAllocations < realisticBaseQuota {
					target[limes.AvailabilityZoneAny][projectID].Desired = realisticBaseQuota - sumOfLocalizedAllocations
				}
			}
		}
		if topology != liquid.AZSeparatedTopology && !slices.Contains(allAZsInOrder, limes.AvailabilityZoneAny) {
			allAZsInOrder = append(allAZsInOrder, limes.AvailabilityZoneAny)
		}
		target.EnforceConstraints(stats, constraints, allAZsInOrder, isProjectID, isAZAware)
		target.TryFulfillDesired(stats, quotaOvercommitReduction)
	}

	// lastly, we create one total entry for the result
	// we create this for any topology, the consumers of project_az_resources are responsible to filter accordingly
	if _, ok := target[liquid.AvailabilityZoneTotal]; !ok {
		target[liquid.AvailabilityZoneTotal] = make(acpqAZTarget, len(isProjectID))
	}
	for projectID := range isProjectID {
		sumForProject := uint64(0)
		for az := range isRelevantAZ {
			sumForProject += target[az][projectID].Allocated
		}
		target[liquid.AvailabilityZoneTotal][projectID] = &acpqProjectAZTarget{
			Allocated: sumForProject,
		}
	}

	return
}

// EnforceConstraints decreases Desired in order to fit into project-local quota constraints
// after increasing Desired, but before increasing Allocated.
func (target acpqGlobalTarget) EnforceConstraints(stats map[limes.AvailabilityZone]clusterAZAllocationStats, constraints map[db.ProjectID]projectLocalQuotaConstraints, allAZs []limes.AvailabilityZone, isProjectID map[db.ProjectID]struct{}, isAZAware bool) {
	// Quota should not be assigned to ANY AZ on AZ aware resources. This causes unusable quota distribution on manual quota overrides.
	resourceAZs := allAZs
	if isAZAware {
		resourceAZs = slices.Clone(allAZs)
		resourceAZs = slices.DeleteFunc(resourceAZs, func(az limes.AvailabilityZone) bool { return az == limes.AvailabilityZoneAny })
	}
	for projectID, c := range constraints {
		// raise Allocated as necessary to fulfil minimum quota
		if minQuota, ok := c.MinQuota.Unpack(); ok && minQuota > 0 {
			// phase 1: distribute quota proportionally to desire in AZs that have capacity
			// if there is sufficient capacity in each AZ, all quota required additionally will be assigned in this phase
			totalAllocated := uint64(0)
			totalCapacity := uint64(0)
			totalDesire := uint64(0)
			for _, az := range resourceAZs {
				t := target[az][projectID]
				totalAllocated += t.Allocated
				totalCapacity += stats[az].Capacity
				totalDesire += t.Requested()
			}
			desireScalePerAZ := make(map[limes.AvailabilityZone]uint64)
			for _, az := range resourceAZs {
				if stats[az].Capacity > 0 {
					if totalDesire > 0 {
						// Desire is normalized to avoid uint overflows when dealing with large desire values
						desireProportion := float64(target[az][projectID].Requested()) / float64(totalDesire)
						desireScalePerAZ[az] = uint64(math.Ceil(float64(minQuota) * desireProportion))
					} else {
						desireScalePerAZ[az] = minQuota
					}
				}
			}
			missingQuota := liquidapi.SaturatingSub(minQuota, totalAllocated)
			extraAllocatedPerAZ := liquidapi.DistributeFairly(missingQuota, desireScalePerAZ)
			for _, az := range resourceAZs {
				extraAllocated := min(extraAllocatedPerAZ[az], stats[az].Capacity)
				target[az][projectID].Allocated += extraAllocated
				missingQuota -= extraAllocated
			}

			// phase 2: if not enough quota could be assigned due to capacity constraints,
			// initiate second distribution round with distribution proportionally to the available capacity.
			// Since min quota should be enforced, more quota than available capacity may be distributed
			if missingQuota > 0 {
				capacityScalePerAZ := make(map[limes.AvailabilityZone]uint64)
				for _, az := range resourceAZs {
					// Capacity is normalized to avoid uint overflows when dealing with large capacities
					capacityProportion := (float64(stats[az].Capacity) / float64(totalCapacity))
					capacityScalePerAZ[az] = uint64(math.Ceil(float64(minQuota) * capacityProportion))
				}
				extraAllocatedPerAZ := liquidapi.DistributeFairly(missingQuota, capacityScalePerAZ)
				for _, az := range resourceAZs {
					target[az][projectID].Allocated += extraAllocatedPerAZ[az]
				}
			}
		}

		// lower Desired as necessary to fulfil maximum quota
		if maxQuota, ok := c.MaxQuota.Unpack(); ok {
			totalAllocated := uint64(0)
			totalDesired := uint64(0)
			extraDesiredPerAZ := make(map[limes.AvailabilityZone]uint64)
			for _, az := range allAZs {
				t := target[az][projectID]
				totalAllocated += t.Allocated
				totalDesired += max(t.Allocated, t.Desired)
				extraDesiredPerAZ[az] = t.Requested()
			}
			if totalDesired > maxQuota {
				extraDesiredPerAZ = liquidapi.DistributeFairly(liquidapi.SaturatingSub(maxQuota, totalAllocated), extraDesiredPerAZ)
				for _, az := range allAZs {
					t := target[az][projectID]
					t.Desired = t.Allocated + extraDesiredPerAZ[az]
				}
			}
		}
	}
}

// TryFulfillDesired tries to increase Allocated towards Desired
// using any remaining capacity in the cluster.
func (target acpqGlobalTarget) TryFulfillDesired(stats map[limes.AvailabilityZone]clusterAZAllocationStats, quotaOvercommitReduction map[limes.AvailabilityZone]uint8) {
	overcommitedDesired := make(map[limes.AvailabilityZone]map[db.ProjectID]uint64)
	// ensure that desires that went unfulfilled cannot be granted by the next round unless it explicitly introduces new desires
	defer target.resetDesiredToAllocated()

	// in AZs where quota overcommit is fully allowed, we do not have to be careful
	for az, azTarget := range target {
		if quotaOvercommitReduction[az] == 0 {
			for _, projectTarget := range azTarget {
				projectTarget.Allocated = max(projectTarget.Desired, projectTarget.Allocated)
			}
		} else {
			overcommitedDesired[az] = make(map[db.ProjectID]uint64)
			for projectID, projectTarget := range azTarget {
				overcommitedDesired[az][projectID] = max(projectTarget.Desired, projectTarget.Allocated)
			}
		}
	}

	// Real AZs (i.e. not "any") can only have their demand fulfilled locally,
	// using capacity in that specific AZ.
	// If a reduction of quota overcommit is in effect, we will reduce the granted quota by this.
	for az, azTarget := range target {
		if az == limes.AvailabilityZoneAny || quotaOvercommitReduction[az] == 0 {
			continue
		}
		reduction := quotaOvercommitReduction[az]
		availableCapacity := liquidapi.SaturatingSub(stats[az].Capacity, azTarget.SumAllocated())
		granted := liquidapi.DistributeFairly(availableCapacity, azTarget.Requested())
		azTarget.AddGranted(granted, overcommitedDesired[az], reduction)
	}

	// the pseudo-AZ "any" can fulfil demand by absorbing all unused capacity
	if quotaOvercommitReduction[limes.AvailabilityZoneAny] == 0 {
		return
	}
	var totalAvailable uint64
	for az, azTarget := range target {
		totalAvailable += liquidapi.SaturatingSub(stats[az].Capacity, azTarget.SumAllocated())
	}
	anyTarget := target[limes.AvailabilityZoneAny]
	reduction := quotaOvercommitReduction[limes.AvailabilityZoneAny]
	granted := liquidapi.DistributeFairly(totalAvailable, anyTarget.Requested())
	anyTarget.AddGranted(granted, overcommitedDesired[limes.AvailabilityZoneAny], reduction)
}

func (target acpqGlobalTarget) resetDesiredToAllocated() {
	for _, azTarget := range target {
		for _, projectTarget := range azTarget {
			projectTarget.Desired = projectTarget.Allocated
		}
	}
}
