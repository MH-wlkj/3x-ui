//go:build !linux

package netlimit

func applyPlatform(string, []PortLimit) error {
	return nil
}

func supportedOnPlatform() bool {
	return false
}
