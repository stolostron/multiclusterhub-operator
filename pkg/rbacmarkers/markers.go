// Copyright Contributors to the Open Cluster Management project

// Package rbacmarkers turns ClusterRole rules into kubebuilder RBAC markers.
package rbacmarkers

import (
	"fmt"
	"strconv"
	"strings"

	rbacv1 "k8s.io/api/rbac/v1"
)

// FromRules returns one //+kubebuilder:rbac marker per rule that names resources.
// Rules with no resources are skipped; non-resource URL rules are not represented
// by this marker form.
func FromRules(rules []rbacv1.PolicyRule) []string {
	lines := []string{}
	for _, rule := range rules {
		if len(rule.Resources) == 0 {
			continue
		}
		for i, group := range rule.APIGroups {
			if group == "" {
				rule.APIGroups[i] = "\"\""
			}
		}
		line := fmt.Sprintf("//+kubebuilder:rbac:groups=%s,resources=%s,verbs=%s",
			joinTokens(rule.APIGroups),
			joinTokens(rule.Resources),
			joinTokens(rule.Verbs),
		)
		lines = append(lines, line)
	}
	return lines
}

// quoteToken quotes a marker value when it contains parser syntax.
//
// controller-gen splits bare marker values on ':'. Constrained-impersonation
// verbs (impersonate:user-info, impersonate-on:serviceaccount:get) are real
// API verbs, so an unquoted value makes `make manifests` fail with
// `expected comma, got ":"` and the chart-sync job never opens a pull request.
func quoteToken(s string) string {
	if strings.ContainsAny(s, ":;,") {
		return strconv.Quote(s)
	}
	return s
}

func joinTokens(parts []string) string {
	quoted := make([]string, len(parts))
	for i, part := range parts {
		quoted[i] = quoteToken(part)
	}
	return strings.Join(quoted, ";")
}
