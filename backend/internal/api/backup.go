package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

type backup struct {
	App           string               `json:"app"`
	Version       int                  `json:"version"` // of the state's format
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
	writeJSON(w, backup{App: "w-vpn-mikrotik", Version: store.Version, Settings: st.Settings, Subscriptions: st.Subscriptions,
		Servers: st.Servers, SelectedID: st.SelectedID})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	var b backup
	if !readJSON(w, r, &b) {
		return
	}
	if b.App != "w-vpn-mikrotik" {
		writeErr(w, http.StatusBadRequest, "not a w-vpn-mikrotik backup")
		return
	}
	store.MigrateSubs(b.Version, b.Subscriptions)
	err := s.store.Update(func(st *store.State) error {
		old := st.Settings
		st.Settings = b.Settings
		if xray.Desktop != nil {
			// a router's backup brings its servers, not its identity: to the
			// panel the PC is another device
			st.Settings.DeviceOS, st.Settings.OSVersion, st.Settings.DeviceModel = old.DeviceOS, old.OSVersion, old.DeviceModel
			st.Settings.Mode, st.Settings.ProxyPort = old.Mode, old.ProxyPort
			st.Settings.KillSwitch = old.KillSwitch
		} else {
			st.Settings.Mode, st.Settings.KillSwitch = "", false
		}
		st.Settings.HWID = old.HWID // backups of older versions have one
		st.Settings.UserAgent = OwnUserAgent(st.Settings.UserAgent, s.Version)
		st.Subscriptions, st.Servers, st.SelectedID = b.Subscriptions, b.Servers, b.SelectedID
		if srv, _ := st.Server(st.SelectedID); srv == nil && xray.Desktop != nil {
			st.Enabled = false // with nothing to run the kill switch would only block the PC
		}
		st.Compact()
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, "restored, but Xray did not start: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}
