// Copyright Contributors to the Open Cluster Management project

//go:build boringcrypto

package utils

import "crypto/boring"

func boringCryptoEnabled() bool {
	return boring.Enabled()
}
