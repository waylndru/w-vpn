package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/netsetup"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// testServer runs a stand-in for Xray that rejects configs holding "BAD".
func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "xray")
	script := "#!/bin/sh\ncase \"$*\" in *-test*) ! grep -q BAD; exit;; esac\nexec sleep 60\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range geoFiles {
		if err := os.WriteFile(filepath.Join(dir, f), make([]byte, minGeoSize), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(filepath.Join(dir, "data"), func(*store.State) {})
	if err != nil {
		t.Fatal(err)
	}
	env, logs := xray.NewEnv(bin, dir), xray.NewLogBuffer(100)
	s := New("test", st, env, nil, xray.NewManager(env, logs), nil, logs, nil)
	t.Cleanup(s.mgr.Stop)
	return s
}

func call(h http.HandlerFunc, id, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func link(id, proto string) store.Server {
	return store.Server{ID: id, Name: id, Kind: store.KindLink, Outbound: json.RawMessage(`{"protocol":"` + proto + `"}`)}
}

func TestRejectedServerIsNotSelected(t *testing.T) {
	s := testServer(t)
	_ = s.store.Update(func(st *store.State) error {
		st.Servers = []store.Server{link("a", "vless"), link("b", "BAD")}
		return nil
	})
	if w := call(s.handleSelect, "a", ""); w.Code != 200 {
		t.Fatalf("select a: %s", w.Body)
	}
	pid := s.mgr.Status().Pid
	if w := call(s.handleSelect, "b", ""); w.Code != 400 {
		t.Errorf("select b: HTTP %d", w.Code)
	}
	if w := call(s.handleServerUpdate, "a", `{"json":{"protocol":"BAD"}}`); w.Code != 400 {
		t.Errorf("edit a: HTTP %d", w.Code)
	}
	if w := call(s.handleServerUpdate, "a", `{"json":null}`); w.Code != 400 {
		t.Errorf("null outbound: HTTP %d", w.Code)
	}
	if st := s.store.Get(); st.SelectedID != "a" || string(st.Servers[0].Outbound) != `{"protocol":"vless"}` {
		t.Errorf("state changed: selected %s, %s", st.SelectedID, st.Servers[0].Outbound)
	}
	if s.mgr.Status().Pid != pid {
		t.Error("Xray was restarted")
	}
}

func TestSettingsRestartOnlyWhenNeeded(t *testing.T) {
	s := testServer(t)
	_ = s.store.Update(func(st *store.State) error {
		st.Settings = store.Settings{DNSPort: 53, ProxyPort: 10808, MTU: 1500, AutoTestMinutes: 1, TestTimeout: 10}
		st.Servers = []store.Server{link("a", "vless")}
		return nil
	})
	call(s.handleSelect, "a", "")
	pid := s.mgr.Status().Pid
	save := func(change func(*store.Settings)) {
		t.Helper()
		cfg := s.store.Get().Settings
		change(&cfg)
		b, _ := json.Marshal(cfg)
		if w := call(s.handleSettingsSave, "", string(b)); w.Code != 200 {
			t.Fatalf("save: %s", w.Body)
		}
	}
	save(func(c *store.Settings) { c.UserAgent = "x" })
	if s.mgr.Status().Pid != pid {
		t.Error("a setting Xray does not see restarted it")
	}
	save(func(c *store.Settings) { c.MTU = 1400 })
	if now := s.mgr.Status(); now.Pid == pid || !now.Running {
		t.Error("a new MTU did not restart Xray")
	}
}

func TestRefreshSub(t *testing.T) {
	s := testServer(t)
	interval, code := "6", 200
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("profile-update-interval", interval)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`[{"remarks":"A & B","outbounds":[{"protocol":"vless","settings":{"address":"h","port":1}}]}]`))
	}))
	defer h.Close()
	const token = "SecretToken123"
	_ = s.store.Update(func(st *store.State) error {
		st.Subscriptions = []store.Subscription{{ID: "s", URL: h.URL + "/sub/" + token}}
		return nil
	})
	refresh := func() store.State {
		_, _ = s.refreshSub(context.Background(), "s")
		return s.store.Get()
	}
	id := refresh().Servers[0].ID
	call(s.handleSelect, id, "")
	call(s.handleServerUpdate, id, `{"name":"Mine"}`)
	pid := s.mgr.Status().Pid
	interval = "3"
	st := refresh()
	if st.SelectedID != id || st.Servers[0].Name != "Mine" {
		t.Errorf("selected %s, name %q", st.SelectedID, st.Servers[0].Name)
	}
	if s.mgr.Status().Pid != pid {
		t.Error("an unchanged server restarted Xray")
	}
	if n := st.Subscriptions[0].UpdateEvery(); n != 3 {
		t.Errorf("interval %d, want the subscription's 3", n)
	}
	code = 500
	refresh()
	h.Close()
	refresh()
	for _, l := range s.logs.Since(0) {
		if strings.Contains(l.Text, token) {
			t.Errorf("token in the log: %s", l.Text)
		}
	}
}

func TestTokenWithPipeInName(t *testing.T) {
	tok, _ := makeToken("s", "a|b")
	if !checkToken("s", "a|b", tok) || checkToken("s", "a", tok) || checkToken("x", "a|b", tok) {
		t.Error("wrong verdict")
	}
}

func asPC(t *testing.T, on bool) {
	t.Helper()
	xray.Desktop = nil
	if on {
		xray.Desktop = &xray.DesktopHost{Uplink: func() (string, []string) { return "", nil }}
	}
	t.Cleanup(func() { xray.Desktop = nil })
}

func TestOwnUserAgent(t *testing.T) {
	const own = "" // replaced by the default
	for _, pc := range []bool{false, true} {
		asPC(t, pc)
		def := map[bool]string{false: "w-vpn/2/RouterOS", true: "w-vpn/2/Windows"}[pc]
		for in, want := range map[string]string{
			"": own, "w-vpn-mikrotik/0.1.0": own, "w-vpn-mikrotik/dev": own, "w-vpn/0.6.0": own,
			"w-vpn/0.6.0/Windows": own, "w-vpn/0.6.0-beta.1/RouterOS": own,
			"Happ/3.6.0": "Happ/3.6.0", "w-vpn": "w-vpn", "w-vpn/1/Android": "w-vpn/1/Android",
			"w-vpn/1/Windows/x": "w-vpn/1/Windows/x", "w-vpn/1 (mine)": "w-vpn/1 (mine)",
			"w-vpn-mikrotik/1;x": "w-vpn-mikrotik/1;x", "my w-vpn/1": "my w-vpn/1",
		} {
			if want == own {
				want = def
			}
			if got := OwnUserAgent(in, "2"); got != want {
				t.Errorf("PC %v, %q: got %q, want %q", pc, in, got, want)
			}
		}
	}
}

func TestSystemTellsOwnUserAgent(t *testing.T) {
	s := testServer(t)
	s.net = &netsetup.Setup{}
	s.env.SetBin("/bin/false") // the stand-in does not know "version"
	var v struct{ OwnUserAgent string }
	if err := json.Unmarshal(call(s.handleSystem, "", "").Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.OwnUserAgent != "w-vpn/test/RouterOS" {
		t.Errorf("got %q", v.OwnUserAgent)
	}
}

func TestStartsBeforeGeoFiles(t *testing.T) {
	s := testServer(t)
	for _, f := range geoFiles {
		_ = os.Remove(filepath.Join(s.env.AssetDir, f))
	}
	release := make(chan struct{})
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release // a slow download
		_, _ = w.Write(geoFile())
	}))
	defer h.Close()
	_ = s.store.Update(func(st *store.State) error {
		st.Settings.GeoIPURL, st.Settings.GeoSiteURL = h.URL, h.URL
		st.Servers = []store.Server{link("a", "vless")}
		st.SelectedID, st.Enabled = "a", true
		return nil
	})
	done := make(chan struct{})
	go func() { s.bringUp(context.Background()); close(done) }()
	for i := 0; i < 50 && !s.mgr.Status().Running; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	pid := s.mgr.Status().Pid
	close(release)
	<-done
	if pid == 0 {
		t.Error("Xray waited for the geo files")
	}
	if !s.haveGeo() {
		t.Error("no geo files")
	}
	if s.mgr.Status().Pid != pid {
		t.Error("Xray was restarted for files it does not use")
	}
}

func TestKillSwitch(t *testing.T) {
	s := testServer(t)
	up := false
	var broken error
	s.Guard = func(on bool) error {
		if on && !up && s.mgr.Status().Running {
			t.Error("the block came after Xray had started")
		}
		if on && broken != nil {
			return broken
		}
		up = on
		return nil
	}
	_ = s.store.Update(func(st *store.State) error {
		st.Settings.KillSwitch = true
		st.Servers = []store.Server{link("a", "vless"), link("b", "BAD")}
		return nil
	})
	call(s.handleSelect, "a", "")
	if !up || !s.mgr.Status().Running {
		t.Fatalf("on: block %v, Xray %v", up, s.mgr.Status().Running)
	}
	// the VPN is on but has nothing to run
	_ = s.store.Update(func(st *store.State) error { st.SelectedID = "gone"; return nil })
	_ = s.apply()
	if !up || s.mgr.Status().Running {
		t.Errorf("without a server: block %v, Xray %v", up, s.mgr.Status().Running)
	}
	call(s.handleConnect, "", `{"enabled":false}`)
	if up {
		t.Error("the block stayed after the VPN was turned off")
	}
	broken = errors.New("no filters")
	if w := call(s.handleSelect, "a", ""); w.Code == 200 || s.mgr.Status().Running {
		t.Errorf("without a working block: HTTP %d, Xray %v", w.Code, s.mgr.Status().Running)
	}
}

func TestBackupLeavesHWIDAlone(t *testing.T) {
	s := testServer(t)
	set := func(id string) {
		_ = s.store.Update(func(st *store.State) error { st.Settings.HWID = id; return nil })
	}
	set("one")
	b := call(s.handleBackup, "", "").Body.String()
	if strings.Contains(b, `"one"`) {
		t.Error("the backup holds the HWID")
	}
	set("two")
	for _, body := range []string{b, strings.Replace(b, `"hwid":""`, `"hwid":"old"`, 1)} { // older versions wrote it
		if w := call(s.handleRestore, "", body); w.Code != 200 {
			t.Fatal(w.Body)
		}
		if got := s.store.Get().Settings.HWID; got != "two" {
			t.Errorf("HWID became %q", got)
		}
	}
}

// deviceSettings differ in every field between the two platforms, and between
// the device a backup is from (n = 1) and the one it is restored on (n = 2).
func deviceSettings(pc bool, n int) store.Settings {
	id := map[bool]string{false: "router", true: "pc"}[pc] + strconv.Itoa(n)
	c := store.Settings{UserAgent: "Mine/" + id, SendHWID: n == 1, HWID: "hwid-" + id, DeviceOS: "os-" + id, OSVersion: "ver-" + id,
		DeviceModel: "model-" + id, DNSEnabled: n == 1, DNSPort: 50 + n, ProxyEnabled: n == 1, ProxyPort: 1000 + n, MTU: 1400 + n,
		LogLevel: "level-" + id, AccessLog: n == 1, LinkRouting: json.RawMessage(`{"r":"` + id + `"}`),
		LinkDNS: json.RawMessage(`{"d":"` + id + `"}`), TestURL: "http://test-" + id, TestTimeout: n, AutoTest: n == 1, AutoTestMinutes: n,
		GeoIPURL: "ip-" + id, GeoSiteURL: "site-" + id}
	if pc {
		c.Mode, c.KillSwitch = map[int]string{1: xray.ModeBoth, 2: xray.ModeTun}[n], n == 1
	}
	return c
}

func setSettings(s *Server, c store.Settings) {
	_ = s.store.Update(func(st *store.State) error { st.Settings = c; return nil })
}

// oldBackup makes a backup what the versions before 0.6.0 wrote.
func oldBackup(t *testing.T, b string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(b), &m); err != nil {
		t.Fatal(err)
	}
	m["app"] = "w-vpn-mikrotik"
	delete(m, "platform")
	out, _ := json.Marshal(m)
	return string(out)
}

func TestRestoreBetweenPlatforms(t *testing.T) {
	for _, from := range []bool{false, true} {
		asPC(t, from)
		src := testServer(t)
		setSettings(src, deviceSettings(from, 1))
		_ = src.store.Update(func(st *store.State) error {
			st.Servers, st.SelectedID = []store.Server{link("a", "vless")}, "a"
			st.Subscriptions = []store.Subscription{{ID: "s"}}
			return nil
		})
		b := call(src.handleBackup, "", "").Body.String()
		if mark := map[bool]string{false: `"platform":"routeros"`, true: `"platform":"windows"`}[from]; !strings.Contains(b, mark) ||
			!strings.Contains(b, `"app":"w-vpn"`) {
			t.Errorf("PC %v: no %s or app mark", from, mark)
		}
		for _, to := range []bool{false, true} {
			for _, old := range []bool{false, true} {
				body := b
				if old {
					body = oldBackup(t, b)
				}
				asPC(t, to)
				s := testServer(t)
				now := deviceSettings(to, 2)
				setSettings(s, now)
				if w := call(s.handleRestore, "", body); w.Code != 200 {
					t.Fatal(w.Body)
				}
				want := deviceSettings(from, 1)
				want.HWID = now.HWID
				if from != to {
					want.Mode, want.KillSwitch = now.Mode, now.KillSwitch
					want.DNSEnabled, want.DNSPort = now.DNSEnabled, now.DNSPort
					want.ProxyEnabled, want.ProxyPort, want.MTU = now.ProxyEnabled, now.ProxyPort, now.MTU
					want.DeviceOS, want.OSVersion, want.DeviceModel = now.DeviceOS, now.OSVersion, now.DeviceModel
				}
				st := s.store.Get()
				if !reflect.DeepEqual(st.Settings, want) {
					t.Errorf("PC %v -> PC %v, old %v:\n got %+v\nwant %+v", from, to, old, st.Settings, want)
				}
				if len(st.Servers) != 1 || len(st.Subscriptions) != 1 || st.SelectedID != "a" {
					t.Errorf("PC %v -> PC %v, old %v: servers or subscriptions are missing", from, to, old)
				}
			}
		}
	}
}

func TestRestoreDefaultUserAgent(t *testing.T) {
	asPC(t, true)
	s := testServer(t)
	for _, ua := range []string{"w-vpn-mikrotik/0.5.1", "w-vpn/0.6.0/RouterOS", ""} {
		if w := call(s.handleRestore, "", `{"app":"w-vpn","platform":"routeros","settings":{"userAgent":"`+ua+`"}}`); w.Code != 200 {
			t.Fatal(w.Body)
		}
		if got := s.store.Get().Settings.UserAgent; got != "w-vpn/test/Windows" {
			t.Errorf("%q became %q", ua, got)
		}
	}
}

func TestRestoreRefusesForeignAndDamaged(t *testing.T) {
	for _, pc := range []bool{false, true} {
		asPC(t, pc)
		s := testServer(t)
		now := deviceSettings(pc, 2)
		setSettings(s, now)
		if w := call(s.handleRestore, "", `{"app":"other"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "not a w-vpn backup") {
			t.Errorf("foreign: HTTP %d %s", w.Code, w.Body)
		}
		// numbers and texts that cannot be right, or are not there, leave what was
		own := strings.ToLower(platform())
		for _, settings := range []string{`{}`, `{"mode":"","linkRouting":null,"linkDns":[1]}`,
			`{"mode":"warp","dnsPort":-1,"proxyPort":70000,"mtu":1,"testTimeout":-5,"autoTestMinutes":99999}`} {
			if w := call(s.handleRestore, "", `{"app":"w-vpn","platform":"`+own+`","settings":`+settings+`}`); w.Code != 200 {
				t.Fatal(w.Body)
			}
			want := now
			want.UserAgent, want.SendHWID, want.AutoTest = OwnUserAgent("", "test"), false, false
			if got := s.store.Get().Settings; !reflect.DeepEqual(got, want) {
				t.Errorf("PC %v, %s:\n got %+v\nwant %+v", pc, settings, got, want)
			}
		}
	}
}

// A restored mode and kill switch take effect like changed ones.
func TestRestoreAppliesModeAndKillSwitch(t *testing.T) {
	asPC(t, true)
	s := testServer(t)
	up := false
	s.Guard = func(on bool) error {
		if running := s.mgr.Status().Running; on && !up && running && !strings.Contains(string(s.mgr.Config()), `"mixed"`) {
			t.Error("the block came after the new Xray had started")
		}
		up = on
		return nil
	}
	restore := func(mode string, kill bool, server, selected string) int {
		t.Helper()
		b, _ := json.Marshal(backup{App: "w-vpn", Platform: "windows", Version: store.Version, SelectedID: selected,
			Settings: store.Settings{Mode: mode, KillSwitch: kill, ProxyPort: 17881, MTU: 1500},
			Servers:  []store.Server{link("a", server)}})
		return call(s.handleRestore, "", string(b)).Code
	}
	check := func(what string, block, running bool, inbounds string) {
		t.Helper()
		got := ""
		var cfg struct{ Inbounds []struct{ Protocol string } }
		_ = json.Unmarshal(s.mgr.Config(), &cfg)
		for _, in := range cfg.Inbounds {
			got += in.Protocol + " "
		}
		if run := s.mgr.Status().Running; up != block || s.guard.get().up != block || run != running || got != inbounds {
			t.Errorf("%s: block %v, Xray %v with %q", what, up, run, got)
		}
	}

	restore(xray.ModeTun, true, "vless", "a")
	check("VPN off", false, false, "")
	restore(xray.ModeProxy, false, "vless", "a")
	call(s.handleConnect, "", `{"enabled":true}`)
	check("VPN on", false, true, "mixed ")
	restore(xray.ModeTun, true, "vless", "a")
	check("proxy to TUN with the kill switch", true, true, "tun ")
	if code := restore(xray.ModeProxy, false, "BAD", "a"); code != 400 {
		t.Errorf("a config Xray rejects: HTTP %d", code)
	}
	check("rejected", true, true, "tun ")
	if c := s.store.Get().Settings; c.Mode != xray.ModeTun || !c.KillSwitch {
		t.Errorf("rejected, but stored: %s, %v", c.Mode, c.KillSwitch)
	}
	restore(xray.ModeProxy, true, "vless", "a")
	check("the proxy alone has no block", false, true, "mixed ")
	restore(xray.ModeBoth, true, "vless", "a")
	check("both", true, true, "tun mixed ")
	restore(xray.ModeBoth, true, "vless", "gone")
	check("nothing selected", false, false, "")
	if s.store.Get().Enabled {
		t.Error("the VPN stayed on without a server")
	}
}

func TestSettingsKeepTheHWID(t *testing.T) {
	s := testServer(t)
	_ = s.store.Update(func(st *store.State) error {
		st.Settings.HWID, st.Settings.DNSPort, st.Settings.ProxyPort = "mine", 53, 1080
		st.Settings.MTU, st.Settings.AutoTestMinutes, st.Settings.TestTimeout = 1500, 10, 10
		return nil
	})
	for _, id := range []string{"another", ""} {
		in := s.store.Get().Settings
		in.HWID, in.MTU = id, in.MTU-10
		body, _ := json.Marshal(in)
		if w := call(s.handleSettingsSave, "", string(body)); w.Code != http.StatusOK {
			t.Fatal(w.Body)
		}
		if got := s.store.Get().Settings; got.HWID != "mine" || got.MTU != in.MTU {
			t.Errorf("sent %q: HWID %q, MTU %d", id, got.HWID, got.MTU)
		}
	}
}
