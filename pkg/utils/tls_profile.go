// Copyright Contributors to the Open Cluster Management project

package utils

import (
	"crypto/tls"
	"fmt"

	configv1 "github.com/openshift/api/config/v1"
)

// TLSConfigFromProfile converts an OpenShift TLS profile into the settings used by
// the operator's webhook. If groups are not applied, CurvePreferences remains
// unset so crypto/tls uses its defaults.
func TLSConfigFromProfile(
	profile *configv1.TLSProfileSpec,
	groupsConfigured bool,
) (*tls.Config, []configv1.TLSGroup, error) {
	return tlsConfigFromProfile(profile, groupsConfigured, fipsModeEnabled(), boringCryptoEnabled())
}

func tlsConfigFromProfile(
	profile *configv1.TLSProfileSpec,
	groupsConfigured bool,
	fipsMode bool,
	boringCrypto bool,
) (*tls.Config, []configv1.TLSGroup, error) {
	if profile == nil {
		return nil, nil, fmt.Errorf("TLS profile is nil")
	}

	minTLSVersion := ConvertTLSVersion(profile.MinTLSVersion)
	tlsConfig := &tls.Config{MinVersion: minTLSVersion}
	if minTLSVersion < tls.VersionTLS13 {
		if cipherSuites := ConvertCipherSuites(profile.Ciphers); len(cipherSuites) > 0 {
			tlsConfig.CipherSuites = cipherSuites
		}
	}

	if !groupsConfigured {
		return tlsConfig, nil, nil
	}
	if len(profile.Groups) == 0 {
		return nil, nil, fmt.Errorf("TLS groups were marked configured but the profile contains no groups")
	}

	groups, unsupported := convertTLSGroups(profile.Groups, fipsMode, boringCrypto)
	if len(groups) == 0 {
		return nil, unsupported, fmt.Errorf(
			"TLS profile explicitly configures groups, but none are usable by this Go TLS build and FIPS policy: %v",
			profile.Groups,
		)
	}
	tlsConfig.CurvePreferences = groups
	return tlsConfig, unsupported, nil
}

func convertTLSGroups(
	groups []configv1.TLSGroup,
	fipsMode bool,
	boringCrypto bool,
) ([]tls.CurveID, []configv1.TLSGroup) {
	var curveIDs []tls.CurveID
	var unsupported []configv1.TLSGroup

	for _, group := range groups {
		curveID, ok := tlsGroupID(group)
		if !ok || isFIPSIncompatibleGroup(group, fipsMode, boringCrypto) {
			unsupported = append(unsupported, group)
			continue
		}
		curveIDs = append(curveIDs, curveID)
	}

	return curveIDs, unsupported
}

func tlsGroupID(group configv1.TLSGroup) (tls.CurveID, bool) {
	switch group {
	case configv1.TLSGroupX25519:
		return tls.X25519, true
	case configv1.TLSGroupSecP256r1:
		return tls.CurveP256, true
	case configv1.TLSGroupSecP384r1:
		return tls.CurveP384, true
	case configv1.TLSGroupSecP521r1:
		return tls.CurveP521, true
	case configv1.TLSGroupX25519MLKEM768:
		return tls.X25519MLKEM768, true
	case configv1.TLSGroupSecP256r1MLKEM768:
		return tls.SecP256r1MLKEM768, true
	case configv1.TLSGroupSecP384r1MLKEM1024:
		return tls.SecP384r1MLKEM1024, true
	default:
		return 0, false
	}
}

func isFIPSIncompatibleGroup(group configv1.TLSGroup, fipsMode, boringCrypto bool) bool {
	if !fipsMode {
		return false
	}

	switch group {
	case configv1.TLSGroupX25519, configv1.TLSGroupX25519MLKEM768:
		// X25519 is not included in Go's FIPS-approved curve set. The OpenShift
		// API also documents X25519MLKEM768 as not FIPS-approved.
		return true
	case configv1.TLSGroupSecP256r1MLKEM768, configv1.TLSGroupSecP384r1MLKEM1024:
		// Go's native FIPS module supports these groups, but BoringCrypto does
		// not support ML-KEM in FIPS mode.
		return boringCrypto
	default:
		return false
	}
}
