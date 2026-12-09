# TLS group preferences

The multiclusterhub-operator reads `spec.tlsSecurityProfile` from the cluster
`APIServer` resource during startup and configures the webhook server from that
profile. TLS groups are used only when `TLSGroupPreferences` is enabled for the
desired OpenShift payload version.

## Group selection

- The operator reads `FeatureGate.status.featureGates` for the version in
  `ClusterVersion.status.desired.version` (falling back to the newest history
  entry only when the desired version is empty). It does not infer gate state
  from `spec.featureSet` or from another payload version's status.
- If the gate is disabled, the desired version is missing from FeatureGate
  status, or either status resource cannot be read, `CurvePreferences` is left
  unset so Go retains its defaults. Profile-based minimum TLS version and cipher
  selection continue independently of the gate.
- If `tlsSecurityProfile` is omitted, the operator uses the Intermediate profile
  for minimum TLS version and cipher suites; when the gate is enabled, its
  Intermediate groups are applied as well.
- If the APIServer profile cannot be read, the webhook keeps the existing TLS
  1.2 and fallback cipher configuration and leaves groups unset.
- If an Old, Intermediate, or Modern profile is selected and the gate is enabled,
  its groups from `configv1.TLSProfiles` are applied.
- For a Custom profile, groups are applied only when the gate is enabled and the
  `groups` list is non-empty. An omitted list retains Go defaults.
- Group ordering in the API is not a negotiated preference order for Go TLS;
  Go uses its internal preference order and treats configured groups as an
  allowed-set filter.
- Values not recognized by the current OpenShift API-to-Go group mapping are
  skipped. If an explicitly configured list has no usable groups after
  compatibility filtering, webhook startup fails with an error rather than
  silently using Go's unrestricted defaults.

When webhooks are enabled, the profile and gate are read at startup. Updating
either requires restarting the operator to refresh webhook TLS configuration.

When `ENABLE_WEBHOOKS=false`, the operator skips webhook TLS profile and
feature-gate reads, TLS group validation, and webhook server configuration.
This lets the manager start when no webhook will be registered, while keeping
the invalid explicit-group policy error when webhooks are enabled.

## FIPS behavior

FIPS mode is detected through Go's `crypto/fips140` status, and through
`crypto/boring` in BoringCrypto builds. `X25519` and `X25519MLKEM768` are
filtered in FIPS mode. The two NIST-curve ML-KEM groups are retained for Go's
native FIPS module and filtered for BoringCrypto, whose TLS implementation does
not support ML-KEM. Classical P-256, P-384, and P-521 groups remain available.
If filtering leaves no group, the explicit group policy is treated as an error,
never as permission to use defaults.

## API and dependency notes

The pinned dependency `github.com/openshift/api`
`v0.0.0-20260825094607-13a84dedc5a3` defines both
`configv1.TLSProfileSpec.Groups` and the seven `configv1.TLSGroup` constants
used by this operator; no dependency or Go-version change is needed.

The field was introduced as `Curves` in
[openshift/api commit e11c769](https://github.com/openshift/api/commit/e11c7699a894d2dd6d746af1e8bf876d0ca408e9)
and renamed to `Groups` in
[commit 277d26d](https://github.com/openshift/api/commit/277d26dcb9b757752f49d6594053b58e1685e08b).
It is gated by `TLSGroupPreferences`, enabled in DevPreview and TechPreview
feature sets. The operator checks the gate explicitly because named TLS profiles
resolve their default groups independently of the API field's presence. It uses
the FeatureGate status entry matching the desired OpenShift payload version, as
required by the FeatureGate API.

## Validation

Unit tests cover FeatureGate version selection and unknown status, explicit and
omitted profiles/groups, group conversion, unsupported values, FIPS filtering,
all-filtered errors, disabled-webhook validation bypass, and a TLS handshake
that succeeds with a shared configured group and fails without one.

Integration validation must use a cluster with the `TLSGroupPreferences`
feature gate enabled. The default 5.0.0-ec.4 cluster has the gate disabled and
cannot expose `spec.tlsSecurityProfile.custom.groups`; a successful test there
would not validate the custom-groups path.
