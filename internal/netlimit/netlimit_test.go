package netlimit

import (
	"reflect"
	"strings"
	"testing"
)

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

func TestNormalizeLimitsKeepsClientsOnOnePortSeparate(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 10, DownMbps: 50},
		{Client: "bob", Port: 443, IP: "203.0.113.11", UpMbps: 5, DownMbps: 20},
	})
	if len(limits) != 2 {
		t.Fatalf("expected two independent entries, got %+v", limits)
	}
	byClient := map[string]ClientLimit{}
	for _, l := range limits {
		byClient[l.Client] = l
	}
	if got := byClient["alice"]; got.DownMbps != 50 || got.UpMbps != 10 {
		t.Fatalf("alice = %+v, want up 10 down 50", got)
	}
	if got := byClient["bob"]; got.DownMbps != 20 || got.UpMbps != 5 {
		t.Fatalf("bob = %+v, want up 5 down 20", got)
	}
}

func TestNormalizeLimitsCollapsesSharedNATAddress(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "198.51.100.7", UpMbps: 10, DownMbps: 50},
		{Client: "bob", Port: 443, IP: "198.51.100.7", UpMbps: 5, DownMbps: 20},
	})
	if len(limits) != 1 {
		t.Fatalf("expected one shared entry, got %+v", limits)
	}
	got := limits[0]
	if got.Client != "alice,bob" {
		t.Fatalf("client = %q, want %q", got.Client, "alice,bob")
	}
	if got.UpMbps != 5 || got.DownMbps != 20 {
		t.Fatalf("shared entry = %+v, want tightest up 5 down 20", got)
	}
}

func TestNormalizeLimitsKeepsPortsApartForOneAddress(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", DownMbps: 50},
		{Client: "alice", Port: 8443, IP: "203.0.113.10", DownMbps: 50},
	})
	if len(limits) != 2 {
		t.Fatalf("expected one entry per port, got %+v", limits)
	}
	for _, l := range limits {
		if l.Client != "alice" {
			t.Fatalf("client = %q, want alice", l.Client)
		}
	}
}

func TestNormalizeLimitsCollapsesIPv6ByAddress(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "2001:db8::10", DownMbps: 50},
		{Client: "alice", Port: 8443, IP: "2001:db8::10", DownMbps: 50},
		{Client: "bob", Port: 443, IP: "2001:db8::10", DownMbps: 10},
	})
	if len(limits) != 1 {
		t.Fatalf("expected one IPv6 entry, got %+v", limits)
	}
	got := limits[0]
	if got.Client != "alice,bob" {
		t.Fatalf("client = %q, want %q", got.Client, "alice,bob")
	}
	if got.DownMbps != 10 {
		t.Fatalf("down = %d, want tightest 10", got.DownMbps)
	}
}

func TestNormalizeLimitsDropsInvalidInput(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "a", Port: 0, IP: "203.0.113.10", DownMbps: 50},
		{Client: "a", Port: 70000, IP: "203.0.113.10", DownMbps: 50},
		{Client: "a", Port: 443, IP: "not-an-ip", DownMbps: 50},
		{Client: "", Port: 443, IP: "203.0.113.10", DownMbps: 50},
		{Client: "a", Port: 443, IP: "203.0.113.10"},
		{Client: "b", Port: 443, IP: "203.0.113.11", UpMbps: -5, DownMbps: 20},
	})
	if len(limits) != 1 {
		t.Fatalf("expected one valid entry, got %+v", limits)
	}
	if limits[0].Client != "b" || limits[0].UpMbps != 0 || limits[0].DownMbps != 20 {
		t.Fatalf("entry = %+v, want client b with clamped zero uplink and 20 downlink", limits[0])
	}
}

func TestNormalizeLimitsDropsAllNegativeEntry(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "b", Port: 443, IP: "203.0.113.11", UpMbps: -5, DownMbps: -5},
	})
	if len(limits) != 0 {
		t.Fatalf("expected no entry when both directions clamp to zero, got %+v", limits)
	}
}

func TestEgressBucketsShareOneClassPerClient(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", DownMbps: 50},
		{Client: "alice", Port: 8443, IP: "203.0.113.10", DownMbps: 50},
		{Client: "bob", Port: 443, IP: "203.0.113.11", DownMbps: 20},
	})
	buckets, err := egressBuckets(limits)
	if err != nil {
		t.Fatalf("egressBuckets: %v", err)
	}
	if len(buckets) != 2 {
		t.Fatalf("expected two buckets, got %+v", buckets)
	}
	byClient := map[string]egressBucket{}
	for _, b := range buckets {
		if len(b.entries) == 0 {
			t.Fatalf("bucket %+v has no entries", b)
		}
		byClient[b.entries[0].Client] = b
	}
	alice := byClient["alice"]
	if len(alice.entries) != 2 {
		t.Fatalf("alice bucket entries = %d, want 2 (one per port)", len(alice.entries))
	}
	if alice.downMbps != 50 {
		t.Fatalf("alice down = %d, want 50", alice.downMbps)
	}
	if byClient["bob"].downMbps != 20 {
		t.Fatalf("bob down = %d, want 20", byClient["bob"].downMbps)
	}
}

func TestEgressBucketsSkipUpOnlyClients(t *testing.T) {
	limits := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 10},
	})
	buckets, err := egressBuckets(limits)
	if err != nil {
		t.Fatalf("egressBuckets: %v", err)
	}
	if len(buckets) != 0 {
		t.Fatalf("expected no egress buckets, got %+v", buckets)
	}
}

func TestEgressFilterArgsMatchClientAddressAndPort(t *testing.T) {
	args, err := egressFilterArgs("eth0", 10, "1:10", ClientLimit{Client: "alice", Port: 443, IP: "203.0.113.10"})
	if err != nil {
		t.Fatalf("egressFilterArgs: %v", err)
	}
	want := []string{
		"filter", "add", "dev", "eth0", "parent", "1:", "protocol", "ip", "prio", "10", "u32",
		"match", "ip", "dst", "203.0.113.10/32",
		"match", "ip", "sport", "443", "0xffff",
		"flowid", "1:10",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

func TestEgressFilterArgsMatchIPv6ByAddress(t *testing.T) {
	args, err := egressFilterArgs("eth0", 11, "1:11", ClientLimit{Client: "alice", Port: 443, IP: "2001:db8::10"})
	if err != nil {
		t.Fatalf("egressFilterArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, fragment := range []string{"protocol ipv6", "match ip6 dst 2001:db8::10/128", "flowid 1:11"} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("args %q missing %q", joined, fragment)
		}
	}
	if strings.Contains(joined, "sport") {
		t.Fatalf("IPv6 egress filter must not carry a port match: %q", joined)
	}
}

func TestIngressFilterArgsPoliceClientAddress(t *testing.T) {
	args, err := ingressFilterArgs("eth0", 10, ClientLimit{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 5})
	if err != nil {
		t.Fatalf("ingressFilterArgs: %v", err)
	}
	want := []string{
		"filter", "add", "dev", "eth0", "parent", "ffff:", "protocol", "ip", "prio", "10", "u32",
		"match", "ip", "src", "203.0.113.10/32",
		"match", "ip", "dport", "443", "0xffff",
		"police", "rate", "5mbit", "burst", "96k", "drop", "flowid", ":1",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
}

func TestIngressFilterArgsIPv6UsesSourceAddress(t *testing.T) {
	args, err := ingressFilterArgs("eth0", 10, ClientLimit{Client: "alice", Port: 443, IP: "2001:db8::10", UpMbps: 5})
	if err != nil {
		t.Fatalf("ingressFilterArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, fragment := range []string{"protocol ipv6", "match ip6 src 2001:db8::10/128", "police rate 5mbit"} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("args %q missing %q", joined, fragment)
		}
	}
}

func TestFilterArgsRejectInvalidAddress(t *testing.T) {
	if _, err := egressFilterArgs("eth0", 10, "1:10", ClientLimit{Client: "alice", Port: 443, IP: "nope"}); err == nil {
		t.Fatal("expected an error for an invalid address")
	}
	if _, err := ingressFilterArgs("eth0", 10, ClientLimit{Client: "alice", Port: 443, IP: "nope", UpMbps: 5}); err == nil {
		t.Fatal("expected an error for an invalid address")
	}
}

func TestLimitsFingerprintTracksRuleSet(t *testing.T) {
	a := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 10, DownMbps: 50},
		{Client: "bob", Port: 443, IP: "203.0.113.11", DownMbps: 20},
	})
	b := normalizeLimits([]ClientLimit{
		{Client: "bob", Port: 443, IP: "203.0.113.11", DownMbps: 20},
		{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 10, DownMbps: 50},
	})
	if limitsFingerprint(a) != limitsFingerprint(b) {
		t.Fatal("expected the same fingerprint regardless of input order")
	}
	c := normalizeLimits([]ClientLimit{
		{Client: "alice", Port: 443, IP: "203.0.113.10", UpMbps: 10, DownMbps: 40},
		{Client: "bob", Port: 443, IP: "203.0.113.11", DownMbps: 20},
	})
	if limitsFingerprint(a) == limitsFingerprint(c) {
		t.Fatal("expected a different fingerprint after a ceiling change")
	}
}
