package xray

import (
	"encoding/json"
	"net/netip"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

// DesktopHost is what differs when w-vpn is the VPN client of the PC it runs
// on rather than of a router's LAN.
type DesktopHost struct {
	// Uplink is the interface with the PC's real internet connection and its
	// DNS servers; "" if there is none now.
	Uplink func() (iface string, dns []string)
}

// Desktop is set once, before anything else runs, by the Windows app. On a
// router it is nil.
var Desktop *DesktopHost

// The mixed inbound and the TUN take traffic apart or together (Settings.Mode).
const (
	ModeTun   = "tun"
	ModeProxy = "proxy"
	ModeBoth  = "both"
)

// ModeOf is the PC's mode; anything unknown (a router's backup) is the TUN.
func ModeOf(s *store.Settings) (tun, proxy bool) {
	switch s.Mode {
	case ModeProxy:
		return false, true
	case ModeBoth:
		return true, true
	}
	return true, false
}

// Guarded tells whether the kill switch has to be up. It is about the TUN: with
// the system proxy alone, programs that ignore the proxy go direct by design.
func Guarded(s *store.State) bool {
	tun, _ := ModeOf(&s.Settings)
	return s.Enabled && s.Settings.KillSwitch && tun
}

// LanPrefixes is lanRanges parsed.
func LanPrefixes() (out []netip.Prefix) {
	for _, c := range lanRanges {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// desktopDNS is what programs ask while the TUN is up. Being ordinary public
// addresses, the queries follow the config's own rules like any traffic, so
// templates need nothing added.
var desktopDNS = []string{"1.1.1.1", "8.8.8.8"}

// lanRanges never enter the TUN: the local network and whatever is behind it,
// other VPNs' addresses, multicast.
var lanRanges = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
	"172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/3",
}

// tunRoutes is all of IPv4 but lanRanges. As every route is narrower than the
// default one, they win whatever the interfaces' metrics are.
var tunRoutes = func() []string {
	lan := LanPrefixes()
	var out []string
	var split func(p netip.Prefix)
	split = func(p netip.Prefix) {
		overlaps := false
		for _, l := range lan {
			if l.Bits() <= p.Bits() && l.Contains(p.Addr()) {
				return
			}
			overlaps = overlaps || l.Overlaps(p)
		}
		if !overlaps {
			out = append(out, p.String())
			return
		}
		a := p.Addr().As4()
		split(netip.PrefixFrom(p.Addr(), p.Bits()+1))
		a[p.Bits()/8] |= 0x80 >> (p.Bits() % 8)
		split(netip.PrefixFrom(netip.AddrFrom4(a), p.Bits()+1))
	}
	split(netip.MustParsePrefix("0.0.0.0/0"))
	return out
}()

// desktopInbounds: Xray sets the routes and DNS of the TUN itself, keeps its
// own connections out of it, and blocks DNS and IPv6 (which the TUN does not
// carry) from leaving past it.
func desktopInbounds(st *store.State, sniff any) []any {
	tun, proxy := ModeOf(&st.Settings)
	var in []any
	if tun {
		in = append(in, obj{
			"tag": tagTun, "protocol": "tun", "port": 0,
			"settings": obj{
				"name": DesktopTunName, "desc": "w-vpn", "mtu": tunMTU(st), "gateway": []string{TunGateway},
				"dns": desktopDNS, "autoSystemRoutingTable": tunRoutes, "autoOutboundsInterface": "auto",
				"autoSystemWfpBlockLeak": []string{"dns", "misconfigtun"},
			},
			"sniffing": sniff,
		})
	}
	if proxy {
		in = append(in, obj{
			"tag": tagMixed, "protocol": "mixed", "listen": "127.0.0.1", "port": st.Settings.ProxyPort,
			"settings": obj{"udp": true}, "sniffing": sniff,
		})
	}
	return in
}

const (
	tagTestDNS    = "w-test-dns"
	tagTestDirect = "w-test-direct"
)

// bindToUplink keeps a test instance out of the TUN of the main one: without
// it the test would measure the server through the VPN that is on, and fail
// for every server when that VPN is down. Names are resolved with the
// uplink's DNS for the same reason.
func bindToUplink(cfg []byte, iface string, dns []string) ([]byte, error) {
	if iface == "" {
		return cfg, nil
	}
	var m obj
	if err := json.Unmarshal(cfg, &m); err != nil {
		return nil, err
	}
	child := func(o obj, key string) obj {
		c, _ := o[key].(obj)
		if c == nil {
			c = obj{}
			o[key] = c
		}
		return c
	}
	outs, _ := m["outbounds"].([]any)
	for _, x := range outs {
		o, ok := x.(obj)
		if !ok {
			continue
		}
		if p, _ := o["protocol"].(string); p == "blackhole" || p == "dns" {
			continue
		}
		so := child(child(o, "streamSettings"), "sockopt")
		if d, _ := so["dialerProxy"].(string); d != "" {
			continue // leaves through another outbound, which is bound
		}
		so["interface"] = iface
		if s, _ := so["domainStrategy"].(string); len(dns) > 0 && (s == "" || s == "AsIs") {
			so["domainStrategy"] = "UseIP"
		}
	}
	if len(dns) > 0 {
		m["outbounds"] = append(outs, obj{"tag": tagTestDirect, "protocol": "freedom",
			"streamSettings": obj{"sockopt": obj{"interface": iface}}})
		m["dns"] = obj{"servers": dns, "tag": tagTestDNS}
		routing := child(m, "routing")
		rules, _ := routing["rules"].([]any)
		routing["rules"] = append([]any{obj{"type": "field", "inboundTag": []string{tagTestDNS},
			"outboundTag": tagTestDirect}}, rules...)
	}
	return json.Marshal(m)
}
