package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/netlimit"
	"github.com/mhsanaei/3x-ui/v3/internal/util/json_util"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestCollectPortLimits(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		port     int
		want     netlimit.PortLimit
		found    bool
	}{
		{
			name:     "strictest wins across clients on one port",
			settings: `{"clients":[{"email":"a","enable":true,"upSpeed":10,"downSpeed":50},{"email":"b","enable":true,"upSpeed":5,"downSpeed":0}]}`,
			port:     443,
			want:     netlimit.PortLimit{Port: 443, UpMbps: 5, DownMbps: 50},
			found:    true,
		},
		{
			name:     "disabled client is ignored",
			settings: `{"clients":[{"email":"a","enable":true,"upSpeed":20,"downSpeed":20},{"email":"b","enable":false,"upSpeed":1,"downSpeed":1}]}`,
			port:     8443,
			want:     netlimit.PortLimit{Port: 8443, UpMbps: 20, DownMbps: 20},
			found:    true,
		},
		{
			name:     "unlimited client contributes nothing",
			settings: `{"clients":[{"email":"a","enable":true,"upSpeed":0,"downSpeed":0}]}`,
			port:     2053,
			want:     netlimit.PortLimit{},
			found:    false,
		},
		{
			name:     "one direction only",
			settings: `{"clients":[{"email":"a","enable":true,"upSpeed":0,"downSpeed":100}]}`,
			port:     8080,
			want:     netlimit.PortLimit{Port: 8080, UpMbps: 0, DownMbps: 100},
			found:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &xray.Config{InboundConfigs: []xray.InboundConfig{
				{Port: tt.port, Settings: json_util.RawMessage(tt.settings)},
			}}
			limits := CollectPortLimits(cfg)
			if !tt.found {
				if len(limits) != 0 {
					t.Fatalf("expected no limits, got %+v", limits)
				}
				return
			}
			if len(limits) != 1 {
				t.Fatalf("expected exactly one port limit, got %+v", limits)
			}
			if limits[0] != tt.want {
				t.Fatalf("expected %+v, got %+v", tt.want, limits[0])
			}
		})
	}
}

func TestCollectPortLimitsKeepsPortsSeparate(t *testing.T) {
	cfg := &xray.Config{InboundConfigs: []xray.InboundConfig{
		{Port: 443, Settings: json_util.RawMessage(`{"clients":[{"email":"a","enable":true,"downSpeed":30}]}`)},
		{Port: 444, Settings: json_util.RawMessage(`{"clients":[{"email":"b","enable":true,"downSpeed":70}]}`)},
	}}
	limits := CollectPortLimits(cfg)
	if len(limits) != 2 {
		t.Fatalf("expected two port limits, got %+v", limits)
	}
	byPort := map[int]netlimit.PortLimit{}
	for _, l := range limits {
		byPort[l.Port] = l
	}
	if byPort[443].DownMbps != 30 {
		t.Fatalf("port 443 expected 30, got %d", byPort[443].DownMbps)
	}
	if byPort[444].DownMbps != 70 {
		t.Fatalf("port 444 expected 70, got %d", byPort[444].DownMbps)
	}
}

func TestCollectPortLimitsNilConfig(t *testing.T) {
	if got := CollectPortLimits(nil); got != nil {
		t.Fatalf("expected nil for nil config, got %+v", got)
	}
}
