//go:build linux

package netlimit

import (
	"errors"
	"fmt"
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

func run(args ...string) error {
	cmd := exec.Command("tc", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tc %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
