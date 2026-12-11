package netlimit

import "strings"

/*
PortLimit is one inbound port that must be shaped on the host interface.

	A zero value on either direction means that direction stays unlimited.
*/
type PortLimit struct {
	Port     int
	UpMbps   int
	DownMbps int
}

/*
Apply installs or refreshes the kernel-level shaping rules for the given

	interface. Passing an empty limit set removes every rule this package owns,
	so disabling the feature restores the untouched interface.
*/
func Apply(iface string, limits []PortLimit) error {
	return applyPlatform(normalizeInterface(iface), normalizeLimits(limits))
}

/* Supported reports whether the current platform can enforce speed limits. */
func Supported() bool {
	return supportedOnPlatform()
}

func normalizeInterface(iface string) string {
	trimmed := strings.TrimSpace(iface)
	if trimmed == "" {
		return "eth0"
	}
	return trimmed
}

func normalizeLimits(limits []PortLimit) []PortLimit {
	out := make([]PortLimit, 0, len(limits))
	for _, l := range limits {
		if l.Port <= 0 || l.Port > 65535 {
			continue
		}
		if l.UpMbps <= 0 && l.DownMbps <= 0 {
			continue
		}
		if l.UpMbps < 0 {
			l.UpMbps = 0
		}
		if l.DownMbps < 0 {
			l.DownMbps = 0
		}
		out = append(out, l)
	}
	return out
}
