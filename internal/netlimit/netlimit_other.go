//go:build !linux

package netlimit

import "errors"

func applyPlatform(string, []ClientLimit) error {
	return nil
}

func supportedOnPlatform() bool {
	return false
}

func DetectInterface() (string, error) {
	return "", errors.New("automatic interface detection requires Linux with iproute2")
}
