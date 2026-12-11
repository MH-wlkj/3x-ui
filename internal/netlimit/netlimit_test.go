package netlimit

import "testing"

func TestParseDefaultRouteInterface(t *testing.T) {
	t.Run("extracts dev from ip -o output", func(t *testing.T) {
		got := parseDefaultRouteInterface("default via 185.12.9.33 dev ens3 proto static metric 100\n")
		if got != "ens3" {
			t.Fatalf("parseDefaultRouteInterface = %q, want %q", got, "ens3")
		}
	})
	t.Run("extracts dev from plain ip route output", func(t *testing.T) {
		got := parseDefaultRouteInterface("default via 10.0.0.1 dev eth0 proto static\n")
		if got != "eth0" {
			t.Fatalf("parseDefaultRouteInterface = %q, want %q", got, "eth0")
		}
	})
	t.Run("ignores non default lines", func(t *testing.T) {
		got := parseDefaultRouteInterface("10.0.0.0/24 dev docker0 proto kernel scope link src 172.17.0.1\n")
		if got != "docker0" {
			t.Fatalf("parseDefaultRouteInterface = %q, want %q", got, "docker0")
		}
	})
	t.Run("empty output yields empty", func(t *testing.T) {
		if got := parseDefaultRouteInterface(""); got != "" {
			t.Fatalf("parseDefaultRouteInterface = %q, want empty", got)
		}
	})
	t.Run("dev as last field is ignored", func(t *testing.T) {
		if got := parseDefaultRouteInterface("default dev"); got != "" {
			t.Fatalf("parseDefaultRouteInterface = %q, want empty", got)
		}
	})
	t.Run("first dev wins across lines", func(t *testing.T) {
		got := parseDefaultRouteInterface("default via 1.2.3.4 dev ens18 proto static\ndefault via 5.6.7.8 dev ens3 proto dhcp\n")
		if got != "ens18" {
			t.Fatalf("parseDefaultRouteInterface = %q, want %q", got, "ens18")
		}
	})
}
