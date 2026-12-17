// Copyright Contributors to the Open Cluster Management project

/*
Copyright 2021.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"

	admissionregistration "k8s.io/api/admissionregistration/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

const multiclusterHubsResource = "multiclusterhubs"

var (
	blockDeletionResources = []struct {
		Name           string
		GVK            schema.GroupVersionKind
		ExceptionTotal int
		Exceptions     []string
	}{
		{
			Name: "ManagedCluster",
			GVK: schema.GroupVersionKind{
				Group:   "cluster.open-cluster-management.io",
				Version: "v1",
				Kind:    "ManagedClusterList",
			},
			ExceptionTotal: 1,
			Exceptions:     []string{"local-cluster"},
		},
		{
			Name: "MultiClusterObservability",
			GVK: schema.GroupVersionKind{
				Group:   "observability.open-cluster-management.io",
				Version: "v1beta2",
				Kind:    "MultiClusterObservabilityList",
			},
			ExceptionTotal: 0,
			Exceptions:     []string{},
		},
		{
			Name: "DiscoveryConfig",
			GVK: schema.GroupVersionKind{
				Group:   "discovery.open-cluster-management.io",
				Version: "v1",
				Kind:    "DiscoveryConfigList",
			},
			ExceptionTotal: 0,
			Exceptions:     []string{},
		},
		{
			Name: "AgentServiceConfig",
			GVK: schema.GroupVersionKind{
				Group:   "agent-install.openshift.io",
				Version: "v1beta1",
				Kind:    "AgentServiceConfigList",
			},
			ExceptionTotal: 0,
			Exceptions:     []string{},
		},
	}
)

var (
	mchlog      = log.Log.WithName("multiclusterhub-resource")
	Client      client.Client
	authChecker subjectAccessReviewCreator
)

type subjectAccessReviewCreator interface {
	Create(ctx context.Context, sar *authorizationv1.SubjectAccessReview,
		opts metav1.CreateOptions) (*authorizationv1.SubjectAccessReview, error)
}

func (r *MultiClusterHub) SetupWebhookWithManager(mgr ctrl.Manager) error {
	Client = mgr.GetClient()
	clientset, err := kubernetes.NewForConfig(mgr.GetConfig())
	if err != nil {
		return fmt.Errorf("unable to create clientset for MultiClusterHub authorization checks: %w", err)
	}
	authChecker = clientset.AuthorizationV1().SubjectAccessReviews()
	return builder.WebhookManagedBy(mgr, r).
		WithDefaulter(r).
		WithValidator(r).
		Complete()
}

var _ admission.Defaulter[*MultiClusterHub] = &MultiClusterHub{}

// Default implements admission.Defaulter so a webhook will be registered for the type
func (r *MultiClusterHub) Default(ctx context.Context, obj *MultiClusterHub) error {
	mchlog.Info("default", "name", obj.Name)
	return nil
}

//+kubebuilder:webhook:name=multiclusterhub-operator-validating-webhook,path=/validate-operator-open-cluster-management-io-v1-multiclusterhub,mutating=false,failurePolicy=fail,sideEffects=None,groups=operator.open-cluster-management.io,resources=multiclusterhubs,verbs=create;update;delete,versions=v1,name=multiclusterhub.validating-webhook.open-cluster-management.io,admissionReviewVersions={v1,v1beta1}

var _ admission.Validator[*MultiClusterHub] = &MultiClusterHub{}

// ValidateCreate implements admission.Validator so a webhook will be registered for the type
func (r *MultiClusterHub) ValidateCreate(ctx context.Context, obj *MultiClusterHub) (admission.Warnings, error) {
	mchlog.Info("validate create", "Name", obj.Name, "Namespace", obj.Namespace)
	if err := authorizeMCHRequester(ctx); err != nil {
		return nil, err
	}

	multiClusterHubList := &MultiClusterHubList{}
	if err := Client.List(ctx, multiClusterHubList); err != nil {
		return nil, fmt.Errorf("unable to list MultiClusterHubs: %s", err)
	}

	// Prevent two standalone MCH's
	if len(multiClusterHubList.Items) > 0 {
		existingMCH := multiClusterHubList.Items[0]
		return nil, fmt.Errorf("MultiClusterHub in Standalone mode already exists: `%s`", existingMCH.GetName())
	}

	if (obj.Spec.AvailabilityConfig != HABasic) && (obj.Spec.AvailabilityConfig != HAHigh) && (obj.Spec.AvailabilityConfig != "") {
		return nil, fmt.Errorf("invalid AvailabilityConfig given")
	}

	// Validate components
	if obj.Spec.Overrides != nil {
		for _, c := range obj.Spec.Overrides.Components {
			if !ValidComponent(c, MCHComponents) {
				return nil, fmt.Errorf("invalid component config: %s is not a known component", c.Name)
			}
			// Block edge-manager-preview component
			if c.Name == EdgeManagerPreview {
				return nil, fmt.Errorf("Red Hat Edge Manager can now be installed directly from the OpenShift operator hub. " +
					"The tech preview versions included with ACM are no longer supported and cannot be enabled")
			}
		}
	}

	return nil, nil
}

func authorizeMCHRequester(ctx context.Context) error {
	req, err := admission.RequestFromContext(ctx)
	if err != nil {
		return fmt.Errorf("unable to authorize MultiClusterHub create: admission request missing from context")
	}
	if req.UserInfo.Username == "" {
		return fmt.Errorf("unable to authorize MultiClusterHub create: requester identity missing from admission request")
	}
	if authChecker == nil {
		return fmt.Errorf("unable to authorize MultiClusterHub create: SubjectAccessReview client is not configured")
	}

	extra := map[string]authorizationv1.ExtraValue{}
	for k, v := range req.UserInfo.Extra {
		extra[k] = authorizationv1.ExtraValue(v)
	}
	sar := &authorizationv1.SubjectAccessReview{
		Spec: authorizationv1.SubjectAccessReviewSpec{
			User:   req.UserInfo.Username,
			UID:    req.UserInfo.UID,
			Groups: req.UserInfo.Groups,
			Extra:  extra,
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				// Namespace intentionally omitted so namespace RoleBindings cannot satisfy this SAR.
				Verb:     "create",
				Group:    GroupVersion.Group,
				Version:  GroupVersion.Version,
				Resource: multiclusterHubsResource,
			},
		},
	}

	created, err := authChecker.Create(ctx, sar, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("unable to verify authorization to create MultiClusterHub: %w", err)
	}
	if !created.Status.Allowed || created.Status.Denied {
		reason := subjectAccessReviewDenialReason(created.Status)
		mchlog.Info("Denying MultiClusterHub create: requester lacks cluster-scoped create permission",
			"user", req.UserInfo.Username,
			"allowed", created.Status.Allowed,
			"denied", created.Status.Denied,
			"reason", reason,
			"evaluationError", created.Status.EvaluationError)
		return fmt.Errorf(
			"user %q is not authorized to create MultiClusterHub: cluster-scoped permission to "+
				"create %s.%s is required. Namespace-scoped edit/admin access (including "+
				"OLM-aggregated permissions) is not sufficient",
			req.UserInfo.Username, multiclusterHubsResource, GroupVersion.Group)
	}
	return nil
}

func subjectAccessReviewDenialReason(status authorizationv1.SubjectAccessReviewStatus) string {
	if reason := strings.TrimSpace(status.Reason); reason != "" {
		return reason
	}
	if evaluationError := strings.TrimSpace(status.EvaluationError); evaluationError != "" {
		return evaluationError
	}
	return "requester lacks cluster-scoped create permission"
}

// ValidateUpdate implements admission.Validator so a webhook will be registered for the type
func (r *MultiClusterHub) ValidateUpdate(ctx context.Context, oldObj, newObj *MultiClusterHub) (admission.Warnings, error) {
	mchlog.Info("validate update", "Name", newObj.Name, "Namespace", newObj.Namespace)

	if oldObj.Spec.SeparateCertificateManagement != newObj.Spec.SeparateCertificateManagement {
		return nil, fmt.Errorf("updating SeparateCertificateManagement is forbidden")
	}

	if !reflect.DeepEqual(oldObj.Spec.Hive, newObj.Spec.Hive) {
		return nil, fmt.Errorf("hive updates are forbidden")
	}

	if (newObj.Spec.AvailabilityConfig != HABasic) && (newObj.Spec.AvailabilityConfig != HAHigh) && (newObj.Spec.AvailabilityConfig != "") {
		return nil, fmt.Errorf("invalid AvailabilityConfig given")
	}

	// Validate components
	if newObj.Spec.Overrides != nil {
		for _, c := range newObj.Spec.Overrides.Components {
			if !ValidComponent(c, MCHComponents) {
				return nil, fmt.Errorf("invalid componentconfig: %s is not a known component", c.Name)
			}
			// Block enabling edge-manager-preview component (allow if already enabled)
			if c.Name == EdgeManagerPreview && c.Enabled && !oldObj.Enabled(EdgeManagerPreview) {
				return nil, fmt.Errorf("Red Hat Edge Manager can now be installed directly from the OpenShift operator hub. " +
					"The tech preview versions included with ACM are no longer supported and cannot be enabled")
			}
		}
	}

	return nil, nil
}

var cfg *rest.Config

// ValidateDelete implements admission.Validator so a webhook will be registered for the type
func (r *MultiClusterHub) ValidateDelete(ctx context.Context, obj *MultiClusterHub) (admission.Warnings, error) {
	mchlog.Info("validate delete", "Name", obj.Name, "Namespace", obj.Namespace)

	if val, ok := os.LookupEnv("ENV_TEST"); !ok || val == "false" {
		var err error
		cfg, err = config.GetConfig()
		if err != nil {
			return nil, err
		}
	}

	c, err := discovery.NewDiscoveryClientForConfig(cfg)
	if err != nil {
		return nil, err
	}

	for _, resource := range blockDeletionResources {
		list := &unstructured.UnstructuredList{}
		list.SetGroupVersionKind(resource.GVK)
		err := discovery.ServerSupportsVersion(c, list.GroupVersionKind().GroupVersion())
		if err == nil {
			// List all resources
			if err := Client.List(ctx, list); err != nil {
				return nil, fmt.Errorf("unable to list %s: %s", resource.Name, err)
			}
			// If there are any unexpected resources, deny deletion
			if len(list.Items) > resource.ExceptionTotal {
				return nil, fmt.Errorf("cannot delete MultiClusterHub resource because %s resource(s) exist", resource.Name)
			}
			// if exception resources are present, check if they are the same as the exception resources
			if resource.ExceptionTotal > 0 {
				for _, item := range list.Items {
					if !contains(resource.Exceptions, item.GetName()) {
						return nil, fmt.Errorf("cannot delete MultiClusterHub resource because %s resource(s) exist", resource.Name)
					}
				}
			}
		}
	}
	return nil, nil
}

// ValidatingWebhook returns the ValidatingWebhookConfiguration used for the multiclusterhub
// linked to a service in the provided namespace
func ValidatingWebhook(namespace string) *admissionregistration.ValidatingWebhookConfiguration {
	fail := admissionregistration.Fail
	none := admissionregistration.SideEffectClassNone
	path := "/validate-operator-open-cluster-management-io-v1-multiclusterhub"
	return &admissionregistration.ValidatingWebhookConfiguration{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admissionregistration.k8s.io/v1",
			Kind:       "ValidatingWebhookConfiguration",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:        "multiclusterhub-operator-validating-webhook",
			Annotations: map[string]string{"service.beta.openshift.io/inject-cabundle": "true"},
		},
		Webhooks: []admissionregistration.ValidatingWebhook{
			{
				AdmissionReviewVersions: []string{
					"v1",
					"v1beta1",
				},
				Name: "multiclusterhub.validating-webhook.open-cluster-management.io",
				ClientConfig: admissionregistration.WebhookClientConfig{
					Service: &admissionregistration.ServiceReference{
						Name:      "multiclusterhub-operator-webhook",
						Namespace: namespace,
						Path:      &path,
					},
				},
				FailurePolicy: &fail,
				Rules: []admissionregistration.RuleWithOperations{
					{
						Rule: admissionregistration.Rule{
							APIGroups:   []string{GroupVersion.Group},
							APIVersions: []string{GroupVersion.Version},
							Resources:   []string{"multiclusterhubs"},
						},
						Operations: []admissionregistration.OperationType{
							admissionregistration.Create,
							admissionregistration.Update,
							admissionregistration.Delete,
						},
					},
				},
				SideEffects: &none,
			},
		},
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
