// Copyright Contributors to the Open Cluster Management project

package utils

import "crypto/fips140"

func fipsModeEnabled() bool {
	return fips140.Enabled() || boringCryptoEnabled()
}
