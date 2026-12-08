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
