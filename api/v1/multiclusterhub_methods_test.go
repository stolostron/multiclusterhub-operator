package v1

import (
	"reflect"
	"testing"

	backplanev1 "github.com/stolostron/backplane-operator/api/v1"
)

func TestMCEComponentsAreBackplaneComponents(t *testing.T) {
	backplaneComponents := make(map[string]struct{}, len(backplanev1.AllComponents))
	for _, component := range backplanev1.AllComponents {
		backplaneComponents[component] = struct{}{}
	}

	for _, component := range MCEComponents {
		target := MCEComponentName(component)
		if _, found := backplaneComponents[target]; !found {
			t.Errorf("MCE component %q maps to invalid backplane component %q", component, target)
		}
	}
}

func TestMCEComponentsDoNotUseMCHComponentNames(t *testing.T) {
	mchComponents := make(map[string]struct{}, len(MCHComponents))
	for _, component := range MCHComponents {
		mchComponents[component] = struct{}{}
	}

	for _, component := range MCEComponents {
		if _, found := mchComponents[component]; found {
			t.Errorf("MCE component %q collides with an MCH component", component)
		}
	}
}

func TestMCEComponentsExposeCAPKOnlyAsPreview(t *testing.T) {
	previewFound := false
	for _, component := range MCEComponents {
		if component == MCEClusterAPIProviderKubeVirtPreview {
			previewFound = true
		}
		if component == "cluster-api-provider-kubevirt" {
			t.Error("MCEComponents must not expose the stable CAPK component")
		}
	}
	if !previewFound {
		t.Error("MCEComponents must expose the Tech Preview CAPK component")
	}
}

func TestMultiClusterHub_Prune(t *testing.T) {
	tests := []struct {
		name      string
		have      []ComponentConfig
		component string
		want      bool
		want2     []ComponentConfig
	}{
		{
			name: "solo component pruned",
			have: []ComponentConfig{
				{Name: ManagementIngress, Enabled: true},
			},
			component: ManagementIngress,
			want:      true,
			want2:     []ComponentConfig{},
		},
		{
			name: "component pruned",
			have: []ComponentConfig{
				{Name: ClusterLifecycle, Enabled: true},
				{Name: ManagementIngress, Enabled: true},
				{Name: Search, Enabled: true},
			},
			component: ManagementIngress,
			want:      true,
			want2: []ComponentConfig{
				{Name: ClusterLifecycle, Enabled: true},
				{Name: Search, Enabled: true},
			},
		},
		{
			name: "nothing to prune",
			have: []ComponentConfig{
				{Name: ClusterLifecycle, Enabled: true},
				{Name: Search, Enabled: true},
			},
			component: ManagementIngress,
			want:      false,
			want2: []ComponentConfig{
				{Name: ClusterLifecycle, Enabled: true},
				{Name: Search, Enabled: true},
			},
		},
		{
			name:      "nil list",
			have:      nil,
			component: ManagementIngress,
			want:      false,
			want2:     nil,
		},
	}
	for _, tt := range tests {
		mch := &MultiClusterHub{
			Spec: MultiClusterHubSpec{
				Overrides: &Overrides{
					Components: tt.have,
				},
			},
		}
		t.Run(tt.name, func(t *testing.T) {
			got := mch.Prune(tt.component)
			if got != tt.want {
				t.Errorf("MultiClusterHub.Prune() = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(mch.Spec.Overrides.Components, tt.want2) {
				t.Errorf("MultiClusterHub.Prune() = %v, want %v", mch.Spec.Overrides.Components, tt.want2)
			}
		})
	}
}

func TestGetDisabledComponents(t *testing.T) {
	tests := []struct {
		name      string
		component string
		want      bool
		want2     int
	}{
		{
			name:      "default disabled components",
			component: ClusterBackup,
			want:      true,
			want2:     6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disabledComponents, err := GetDefaultDisabledComponents()

			if err != nil {
				t.Errorf("GetDefaultDisabledComponents() = %v, want: %v", err.Error(), nil)
			}

			pass := false
			for _, c := range disabledComponents {
				if c == tt.component {
					pass = true
				}
			}

			if !pass {
				t.Errorf("GetDefaultDisabledComponents() = %v, want: %v", pass, tt.want)
			}

			if len(disabledComponents) != tt.want2 {
				t.Errorf("GetDefaultDisabledComponents() = %v, want: %v", len(disabledComponents), tt.want2)
			}
		})
	}
}

func TestGetClusterManagementAddonName(t *testing.T) {
	tests := []struct {
		name      string
		component string
		want      string
	}{
		{
			name:      "submariner ClusterManagementAddOn",
			component: SubmarinerAddon,
			want:      "submariner",
		},
		{
			name:      "unknown ClusterManagementAddOn",
			component: "unknown",
			want:      "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := GetClusterManagementAddonName(tt.component)
			if err != nil && tt.component != "unknown" {
				t.Errorf("GetClusterManagementAddonName(%v) = %v, want: %v", tt.component, err.Error(), tt.want)
			}

			if got != tt.want {
				t.Errorf("GetClusterManagementAddonName(%v) = %v, want: %v", tt.component, got, tt.want)
			}
		})
	}
}
