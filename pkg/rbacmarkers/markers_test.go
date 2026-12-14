// Copyright Contributors to the Open Cluster Management project

package rbacmarkers

import (
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
)

func TestFromRulesQuotesMarkerSyntax(t *testing.T) {
	rules := []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			Resources: []string{"users", "groups", "serviceaccounts"},
			Verbs:     []string{"impersonate"},
		},
		{
			APIGroups: []string{"authentication.k8s.io"},
			Resources: []string{"serviceaccounts"},
			Verbs:     []string{"impersonate:serviceaccount"},
		},
		{
			APIGroups: []string{"authentication.k8s.io"},
			Resources: []string{"users", "groups"},
			Verbs:     []string{"impersonate:user-info"},
		},
		{
			APIGroups: []string{"authentication.k8s.io"},
			Resources: []string{"userextras/*"},
			Verbs:     []string{"impersonate", "impersonate:user-info"},
		},
		{
			APIGroups: []string{"clusterview.open-cluster-management.io"},
			Resources: []string{"userpermissions"},
			Verbs:     []string{"impersonate-on:serviceaccount:get", "impersonate-on:user-info:get"},
		},
		{
			Verbs:           []string{"get"},
			NonResourceURLs: []string{"/healthz"},
		},
	}

	got := FromRules(rules)
	want := []string{
		`//+kubebuilder:rbac:groups="",resources=users;groups;serviceaccounts,verbs=impersonate`,
		`//+kubebuilder:rbac:groups=authentication.k8s.io,resources=serviceaccounts,verbs="impersonate:serviceaccount"`,
		`//+kubebuilder:rbac:groups=authentication.k8s.io,resources=users;groups,verbs="impersonate:user-info"`,
		`//+kubebuilder:rbac:groups=authentication.k8s.io,resources=userextras/*,verbs=impersonate;"impersonate:user-info"`,
		`//+kubebuilder:rbac:groups=clusterview.open-cluster-management.io,resources=userpermissions,verbs="impersonate-on:serviceaccount:get";"impersonate-on:user-info:get"`,
	}

	if len(got) != len(want) {
		t.Fatalf("FromRules() returned %d lines, want %d\n%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d\n got %s\nwant %s", i, got[i], want[i])
		}
	}
}
