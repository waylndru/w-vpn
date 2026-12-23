package desktop

import (
	"net/netip"
	"slices"
	"sync"

	"github.com/tailscale/wf"
	"golang.org/x/sys/windows"
)

// KillSwitch keeps programs from reaching the internet past the VPN. Its
// filters do not watch whether the VPN is up: what leaves with the TUN's own
// address passes, and with the TUN gone nothing has that address. So there is
// no moment between a crash of Xray and the block.
//
// Windows drops the filters when our process ends, however it ends: a broken
// app must not leave the PC without a network.
type KillSwitch struct {
	TUN netip.Addr     // the TUN's address
	LAN []netip.Prefix // reached directly, as with the VPN on

	mu   sync.Mutex
	sess *wf.Session
	apps []string
}

// lan6 is what stays reachable over IPv6, which the TUN does not carry.
var lan6 = []netip.Prefix{
	netip.MustParsePrefix("fe80::/10"), netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("ff00::/8"),
}

// Set turns the block on or off. apps are the programs it does not apply to:
// Xray, which has to reach its server, and the service itself.
func (k *KillSwitch) Set(on bool, apps ...string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !on {
		apps = nil
	}
	if (k.sess != nil) == on && slices.Equal(k.apps, apps) {
		return nil
	}
	var sess *wf.Session
	if on {
		var err error
		if sess, err = k.open(apps); err != nil {
			return err
		}
	}
	if k.sess != nil { // the new filters work already: no gap
		k.sess.Close()
	}
	k.sess, k.apps = sess, apps
	return nil
}

func (k *KillSwitch) open(apps []string) (_ *wf.Session, err error) {
	sess, err := wf.New(&wf.Options{Name: "w-vpn kill switch", Dynamic: true})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			sess.Close()
		}
	}()
	id, err := windows.GenerateGUID()
	if err != nil {
		return nil, err
	}
	sub := wf.SublayerID(id)
	if err := sess.AddSublayer(&wf.Sublayer{ID: sub, Name: "w-vpn kill switch", Weight: 0xffff}); err != nil {
		return nil, err
	}
	add := func(name string, layer wf.LayerID, weight uint64, action wf.Action, when ...*wf.Match) error {
		id, err := windows.GenerateGUID()
		if err != nil {
			return err
		}
		return sess.AddRule(&wf.Rule{ID: wf.RuleID(id), Name: "w-vpn: " + name, Layer: layer, Sublayer: sub,
			Weight: weight, Conditions: when, Action: action})
	}
	prefixes := func(list []netip.Prefix) (m []*wf.Match) { // any of them
		for _, p := range list {
			m = append(m, &wf.Match{Field: wf.FieldIPRemoteAddress, Op: wf.MatchTypePrefix, Value: p})
		}
		return m
	}
	for _, l := range []struct {
		id  wf.LayerID
		lan []netip.Prefix
	}{{wf.LayerALEAuthConnectV4, k.LAN}, {wf.LayerALEAuthConnectV6, lan6}} {
		// from the most important down; the first that fits decides
		if err := add("loopback", l.id, 60, wf.ActionPermit,
			&wf.Match{Field: wf.FieldFlags, Op: wf.MatchTypeFlagsAllSet, Value: wf.ConditionFlagIsLoopback}); err != nil {
			return nil, err
		}
		for _, app := range apps {
			appID, err := wf.AppID(app)
			if err != nil {
				return nil, err
			}
			if err := add("own programs", l.id, 50, wf.ActionPermit,
				&wf.Match{Field: wf.FieldALEAppID, Op: wf.MatchTypeEqual, Value: appID}); err != nil {
				return nil, err
			}
		}
		if l.id == wf.LayerALEAuthConnectV4 {
			if err := add("the VPN", l.id, 40, wf.ActionPermit,
				&wf.Match{Field: wf.FieldIPLocalAddress, Op: wf.MatchTypeEqual, Value: k.TUN}); err != nil {
				return nil, err
			}
		}
		// a router on the LAN would pass the names on to the provider
		if err := add("DNS past the VPN", l.id, 30, wf.ActionBlock,
			&wf.Match{Field: wf.FieldIPRemotePort, Op: wf.MatchTypeEqual, Value: uint16(53)}); err != nil {
			return nil, err
		}
		if err := add("local network", l.id, 20, wf.ActionPermit, prefixes(l.lan)...); err != nil {
			return nil, err
		}
		if err := add("everything else", l.id, 10, wf.ActionBlock); err != nil {
			return nil, err
		}
	}
	return sess, nil
}
