// SPDX-FileCopyrightText: 2026 SAP SE or an SAP affiliate company
// SPDX-License-Identifier: Apache-2.0

package reports_v2

import (
	"fmt"
	"strings"

	resourcesv2 "github.com/sapcc/go-api-declarations/limitas/resources"
)

// EvalClusterResourceExtraProps can validate resourcesv2.ClusterReportOptions and
// remove unchecked options tagged in the following style, named
// similarly to the opts query string param from the sql string:
// $with_[opt]{{[optional sql]}}
// If the option is checked (true), the [optional sql] is retained.
// If an unknown [opt] is found, the function panics.
func EvalClusterResourceExtraProps(sql string, opts resourcesv2.ClusterReportOptions) string {
	optSettings := map[string]bool{
		"commitment_stats": opts.WithCommitmentStats,
		"timing":           opts.WithTiming,
		"subcapacities":    opts.WithSubcapacities,
	}
	return handleProps(sql, optSettings)
}

// EvalDomainResourceExtraProps works like EvalClusterResourceExtraProps but with
// resourcesv2.DomainReportOptions.
func EvalDomainResourceExtraProps(sql string, opts resourcesv2.DomainReportOptions) string {
	optSettings := map[string]bool{
		"commitment_stats": opts.WithCommitmentStats,
	}
	return handleProps(sql, optSettings)
}

// EvalProjectResourceExtraProps works like EvalClusterResourceExtraProps but with
// resourcesv2.ProjectReportOptions.
func EvalProjectResourceExtraProps(sql string, opts resourcesv2.ProjectReportOptions) string {
	optSettings := map[string]bool{
		"constraints":      opts.WithConstraints,
		"commitment_stats": opts.WithCommitmentStats,
		"timing":           opts.WithTiming,
		"subresources":     opts.WithSubresources,
		"historical_usage": opts.WithHistoricalUsage,
	}
	return handleProps(sql, optSettings)
}

// EvalCommitmentListExtraProps works like EvalClusterResourceExtraProps but with
// resourcesv2.CommitmentListOptions.
func EvalCommitmentListExtraProps(sql string, opts resourcesv2.CommitmentListOptions) string {
	optSettings := map[string]bool{
		"obsolete": opts.WithObsolete,
		"public":   opts.OnlyPublic,
	}
	return handleProps(sql, optSettings)
}

// handleProps is the generic, unexported function which takes an array of
// optStrings and does the replacement according to the chosen options.
// It panics when $with_[opt]{{...}} or $without_[opt]{{...}} is found in the sql string, but not in the optSettings map.
// It counts nested {{ and }} to find the correct matching closing delimiter.
func handleProps(sql string, optSettings map[string]bool) string {
	for {
		// find start of next $with_foo{{...}} or $without_foo{{...}} block
		var (
			idx1      = strings.Index(sql, "$with_")
			idx2      = strings.Index(sql, "$without_")
			idx       int
			operation string
		)
		switch {
		case idx1 == -1 && idx2 == -1:
			// no more replacements need to be performed
			return sql
		case idx2 == -1 || (idx1 != -1 && idx1 < idx2):
			idx = idx1
			operation = "$with_"
		default:
			idx = idx2
			operation = "$without_"
		}

		// find option name after "$with_" or "$without_"
		nameEnd := strings.Index(sql[idx:], "{{")
		optName := sql[idx+len(operation) : idx+nameEnd]
		contentStart := idx + nameEnd + 2

		// find matching }} by counting nested braces
		depth, pos := 1, contentStart
		for pos < len(sql)-1 && depth > 0 {
			switch {
			case sql[pos] == '{' && sql[pos+1] == '{':
				depth++
				pos += 2
			case sql[pos] == '}' && sql[pos+1] == '}':
				depth--
				pos += 2
			default:
				pos++
			}
		}

		checked, ok := optSettings[optName]
		if !ok {
			panic(fmt.Sprintf("unknown %s option: %s", operation, optName))
		}
		if checked == (operation == "$with_") {
			sql = sql[:idx] + sql[contentStart:pos-2] + sql[pos:]
		} else {
			sql = sql[:idx] + sql[pos:]
		}
	}
}
