// Copyright Contributors to the Open Cluster Management project

package controllers

import (
	"context"
	"testing"

	operatorv1 "github.com/stolostron/multiclusterhub-operator/api/v1"
	"github.com/stolostron/multiclusterhub-operator/pkg/utils"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestEnsureComponentNamespaces_DSF(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("register core API types: %v", err)
	}

	pullSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "pull-secret", Namespace: "open-cluster-management"},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{}}`)},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pullSecret).Build()
	reconciler := &MultiClusterHubReconciler{Client: client}
	hub := &operatorv1.MultiClusterHub{
		ObjectMeta: metav1.ObjectMeta{Name: "mch", Namespace: "open-cluster-management"},
		Spec: operatorv1.MultiClusterHubSpec{
			ImagePullSecret: pullSecret.Name,
			Overrides: &operatorv1.Overrides{Components: []operatorv1.ComponentConfig{{
				Name: operatorv1.DynamicScoringFrameworkPreview, Enabled: true,
			}}},
		},
	}

	result, err := reconciler.ensureComponentNamespaces(hub)
	if err != nil {
		t.Fatalf("ensure DSF namespace: %v", err)
	}
	if result.RequeueAfter == 0 {
		t.Fatal("expected reconcile to wait for newly created namespace to become Active")
	}

	namespace := &corev1.Namespace{}
	if err := client.Get(context.Background(), clientKey(utils.DynamicScoringNamespace), namespace); err != nil {
		t.Fatalf("get DSF namespace: %v", err)
	}
	if namespace.Labels["installer.name"] != hub.Name || namespace.Labels["installer.namespace"] != hub.Namespace {
		t.Fatalf("new namespace missing installer ownership labels: %v", namespace.Labels)
	}

	namespace.Status.Phase = corev1.NamespaceActive
	if err := client.Status().Update(context.Background(), namespace); err != nil {
		t.Fatalf("mark DSF namespace Active: %v", err)
	}

	result, err = reconciler.ensureComponentNamespaces(hub)
	if err != nil {
		t.Fatalf("ensure DSF namespace and pull secret after activation: %v", err)
	}
	if result != (ctrl.Result{}) {
		t.Fatalf("expected no requeue after namespace activation, got %+v", result)
	}

	copy := &corev1.Secret{}
	if err := client.Get(context.Background(), clientKeyInNamespace(pullSecret.Name, utils.DynamicScoringNamespace), copy); err != nil {
		t.Fatalf("get copied DSF pull secret: %v", err)
	}
	if string(copy.Data[corev1.DockerConfigJsonKey]) != string(pullSecret.Data[corev1.DockerConfigJsonKey]) {
		t.Fatal("DSF pull-secret data does not match MCH pull secret")
	}
}

func TestEnsureComponentNamespaces_DSFDoesNotAdoptExistingNamespace(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("register core API types: %v", err)
	}

	existingNamespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: utils.DynamicScoringNamespace},
		Status:     corev1.NamespaceStatus{Phase: corev1.NamespaceActive},
	}
	client := fake.NewClientBuilder().WithScheme(scheme).WithObjects(existingNamespace).Build()
	reconciler := &MultiClusterHubReconciler{Client: client}
	hub := &operatorv1.MultiClusterHub{
		ObjectMeta: metav1.ObjectMeta{Name: "mch", Namespace: "open-cluster-management"},
		Spec: operatorv1.MultiClusterHubSpec{Overrides: &operatorv1.Overrides{Components: []operatorv1.ComponentConfig{{
			Name: operatorv1.DynamicScoringFrameworkPreview, Enabled: true,
		}}}},
	}

	if result, err := reconciler.ensureComponentNamespaces(hub); err != nil || result != (ctrl.Result{}) {
		t.Fatalf("ensure existing DSF namespace = (%+v, %v), want empty result and nil error", result, err)
	}

	if err := client.Get(context.Background(), clientKey(utils.DynamicScoringNamespace), existingNamespace); err != nil {
		t.Fatalf("get existing DSF namespace: %v", err)
	}
	if _, managed := existingNamespace.Labels["installer.name"]; managed {
		t.Fatalf("existing namespace unexpectedly adopted: %v", existingNamespace.Labels)
	}
}

func clientKey(name string) types.NamespacedName {
	return types.NamespacedName{Name: name}
}

func clientKeyInNamespace(name, namespace string) types.NamespacedName {
	return types.NamespacedName{Name: name, Namespace: namespace}
}
