// Copyright Contributors to the Open Cluster Management project

package v1

import (
	"context"
	"fmt"
	"testing"

	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type fakeSARCreator struct {
	allowed  bool
	denied   bool
	reason   string
	err      error
	captured *authorizationv1.SubjectAccessReview
}

func (f *fakeSARCreator) Create(_ context.Context, sar *authorizationv1.SubjectAccessReview,
	_ metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error) {
	f.captured = sar
	if f.err != nil {
		return nil, f.err
	}
	out := sar.DeepCopy()
	out.Status = authorizationv1.SubjectAccessReviewStatus{
		Allowed: f.allowed,
		Denied:  f.denied,
		Reason:  f.reason,
	}
	return out, nil
}

func ctxWithUser(username string, groups ...string) context.Context {
	req := admission.Request{
		AdmissionRequest: admissionv1.AdmissionRequest{
			UserInfo: authenticationv1.UserInfo{
				Username: username,
				Groups:   groups,
			},
		},
	}
	return admission.NewContextWithRequest(context.Background(), req)
}

func TestAuthorizeMCHRequester(t *testing.T) {
	orig := authChecker
	t.Cleanup(func() { authChecker = orig })

	t.Run("allows cluster-scoped create permission", func(t *testing.T) {
		f := &fakeSARCreator{allowed: true}
		authChecker = f
		if err := authorizeMCHRequester(ctxWithUser("cluster-admin-user", "system:cluster-admins")); err != nil {
			t.Fatalf("expected authorization to succeed, got: %v", err)
		}
		if f.captured == nil || f.captured.Spec.ResourceAttributes == nil {
			t.Fatal("expected a SubjectAccessReview with ResourceAttributes")
		}
		ra := f.captured.Spec.ResourceAttributes
		if ra.Namespace != "" {
			t.Errorf("expected cluster-scoped SAR (empty namespace), got %q", ra.Namespace)
		}
		if ra.Verb != "create" || ra.Resource != multiclusterHubsResource || ra.Group != GroupVersion.Group {
			t.Errorf("unexpected SAR resource attributes: %+v", ra)
		}
		if f.captured.Spec.User != "cluster-admin-user" {
			t.Errorf("expected SAR user %q, got %q", "cluster-admin-user", f.captured.Spec.User)
		}
	})

	t.Run("denies namespace-only requester", func(t *testing.T) {
		authChecker = &fakeSARCreator{allowed: false, reason: "no cluster-scoped grant"}
		if err := authorizeMCHRequester(ctxWithUser("tenant-user")); err == nil {
			t.Fatal("expected authorization to be denied")
		}
	})

	t.Run("denies explicit deny even when allowed", func(t *testing.T) {
		authChecker = &fakeSARCreator{allowed: true, denied: true, reason: "explicitly denied"}
		if err := authorizeMCHRequester(ctxWithUser("tenant-user")); err == nil {
			t.Fatal("expected authorization to be denied when Status.Denied is true")
		}
	})

	t.Run("fails closed on SAR error", func(t *testing.T) {
		authChecker = &fakeSARCreator{err: fmt.Errorf("apiserver unavailable")}
		if err := authorizeMCHRequester(ctxWithUser("tenant-user")); err == nil {
			t.Fatal("expected authorization to fail closed")
		}
	})

	t.Run("fails closed without admission request", func(t *testing.T) {
		f := &fakeSARCreator{allowed: false}
		authChecker = f
		if err := authorizeMCHRequester(context.Background()); err == nil {
			t.Fatal("expected authorization to fail without an admission request")
		}
		if f.captured != nil {
			t.Error("expected no SAR when the admission request is missing")
		}
	})

	t.Run("fails closed without requester identity", func(t *testing.T) {
		f := &fakeSARCreator{allowed: false}
		authChecker = f
		if err := authorizeMCHRequester(ctxWithUser("")); err == nil {
			t.Fatal("expected authorization to fail without requester identity")
		}
		if f.captured != nil {
			t.Error("expected no SAR when requester identity is empty")
		}
	})

	t.Run("fails closed without checker", func(t *testing.T) {
		authChecker = nil
		if err := authorizeMCHRequester(ctxWithUser("tenant-user")); err == nil {
			t.Fatal("expected authorization to fail without a SAR client")
		}
	})
}

func TestSubjectAccessReviewDenialReason(t *testing.T) {
	tests := []struct {
		name   string
		status authorizationv1.SubjectAccessReviewStatus
		want   string
	}{
		{
			name:   "uses SAR reason",
			status: authorizationv1.SubjectAccessReviewStatus{Reason: "no matching rule"},
			want:   "no matching rule",
		},
		{
			name:   "falls back to evaluation error",
			status: authorizationv1.SubjectAccessReviewStatus{EvaluationError: "authorization cache unavailable"},
			want:   "authorization cache unavailable",
		},
		{
			name:   "uses generic reason when SAR details are empty",
			status: authorizationv1.SubjectAccessReviewStatus{},
			want:   "requester lacks cluster-scoped create permission",
		},
		{
			name: "prefers SAR reason over evaluation error",
			status: authorizationv1.SubjectAccessReviewStatus{
				Reason:          "no matching rule",
				EvaluationError: "authorization cache unavailable",
			},
			want: "no matching rule",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := subjectAccessReviewDenialReason(tt.status); got != tt.want {
				t.Errorf("subjectAccessReviewDenialReason() = %q, want %q", got, tt.want)
			}
		})
	}
}
