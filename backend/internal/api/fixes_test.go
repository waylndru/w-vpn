package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func saveSettings(t *testing.T, s *Server, set func(*store.Settings)) *httptest.ResponseRecorder {
	t.Helper()
	in := s.store.Get().Settings
	in.DNSPort, in.ProxyPort, in.MTU, in.AutoTestMinutes, in.TestTimeout = 53, 1080, 1500, 1, 10
	set(&in)
	body, _ := json.Marshal(in)
	return call(s.handleSettingsSave, "", string(body))
}

func TestDelayTestSettingsAreChecked(t *testing.T) {
	s := testServer(t)
	for u, ok := range map[string]bool{
		"https://www.gstatic.com/generate_204": true, " http://1.1.1.1:80/x ": true, "": true,
		"1.1.1.1:80": false, "http://host:abc/": false, "https://h/%zz": false, "google.com": false, "ftp://h/": false, "http://": false,
	} {
		if w := saveSettings(t, s, func(in *store.Settings) { in.TestURL = u }); (w.Code == 200) != ok {
			t.Errorf("address %q: HTTP %d %s", u, w.Code, w.Body)
		} else if ok && s.store.Get().Settings.TestURL != strings.TrimSpace(u) {
			t.Errorf("address %q saved as %q", u, s.store.Get().Settings.TestURL)
		}
	}
	for n, ok := range map[int]bool{0: false, -1: false, 1: true, 300: true, 301: false} {
		if w := saveSettings(t, s, func(in *store.Settings) { in.TestTimeout = n }); (w.Code == 200) != ok {
			t.Errorf("timeout %d: HTTP %d", n, w.Code)
		}
	}
}

// /json out of order for a moment: the JSON servers and the choice stay.
func TestJSONSubscriptionOutlivesAFailure(t *testing.T) {
	s := testServer(t)
	code := 200
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasSuffix(r.URL.Path, "/json"):
			_, _ = w.Write([]byte("vless://id@h:443#DE\n"))
		case code != 200:
			w.WriteHeader(code)
		default:
			_, _ = w.Write([]byte(`[{"remarks":"DE","outbounds":[{"protocol":"vless","settings":{"address":"h","port":1}}]},
				{"remarks":"Auto","outbounds":[{"protocol":"vless","settings":{"address":"h","port":2}}]}]`))
		}
	}))
	defer h.Close()
	_ = s.store.Update(func(st *store.State) error {
		st.Subscriptions = []store.Subscription{{ID: "s", URL: h.URL + "/sub/abcdefgh"}}
		return nil
	})
	refresh := func() store.State { _, _ = s.refreshSub(context.Background(), "s"); return s.store.Get() }
	id := refresh().Servers[1].ID
	call(s.handleSelect, id, "")
	for _, code = range []int{502, 429} {
		st := refresh()
		if len(st.Servers) != 2 || st.SelectedID != id || st.Servers[1].Kind != store.KindJSON || st.Subscriptions[0].LastError == "" {
			t.Errorf("HTTP %d: selected %q, error %q, servers %+v", code, st.SelectedID, st.Subscriptions[0].LastError, st.Servers)
		}
	}
	code = 404 // the panel does not offer it any more
	if st := refresh(); len(st.Servers) != 1 || st.Servers[0].Kind != store.KindLink {
		t.Errorf("404: %+v", st.Servers)
	}
}

func TestSubscriptionMovedDuringUpdate(t *testing.T) {
	s := testServer(t)
	h := httptest.NewServer(nil)
	defer h.Close()
	h.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "new"
		if strings.HasPrefix(r.URL.Path, "/old") {
			name = "old"
			_ = s.store.Update(func(st *store.State) error { st.Subscriptions[0].URL = h.URL + "/new/json"; return nil })
		}
		_, _ = w.Write([]byte("vless://id@h:443#" + name + "\n"))
	})
	_ = s.store.Update(func(st *store.State) error {
		st.Subscriptions = []store.Subscription{{ID: "s", URL: h.URL + "/old/json"}}
		return nil
	})
	if _, err := s.refreshSub(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}
	if st := s.store.Get(); len(st.Servers) != 1 || st.Servers[0].Name != "new" {
		t.Errorf("%+v", st.Servers)
	}
}

func TestEditedOutboundIsShown(t *testing.T) {
	s := testServer(t)
	_ = s.store.Update(func(st *store.State) error {
		srv := link("a", "vless")
		srv.Protocol, srv.Security, srv.Address, srv.Port = "vless", "reality", "old", 443
		st.Servers = []store.Server{srv}
		return nil
	})
	edit := func(ob string) store.Server {
		if w := call(s.handleServerUpdate, "a", `{"json":`+ob+`}`); w.Code != 200 {
			t.Fatal(w.Body)
		}
		return s.store.Get().Servers[0]
	}
	if v := edit(`{"protocol":"trojan","settings":{"address":"new","port":8443,"password":"p"},"streamSettings":{"network":"ws","security":"tls"}}`); v.Protocol != "trojan" || v.Transport != "ws" || v.Security != "tls" || v.Address != "new" || v.Port != 8443 {
		t.Errorf("%+v", v)
	}
	if v := edit(`{"protocol":"hysteria","settings":{"address":"h","port":1}}`); v.Protocol != "hysteria2" || v.Security != "none" {
		t.Errorf("%+v", v)
	}
}

func TestFirstServerStartsAWaitingVPN(t *testing.T) {
	s := testServer(t)
	_ = s.store.Update(func(st *store.State) error { st.Enabled = true; return nil })
	if w := call(s.handleImport, "", `{"text":"vless://id@h:443#a"}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if !s.mgr.Status().Running {
		t.Error("Xray is not running")
	}
}
