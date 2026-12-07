// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package reports_v2

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/lib/pq"
	ratesv2 "github.com/sapcc/go-api-declarations/limitas/rates"
	resourcesv2 "github.com/sapcc/go-api-declarations/limitas/resources"

	"github.com/sapcc/limes/internal/core"
	"github.com/sapcc/limes/internal/db"
	"github.com/sapcc/limes/internal/util"
)

// PathFilter is a version of FilteredServiceInfoSnapshot which gets
// constructed from API query options. It has a method for applying
// the FilteredServiceInfoSnapshot values to sql strings, to allow
// for less joins of service info related tables.
type PathFilter struct {
	core.FilteredServiceInfoSnapshot
}

// FilterFromResourceOpts returns a PathFilter from apiv2.ResourceReportOpts.
func FilterFromResourceOpts(cluster *core.Cluster, opts resourcesv2.ReportOptions) (f PathFilter, err error) {
	sis := cluster.SIC.GetSnapshot()
	f = PathFilter{sis.Filter(core.ServiceInfoFilter{
		ServiceArea:  opts.AreaName,
		ServiceType:  opts.ServiceName,
		Category:     opts.CategoryName,
		ResourceName: opts.ResourceName,
	})}
	services := f.GetServices()
	if area, ok := opts.AreaName.Unpack(); ok && services.Len() == 0 {
		return f, fmt.Errorf(`no services found for area %q`, area)
	}
	if serviceType, ok := opts.ServiceName.Unpack(); ok && services.Len() == 0 {
		return f, fmt.Errorf(`no services found for type %q`, serviceType)
	}
	hasResources := false
	for serviceType := range f.GetServices().Keys() {
		if f.GetResourcesForType(serviceType).Len() > 0 {
			hasResources = true
			break
		}
	}
	if category, ok := opts.CategoryName.Unpack(); ok && !hasResources {
		return f, fmt.Errorf(`no resources found for category %q`, category)
	}
	if name, ok := opts.ResourceName.Unpack(); ok && !hasResources {
		return f, fmt.Errorf(`no resources found for name %q`, name)
	}
	return f, nil
}

// FilterFromCommitmentListOpts returns a PathFilter from resourcesv2.CommitmentListOptions.
func FilterFromCommitmentListOpts(cluster *core.Cluster, opts resourcesv2.CommitmentListOptions) (f PathFilter, err error) {
	sis := cluster.SIC.GetSnapshot()
	f = PathFilter{sis.Filter(core.ServiceInfoFilter{
		ServiceType:  opts.ServiceName,
		Category:     opts.CategoryName,
		ResourceName: opts.ResourceName,
	})}
	services := f.GetServices()
	if serviceType, ok := opts.ServiceName.Unpack(); ok && services.Len() == 0 {
		return f, fmt.Errorf(`no services found for type %q`, serviceType)
	}
	hasResources := false
	for serviceType := range f.GetServices().Keys() {
		if f.GetResourcesForType(serviceType).Len() > 0 {
			hasResources = true
			break
		}
	}
	if category, ok := opts.CategoryName.Unpack(); ok && !hasResources {
		return f, fmt.Errorf(`no resources found for category %q`, category)
	}
	if name, ok := opts.ResourceName.Unpack(); ok && !hasResources {
		return f, fmt.Errorf(`no resources found for name %q`, name)
	}
	return f, nil
}

// FilterFromRateOpts returns a PathFilter from apiv2.RateReportOpts.
func FilterFromRateOpts(cluster *core.Cluster, opts ratesv2.ReportOptions) (f PathFilter, err error) {
	sis := cluster.SIC.GetSnapshot()
	f = PathFilter{sis.Filter(core.ServiceInfoFilter{
		ServiceArea: opts.AreaName,
		ServiceType: opts.ServiceName,
		Category:    opts.CategoryName,
		RateName:    opts.RateName,
	})}
	services := f.GetServices()
	if area, ok := opts.AreaName.Unpack(); ok && services.Len() == 0 {
		return f, fmt.Errorf(`no services found for area %q`, area)
	}
	if serviceType, ok := opts.ServiceName.Unpack(); ok && services.Len() == 0 {
		return f, fmt.Errorf(`no services found for type %q`, serviceType)
	}
	hasRates := false
	for serviceType := range f.GetServices().Keys() {
		if f.GetRatesForType(serviceType).Len() > 0 {
			hasRates = true
			break
		}
	}
	if category, ok := opts.CategoryName.Unpack(); ok && !hasRates {
		return f, fmt.Errorf(`no rates found for category %q`, category)
	}
	if name, ok := opts.RateName.Unpack(); ok && !hasRates {
		return f, fmt.Errorf(`no rates found for name %q`, name)
	}
	return f, nil
}

var filterReplaceRx = regexp.MustCompile(`{{(\S+?) = ANY\(\$(service_id|resource_id|az_resource_id|rate_id)\)}}`)

// ExpandServiceFilters takes an SQL query string with curly-bracketed
// where-clauses and will replace each one with an arg position and return the
// according SQL args for this filter, namely a list of entity IDs.
// The expressions must be of the form "{{[filter-field] = ANY($[id-field])}}"
// where filter-field can be a primary key column or a foreign key and id-field
// is the name of the entity whose ID-column values are used.
// It supports service_id, resource_id, az_resource_id and rate_id.
// On unknown keywords it will panic.
func (f PathFilter) ExpandServiceFilters(originalQuery string, originalArgs ...any) (query string, args []any) {
	// get current highest index
	var err error
	i := 0
	queryVariables := regexp.MustCompile(`\$(\d+)`)
	matches := queryVariables.FindAllString(originalQuery, -1)
	if len(matches) > 0 {
		last := matches[len(matches)-1]
		i, err = strconv.Atoi(queryVariables.FindStringSubmatch(last)[1])
		if err != nil {
			panic("digits should be parseable integer")
		}
	}
	args = append(args, originalArgs...)

	query = filterReplaceRx.ReplaceAllStringFunc(originalQuery, func(matchStr string) string {
		// optimization: when not filtered, replace filter with no-op
		if f.FilterIsEmpty() {
			return util.SQLFilterNoop
		}
		match := filterReplaceRx.FindStringSubmatch(matchStr)

		switch match[2] {
		case "service_id":
			args = append(args, pq.Array(f.getServiceIDs()))
		case "resource_id":
			args = append(args, pq.Array(f.getResourceIDs()))
		case "az_resource_id":
			args = append(args, pq.Array(f.getAZResourceIDs()))
		case "rate_id":
			args = append(args, pq.Array(f.getRateIDs()))
		default:
			panic("unreachable")
		}
		i++
		return match[1] + " = ANY($" + strconv.Itoa(i) + ")"
	})
	return query, args
}

func (f PathFilter) getServiceIDs() (ids []db.ServiceID) {
	for service := range f.GetServices().Values() {
		ids = append(ids, service.ID)
	}
	return ids
}

func (f PathFilter) getResourceIDs() (ids []db.ResourceID) {
	for serviceType := range f.GetServices().Keys() {
		for resource := range f.GetResourcesForType(serviceType).Values() {
			ids = append(ids, resource.ID)
		}
	}
	return ids
}

func (f PathFilter) getAZResourceIDs() (ids []db.AZResourceID) {
	for serviceType := range f.GetServices().Keys() {
		for res := range f.GetResourcesForType(serviceType).Values() {
			for azResource := range f.GetAZResourcesForPath(res.Path).Values() {
				ids = append(ids, azResource.ID)
			}
		}
	}
	return ids
}

func (f PathFilter) getRateIDs() (ids []db.RateID) {
	for serviceType := range f.GetServices().Keys() {
		for rate := range f.GetRatesForType(serviceType).Values() {
			ids = append(ids, rate.ID)
		}
	}
	return ids
}
