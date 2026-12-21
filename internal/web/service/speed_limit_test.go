package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/netlimit"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestCollectClientLimits(t *testing.T) {
	inbound443 := &model.Inbound{
		Enable: true,
		Port:   443,
		Settings: `{"clients":[
			{"email":"alice","enable":true,"upSpeed":10,"downSpeed":50},
			{"email":"bob","enable":true,"upSpeed":5,"downSpeed":20},
			{"email":"disabled","enable":false,"upSpeed":1,"downSpeed":1},
			{"email":"unlimited","enable":true,"upSpeed":0,"downSpeed":0}
		]}`,
	}
	ips := map[string][]string{
		"alice":     {"203.0.113.10"},
		"bob":       {"203.0.113.11"},
		"disabled":  {"203.0.113.12"},
		"unlimited": {"203.0.113.13"},
		"offline":   {"203.0.113.14"},
	}
	limits := CollectClientLimits([]*model.Inbound{inbound443}, ips)
	if len(limits) != 2 {
		t.Fatalf("expected one limit per capped client, got %+v", limits)
	}
	byClient := map[string]netlimit.ClientLimit{}
	for _, l := range limits {
		byClient[l.Client] = l
	}
	alice := byClient["alice"]
	if alice.Port != 443 || alice.IP != "203.0.113.10" || alice.UpMbps != 10 || alice.DownMbps != 50 {
		t.Fatalf("alice = %+v, want port 443 ip 203.0.113.10 up 10 down 50", alice)
	}
	bob := byClient["bob"]
	if bob.Port != 443 || bob.IP != "203.0.113.11" || bob.UpMbps != 5 || bob.DownMbps != 20 {
		t.Fatalf("bob = %+v, want port 443 ip 203.0.113.11 up 5 down 20", bob)
	}
}

func TestCollectClientLimitsSkipsClientsWithoutAddress(t *testing.T) {
	inbound := &model.Inbound{
		Enable:   true,
		Port:     443,
		Settings: `{"clients":[{"email":"alice","enable":true,"downSpeed":50}]}`,
	}
	if limits := CollectClientLimits([]*model.Inbound{inbound}, nil); len(limits) != 0 {
		t.Fatalf("expected no limits before the core reports an address, got %+v", limits)
	}
}

func TestCollectClientLimitsFollowsClientAcrossInbounds(t *testing.T) {
	inbounds := []*model.Inbound{
		{Enable: true, Port: 443, Settings: `{"clients":[{"email":"alice","enable":true,"downSpeed":50}]}`},
		{Enable: true, Port: 8443, Settings: `{"clients":[{"email":"alice","enable":true,"downSpeed":30}]}`},
	}
	ips := map[string][]string{"alice": {"203.0.113.10", "2001:db8::10"}}
	limits := CollectClientLimits(inbounds, ips)
	if len(limits) != 4 {
		t.Fatalf("expected two ports times two addresses, got %+v", limits)
	}
	for _, l := range limits {
		if l.Client != "alice" {
			t.Fatalf("client = %q, want alice", l.Client)
		}
		if l.DownMbps != 30 {
			t.Fatalf("down = %d, want the tightest ceiling 30", l.DownMbps)
		}
	}
}

func TestCollectClientLimitsIgnoresDisabledInbound(t *testing.T) {
	inbounds := []*model.Inbound{
		{Enable: false, Port: 443, Settings: `{"clients":[{"email":"alice","enable":true,"downSpeed":50}]}`},
	}
	ips := map[string][]string{"alice": {"203.0.113.10"}}
	if limits := CollectClientLimits(inbounds, ips); len(limits) != 0 {
		t.Fatalf("expected no limits for a disabled inbound, got %+v", limits)
	}
}

func TestClientIPsFromOnlineUsers(t *testing.T) {
	users := []xray.OnlineUser{
		{
			Email: "alice",
			IPs: []xray.OnlineIP{
				{IP: "203.0.113.10"},
				{IP: "203.0.113.10"},
				{IP: "2001:0db8:0:0:0:0:0:10"},
				{IP: "127.0.0.1"},
				{IP: "not-an-ip"},
			},
		},
		{Email: "bob", IPs: []xray.OnlineIP{{IP: "127.0.0.1"}}},
	}
	got := clientIPsFromOnlineUsers(users)
	if len(got) != 1 {
		t.Fatalf("expected only alice, got %+v", got)
	}
	want := []string{"2001:db8::10", "203.0.113.10"}
	if len(got["alice"]) != len(want) {
		t.Fatalf("alice addresses = %v, want %v", got["alice"], want)
	}
	for i := range want {
		if got["alice"][i] != want[i] {
			t.Fatalf("alice addresses = %v, want %v", got["alice"], want)
		}
	}
}

func TestSameClientIPSnapshot(t *testing.T) {
	a := map[string][]string{"alice": {"203.0.113.10"}, "bob": {"203.0.113.11"}}
	b := map[string][]string{"alice": {"203.0.113.10"}, "bob": {"203.0.113.11"}}
	if !sameClientIPSnapshot(a, b) {
		t.Fatal("expected identical snapshots to compare equal")
	}
	c := map[string][]string{"alice": {"203.0.113.10"}, "bob": {"203.0.113.12"}}
	if sameClientIPSnapshot(a, c) {
		t.Fatal("expected a changed address to be detected")
	}
	d := map[string][]string{"alice": {"203.0.113.10"}}
	if sameClientIPSnapshot(a, d) {
		t.Fatal("expected a dropped client to be detected")
	}
}
