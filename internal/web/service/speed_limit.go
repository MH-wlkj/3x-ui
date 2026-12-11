package service

import (
	"strconv"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/netlimit"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func (s *SettingService) GetSpeedLimitEnabled() (bool, error) {
	return s.getBool("speedLimitEnabled")
}

func (s *SettingService) GetSpeedLimitInterface() (string, error) {
	return s.getString("speedLimitInterface")
}

/*
CollectPortLimits folds every client's speed ceiling onto the listening port

	that carries it. A single port can host many clients, so the strictest
	ceiling among them wins: shaping is done per port, and over-limiting one
	shared port is safer than letting a capped client exceed its quota.
*/
func CollectPortLimits(cfg *xray.Config) []netlimit.PortLimit {
	if cfg == nil {
		return nil
	}
	byPort := make(map[int]netlimit.PortLimit)
	for _, inbound := range cfg.InboundConfigs {
		if inbound.Port <= 0 || len(inbound.Settings) == 0 {
			continue
		}
		clients, err := ParseInboundSettingsClients(string(inbound.Settings))
		if err != nil {
			continue
		}
		for _, client := range clients {
			if !client.Enable {
				continue
			}
			if client.UpSpeed <= 0 && client.DownSpeed <= 0 {
				continue
			}
			entry, ok := byPort[inbound.Port]
			if !ok {
				entry = netlimit.PortLimit{Port: inbound.Port}
			}
			entry.UpMbps = tightestCeiling(entry.UpMbps, client.UpSpeed)
			entry.DownMbps = tightestCeiling(entry.DownMbps, client.DownSpeed)
			byPort[inbound.Port] = entry
		}
	}
	limits := make([]netlimit.PortLimit, 0, len(byPort))
	for _, entry := range byPort {
		limits = append(limits, entry)
	}
	return limits
}

/*
CollectPortLimitsFromInbounds does the same folding as CollectPortLimits but

	reads the panel's own inbound rows. The generated xray config drops the
	speed fields because Xray has no use for them, so the database is the only
	place that still carries every client's ceiling.
*/
func CollectPortLimitsFromInbounds(inbounds []*model.Inbound) []netlimit.PortLimit {
	byPort := make(map[int]netlimit.PortLimit)
	for _, inbound := range inbounds {
		if inbound == nil || inbound.Port <= 0 || inbound.Settings == "" {
			continue
		}
		clients, err := ParseInboundSettingsClients(inbound.Settings)
		if err != nil {
			continue
		}
		for _, client := range clients {
			if !client.Enable {
				continue
			}
			if client.UpSpeed <= 0 && client.DownSpeed <= 0 {
				continue
			}
			entry, ok := byPort[inbound.Port]
			if !ok {
				entry = netlimit.PortLimit{Port: inbound.Port}
			}
			entry.UpMbps = tightestCeiling(entry.UpMbps, client.UpSpeed)
			entry.DownMbps = tightestCeiling(entry.DownMbps, client.DownSpeed)
			byPort[inbound.Port] = entry
		}
	}
	limits := make([]netlimit.PortLimit, 0, len(byPort))
	for _, entry := range byPort {
		limits = append(limits, entry)
	}
	return limits
}

func tightestCeiling(current int, candidate int) int {
	if candidate <= 0 {
		return current
	}
	if current <= 0 || candidate < current {
		return candidate
	}
	return current
}

/*
ApplySpeedLimits reconciles the host shaping tree with the config that is

	about to serve traffic. It never blocks a restart: shaping needs root plus
	the iproute2 package, and a panel that lacks either still serves clients,
	only without the ceiling.
*/
func (s *XrayService) ApplySpeedLimits(cfg *xray.Config) {
	enabled, err := s.settingService.GetSpeedLimitEnabled()
	if err != nil || !enabled {
		if err != nil {
			logger.Warning("speed limit setting unavailable:", err)
		} else {
			s.ClearSpeedLimits()
		}
		return
	}
	iface, err := s.settingService.GetSpeedLimitInterface()
	if err != nil {
		logger.Warning("speed limit interface unavailable:", err)
		return
	}
	limits := CollectPortLimits(cfg)
	if inbounds, err := (&InboundService{}).GetAllInbounds(); err == nil {
		limits = CollectPortLimitsFromInbounds(inbounds)
	} else {
		logger.Warning("speed limit inbounds unavailable:", err)
	}
	if err := netlimit.Apply(iface, limits); err != nil {
		logger.Warning("speed limit rules not applied:", err)
	}
}

/*
ClearSpeedLimits drops every rule this panel installed. Called when the

	feature is switched off so the interface returns to its original state.
*/
func (s *XrayService) ClearSpeedLimits() {
	iface, err := s.settingService.GetSpeedLimitInterface()
	if err != nil {
		return
	}
	if err := netlimit.Apply(iface, nil); err != nil {
		logger.Warning("speed limit rules not cleared:", err)
	}
}

/*
AutoDetectSpeedLimit matches the speed-limit switch to the host the panel
runs on, so a fresh deploy needs no manual interface hunt: tc availability
decides whether shaping is possible at all, the host's default route decides
which interface carries it, and the switch turns on by itself. The stored
interface is only replaced while it still holds the shipped placeholder, so
an operator's explicit choice survives restarts.
*/
func (s *SettingService) AutoDetectSpeedLimit() {
	if !netlimit.Supported() {
		logger.Info("speed limit auto-detect skipped: tc unavailable on this host")
		return
	}
	iface, err := netlimit.DetectInterface()
	if err != nil || iface == "" {
		logger.Warning("speed limit auto-detect skipped:", err)
		return
	}
	currentIface, err := s.getString("speedLimitInterface")
	if err != nil {
		logger.Warning("speed limit auto-detect skipped: reading current interface:", err)
		return
	}
	enabled := false
	if raw, err := s.getBool("speedLimitEnabled"); err == nil {
		enabled = raw
	}
	nextIface, nextEnabled, changed := planSpeedLimitAutodetect(currentIface, iface, enabled)
	if !changed {
		return
	}
	if err := s.saveSetting("speedLimitInterface", nextIface); err != nil {
		logger.Warning("speed limit auto-detect: saving interface:", err)
		return
	}
	if err := s.saveSetting("speedLimitEnabled", strconv.FormatBool(nextEnabled)); err != nil {
		logger.Warning("speed limit auto-detect: saving switch:", err)
		return
	}
	logger.Info("speed limit auto-detected on interface", iface)
	(&XrayService{}).ApplySpeedLimits(nil)
}

/*
planSpeedLimitAutodetect is the pure decision behind AutoDetectSpeedLimit:
the placeholder or empty interface is replaced by the detected one, the
switch turns on, and an already-explicit interface or a fully configured
state is left untouched.
*/
func planSpeedLimitAutodetect(currentIface string, detectedIface string, enabled bool) (string, bool, bool) {
	if detectedIface == "" {
		return currentIface, enabled, false
	}
	iface := currentIface
	if currentIface == "" || currentIface == netlimit.DefaultInterface {
		iface = detectedIface
	}
	if iface == currentIface && enabled {
		return currentIface, enabled, false
	}
	return iface, true, true
}
