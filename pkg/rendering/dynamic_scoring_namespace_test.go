package renderer

import (
	"os"
	"testing"

	v1 "github.com/stolostron/multiclusterhub-operator/api/v1"
	"github.com/stolostron/multiclusterhub-operator/pkg/utils"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestDynamicScoringChartsUseFixedNamespace guards against regressions in
// the dynamic-scoring-framework / dynamic-scoring-sample-scorer charts'
// namespace handling. Both charts install into a dedicated namespace
// (utils.DynamicScoringNamespace) rather than mch.Namespace, via the
// installer-dev-tools 'fixed-namespace' chart-config option. That only
// works if every namespace-scoped resource the chart renders is actually
// hardcoded to the fixed literal -- this renderer always sets
// .Values.global.namespace to mch.Namespace, so any resource relying on
// the chart's own `{{ default "<literal>" .Values.global.namespace }}`
// templating (or on this renderer's implicit per-kind namespace stamping,
// see renderTemplates) silently lands in mch.Namespace instead.
//
// This exact bug was found three times while building the fixed-namespace
// feature (Deployment, ServiceAccount, and a stray PLACEHOLDER_NAMESPACE
// leak on CRD-defined kinds the installer-dev-tools generator doesn't
// recognize) -- each only visible by actually rendering the chart, not by
// inspecting the YAML in isolation.
func TestDynamicScoringChartsUseFixedNamespace(t *testing.T) {
	testMCH := &v1.MultiClusterHub{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "testmch",
			Namespace: "open-cluster-management",
		},
	}
	os.Setenv("POD_NAMESPACE", "open-cluster-management")
	os.Setenv("DIRECTORY_OVERRIDE", "../templates")
	os.Setenv("ACM_HUB_OCP_VERSION", "4.10.0")

	testImages := map[string]string{}
	for _, v := range utils.GetTestImages() {
		testImages[v] = "quay.io/test/test:Test"
	}

	// Kinds that must always carry the fixed namespace -- if any of these
	// end up missing from a chart's rendered output, the coverage this test
	// provides has silently regressed.
	mustBeNamespaced := map[string]bool{
		"Deployment":     false,
		"ServiceAccount": false,
		"Role":           false,
		"RoleBinding":    false,
	}

	for _, chartLoc := range []string{
		utils.DynamicScoringFrameworkChartLocation,
		utils.DynamicScoringSampleScorerPreviewChartLocation,
	} {
		templates, errs := RenderChart(chartLoc, testMCH, testImages, map[string]string{}, false, "v0")
		for _, err := range errs {
			t.Errorf("render error for %s: %v", chartLoc, err)
		}

		seen := map[string]bool{}
		for k := range mustBeNamespaced {
			seen[k] = false
		}

		for _, tpl := range templates {
			kind := tpl.GetKind()
			ns := tpl.GetNamespace()

			if _, tracked := mustBeNamespaced[kind]; tracked {
				seen[kind] = true
				if ns != utils.DynamicScoringNamespace {
					t.Errorf("%s: kind=%s name=%s got namespace %q, want %q",
						chartLoc, kind, tpl.GetName(), ns, utils.DynamicScoringNamespace)
				}
				continue
			}

			// Every other namespace-scoped resource must still be either the
			// fixed namespace or empty (cluster-scoped, e.g. ClusterRole,
			// ClusterManagementAddOn, the Namespace resource itself).
			if ns != "" && ns != utils.DynamicScoringNamespace {
				t.Errorf("%s: kind=%s name=%s got unexpected namespace %q, want %q or empty (cluster-scoped)",
					chartLoc, kind, tpl.GetName(), ns, utils.DynamicScoringNamespace)
			}
		}

		for kind, found := range seen {
			if !found {
				t.Logf("%s: no %s resource present (ok if this chart doesn't ship one)", chartLoc, kind)
			}
		}
	}
}

// TestDynamicScoringNamespaceOwnedByExactlyOneChart guards against a more
// serious regression than TestDynamicScoringChartsUseFixedNamespace: both
// dynamic-scoring-framework and dynamic-scoring-sample-scorer share
// utils.DynamicScoringNamespace, but neither upstream chart creates that
// namespace itself (confirmed against both repos' current HEAD), so each
// toggle component previously ended up with its own machine-synthesized
// Namespace manifest.
//
// That's not just redundant -- it's dangerous. ensureNoComponent (see
// controllers/components.go) deletes every template a disabled component
// rendered, and deleteTemplate has no special case for kind=Namespace (only
// NetworkPolicy is skipped). Disabling DynamicScoringSampleScorerPreview
// alone (a combination the webhook allows -- only the reverse, DSF without
// the sample scorer, and enabling the sample scorer without DSF, are
// blocked) would delete the sample scorer's own copy of the namespace,
// cascading to remove DynamicScoringFrameworkPreview's still-enabled
// Deployment, RBAC, and every other resource living in it.
//
// Until the installer-dev-tools generator gains a way for one chart to
// reference a fixed-namespace without also owning/creating it, exactly one
// of these two charts -- dynamic-scoring-framework, since
// validateSampleScorerDependency guarantees it's enabled whenever the
// sample scorer is -- must be the one to carry the Namespace manifest.
func TestDynamicScoringNamespaceOwnedByExactlyOneChart(t *testing.T) {
	testMCH := &v1.MultiClusterHub{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "testmch",
			Namespace: "open-cluster-management",
		},
	}
	os.Setenv("POD_NAMESPACE", "open-cluster-management")
	os.Setenv("DIRECTORY_OVERRIDE", "../templates")
	os.Setenv("ACM_HUB_OCP_VERSION", "4.10.0")

	testImages := map[string]string{}
	for _, v := range utils.GetTestImages() {
		testImages[v] = "quay.io/test/test:Test"
	}

	namespaceOwners := map[string][]string{}
	for _, chartLoc := range []string{
		utils.DynamicScoringFrameworkChartLocation,
		utils.DynamicScoringSampleScorerPreviewChartLocation,
	} {
		templates, errs := RenderChart(chartLoc, testMCH, testImages, map[string]string{}, false, "v0")
		for _, err := range errs {
			t.Fatalf("render error for %s: %v", chartLoc, err)
		}

		for _, tpl := range templates {
			if tpl.GetKind() == "Namespace" && tpl.GetName() == utils.DynamicScoringNamespace {
				namespaceOwners[chartLoc] = append(namespaceOwners[chartLoc], tpl.GetName())
			}
		}
	}

	owningCharts := 0
	for chartLoc, names := range namespaceOwners {
		owningCharts++
		t.Logf("%s owns the Namespace manifest (%v)", chartLoc, names)
	}

	if owningCharts != 1 {
		t.Errorf("expected exactly 1 chart to own the %q Namespace manifest, found %d: %v",
			utils.DynamicScoringNamespace, owningCharts, namespaceOwners)
	}

	if _, ok := namespaceOwners[utils.DynamicScoringFrameworkChartLocation]; !ok {
		t.Errorf("expected dynamic-scoring-framework to own the %q Namespace manifest "+
			"(validateSampleScorerDependency guarantees it's enabled whenever the sample scorer is)",
			utils.DynamicScoringNamespace)
	}
}
