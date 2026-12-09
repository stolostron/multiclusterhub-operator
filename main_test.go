// Copyright Contributors to the Open Cluster Management project

package main

import (
	"context"
	"testing"

	configv1 "github.com/openshift/api/config/v1"
	"github.com/openshift/api/features"
	"github.com/stolostron/multiclusterhub-operator/pkg/utils"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestConfigureWebhookServerTLS(t *testing.T) {
	tests := []struct {
		name            string
		webhooksEnabled bool
		groups          []configv1.TLSGroup
		wantErr         bool
		wantServer      bool
	}{
		{
			name:            "disabled webhooks skip invalid TLS group validation",
			webhooksEnabled: false,
			groups:          []configv1.TLSGroup{"future-group"},
		},
		{
			name:            "enabled webhooks reject unusable configured groups",
			webhooksEnabled: true,
			groups:          []configv1.TLSGroup{"future-group"},
			wantErr:         true,
		},
		{
			name:            "enabled webhooks configure usable groups",
			webhooksEnabled: true,
			groups:          []configv1.TLSGroup{configv1.TLSGroupSecP256r1},
			wantServer:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(utils.UnitTestEnvVar, "false")
			mgrOptions := &ctrl.Options{}
			err := configureWebhookServerTLS(context.Background(), webhookTLSFakeClient(t, tt.groups), mgrOptions, tt.webhooksEnabled)
			if (err != nil) != tt.wantErr {
				t.Fatalf("configureWebhookServerTLS() error = %v, wantErr %v", err, tt.wantErr)
			}
			if got := mgrOptions.WebhookServer != nil; got != tt.wantServer {
				t.Errorf("WebhookServer configured = %v, want %v", got, tt.wantServer)
			}
		})
	}
}

func webhookTLSFakeClient(t *testing.T, groups []configv1.TLSGroup) client.Client {
	t.Helper()

	scheme := runtime.NewScheme()
	if err := configv1.AddToScheme(scheme); err != nil {
		t.Fatalf("add config API to scheme: %v", err)
	}

	const payloadVersion = "4.20.0"
	apiServer := &configv1.APIServer{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Spec: configv1.APIServerSpec{
			TLSSecurityProfile: &configv1.TLSSecurityProfile{
				Type: configv1.TLSProfileCustomType,
				Custom: &configv1.CustomTLSProfile{TLSProfileSpec: configv1.TLSProfileSpec{
					MinTLSVersion: configv1.VersionTLS12,
					Groups:        groups,
				}},
			},
		},
	}
	clusterVersion := &configv1.ClusterVersion{
		ObjectMeta: metav1.ObjectMeta{Name: "version"},
		Status: configv1.ClusterVersionStatus{
			Desired: configv1.Release{Version: payloadVersion},
		},
	}
	featureGate := &configv1.FeatureGate{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster"},
		Status: configv1.FeatureGateStatus{FeatureGates: []configv1.FeatureGateDetails{{
			Version: payloadVersion,
			Enabled: []configv1.FeatureGateAttributes{{Name: features.FeatureGateTLSGroupPreferences}},
		}}},
	}

	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(apiServer, clusterVersion, featureGate).Build()
}
