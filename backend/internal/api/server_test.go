package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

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
		st.Settings = store.Settings{DNSPort: 53, ProxyPort: 10808, MTU: 1500, AutoTestMinutes: 1}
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

func TestOwnUserAgent(t *testing.T) {
	for in, want := range map[string]string{"": "w-vpn-mikrotik/2", "w-vpn-mikrotik/0.1.0": "w-vpn-mikrotik/2", "Happ/3.6.0": "Happ/3.6.0"} {
		if got := OwnUserAgent(in, "2"); got != want {
			t.Errorf("%q: got %q", in, got)
		}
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
		_, _ = w.Write(make([]byte, minGeoSize))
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

func TestWebLinkWorksOnce(t *testing.T) {
	s := testServer(t)
	s.ui = fstest.MapFS{}
	key := s.enter.newKey()
	enter := func(key string) int {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/enter?key="+key, nil))
		return len(w.Result().Cookies())
	}
	if enter("") != 0 || enter("x") != 0 {
		t.Error("let in without the key")
	}
	if enter(key) != 1 {
		t.Error("the key does not work")
	}
	if enter(key) != 0 || enter("") != 0 {
		t.Error("the key worked twice")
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
