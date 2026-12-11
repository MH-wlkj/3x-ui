package service

import (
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
	if err := netlimit.Apply(iface, CollectPortLimits(cfg)); err != nil {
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
