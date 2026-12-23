package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.store.Get().Settings)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !readJSON(w, r, &in) {
		return
	}
	for name, raw := range map[string]json.RawMessage{"routing": in.LinkRouting, "DNS": in.LinkDNS} {
		var obj map[string]any
		if len(raw) > 0 && json.Unmarshal(raw, &obj) != nil {
			writeErr(w, http.StatusBadRequest, name+" must be a JSON object")
			return
		}
	}
	if in.DNSPort <= 0 || in.DNSPort > 65535 || in.ProxyPort <= 0 || in.ProxyPort > 65535 {
		writeErr(w, http.StatusBadRequest, "ports must be between 1 and 65535")
		return
	}
	if in.MTU < 576 || in.MTU > 9000 {
		writeErr(w, http.StatusBadRequest, "MTU must be between 576 and 9000")
		return
	}
	if in.AutoTestMinutes < 1 || in.AutoTestMinutes > 1440 {
		writeErr(w, http.StatusBadRequest, "background tests run every 1 to 1440 minutes")
		return
	}
	if xray.Desktop == nil {
		in.Mode, in.KillSwitch = "", false
	} else if !slices.Contains([]string{xray.ModeTun, xray.ModeProxy, xray.ModeBoth}, in.Mode) {
		writeErr(w, http.StatusBadRequest, "mode must be tun, proxy or both")
		return
	}
	err := s.change(func(st *store.State) error {
		st.Settings = in
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// OwnUserAgent keeps the default User-Agent at the running version; one the
// user chose is left as it is.
func OwnUserAgent(ua, version string) string {
	const own = "w-vpn-mikrotik/"
	if ua == "" || (strings.HasPrefix(ua, own) && !strings.ContainsAny(ua, " ;(")) {
		return own + version
	}
	return ua
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	st := s.store.Get()
	if !checkPassword(st.Auth.PasswordHash, req.Current) {
		writeErr(w, http.StatusBadRequest, "current password is wrong")
		return
	}
	if len(req.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "use at least 6 characters")
		return
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = st.Auth.Username
	}
	hash, err := HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	secret := store.NewID() + store.NewID()
	_ = s.store.Update(func(st *store.State) error {
		st.Auth = store.Auth{Username: user, PasswordHash: hash, Secret: secret}
		return nil
	})
	setSession(w, secret, user)
	writeJSON(w, map[string]any{"ok": true})
}
