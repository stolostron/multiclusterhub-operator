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

// fakeSARCreator is a test double for subjectAccessReviewCreator. It records the SAR it was
// handed and returns a canned decision (or error), letting tests assert both the request shape
// and the resulting authorization behavior.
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
	// Preserve and restore the package-level checker to avoid cross-test contamination.
	orig := authChecker
	t.Cleanup(func() { authChecker = orig })

	t.Run("allows requester with cluster-scoped create permission", func(t *testing.T) {
		f := &fakeSARCreator{allowed: true}
		authChecker = f

		err := authorizeMCHRequester(ctxWithUser("cluster-admin-user", "system:cluster-admins"))
		if err != nil {
			t.Fatalf("expected authorization to succeed, got: %v", err)
		}

		// The SAR must be cluster-scoped (no namespace) so a namespace RoleBinding can't satisfy it.
		if f.captured == nil {
			t.Fatal("expected a SubjectAccessReview to be created")
		}
		ra := f.captured.Spec.ResourceAttributes
		if ra == nil {
			t.Fatal("expected ResourceAttributes to be set")
		}
		if ra.Namespace != "" {
			t.Errorf("expected cluster-scoped SAR (empty namespace), got namespace %q", ra.Namespace)
		}
		if ra.Verb != "create" || ra.Resource != multiclusterHubsResource || ra.Group != GroupVersion.Group {
			t.Errorf("unexpected SAR resource attributes: %+v", ra)
		}
		if f.captured.Spec.User != "cluster-admin-user" {
			t.Errorf("expected SAR user %q, got %q", "cluster-admin-user", f.captured.Spec.User)
		}
	})

	t.Run("denies namespace-only edit/admin requester", func(t *testing.T) {
		f := &fakeSARCreator{allowed: false, reason: "no cluster-scoped grant"}
		authChecker = f

		err := authorizeMCHRequester(ctxWithUser("tenant-user"))
		if err == nil {
			t.Fatal("expected authorization to be denied for namespace-only requester")
		}
	})

	t.Run("denies when explicitly denied even if allowed is true", func(t *testing.T) {
		f := &fakeSARCreator{allowed: true, denied: true, reason: "explicitly denied"}
		authChecker = f

		err := authorizeMCHRequester(ctxWithUser("tenant-user"))
		if err == nil {
			t.Fatal("expected authorization to be denied when Status.Denied is true")
		}
	})

	t.Run("fails closed on SAR error", func(t *testing.T) {
		f := &fakeSARCreator{err: fmt.Errorf("apiserver unavailable")}
		authChecker = f

		err := authorizeMCHRequester(ctxWithUser("tenant-user"))
		if err == nil {
			t.Fatal("expected authorization to fail closed when the SAR call errors")
		}
	})

	t.Run("fails closed when no admission request is in context", func(t *testing.T) {
		f := &fakeSARCreator{allowed: false}
		authChecker = f

		// A create request without requester identity cannot be authorized safely.
		err := authorizeMCHRequester(context.Background())
		if err == nil {
			t.Fatal("expected authorization to fail when no admission request is in context")
		}
		if f.captured != nil {
			t.Error("expected no SAR to be issued when there is no admission request")
		}
	})

	t.Run("fails closed when user info is empty", func(t *testing.T) {
		f := &fakeSARCreator{allowed: false}
		authChecker = f

		err := authorizeMCHRequester(ctxWithUser(""))
		if err == nil {
			t.Fatal("expected authorization to fail when requester identity is empty")
		}
		if f.captured != nil {
			t.Error("expected no SAR to be issued when user info is empty")
		}
	})

	t.Run("fails closed when no checker is configured", func(t *testing.T) {
		authChecker = nil

		err := authorizeMCHRequester(ctxWithUser("tenant-user"))
		if err == nil {
			t.Fatal("expected authorization to fail when no SubjectAccessReview client is configured")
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
