package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

type backup struct {
	App           string               `json:"app"`
	Platform      string               `json:"platform"` // "windows" or "routeros"; none in older backups
	Version       int                  `json:"version"`  // of the state's format
	Settings      store.Settings       `json:"settings"`
	Subscriptions []store.Subscription `json:"subscriptions"`
	Servers       []store.Server       `json:"servers"`
	SelectedID    string               `json:"selectedId"`
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	st.Settings.HWID = "" // names this device; a restored one is another
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="w-vpn-backup-%s.json"`, time.Now().Format("20060102-1504")))
	writeJSON(w, backup{App: "w-vpn", Platform: strings.ToLower(platform()), Version: store.Version,
		Settings: st.Settings, Subscriptions: st.Subscriptions, Servers: st.Servers, SelectedID: st.SelectedID})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var b backup
	if !readJSON(w, r, &b) {
		return
	}
	if b.App != "w-vpn" && b.App != "w-vpn-mikrotik" { // the mark until 0.6.0
		writeErr(w, http.StatusBadRequest, "not a w-vpn backup")
		return
	}
	store.MigrateSubs(b.Version, b.Subscriptions)
	err := s.change(func(st *store.State) error {
		st.Settings = restoredSettings(&b, st.Settings, s.Version)
		st.Subscriptions, st.Servers, st.SelectedID = b.Subscriptions, b.Servers, b.SelectedID
		if srv, _ := st.Server(st.SelectedID); srv == nil && xray.Desktop != nil {
			st.Enabled = false // with nothing to run the kill switch would only block the PC
		}
		st.Compact()
		return nil
	})
	if errors.Is(err, errRejected) {
		err = fmt.Errorf("%w. With the VPN off the backup can be restored as it is", err)
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// restoredSettings are the backup's settings without what belongs to the
// device or to another platform, and without values that cannot be right.
func restoredSettings(b *backup, now store.Settings, version string) store.Settings {
	in := b.Settings
	from := b.Platform
	if from == "" { // an older backup: only a PC has a mode
		from = "routeros"
		if in.Mode != "" {
			from = "windows"
		}
	}
	if !strings.EqualFold(from, platform()) {
		in.Mode, in.KillSwitch = now.Mode, now.KillSwitch
		in.ProxyEnabled, in.ProxyPort = now.ProxyEnabled, now.ProxyPort
		in.DNSEnabled, in.DNSPort = now.DNSEnabled, now.DNSPort
		in.MTU = now.MTU
		// to the panel this is another device
		in.DeviceOS, in.OSVersion, in.DeviceModel = now.DeviceOS, now.OSVersion, now.DeviceModel
	}
	if xray.Desktop == nil {
		in.Mode, in.KillSwitch = "", false
	} else if !validMode(in.Mode) {
		in.Mode = now.Mode
	}
	in.HWID = now.HWID // backups of older versions have one
	in.UserAgent = OwnUserAgent(in.UserAgent, version)

	// a damaged backup, or one from before a setting existed
	keep(&in.ProxyPort, now.ProxyPort, validPort(in.ProxyPort))
	keep(&in.DNSPort, now.DNSPort, validPort(in.DNSPort))
	keep(&in.MTU, now.MTU, validMTU(in.MTU))
	keep(&in.AutoTestMinutes, now.AutoTestMinutes, validTestMinutes(in.AutoTestMinutes))
	keep(&in.TestTimeout, now.TestTimeout, validTestTimeout(in.TestTimeout))
	keep(&in.DeviceOS, now.DeviceOS, in.DeviceOS != "")
	keep(&in.OSVersion, now.OSVersion, in.OSVersion != "")
	keep(&in.DeviceModel, now.DeviceModel, in.DeviceModel != "")
	keep(&in.LogLevel, now.LogLevel, in.LogLevel != "")
	keep(&in.TestURL, now.TestURL, ValidTestURL(in.TestURL))
	keep(&in.GeoIPURL, now.GeoIPURL, in.GeoIPURL != "")
	keep(&in.GeoSiteURL, now.GeoSiteURL, in.GeoSiteURL != "")
	keep(&in.LinkRouting, now.LinkRouting, isObject(in.LinkRouting))
	keep(&in.LinkDNS, now.LinkDNS, isObject(in.LinkDNS))
	return in
}

// keep puts the current value back unless the restored one is good.
func keep[T any](v *T, now T, good bool) {
	if !good {
		*v = now
	}
}

func isObject(raw json.RawMessage) bool {
	var obj map[string]any
	return json.Unmarshal(raw, &obj) == nil && obj != nil
}
