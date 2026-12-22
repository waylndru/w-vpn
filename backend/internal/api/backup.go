package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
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
		hwid := st.Settings.HWID
		st.Settings = b.Settings
		if st.Settings.HWID == "" {
			st.Settings.HWID = hwid
		}
		st.Settings.UserAgent = OwnUserAgent(st.Settings.UserAgent, s.Version)
		st.Subscriptions, st.Servers, st.SelectedID = b.Subscriptions, b.Servers, b.SelectedID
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
