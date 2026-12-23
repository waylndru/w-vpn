package xray

import (
	"encoding/json"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func asDesktop(t *testing.T) {
	Desktop = &DesktopHost{Uplink: func() (string, []string) { return "", nil }}
	t.Cleanup(func() { Desktop = nil })
}

func inTun(ip string) bool {
	for _, r := range tunRoutes {
		if netip.MustParsePrefix(r).Contains(netip.MustParseAddr(ip)) {
			return true
		}
	}
	return false
}

func TestTunRoutes(t *testing.T) {
	for _, ip := range []string{"1.1.1.1", "8.8.8.8", "9.255.255.255", "11.0.0.0", "100.63.255.255", "100.128.0.0",
		"126.1.1.1", "128.0.0.1", "172.15.255.255", "172.32.0.0", "192.167.1.1", "192.169.0.0", "198.18.0.2", "223.255.255.255"} {
		if !inTun(ip) {
			t.Errorf("%s misses the TUN", ip)
		}
	}
	for _, ip := range []string{"0.0.0.1", "10.0.0.1", "100.64.0.1", "127.0.0.1", "169.254.1.1", "172.16.0.1", "172.18.20.2",
		"172.31.255.255", "192.168.1.1", "224.0.0.251", "255.255.255.255"} {
		if inTun(ip) {
			t.Errorf("%s goes into the TUN", ip)
		}
	}
	for i, a := range tunRoutes { // Windows gets each address once
		for _, b := range tunRoutes[i+1:] {
			if netip.MustParsePrefix(a).Overlaps(netip.MustParsePrefix(b)) {
				t.Errorf("%s overlaps %s", a, b)
			}
		}
	}
}

func TestDesktopModes(t *testing.T) {
	asDesktop(t)
	srv := &store.Server{Kind: store.KindJSON, Config: json.RawMessage(rwTemplate)}
	for mode, want := range map[string]string{ModeTun: "tun", ModeProxy: "mixed", ModeBoth: "tun,mixed", "": "tun"} {
		// a router's backup may have the LAN's DNS server on
		st := &store.State{Settings: store.Settings{Mode: mode, ProxyPort: 17881, DNSEnabled: true, DNSPort: 53}}
		raw, err := Build(st, srv)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Inbounds []struct{ Protocol, Listen string }
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, in := range cfg.Inbounds {
			got = append(got, in.Protocol)
			if in.Protocol == "mixed" && in.Listen != "127.0.0.1" {
				t.Errorf("proxy listens on %q", in.Listen)
			}
		}
		if s := strings.Join(got, ","); s != want {
			t.Errorf("mode %q: inbounds %s, want %s", mode, s, want)
		}
		if strings.Contains(string(raw), tagDNSOut) {
			t.Errorf("mode %q: has the LAN's DNS path", mode)
		}
	}
}

func TestBindToUplink(t *testing.T) {
	in := `{"outbounds":[
	  {"tag":"a","protocol":"vless","streamSettings":{"network":"raw"}},
	  {"tag":"b","protocol":"vless","streamSettings":{"sockopt":{"dialerProxy":"a"}}},
	  {"tag":"c","protocol":"freedom","streamSettings":{"sockopt":{"domainStrategy":"UseIPv4"}}},
	  {"tag":"d","protocol":"blackhole"}],
	  "routing":{"rules":[{"type":"field","inboundTag":["tun"],"outboundTag":"a"}]}}`
	out, err := bindToUplink([]byte(in), "Ethernet 2", []string{"192.168.1.1"})
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Outbounds []struct {
			Tag            string
			StreamSettings struct{ Sockopt map[string]string }
		}
		Routing struct {
			Rules []struct{ InboundTag []string }
		}
	}
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{"a": {"Ethernet 2", "UseIP"}, "b": {"", ""}, "c": {"Ethernet 2", "UseIPv4"},
		"d": {"", ""}, tagTestDirect: {"Ethernet 2", ""}}
	for _, o := range m.Outbounds {
		so := o.StreamSettings.Sockopt
		if got := [2]string{so["interface"], so["domainStrategy"]}; got != want[o.Tag] {
			t.Errorf("%s: %v, want %v", o.Tag, got, want[o.Tag])
		}
		delete(want, o.Tag)
	}
	if len(want) > 0 {
		t.Errorf("missing outbounds: %v", want)
	}
	if len(m.Routing.Rules) != 2 || m.Routing.Rules[0].InboundTag[0] != tagTestDNS {
		t.Errorf("rules: %+v", m.Routing.Rules)
	}
	if same, _ := bindToUplink([]byte(in), "", nil); string(same) != in {
		t.Error("changed without an uplink")
	}
}

// The real Xray has to accept the desktop configs (XRAY_BIN, see dev-go.sh).
func TestDesktopConfigsAccepted(t *testing.T) {
	bin := os.Getenv("XRAY_BIN")
	if bin == "" {
		t.Skip("XRAY_BIN is not set")
	}
	asDesktop(t)
	env := NewEnv(bin, os.Getenv("XRAY_LOCATION_ASSET"))
	srv := &store.Server{Kind: store.KindJSON, Config: json.RawMessage(strings.ReplaceAll(rwTemplate, "geoip:private", "10.0.0.0/8"))}
	for _, mode := range []string{ModeTun, ModeProxy, ModeBoth} {
		st := &store.State{Settings: store.Settings{Mode: mode, ProxyPort: 17881}}
		cfg, err := Build(st, srv)
		if err != nil {
			t.Fatal(err)
		}
		if err := env.Check(cfg); err != nil {
			t.Errorf("mode %s: %v", mode, err)
		}
	}
	st := &store.State{}
	cfg, err := BuildTest(st, srv, 21080)
	if err == nil {
		cfg, err = narrowForTest(cfg)
	}
	if err == nil {
		cfg, err = bindToUplink(cfg, "lo", []string{"192.168.1.1"})
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Check(cfg); err != nil {
		t.Errorf("test config: %v", err)
	}
}

func TestRetryDelayDesktop(t *testing.T) {
	asDesktop(t)
	for fails, want := range []time.Duration{100 * time.Millisecond, 3 * time.Second, 6 * time.Second} {
		if got := retryDelay(fails); got != want {
			t.Errorf("after %d failures: %s, want %s", fails, got, want)
		}
	}
}

func TestGuarded(t *testing.T) {
	st := func(on, kill bool, mode string) *store.State {
		return &store.State{Enabled: on, Settings: store.Settings{KillSwitch: kill, Mode: mode}}
	}
	for _, c := range []struct {
		st   *store.State
		want bool
	}{
		{st(true, true, ModeTun), true}, {st(true, true, ModeBoth), true}, {st(true, true, ModeProxy), false},
		{st(false, true, ModeTun), false}, {st(true, false, ModeTun), false},
	} {
		if got := Guarded(c.st); got != c.want {
			t.Errorf("%+v: %v", c.st.Settings, got)
		}
	}
}
