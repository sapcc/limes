// SPDX-FileCopyrightText: 2017 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/sapcc/go-api-declarations/limes"
	limesrates "github.com/sapcc/go-api-declarations/limes/rates"
	limesresources "github.com/sapcc/go-api-declarations/limes/resources"
	"github.com/sapcc/go-api-declarations/limitas"
	"github.com/sapcc/go-api-declarations/liquid"
	"github.com/sapcc/go-bits/errext"
	"github.com/sapcc/go-bits/promquery"
	"github.com/sapcc/go-bits/regexpext"
	"go.xyrillian.de/gg/gsql"
	. "go.xyrillian.de/gg/option"

	"github.com/sapcc/limes/internal/db"
	"github.com/sapcc/limes/internal/util"
)

// ClusterConfiguration contains all the configuration data for a single
// cluster. It is instantiated from JSON and then transformed into type
// Cluster during the startup phase.
type ClusterConfiguration struct {
	AvailabilityZones        []limes.AvailabilityZone               `json:"availability_zones"`
	Discovery                DiscoveryConfiguration                 `json:"discovery"`
	Areas                    map[limitas.AreaName]AreaInfo          `json:"areas"`
	Liquids                  map[db.ServiceType]LiquidConfiguration `json:"liquids"`
	ResourceBehaviors        []ResourceBehavior                     `json:"resource_behavior"`
	RateBehaviors            []RateBehavior                         `json:"rate_behavior"`
	QuotaDistributionConfigs []QuotaDistributionConfiguration       `json:"quota_distribution_configs"`
	MailNotifications        Option[*MailConfiguration]             `json:"mail_notifications"`
}

// GetLiquidConfigurationForType returns the LiquidConfiguration or false.
func (cluster *ClusterConfiguration) GetLiquidConfigurationForType(serviceType db.ServiceType) (LiquidConfiguration, bool) {
	for st, l := range cluster.Liquids {
		if serviceType == st {
			return l, true
		}
	}
	return LiquidConfiguration{}, false
}

// DiscoveryConfiguration describes the method of discovering Keystone domains
// and projects.
type DiscoveryConfiguration struct {
	Method                       string                       `json:"method"`
	ExcludeDomainRx              regexpext.PlainRegexp        `json:"except_domains"`
	IncludeDomainRx              regexpext.PlainRegexp        `json:"only_domains"`
	StaticDiscoveryConfiguration StaticDiscoveryConfiguration `json:"static_config"`
}

// StaticDiscoveryConfiguration appears in type DiscoveryConfiguration.
// It contains configuration for the discovery method "static".
type StaticDiscoveryConfiguration struct {
	Domains  []KeystoneDomain             `json:"domains"`
	Projects map[string][]KeystoneProject `json:"projects"`
}

// FilterDomains applies the configured ExcludeDomainRx and IncludeDomainRx to
// the given list of domains.
func (c DiscoveryConfiguration) FilterDomains(domains []KeystoneDomain) []KeystoneDomain {
	result := make([]KeystoneDomain, 0, len(domains))
	for _, domain := range domains {
		if c.ExcludeDomainRx != "" {
			if c.ExcludeDomainRx.MatchString(domain.Name) {
				continue
			}
		}
		if c.IncludeDomainRx != "" {
			if !c.IncludeDomainRx.MatchString(domain.Name) {
				continue
			}
		}
		result = append(result, domain)
	}
	return result
}

// AreaInfo describes an area that can group services in form of liquids.
// This type appears in type ClusterConfiguration.
type AreaInfo struct {
	DisplayName string `json:"display_name"`
}

// LiquidConfiguration describes a service that is enabled for a certain cluster by means of a corresponding running liquid.
// It holds configurations for how to deal with the service on project level (quota, usage, commitment) as well as cluster level (capacity).
type LiquidConfiguration struct {
	Area limitas.AreaName `json:"area"`

	// FixedCapacityConfiguration and PrometheusCapacityConfiguration are additional means of providing capacity for this
	// service_type besides the liquid.ServiceCapacityReport. All means are not exclusive and can be combined, as long as
	// they don't write capacity to the same liquid.ResourceName.
	FixedCapacityConfiguration      Option[map[liquid.ResourceName]uint64]  `json:"fixed_capacity_values"`
	PrometheusCapacityConfiguration Option[PrometheusCapacityConfiguration] `json:"capacity_values_from_prometheus"`

	// RateLimits describes the global rate limits (all requests for to a backend) and default project level rate limits.
	RateLimits ServiceRateLimitConfiguration `json:"rate_limits"`

	// Use Cluster.CommitmentBehaviorForResource() to access this.
	CommitmentBehaviorPerResource regexpext.ConfigSet[liquid.ResourceName, CommitmentBehavior] `json:"commitment_behavior_per_resource"`
}

// PrometheusCapacityConfiguration appears in type LiquidConfiguration.
type PrometheusCapacityConfiguration struct {
	APIConfig         promquery.Config               `json:"api"`
	Queries           map[liquid.ResourceName]string `json:"queries"`
	AllowZeroCapacity bool                           `json:"allow_zero_capacity"`
}

// ServiceRateLimitConfiguration describes the global and project-level default rate limit configurations for a service.
type ServiceRateLimitConfiguration struct {
	Global         []RateLimitConfiguration `json:"global"`
	ProjectDefault []RateLimitConfiguration `json:"project_default"`
}

// GetGlobalRateLimit returns the global rate limit for a given rate name, or None if no such limit exists.
func (svcRlConfig ServiceRateLimitConfiguration) GetGlobalRateLimit(name liquid.RateName) Option[RateLimitConfiguration] {
	for _, rateCfg := range svcRlConfig.Global {
		if rateCfg.Name == name {
			return Some(rateCfg)
		}
	}
	return None[RateLimitConfiguration]()
}

// GetProjectDefaultRateLimit returns the default project-level rate limit for a given rate name, or None if no such limit exists.
func (svcRlConfig ServiceRateLimitConfiguration) GetProjectDefaultRateLimit(name liquid.RateName) Option[RateLimitConfiguration] {
	for _, rateCfg := range svcRlConfig.ProjectDefault {
		if rateCfg.Name == name {
			return Some(rateCfg)
		}
	}
	return None[RateLimitConfiguration]()
}

// RateLimitConfiguration describes a rate limit configuration.
type RateLimitConfiguration struct {
	Name   liquid.RateName   `json:"name"`
	Unit   limes.Unit        `json:"unit"`
	Limit  uint64            `json:"limit"`
	Window limesrates.Window `json:"window"`
}

// QuotaDistributionConfiguration contains configuration options for specifying
// the QuotaDistributionModel of specific resources.
type QuotaDistributionConfiguration struct {
	FullResourceNameRx regexpext.BoundedRegexp               `json:"resource"`
	Model              limesresources.QuotaDistributionModel `json:"model"`
	// options for AutogrowQuotaDistribution
	Autogrow Option[AutogrowQuotaDistributionConfiguration] `json:"autogrow"`
}

// AutogrowQuotaDistributionConfiguration appears in type QuotaDistributionConfiguration.
type AutogrowQuotaDistributionConfiguration struct {
	AllowQuotaOvercommitUntilAllocatedPercent Option[float64]              `json:"allow_quota_overcommit_until_allocated_percent"`
	ReduceQuotaOvercommitFromAllocatedPercent Option[float64]              `json:"reduce_quota_overcommit_from_allocated_percent"`
	ProjectBaseQuota                          uint64                       `json:"project_base_quota"`
	GrowthMultiplier                          float64                      `json:"growth_multiplier"`
	GrowthMinimum                             uint64                       `json:"growth_minimum"`
	UsageDataRetentionPeriod                  util.MarshalableTimeDuration `json:"usage_data_retention_period"`
}

// MailConfiguration appears in type Configuration.
type MailConfiguration struct {
	Endpoint  string                    `json:"endpoint"`
	Templates MailTemplateConfiguration `json:"templates"`
}

// MailTemplateConfiguration appears in type Configuration.
// It contains the mail template for each notification case.
// The templates will be filled with the details collected from the limes collect job.
type MailTemplateConfiguration struct {
	ConfirmedCommitments   MailTemplate `json:"confirmed_commitments"`
	ExpiringCommitments    MailTemplate `json:"expiring_commitments"`
	TransferredCommitments MailTemplate `json:"transferred_commitments"`
}

// NewClusterFromJSON reads and validates the configuration in the given JSON document.
// Errors are logged and will result in program termination, causing the function to not return.
func NewClusterFromJSON(configBytes []byte, timeNow func() time.Time, dbm *gsql.DB, fillLiquidConnections bool) (cluster *Cluster, errs errext.ErrorSet) {
	var config ClusterConfiguration
	err := json.Unmarshal(configBytes, &config)
	if err != nil {
		errs.Addf("parse configuration: %w", err)
		return nil, errs
	}

	// cannot proceed if the config is not valid
	errs.Append(config.validateConfig())
	if !errs.IsEmpty() {
		return nil, errs
	}

	// inflate the ClusterConfiguration instances into Cluster, thereby validating
	// the existence of the requested liquids and initializing some handy lookup tables
	if config.Discovery.Method == "" {
		// choose default discovery method
		config.Discovery.Method = "list"
	}
	return NewCluster(config, timeNow, dbm, fillLiquidConnections)
}

func (cluster ClusterConfiguration) validateConfig() (errs errext.ErrorSet) {
	missing := func(key string) {
		errs.Addf("missing configuration value: %s", key)
	}

	if len(cluster.AvailabilityZones) == 0 {
		missing("availability_zones[]")
	}
	for idx, az := range cluster.AvailabilityZones {
		if !az.IsReal() {
			errs.Addf("invalid value for availability_zones[%d]: %q is not an acceptable name for a real AZ", idx, az)
		}
	}

	usedAreas := make(map[limitas.AreaName]bool)
	// NOTE: Liquids[].FixedCapacityConfiguration and Liquids[].PrometheusCapacityConfiguration are optional
	var occupiedConversionIdentifiers []ConversionRuleIdentifier
	// sorted for deterministic test order
	for _, serviceType := range slices.Sorted(maps.Keys(cluster.Liquids)) {
		l := cluster.Liquids[serviceType]
		if l.Area == "" {
			missing(fmt.Sprintf("liquids.%s.area", string(serviceType)))
		} else if _, exists := cluster.Areas[l.Area]; !exists {
			errs.Addf(`liquids.%s has area %s which is not defined in areas`, string(serviceType), l.Area)
		}
		usedAreas[l.Area] = true
		serviceIdentifiers := make([]ConversionRuleIdentifier, 0, len(l.CommitmentBehaviorPerResource))
		for idx2, behavior := range l.CommitmentBehaviorPerResource {
			var (
				validationErrs      errext.ErrorSet
				resourceIdentifiers []ConversionRuleIdentifier
			)
			validationErrs, resourceIdentifiers = behavior.Value.Validate(fmt.Sprintf("liquids.%s.commitment_behavior_per_resource[%d]", string(serviceType), idx2), occupiedConversionIdentifiers)
			errs.Append(validationErrs)
			serviceIdentifiers = append(serviceIdentifiers, resourceIdentifiers...)
		}
		occupiedConversionIdentifiers = append(occupiedConversionIdentifiers, serviceIdentifiers...)
	}

	// sorted for deterministic test order
	for _, area := range slices.Sorted(maps.Keys(cluster.Areas)) {
		areaInfo := cluster.Areas[area]
		if areaInfo.DisplayName == "" {
			errs.Addf(`invalid value for areas[%s].display_name: must not be ""`, area)
		}
		if !usedAreas[area] {
			errs.Addf(`areas[%s]: not referenced by any liquids[].area`, area)
		}
	}

	for idx, behavior := range cluster.ResourceBehaviors {
		errs.Append(behavior.Validate(fmt.Sprintf("resource_behavior[%d]", idx)))
	}
	for idx, behavior := range cluster.RateBehaviors {
		errs.Append(behavior.Validate(fmt.Sprintf("rate_behavior[%d]", idx)))
	}

	for idx, qdCfg := range cluster.QuotaDistributionConfigs {
		if qdCfg.FullResourceNameRx == "" {
			missing(fmt.Sprintf(`distribution_model_configs[%d].resource`, idx))
		}

		switch qdCfg.Model {
		case limesresources.AutogrowQuotaDistribution:
			autogrowCfg, ok := qdCfg.Autogrow.Unpack()
			if !ok {
				missing(fmt.Sprintf(`distribution_model_configs[%d].autogrow`, idx))
				break
			}
			if autogrowCfg.GrowthMultiplier < 0 {
				errs.Addf("invalid value for distribution_model_configs[%d].growth_multiplier: %g (must be >= 0)", idx, autogrowCfg.GrowthMultiplier)
			}
			if autogrowCfg.UsageDataRetentionPeriod.Into() == 0 {
				errs.Addf("invalid value for distribution_model_configs[%d].usage_data_retention_period: must not be 0", idx)
			}
			lowerLimit, lowerExists := autogrowCfg.ReduceQuotaOvercommitFromAllocatedPercent.Unpack()
			upperLimit, upperExists := autogrowCfg.AllowQuotaOvercommitUntilAllocatedPercent.Unpack()
			if lowerExists && (lowerLimit < 0 || lowerLimit > 100) {
				errs.Addf("invalid value for distribution_model_configs[%d].reduce_quota_overcommit_from_allocated_percent: must be >= 0 and <= 100", idx)
			}
			if upperExists && (upperLimit < 0 || upperLimit > 100) {
				errs.Addf("invalid value for distribution_model_configs[%d].allow_quota_overcommit_until_allocated_percent: must be >= 0 and <= 100", idx)
			}
			if lowerExists && upperExists && lowerLimit >= upperLimit {
				errs.Addf("invalid value for distribution_model_configs[%d].reduce_quota_overcommit_from_allocated_percent: must be < allow_quota_overcommit_until_allocated_percent", idx)
			}
			if autogrowCfg.ReduceQuotaOvercommitFromAllocatedPercent.IsSome() && autogrowCfg.AllowQuotaOvercommitUntilAllocatedPercent.IsNone() {
				errs.Addf("invalid value for distribution_model_configs[%d].reduce_quota_overcommit_from_allocated_percent: cannot be set without allow_quota_overcommit_until_allocated_percent", idx)
			}
		default:
			errs.Addf("invalid value for distribution_model_configs[%d].model: %q", idx, qdCfg.Model)
		}

		if qdCfg.Model != limesresources.AutogrowQuotaDistribution && qdCfg.Autogrow.IsSome() {
			errs.Addf("invalid value for distribution_model_configs[%d].autogrow: cannot be set for model %q", idx, qdCfg.Model)
		}
	}
	return errs
}
