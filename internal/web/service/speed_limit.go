package service

import (
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"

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
observedClientIPs is the latest live-connection address snapshot reported by
the core's online-stats API, keyed by client email. The traffic job refreshes
it every poll, so a client's ceiling follows the address it is actually
connecting from without waiting for an inbound edit. The map is replaced
wholesale, never mutated, so readers can hold it without copying.
*/
var (
	observedClientIPsMu sync.RWMutex
	observedClientIPs   = map[string][]string{}
)

/*
clientIPsFromOnlineUsers folds the core's per-email online addresses into a
canonical email -> sorted addresses map. Addresses that cannot be matched as an
interface source or destination are dropped; duplicate addresses from several
connections collapse into one entry.
*/
func clientIPsFromOnlineUsers(users []xray.OnlineUser) map[string][]string {
	out := make(map[string][]string, len(users))
	for _, user := range users {
		email := strings.TrimSpace(user.Email)
		if email == "" {
			continue
		}
		seen := make(map[string]struct{}, len(user.IPs))
		ips := make([]string, 0, len(user.IPs))
		for _, entry := range user.IPs {
			ip := net.ParseIP(strings.TrimSpace(entry.IP))
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
				continue
			}
			canon := ip.String()
			if _, ok := seen[canon]; ok {
				continue
			}
			seen[canon] = struct{}{}
			ips = append(ips, canon)
		}
		if len(ips) == 0 {
			continue
		}
		sort.Strings(ips)
		out[email] = ips
	}
	return out
}

func sameClientIPSnapshot(a, b map[string][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for email, ips := range a {
		other, ok := b[email]
		if !ok || len(other) != len(ips) {
			return false
		}
		for i := range ips {
			if ips[i] != other[i] {
				return false
			}
		}
	}
	return true
}

func currentClientIPs() map[string][]string {
	observedClientIPsMu.RLock()
	defer observedClientIPsMu.RUnlock()
	return observedClientIPs
}

/*
ReconcileClientSpeedLimits records the live client addresses reported by the
core and re-applies the shaping rules when the observed set changed. The
traffic job calls it every poll; an unchanged snapshot costs one map compare.
The core's online map is the only address source: the inbound_client_ips table
also carries addresses from remote nodes and stale history, which must not be
shaped on this host.
*/
func (s *XrayService) ReconcileClientSpeedLimits(onlineUsers []xray.OnlineUser) {
	next := clientIPsFromOnlineUsers(onlineUsers)
	observedClientIPsMu.Lock()
	changed := !sameClientIPSnapshot(observedClientIPs, next)
	if changed {
		observedClientIPs = next
	}
	observedClientIPsMu.Unlock()
	if !changed {
		return
	}
	if enabled, err := s.settingService.GetSpeedLimitEnabled(); err != nil || !enabled {
		return
	}
	s.ApplySpeedLimits()
}

type clientSpeedCeiling struct {
	up    int
	down  int
	ports map[int]struct{}
}

/*
CollectClientLimits expands every capped client into one match per inbound
port and observed client address. The ceiling is the client's own value, so
two clients on the same port keep independent ceilings and one slow client no
longer drags every other client on that port down with it. A client with no
observed address yet is skipped until the core reports one; a disabled client
or a disabled inbound contributes nothing.
*/
func CollectClientLimits(inbounds []*model.Inbound, clientIPs map[string][]string) []netlimit.ClientLimit {
	byEmail := make(map[string]*clientSpeedCeiling)
	for _, inbound := range inbounds {
		if inbound == nil || !inbound.Enable || inbound.Port <= 0 || inbound.Settings == "" {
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
			email := strings.TrimSpace(client.Email)
			if email == "" {
				continue
			}
			ceiling, ok := byEmail[email]
			if !ok {
				ceiling = &clientSpeedCeiling{ports: make(map[int]struct{})}
				byEmail[email] = ceiling
			}
			ceiling.up = tightestCeiling(ceiling.up, client.UpSpeed)
			ceiling.down = tightestCeiling(ceiling.down, client.DownSpeed)
			ceiling.ports[inbound.Port] = struct{}{}
		}
	}
	limits := make([]netlimit.ClientLimit, 0, len(byEmail))
	for email, ceiling := range byEmail {
		ips := clientIPs[email]
		if len(ips) == 0 {
			continue
		}
		ports := make([]int, 0, len(ceiling.ports))
		for port := range ceiling.ports {
			ports = append(ports, port)
		}
		sort.Ints(ports)
		for _, port := range ports {
			for _, ip := range ips {
				limits = append(limits, netlimit.ClientLimit{
					Client:   email,
					Port:     port,
					IP:       ip,
					UpMbps:   ceiling.up,
					DownMbps: ceiling.down,
				})
			}
		}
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
ApplySpeedLimits reconciles the host shaping tree with the current client
ceilings and the live client addresses. It never blocks a restart: shaping
needs root plus the iproute2 package, and a panel that lacks either still
serves clients, only without the ceiling. The rule set is fingerprinted inside
netlimit, so calling this with unchanged inputs leaves the installed tree
alone.
*/
func (s *XrayService) ApplySpeedLimits() {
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
	var limits []netlimit.ClientLimit
	if inbounds, err := (&InboundService{}).GetAllInbounds(); err == nil {
		limits = CollectClientLimits(inbounds, currentClientIPs())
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
	(&XrayService{}).ApplySpeedLimits()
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
