package netlimit

import (
	"strings"
)

/*
DefaultInterface is the placeholder shipped in the settings table. It names
no specific host, so autodetect treats it as "not configured yet" and replaces
it with the interface the host actually routes through.
*/
const DefaultInterface = "eth0"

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
		return DefaultInterface
	}
	return trimmed
}

/*
parseDefaultRouteInterface pulls the interface name out of `ip route` output,
which carries it as the field right after "dev" on the default-route line.
*/
func parseDefaultRouteInterface(out string) string {
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "dev" && i+1 < len(fields) {
				return fields[i+1]
			}
		}
	}
	return ""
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
