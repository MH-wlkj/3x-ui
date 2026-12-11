package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/netlimit"
)

func TestPlanSpeedLimitAutodetect(t *testing.T) {
	tests := []struct {
		name          string
		currentIface  string
		detectedIface string
		enabled       bool
		wantIface     string
		wantEnabled   bool
		wantChanged   bool
	}{
		{
			name:          "placeholder replaced by detected",
			currentIface:  netlimit.DefaultInterface,
			detectedIface: "ens3",
			enabled:       true,
			wantIface:     "ens3",
			wantEnabled:   true,
			wantChanged:   true,
		},
		{
			name:          "empty replaced by detected and switch turned on",
			currentIface:  "",
			detectedIface: "ens18",
			enabled:       false,
			wantIface:     "ens18",
			wantEnabled:   true,
			wantChanged:   true,
		},
		{
			name:          "explicit interface survives",
			currentIface:  "ens3",
			detectedIface: "ens18",
			enabled:       true,
			wantIface:     "ens3",
			wantEnabled:   true,
			wantChanged:   false,
		},
		{
			name:          "no detection leaves everything alone",
			currentIface:  netlimit.DefaultInterface,
			detectedIface: "",
			enabled:       true,
			wantIface:     netlimit.DefaultInterface,
			wantEnabled:   true,
			wantChanged:   false,
		},
		{
			name:          "detected placeholder matches current and stays",
			currentIface:  netlimit.DefaultInterface,
			detectedIface: netlimit.DefaultInterface,
			enabled:       true,
			wantIface:     netlimit.DefaultInterface,
			wantEnabled:   true,
			wantChanged:   false,
		},
		{
			name:          "disabled with placeholder turns on and replaces",
			currentIface:  netlimit.DefaultInterface,
			detectedIface: "venet0",
			enabled:       false,
			wantIface:     "venet0",
			wantEnabled:   true,
			wantChanged:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			iface, enabled, changed := planSpeedLimitAutodetect(tt.currentIface, tt.detectedIface, tt.enabled)
			if iface != tt.wantIface || enabled != tt.wantEnabled || changed != tt.wantChanged {
				t.Fatalf("planSpeedLimitAutodetect(%q, %q, %v) = (%q, %v, %v), want (%q, %v, %v)",
					tt.currentIface, tt.detectedIface, tt.enabled,
					iface, enabled, changed, tt.wantIface, tt.wantEnabled, tt.wantChanged)
			}
		})
	}
}
