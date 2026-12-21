package netlimit

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

/*
DefaultInterface is the placeholder shipped in the settings table. It names
no specific host, so autodetect treats it as "not configured yet" and replaces
it with the interface the host actually routes through.
*/
const DefaultInterface = "eth0"

const (
	rootHandle    = "1:"
	ingressHandle = "ffff:"
	defaultClass  = "1:FFFF"
	rootBurst     = "96k"
	rootQdiscTag  = "htb 1:"
	firstClassID  = 0x10
	lastClassID   = 0xFFFD
	maxFilterPrio = 60000
)

const maxShapedClients = lastClassID - firstClassID + 1

/*
ClientLimit is one client's traffic match on the host interface. Client names
the bucket every match of that client shares: all matches with the same Client
are charged to one egress ceiling, so a client capped at N Mbps gets N Mbps in
total regardless of how many inbounds or addresses it uses. Port is the inbound
port carrying the traffic and IP is the client's observed source address. A
zero value on either direction means that direction stays unlimited.
*/
type ClientLimit struct {
	Client   string
	Port     int
	IP       string
	UpMbps   int
	DownMbps int
}

/*
Apply installs or refreshes the kernel-level shaping rules for the given
interface. Passing an empty limit set removes every rule this package owns,
so disabling the feature restores the untouched interface.
*/
func Apply(iface string, limits []ClientLimit) error {
	return applyPlatform(normalizeInterface(iface), normalizeLimits(limits))
}

// Supported reports whether the current platform can enforce speed limits.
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
	for _, line := range strings.Split(out, "\\n") {
		fields := strings.Fields(line)
		for i, field := range fields {
			if field == "dev" && i+1 < len(fields) {
				return fields[i+1]
			}
		}
	}
	return ""
}

/*
normalizeLimits validates the requested rules and folds every rule that
matches the same packets into one entry. IPv4 rules match on destination (or
source) address plus the inbound port, so the address and the port together
identify the match; IPv6 rules can only match on the address itself, so one
address is one match. When two clients are indistinguishable on the wire
(several clients behind one NAT address, or one IPv6 address), the shared
match inherits the strictest ceiling among them and both client names join the
bucket key, which keeps the emitted tc filters disjoint and deterministic.
*/
func normalizeLimits(limits []ClientLimit) []ClientLimit {
	type matchAccumulator struct {
		clients  map[string]struct{}
		ip       net.IP
		port     int
		upMbps   int
		downMbps int
	}
	byMatch := make(map[string]*matchAccumulator, len(limits))
	for _, l := range limits {
		if l.Port <= 0 || l.Port > 65535 {
			continue
		}
		if l.UpMbps < 0 {
			l.UpMbps = 0
		}
		if l.DownMbps < 0 {
			l.DownMbps = 0
		}
		if l.UpMbps == 0 && l.DownMbps == 0 {
			continue
		}
		client := strings.TrimSpace(l.Client)
		if client == "" {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(l.IP))
		if ip == nil {
			continue
		}
		key := matchKey(ip, l.Port)
		acc, ok := byMatch[key]
		if !ok {
			acc = &matchAccumulator{
				clients: make(map[string]struct{}),
				ip:      ip,
				port:    l.Port,
			}
			byMatch[key] = acc
		}
		acc.clients[client] = struct{}{}
		if l.Port < acc.port {
			acc.port = l.Port
		}
		acc.upMbps = tightest(acc.upMbps, l.UpMbps)
		acc.downMbps = tightest(acc.downMbps, l.DownMbps)
	}
	out := make([]ClientLimit, 0, len(byMatch))
	for _, acc := range byMatch {
		clients := make([]string, 0, len(acc.clients))
		for client := range acc.clients {
			clients = append(clients, client)
		}
		sort.Strings(clients)
		out = append(out, ClientLimit{
			Client:   strings.Join(clients, ","),
			Port:     acc.port,
			IP:       acc.ip.String(),
			UpMbps:   acc.upMbps,
			DownMbps: acc.downMbps,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Client != out[j].Client {
			return out[i].Client < out[j].Client
		}
		if out[i].IP != out[j].IP {
			return out[i].IP < out[j].IP
		}
		return out[i].Port < out[j].Port
	})
	return out
}

func matchKey(ip net.IP, port int) string {
	canon := ip.String()
	if ip.To4() != nil {
		return canon + "|" + strconv.Itoa(port)
	}
	return canon
}

func tightest(current int, candidate int) int {
	if candidate <= 0 {
		return current
	}
	if current <= 0 || candidate < current {
		return candidate
	}
	return current
}

/*
limitsFingerprint is the identity of a normalized rule set. The caller uses it
to skip re-installing an identical tree, so repeated reconciles cost one tc
probe instead of a full teardown.
*/
func limitsFingerprint(limits []ClientLimit) string {
	var b strings.Builder
	for _, l := range limits {
		fmt.Fprintf(&b, "%s|%d|%s|%d|%d\n", l.Client, l.Port, l.IP, l.UpMbps, l.DownMbps)
	}
	return b.String()
}

/*
egressBucket is one HTB class on the egress side: every entry shares the class
and therefore the downlink ceiling.
*/
type egressBucket struct {
	classID  string
	downMbps int
	entries  []ClientLimit
}

func egressBuckets(limits []ClientLimit) ([]egressBucket, error) {
	order := make([]string, 0)
	entries := make(map[string][]ClientLimit)
	rates := make(map[string]int)
	for _, l := range limits {
		if l.DownMbps <= 0 {
			continue
		}
		if _, ok := entries[l.Client]; !ok {
			order = append(order, l.Client)
		}
		entries[l.Client] = append(entries[l.Client], l)
		rates[l.Client] = tightest(rates[l.Client], l.DownMbps)
	}
	if len(order) > maxShapedClients {
		return nil, fmt.Errorf("netlimit: %d shaped clients exceed the %d class budget", len(order), maxShapedClients)
	}
	buckets := make([]egressBucket, 0, len(order))
	for index, client := range order {
		buckets = append(buckets, egressBucket{
			classID:  classIDForIndex(index),
			downMbps: rates[client],
			entries:  entries[client],
		})
	}
	return buckets, nil
}

func classIDForIndex(index int) string {
	return fmt.Sprintf("1:%X", firstClassID+index)
}

func nextFilterPrio(prio int) int {
	if prio >= maxFilterPrio {
		return 10
	}
	return prio + 1
}

/*
egressFilterArgs routes the traffic of one match into its bucket class. IPv4
traffic is matched on the client address and the inbound port; IPv6 traffic is
matched on the client address alone, because u32 carries no IPv6 transport
header keys.
*/
func egressFilterArgs(iface string, prio int, classID string, l ClientLimit) ([]string, error) {
	ip := net.ParseIP(l.IP)
	if ip == nil {
		return nil, fmt.Errorf("netlimit: invalid client address %q", l.IP)
	}
	base := []string{"filter", "add", "dev", iface, "parent", rootHandle, "protocol"}
	if v4 := ip.To4(); v4 != nil {
		return append(base, "ip", "prio", strconv.Itoa(prio), "u32",
			"match", "ip", "dst", v4.String()+"/32",
			"match", "ip", "sport", strconv.Itoa(l.Port), "0xffff",
			"flowid", classID), nil
	}
	return append(base, "ipv6", "prio", strconv.Itoa(prio), "u32",
		"match", "ip6", "dst", ip.String()+"/128",
		"flowid", classID), nil
}

/*
ingressFilterArgs polices one match's uplink. Each match carries its own police
filter, so an address that appears behind two ports of the same client is
policed once per match.
*/
func ingressFilterArgs(iface string, prio int, l ClientLimit) ([]string, error) {
	ip := net.ParseIP(l.IP)
	if ip == nil {
		return nil, fmt.Errorf("netlimit: invalid client address %q", l.IP)
	}
	base := []string{"filter", "add", "dev", iface, "parent", ingressHandle, "protocol"}
	var args []string
	if v4 := ip.To4(); v4 != nil {
		args = append(base, "ip", "prio", strconv.Itoa(prio), "u32",
			"match", "ip", "src", v4.String()+"/32",
			"match", "ip", "dport", strconv.Itoa(l.Port), "0xffff")
	} else {
		args = append(base, "ipv6", "prio", strconv.Itoa(prio), "u32",
			"match", "ip6", "src", ip.String()+"/128")
	}
	return append(args, "police", "rate", fmt.Sprintf("%dmbit", l.UpMbps), "burst", rootBurst, "drop", "flowid", ":1"), nil
}
