package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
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
	if !validPort(in.DNSPort) || !validPort(in.ProxyPort) {
		writeErr(w, http.StatusBadRequest, "ports must be between 1 and 65535")
		return
	}
	if !validMTU(in.MTU) {
		writeErr(w, http.StatusBadRequest, "MTU must be between 576 and 9000")
		return
	}
	if !validTestMinutes(in.AutoTestMinutes) {
		writeErr(w, http.StatusBadRequest, "background tests run every 1 to 1440 minutes")
		return
	}
	if !validTestTimeout(in.TestTimeout) {
		writeErr(w, http.StatusBadRequest, "a delay test waits 1 to 300 seconds for an answer")
		return
	}
	in.TestURL = strings.TrimSpace(in.TestURL)
	if in.TestURL != "" && !ValidTestURL(in.TestURL) {
		writeErr(w, http.StatusBadRequest, "the address of the delay test must start with http:// or https://")
		return
	}
	if xray.Desktop == nil {
		in.Mode, in.KillSwitch = "", false
	} else if !validMode(in.Mode) {
		writeErr(w, http.StatusBadRequest, "mode must be tun, proxy or both")
		return
	}
	err := s.change(func(st *store.State) error {
		in.HWID = st.Settings.HWID // made once, for good: to the panel it is this device
		st.Settings = in
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func validPort(n int) bool        { return n >= 1 && n <= 65535 }
func validMTU(n int) bool         { return n >= 576 && n <= 9000 }
func validTestMinutes(n int) bool { return n >= 1 && n <= 1440 }
func validTestTimeout(n int) bool { return n >= 1 && n <= 300 }

// ValidTestURL tells whether delay tests can open the address.
func ValidTestURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

func validMode(m string) bool {
	return slices.Contains([]string{xray.ModeTun, xray.ModeProxy, xray.ModeBoth}, m)
}

// platform is what w-vpn runs on.
func platform() string {
	if xray.Desktop != nil {
		return "Windows"
	}
	return "RouterOS"
}

// Default User-Agents of this and older versions, on either platform.
var defaultUserAgent = regexp.MustCompile(`^(w-vpn-mikrotik/[^\s;(/]+|w-vpn/[^\s;(/]+(/(Windows|RouterOS))?)$`)

// OwnUserAgent keeps the default User-Agent at the running version and
// platform; one the user chose is left as it is.
func OwnUserAgent(ua, version string) string {
	if ua == "" || defaultUserAgent.MatchString(ua) {
		return "w-vpn/" + version + "/" + platform()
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
	err = s.store.Update(func(st *store.State) error {
		st.Auth = store.Auth{Username: user, PasswordHash: hash, Secret: secret}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	setSession(w, secret, user)
	writeJSON(w, map[string]any{"ok": true})
}
