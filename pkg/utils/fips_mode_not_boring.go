// Copyright Contributors to the Open Cluster Management project

//go:build !boringcrypto

package utils

func boringCryptoEnabled() bool {
	return false
}
