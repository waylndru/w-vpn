//go:build !windows

// Package netsetup steers traffic that the router sends into the container
// through Xray's TUN. Only packets that arrive on the LAN interface are
// steered; Xray's own connections start in the container and keep using the
// main table, so they cannot loop back into the TUN.
package netsetup

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	Table     = "100"
	RulePref  = "100"
	LocalPref = "99"
)

type Setup struct {
	LanIface string
	TunName  string
	Log      func(string)

	ifindex atomic.Int64 // of the TUN the route was last seen on
}

func run(args ...string) (string, error) {
	out, err := exec.Command("ip", args...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("ip %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// DetectLan returns the interface of the default route (eth0 in a RouterOS
// container), unless WVPN_LAN_IFACE names one.
func DetectLan() string {
	if v := os.Getenv("WVPN_LAN_IFACE"); v != "" {
		return v
	}
	out, err := run("-4", "route", "show", "default")
	if err == nil {
		f := strings.Fields(out)
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "dev" {
				return f[i+1]
			}
		}
	}
	return "eth0"
}

func readSysctl(path string) string {
	b, err := os.ReadFile("/proc/sys/" + strings.ReplaceAll(path, ".", "/"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func writeSysctl(path, value string) error {
	return os.WriteFile("/proc/sys/"+strings.ReplaceAll(path, ".", "/"), []byte(value), 0o644)
}

// Prepare sets what does not depend on Xray running: forwarding, the rule
// that sends LAN traffic to our table, and the kill switch. While the TUN is
// missing (Xray stopped or restarting) the table holds only an unreachable
// route, so traffic is refused rather than sent out unprotected.
func (s *Setup) Prepare() error {
	for _, kv := range [][2]string{
		{"net.ipv4.ip_forward", "1"},
		{"net.ipv6.conf.all.forwarding", "1"},
		{"net.ipv4.conf.all.rp_filter", "0"},
		{"net.ipv4.conf.default.rp_filter", "0"},
	} {
		if readSysctl(kv[0]) == kv[1] {
			continue
		}
		if err := writeSysctl(kv[0], kv[1]); err != nil && kv[0] == "net.ipv4.ip_forward" {
			s.Log(fmt.Sprintf("[w-vpn] IP forwarding is off and cannot be enabled (%v); routed traffic will not pass", err))
		}
	}
	for _, fam := range []string{"-4", "-6"} {
		// drop our old rules, if a restart left them
		for _, pref := range []string{LocalPref, RulePref} {
			for i := 0; i < 5; i++ {
				if _, err := run(fam, "rule", "del", "pref", pref); err != nil {
					break
				}
			}
		}
		// Packets for the container itself (web UI, DNS replies, ARP) must be
		// delivered locally before our rule steers the rest into the TUN.
		// Docker keeps "lookup local" at pref 0, but RouterOS containers have
		// it at 200, after our rule; so we put our own copy in front.
		if _, err := run(fam, "rule", "add", "lookup", "local", "pref", LocalPref); err != nil && fam == "-4" {
			return err
		}
		if _, err := run(fam, "rule", "add", "iif", s.LanIface, "lookup", Table, "pref", RulePref); err != nil {
			if fam == "-4" {
				return err
			}
			continue
		}
		if _, err := run(fam, "route", "replace", "unreachable", "default", "metric", "65000", "table", Table); err != nil && fam == "-4" {
			return err
		}
	}
	return nil
}

// AttachTun points the table at the TUN once Xray has created it. A new TUN
// comes with every start of Xray, and its routes go with the old one. Xray
// creates the device before it brings it up, so the link is set up here and
// the route is retried until it takes: one failed attempt would leave the
// table with only the kill switch.
func (s *Setup) AttachTun() error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		err := s.attachOnce()
		if err == nil {
			s.Log(fmt.Sprintf("[w-vpn] traffic from %s now goes through %s", s.LanIface, s.TunName))
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (s *Setup) attachOnce() error {
	if _, err := run("link", "show", s.TunName); err != nil {
		return fmt.Errorf("%s did not appear", s.TunName)
	}
	_, _ = run("link", "set", "dev", s.TunName, "up")
	_ = writeSysctl("net.ipv4.conf."+s.TunName+".rp_filter", "0")
	if _, err := run("-4", "route", "replace", "default", "dev", s.TunName, "metric", "1", "table", Table); err != nil {
		return err
	}
	s.ifindex.Store(tunIndex(s.TunName))
	_, _ = run("-6", "route", "replace", "default", "dev", s.TunName, "metric", "1", "table", Table)
	return nil
}

// TunAttached tells whether the table still sends traffic to the TUN. Asked
// every few seconds, so unless full is set it only looks in /sys whether the
// device is the one the route was put on, and up: a route goes away with its
// device or when that is brought down. full asks `ip` (a new process).
func (s *Setup) TunAttached(full bool) bool {
	idx := tunIndex(s.TunName)
	if !full && idx > 0 {
		return idx == s.ifindex.Load()
	}
	out, err := run("-4", "route", "show", "table", Table, "default", "dev", s.TunName)
	return err == nil && strings.TrimSpace(out) != ""
}

// tunIndex is the interface index of a device that is up, or 0.
func tunIndex(name string) int64 {
	read := func(f string) int64 {
		b, err := os.ReadFile("/sys/class/net/" + name + "/" + f)
		if err != nil {
			return 0
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(string(b)), 0, 64)
		return n
	}
	if read("flags")&1 == 0 { // IFF_UP
		return 0
	}
	return read("ifindex")
}

// ContainerIP returns the IPv4 address of the LAN interface, for the
// RouterOS commands the UI shows.
func (s *Setup) ContainerIP() string {
	out, err := run("-4", "-o", "addr", "show", "dev", s.LanIface)
	if err != nil {
		return ""
	}
	f := strings.Fields(out)
	for i := 0; i+1 < len(f); i++ {
		if f[i] == "inet" {
			ip, _, _ := strings.Cut(f[i+1], "/")
			return ip
		}
	}
	return ""
}

func (s *Setup) Gateway() string {
	out, err := run("-4", "route", "show", "default")
	if err != nil {
		return ""
	}
	f := strings.Fields(out)
	for i := 0; i+1 < len(f); i++ {
		if f[i] == "via" {
			return f[i+1]
		}
	}
	return ""
}
