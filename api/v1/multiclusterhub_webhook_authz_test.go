// Copyright Contributors to the Open Cluster Management project

package v1

import (
	"context"
	"errors"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type fakeMCHSARCreator struct {
	allowed  bool
	denied   bool
	err      error
	captured *authorizationv1.SubjectAccessReview
}

func (f *fakeMCHSARCreator) Create(_ context.Context, sar *authorizationv1.SubjectAccessReview,
	_ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
	f.captured = sar
	if f.err != nil {
		return nil, f.err
	}
	result := sar.DeepCopy()
	result.Status.Allowed = f.allowed
	result.Status.Denied = f.denied
	return result, nil
}

func mchSARContext(username string) context.Context {
	return admission.NewContextWithRequest(context.Background(), admission.Request{
		AdmissionRequest: admissionv1.AdmissionRequest{
			UserInfo: authenticationv1.UserInfo{Username: username},
		},
	})
}

func TestAuthorizeMCHRequester(t *testing.T) {
	original := authChecker
	t.Cleanup(func() { authChecker = original })

	t.Run("allows cluster-scoped create permission", func(t *testing.T) {
		fake := &fakeMCHSARCreator{allowed: true}
		authChecker = fake
		if err := authorizeMCHRequester(mchSARContext("cluster-installer")); err != nil {
			t.Fatalf("expected cluster-scoped installer to be allowed: %v", err)
		}
		if fake.captured == nil || fake.captured.Spec.ResourceAttributes == nil {
			t.Fatal("expected SubjectAccessReview with resource attributes")
		}
		attrs := fake.captured.Spec.ResourceAttributes
		if attrs.Namespace != "" || attrs.Verb != "create" || attrs.Group != GroupVersion.Group || attrs.Resource != multiclusterHubsResource {
			t.Errorf("unexpected SubjectAccessReview resource attributes: %+v", attrs)
		}
	})

	t.Run("denies namespace-only permissions", func(t *testing.T) {
		authChecker = &fakeMCHSARCreator{}
		if err := authorizeMCHRequester(mchSARContext("namespace-editor")); err == nil {
			t.Fatal("expected namespace-only requester to be denied")
		}
	})

	t.Run("fails closed on SubjectAccessReview error", func(t *testing.T) {
		authChecker = &fakeMCHSARCreator{err: errors.New("API unavailable")}
		if err := authorizeMCHRequester(mchSARContext("installer")); err == nil {
			t.Fatal("expected authorization error")
		}
	})

	t.Run("fails closed when admission request is missing", func(t *testing.T) {
		authChecker = &fakeMCHSARCreator{allowed: true}
		if err := authorizeMCHRequester(context.Background()); err == nil {
			t.Fatal("expected missing admission request to be denied")
		}
	})

	t.Run("fails closed when requester identity is missing", func(t *testing.T) {
		authChecker = &fakeMCHSARCreator{allowed: true}
		if err := authorizeMCHRequester(mchSARContext("")); err == nil {
			t.Fatal("expected missing requester identity to be denied")
		}
	})

	t.Run("fails closed when SAR client is missing", func(t *testing.T) {
		authChecker = nil
		if err := authorizeMCHRequester(mchSARContext("installer")); err == nil {
			t.Fatal("expected missing SAR client to be denied")
		}
	})
}
