# KubeVirt provider installation profile

The KubeVirt provider profile is the set of MultiClusterHub component
preferences that the operator propagates to its managed MultiClusterEngine
resource. It is not a separate CLI mode or a new MultiClusterHub field.

## Component mapping

| MultiClusterEngine component | Purpose |
| --- | --- |
| `cluster-api` | CAPI core controllers and CRDs |
| `cluster-api-provider-kubevirt` | CAPK controllers and CRDs |
| `cluster-api-provider-openshift-assisted` | CAPOA bootstrap and control-plane controllers |
| `assisted-service` | Assisted Service APIs and controller |
| `cluster-lifecycle` | Cluster lifecycle components |
| `hive` | Hive cluster provisioning and lifecycle |
| `hypershift` | Optional HyperShift deployment and coexistence validation |

The `-preview` names remain valid admission aliases. Backplane promotes an
enabled preview preference to its stable component during reconciliation and
prunes the preview entry. Users should prefer the stable names for new
configuration.

## Example

For a fresh installation, omit these component preferences to accept the
Tech Preview defaults. To pin the complete profile explicitly, use:

```yaml
apiVersion: operator.open-cluster-management.io/v1
kind: MultiClusterHub
metadata:
  name: multiclusterhub
  namespace: open-cluster-management
spec:
  overrides:
    components:
      - name: cluster-api
        enabled: true
      - name: cluster-api-provider-kubevirt
        enabled: true
      - name: cluster-api-provider-openshift-assisted
        enabled: true
      - name: assisted-service
        enabled: true
      - name: cluster-lifecycle
        enabled: true
      - name: hive
        enabled: true
      - name: hypershift
        enabled: true
```

Remove the `hypershift` preference for a CAPOA+CAPK-only management cluster.
The supported validation topology retains `hypershift: true` and creates a
CAPOA-KubeVirt tenant and an HCP-KubeVirt tenant concurrently.

## Default enablement

For the 5.1 Tech Preview profile, omitting a KubeVirt provider component
preference lets MultiClusterEngine apply its defaults. Current MCE defaults
enable CAPI, CAPK, CAPOA, Assisted Service, cluster-lifecycle, Hive, and
HyperShift in standalone mode. An explicit `enabled: false` preference is
always preserved and is not replaced by a default.

HyperShift is not required to create a CAPOA-KubeVirt tenant. It remains
optional so a management cluster can run only the CAPOA+CAPK profile, but the
supported validation topology enables HyperShift and creates one tenant of
each type concurrently.

## Lifecycle behavior

- **Enable:** Set the stable component preferences to `enabled: true`, or omit
  them to accept the 5.1 Tech Preview defaults.
- **Disable:** Set the relevant component preferences to `enabled: false`. MCE
  removes its owned deployments, RBAC, and webhooks, while retaining CRDs and
  other shared objects still required by HyperShift or existing tenants.
- **Re-enable:** Remove the explicit disabled preference or set it back to
  `enabled: true`; MCE reconciles the same generated chart and image lineage.
- **Upgrade:** MCH forwards only explicit preferences and never synthesizes or
  removes a user override. Backplane preserves compatible CRD storage versions
  and contract labels during upgrades.
- **Uninstall and reinstall:** MCE removes only resources it owns. Existing
  tenant resources and HyperShift-owned CAPK resources are not deleted. A
  reinstall uses the regenerated provider charts and does not require a
  hand-vendored copy.

## Chart provenance

`cluster-api-installer` is the source of truth for CAPK chart generation. Its
scheduled provider-sync workflow updates the `backplane-5.1` branch's
`charts/cluster-api-provider-kubevirt` and
`src/cluster-api-provider-kubevirt.yaml`; backplane imports those generated
artifacts through its bundle automation. No repository may replace that flow
with a manually vendored CAPK chart.
