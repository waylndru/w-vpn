// Package api is the HTTP API the web UI talks to, and the glue that keeps
// Xray in step with the stored state.
package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/geostore"
	"github.com/waylndru/w-vpn-mikrotik/internal/netsetup"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/sub"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

type Server struct {
	Version string
	store   *store.Store
	env     xray.Env
	cores   *xray.Cores
	mgr     *xray.Manager
	net     *netsetup.Setup
	logs    *xray.LogBuffer
	ui      fs.FS
	client  *http.Client

	// Guard, on a PC, turns the kill switch on and off.
	Guard func(on bool) error

	applyMu sync.Mutex
	testMu  sync.Mutex
	testing map[string]bool
	slots   xray.TestSlots // shared by manual and background tests
	subMu   sync.Mutex
	geoMu   sync.Mutex
	geo     *geostore.Store
	geoGet  geoFetching

	stats *statsPoller
	cpu   cpuSampler
	bal   balancerCache
	pick  balancerPick

	coreNotes coreNotes
	enter     enterKey
}

func New(version string, st *store.Store, env xray.Env, cores *xray.Cores, mgr *xray.Manager, ns *netsetup.Setup,
	logs *xray.LogBuffer, ui fs.FS) *Server {
	geo := geostore.Open(env.AssetDir, logs.Add)
	env.Assets = geo.DirFor
	mgr.SetAssets(geo.DirFor)
	return &Server{
		Version: version, store: st, env: env, cores: cores, mgr: mgr, net: ns, logs: logs, ui: ui,
		geo: geo, client: sub.NewClient(), testing: map[string]bool{}, slots: xray.NewTestSlots(3),
		stats: newStatsPoller(),
	}
}

// Start brings Xray up as the stored state wants and runs the background
// jobs: traffic counters and subscription auto-update.
func (s *Server) Start(ctx context.Context) {
	go s.bringUp(ctx)
	go s.stats.run(ctx, func() bool { return s.mgr.Status().Running })
	go s.sampleCPU(ctx)
	go s.autoTestLoop(ctx)
	go s.subLoop(ctx)
	go s.coreLoop(ctx)
	go s.geoLoop(ctx)
}

// bringUp starts Xray right away: the geo files can take minutes to download,
// and many configs do without them. One that needs them is rejected now and
// applied again once they are here.
func (s *Server) bringUp(ctx context.Context) {
	apply := func() {
		if err := s.apply(); err != nil {
			s.logs.Add("[w-vpn] " + err.Error())
		}
	}
	apply()
	if !s.haveGeo() && s.ensureGeo(ctx) {
		apply()
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /enter", s.handleEnter)
	mux.Handle("/api/", s.requireAuth(s.LocalHandler()))
	mux.Handle("/", s.uiHandler())
	return securityHeaders(mux)
}

// LocalHandler is the API without a login, for a listener that itself lets in
// only who may use it: the pipe of the Windows app.
func (s *Server) LocalHandler() http.Handler {
	api := http.NewServeMux()

	api.HandleFunc("GET /api/status", s.handleStatus)
	api.HandleFunc("GET /api/traffic/history", s.handleTrafficHistory)
	api.HandleFunc("POST /api/connect", s.handleConnect)
	api.HandleFunc("GET /api/servers", s.handleServers)
	api.HandleFunc("POST /api/import", s.handleImport)
	api.HandleFunc("PUT /api/servers/{id}", s.handleServerUpdate)
	api.HandleFunc("DELETE /api/servers/{id}", s.handleServerDelete)
	api.HandleFunc("POST /api/servers/{id}/select", s.handleSelect)
	api.HandleFunc("GET /api/servers/{id}/config", s.handleServerConfig)
	api.HandleFunc("POST /api/test", s.handleTest)
	api.HandleFunc("GET /api/subscriptions", s.handleSubs)
	api.HandleFunc("POST /api/subscriptions", s.handleSubCreate)
	api.HandleFunc("PUT /api/subscriptions/{id}", s.handleSubUpdate)
	api.HandleFunc("DELETE /api/subscriptions/{id}", s.handleSubDelete)
	api.HandleFunc("POST /api/subscriptions/{id}/refresh", s.handleSubRefresh)
	api.HandleFunc("GET /api/settings", s.handleSettings)
	api.HandleFunc("PUT /api/settings", s.handleSettingsSave)
	api.HandleFunc("GET /api/logs", s.handleLogs)
	api.HandleFunc("GET /api/config", s.handleEffectiveConfig)
	api.HandleFunc("GET /api/system", s.handleSystem)
	api.HandleFunc("POST /api/geo/update", s.handleGeoUpdate)
	api.HandleFunc("GET /api/core", s.handleCore)
	api.HandleFunc("POST /api/core/check", s.handleCoreCheck)
	api.HandleFunc("POST /api/core/install", s.handleCoreInstall)
	api.HandleFunc("GET /api/backup", s.handleBackup)
	api.HandleFunc("POST /api/restore", s.handleRestore)
	api.HandleFunc("POST /api/password", s.handlePassword)
	return api
}

// WithWebLink adds to LocalHandler a way into the web UI at base without the
// password, for the "open the web interface" button.
func (s *Server) WithWebLink(local http.Handler, base string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/web-link", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"url": base + "/enter?key=" + s.enter.newKey()})
	})
	mux.Handle("/", local)
	return mux
}

// ------------------------------------------------------------- applying

// apply makes Xray match the state: running with the selected server, or
// stopped. If it runs with the same config already it is left alone.
func (s *Server) apply() error { return s.applyWith(s.mgr.Apply) }

// reload is apply that restarts Xray even if its config is the same: the geo
// files or the binary changed.
func (s *Server) reload() error { return s.applyWith(s.mgr.Reload) }

func (s *Server) applyWith(run func(cfg []byte) error) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	st := s.store.Get()
	// The block comes before Xray starts and goes after it has stopped. It
	// stays for a VPN that is on but cannot run: that is what it is for.
	guard := s.Guard != nil && xray.Guarded(&st)
	if guard {
		if err := s.Guard(true); err != nil {
			s.mgr.Stop()
			return fmt.Errorf("the kill switch does not work, so the VPN is not started: %w", err)
		}
	}
	cfg, err := wantedConfig(&st)
	if err != nil {
		return err
	}
	if cfg == nil {
		s.mgr.Stop()
	} else {
		err = run(cfg)
		s.fetchMissingGeo(cfg)
	}
	if s.Guard != nil && !guard {
		if gerr := s.Guard(false); err == nil {
			err = gerr
		}
	}
	return err
}

// wantedConfig is what Xray should run with in this state, nil for nothing.
func wantedConfig(st *store.State) ([]byte, error) {
	srv, _ := st.Server(st.SelectedID)
	if !st.Enabled || srv == nil {
		return nil, nil
	}
	return xray.Build(st, srv)
}

// change is a store.Update made by the user that may change what Xray runs
// with. The new config has to pass xray -test before anything is saved, so
// the stored state and the running Xray never tell different stories.
func (s *Server) change(fn func(*store.State) error) error {
	cfg, err := s.tryChange(fn)
	if !errors.Is(err, errRejected) {
		return err
	}
	// it may need geo files of its own that are not here yet
	missing := s.geo.Missing(cfg)
	if len(missing) == 0 {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, gerr := s.fetchGeo(ctx, missing); gerr != nil {
		return fmt.Errorf("%w; its geo files could not be downloaded: %v", err, gerr)
	}
	_, err = s.tryChange(fn)
	return err
}

var errRejected = errors.New("not saved, Xray rejected the config")

// tryChange also returns the config that was rejected.
func (s *Server) tryChange(fn func(*store.State) error) ([]byte, error) {
	s.applyMu.Lock()
	var cfg []byte
	checked := false
	err := s.store.Update(func(st *store.State) error {
		old, _ := wantedConfig(st)
		if err := fn(st); err != nil {
			return err
		}
		var err error
		if cfg, err = wantedConfig(st); err != nil {
			return err
		}
		// Not checked: a config that stays the same (settings Xray does not
		// see must save even if it is broken), and anything while the geo
		// files of a first start are still coming, after which it is applied.
		if cfg == nil || bytes.Equal(cfg, old) || (!s.haveGeo() && !s.mgr.Status().Running) {
			return nil
		}
		if err := s.env.Check(cfg); err != nil {
			return fmt.Errorf("%w: %v", errRejected, err)
		}
		checked = true
		return nil
	})
	s.applyMu.Unlock()
	if err != nil {
		return cfg, err
	}
	if checked {
		return nil, s.applyWith(func(now []byte) error {
			if bytes.Equal(now, cfg) {
				return s.mgr.Start(cfg)
			}
			return s.mgr.Apply(now)
		})
	}
	if err := s.apply(); err != nil {
		return nil, fmt.Errorf("saved, but %w", err)
	}
	return nil, nil
}
