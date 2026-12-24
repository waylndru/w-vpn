package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	srv, _ := st.Server(st.SelectedID)
	var selected any
	if srv != nil {
		selected = serverView(*srv, false)
	}
	xst := s.mgr.Status()
	pid := 0
	if xst.Running {
		pid = xst.Pid
	}
	guard := s.guard.get()
	if guard.err != "" { // why Xray does not run
		xst.LastError = guard.err
	}
	writeJSON(w, map[string]any{
		"version":     s.Version, // an open window sees that the app was updated
		"enabled":     st.Enabled,
		"guarded":     guard.up, // the kill switch is up
		"xray":        xst,
		"selected":    selected,
		"traffic":     s.stats.snapshot(),
		"defaultPass": st.Auth.Default,
		"cpu":         s.cpu.snapshot(),
		"balancer":    s.bal.get(s.store.Rev(), &st, srv),
		// the outbounds the balancer picks now, as Xray reports it
		"balancerPick": s.pick.get(s.env, srv, pid),
	})
}

// handleTrafficHistory gives the speed chart its last 5 minutes at once;
// now is the server's clock, so the page can place samples on its own.
func (s *Server) handleTrafficHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"now": time.Now().UnixMilli(), "samples": s.stats.history()})
}

func (s *Server) sampleCPU(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		s.cpu.sample(s.mgr.Status().Pid)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	err := s.change(func(st *store.State) error {
		if req.Enabled {
			if srv, _ := st.Server(st.SelectedID); srv == nil {
				return errors.New("select a server first")
			}
		}
		st.Enabled = req.Enabled
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	var since int64
	fmt.Sscan(r.URL.Query().Get("since"), &since)
	writeJSON(w, map[string]any{"lines": s.logs.Since(since)})
}

func (s *Server) handleEffectiveConfig(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	srv, _ := st.Server(st.SelectedID)
	if srv == nil {
		writeErr(w, http.StatusNotFound, "no server selected")
		return
	}
	cfg, err := xray.Build(&st, srv)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(cfg)
}

func (s *Server) handleSystem(w http.ResponseWriter, r *http.Request) {
	geo := map[string]any{}
	for _, f := range []string{"geoip.dat", "geosite.dat"} {
		if fi, err := os.Stat(filepath.Join(s.env.AssetDir, f)); err == nil {
			geo[f] = map[string]any{"size": fi.Size(), "modified": fi.ModTime().Unix()}
		}
	}
	st := s.store.Get()
	brought := []map[string]any{}
	for _, a := range s.geoAssets(&st) {
		size, modified := s.geo.Info(a.Asset)
		brought = append(brought, map[string]any{"file": a.File, "host": a.Host(), "from": a.From, "size": size, "modified": modified})
	}
	writeJSON(w, map[string]any{
		"version": s.Version,
		// what "w-vpn" as the User-Agent stands for here
		"ownUserAgent": OwnUserAgent("", s.Version),
		"xrayVersion":  s.env.Version(),
		"lanIface":     s.net.LanIface,
		"containerIp":  s.net.ContainerIP(),
		"gateway":      s.net.Gateway(),
		"tun":          s.net.TunName,
		"geo":          geo,
		"geoBrought":   brought, // by the configs themselves
	})
}
