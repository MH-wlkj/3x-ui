//go:build linux

package netlimit

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

/*
The shaping tree this package owns on the egress side. The root handle is

	fixed so a refresh can tell our own tree apart from a foreign one.
*/
const (
	rootHandle   = "1:"
	defaultClass = "1:FFFF"
	rootBurst    = "96k"
	rootQdiscTag = "htb 1:"
)

func supportedOnPlatform() bool {
	_, err := exec.LookPath("tc")
	return err == nil
}

func applyPlatform(iface string, limits []PortLimit) error {
	if !supportedOnPlatform() {
		return errors.New("tc is not available on this host")
	}
	if err := clear(iface); err != nil {
		return err
	}
	if len(limits) == 0 {
		return nil
	}
	if err := installEgress(iface, limits); err != nil {
		_ = clear(iface)
		return err
	}
	if err := installIngress(iface, limits); err != nil {
		logger.Warning("netlimit: ingress shaping failed, egress rules stay active:", err)
	}
	return nil
}

func clear(iface string) error {
	if hasOwnRoot(iface) {
		if err := run("qdisc", "del", "dev", iface, "root"); err != nil {
			return err
		}
	}
	_ = run("qdisc", "del", "dev", iface, "ingress")
	return nil
}

func hasOwnRoot(iface string) bool {
	out, err := exec.Command("tc", "qdisc", "show", "dev", iface).CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), rootQdiscTag)
}

func installEgress(iface string, limits []PortLimit) error {
	if err := run("qdisc", "add", "dev", iface, "root", "handle", rootHandle, "htb", "default", defaultClass[2:], "r2q", "1000"); err != nil {
		return err
	}
	if err := run("class", "add", "dev", iface, "parent", rootHandle, "classid", defaultClass, "htb", "rate", "10000mbit", "ceil", "10000mbit"); err != nil {
		return err
	}
	prio := 10
	for _, l := range limits {
		if l.DownMbps <= 0 {
			continue
		}
		rate := fmt.Sprintf("%dmbit", l.DownMbps)
		classid := classIDForPort(l.Port)
		if err := run("class", "add", "dev", iface, "parent", rootHandle, "classid", classid, "htb", "rate", rate, "ceil", rate, "burst", rootBurst, "cburst", rootBurst); err != nil {
			return err
		}
		if err := run("filter", "add", "dev", iface, "parent", rootHandle, "protocol", "ip", "prio", fmt.Sprint(prio), "u32", "match", "ip", "sport", fmt.Sprint(l.Port), "0xffff", "flowid", classid); err != nil {
			return err
		}
		prio++
	}
	return nil
}

func installIngress(iface string, limits []PortLimit) error {
	prio := 10
	added := false
	for _, l := range limits {
		if l.UpMbps <= 0 {
			continue
		}
		if !added {
			if err := run("qdisc", "add", "dev", iface, "handle", "ffff:", "ingress"); err != nil {
				return err
			}
			added = true
		}
		bucket := fmt.Sprintf("%dmbit", l.UpMbps)
		args := []string{
			"filter", "add", "dev", iface, "parent", "ffff:", "protocol", "ip",
			"prio", fmt.Sprint(prio), "u32", "match", "ip", "dport", fmt.Sprint(l.Port), "0xffff",
			"police", "rate", bucket, "burst", rootBurst, "drop", "flowid", ":1",
		}
		if err := run(args...); err != nil {
			return err
		}
		prio++
	}
	return nil
}

func classIDForPort(port int) string {
	if port >= 65535 {
		return "1:FFFE"
	}
	return fmt.Sprintf("1:%X", port)
}

/*
DetectInterface names the interface this host reaches the internet through,
so a fresh panel never has to guess between eth0, ens3 and venet0. The default
route is authoritative; when the host has no route table (some containers) the
first physical interface carrying a routable IPv4 address takes over.
*/
func DetectInterface() (string, error) {
	iface := parseDefaultRouteInterface(routeOutput("ip", "-o", "route", "show", "default"))
	if iface == "" {
		iface = parseDefaultRouteInterface(routeOutput("ip", "route", "show", "default"))
	}
	if iface != "" {
		return iface, nil
	}
	return fallbackInterface()
}

func routeOutput(args ...string) string {
	out, err := exec.Command("ip", args...).CombinedOutput()
	if err != nil {
		logger.Debug("ip route probe failed:", err)
		return ""
	}
	return string(out)
}

func fallbackInterface() (string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	first := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || isVirtualName(iface.Name) {
			continue
		}
		if first == "" {
			first = iface.Name
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil && !ipnet.IP.IsLinkLocalUnicast() {
				return iface.Name, nil
			}
		}
	}
	if first == "" {
		return "", errors.New("no usable host interface found")
	}
	return first, nil
}

func isVirtualName(name string) bool {
	return strings.HasPrefix(name, "docker") ||
		strings.HasPrefix(name, "veth") ||
		strings.HasPrefix(name, "br-") ||
		strings.HasPrefix(name, "virbr") ||
		strings.HasPrefix(name, "tun") ||
		strings.HasPrefix(name, "tap")
}

func run(args ...string) error {
	cmd := exec.Command("tc", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tc %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
