// Package api is the HTTP API the web UI talks to, and the glue that keeps
// Xray in step with the stored state.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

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

	applyMu sync.Mutex
	testMu  sync.Mutex
	testing map[string]bool
	subMu   sync.Mutex

	stats *statsPoller
	cpu   cpuSampler
	bal   balancerCache
	pick  balancerPick

	coreNotes coreNotes
}

func New(version string, st *store.Store, env xray.Env, cores *xray.Cores, mgr *xray.Manager, ns *netsetup.Setup,
	logs *xray.LogBuffer, ui fs.FS) *Server {
	return &Server{
		Version: version, store: st, env: env, cores: cores, mgr: mgr, net: ns, logs: logs, ui: ui,
		client: sub.NewClient(), testing: map[string]bool{},
		stats: newStatsPoller(),
	}
}

// Start brings Xray up as the stored state wants and runs the background
// jobs: traffic counters and subscription auto-update.
func (s *Server) Start(ctx context.Context) {
	go func() {
		s.ensureGeo(ctx)
		if err := s.apply(); err != nil {
			s.logs.Add("[w-vpn] " + err.Error())
		}
	}()
	go s.stats.run(ctx, func() bool { return s.mgr.Status().Running })
	go s.sampleCPU(ctx)
	go s.autoTestLoop(ctx)
	go s.subLoop(ctx)
	go s.coreLoop(ctx)
}

// ensureGeo downloads the geo files on first start; Xray refuses configs
// with geoip:/geosite: rules without them. It retries until it succeeds.
func (s *Server) ensureGeo(ctx context.Context) {
	for attempt := 0; ; attempt++ {
		st := s.store.Get()
		missing := false
		for name, u := range map[string]string{"geoip.dat": st.Settings.GeoIPURL, "geosite.dat": st.Settings.GeoSiteURL} {
			path := filepath.Join(s.env.AssetDir, name)
			if _, err := os.Stat(path); err == nil {
				continue
			}
			s.logs.Add("[w-vpn] downloading " + name + " from " + u)
			if err := s.downloadGeo(ctx, u, path); err != nil {
				s.logs.Add("[w-vpn] " + name + ": " + err.Error())
				missing = true
			}
		}
		if !missing {
			return
		}
		if attempt == 0 {
			// start anyway: configs without geo rules work
			if err := s.apply(); err != nil {
				s.logs.Add("[w-vpn] " + err.Error())
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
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

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.Handle("/api/", s.requireAuth(api))
	mux.Handle("/", s.uiHandler())
	return securityHeaders(mux)
}

// ------------------------------------------------------------- applying

// apply makes Xray match the state: running with the selected server, or
// stopped.
func (s *Server) apply() error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	st := s.store.Get()
	srv, _ := st.Server(st.SelectedID)
	if !st.Enabled || srv == nil {
		s.mgr.Stop()
		return nil
	}
	cfg, err := xray.Build(&st, srv)
	if err != nil {
		return err
	}
	return s.mgr.Apply(cfg)
}

// ------------------------------------------------------------- handlers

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
	writeJSON(w, map[string]any{
		"enabled":     st.Enabled,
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
	err := s.store.Update(func(st *store.State) error {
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
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

type serverOut struct {
	store.Server
	Testing bool `json:"testing"`
}

func serverView(srv store.Server, testing bool) serverOut {
	srv.Outbound = nil
	srv.Config = nil
	return serverOut{Server: srv, Testing: testing}
}

func (s *Server) handleServers(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	s.testMu.Lock()
	out := make([]serverOut, 0, len(st.Servers))
	for _, srv := range st.Servers {
		out = append(out, serverView(srv, s.testing[srv.ID]))
	}
	s.testMu.Unlock()
	writeJSON(w, map[string]any{"servers": out, "selectedId": st.SelectedID})
}

// handleImport takes what the user pasted: a subscription URL, share links,
// or an Xray config / array of configs.
func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	text := strings.TrimSpace(req.Text)
	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		if strings.ContainsAny(text, " \n") {
			writeErr(w, http.StatusBadRequest, "add one subscription URL at a time")
			return
		}
		subID := store.NewID()
		err := s.store.Update(func(st *store.State) error {
			st.Subscriptions = append(st.Subscriptions, store.Subscription{
				ID: subID, Name: req.Name, URL: text, AutoUpdate: true, IntervalHours: 12,
			})
			return nil
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		n, err := s.refreshSub(r.Context(), subID)
		if err != nil {
			writeJSON(w, map[string]any{"subscriptionId": subID, "added": 0, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"subscriptionId": subID, "added": n})
		return
	}
	res, err := sub.ParseBody([]byte(text))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != "" && len(res.Servers) == 1 {
		res.Servers[0].Name = req.Name
	}
	err = s.store.Update(func(st *store.State) error {
		st.Servers = append(st.Servers, res.Servers...)
		if st.SelectedID == "" && len(res.Servers) > 0 {
			st.SelectedID = res.Servers[0].ID
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"added": len(res.Servers), "errors": res.Errors})
}

func (s *Server) handleServerConfig(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	srv, _ := st.Server(r.PathValue("id"))
	if srv == nil {
		writeErr(w, http.StatusNotFound, "no such server")
		return
	}
	body := srv.Config
	if srv.Kind == store.KindLink {
		body = srv.Outbound
	}
	writeJSON(w, map[string]any{"kind": srv.Kind, "name": srv.Name, "link": srv.Link, "json": body})
}

// handleServerUpdate renames a server or replaces its JSON (the outbound of a
// link server, or the whole config of a JSON server).
func (s *Server) handleServerUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name *string         `json:"name"`
		JSON json.RawMessage `json:"json"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	var selected bool
	err := s.store.Update(func(st *store.State) error {
		srv, _ := st.Server(id)
		if srv == nil {
			return errors.New("no such server")
		}
		if req.Name != nil {
			srv.Name = strings.TrimSpace(*req.Name)
		}
		if len(req.JSON) > 0 {
			if srv.Kind == store.KindJSON {
				ns, err := sub.ServerFromConfig(req.JSON)
				if err != nil {
					return err
				}
				srv.Config, srv.Protocol, srv.Transport = ns.Config, ns.Protocol, ns.Transport
				srv.Security, srv.Address, srv.Port = ns.Security, ns.Address, ns.Port
			} else {
				var ob map[string]any
				if err := json.Unmarshal(req.JSON, &ob); err != nil {
					return err
				}
				srv.Outbound = req.JSON
				srv.Link = ""
			}
			srv.Delay = 0
			srv.History = nil
		}
		selected = st.SelectedID == id
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if selected {
		if err := s.apply(); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleServerDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var wasSelected bool
	err := s.store.Update(func(st *store.State) error {
		_, i := st.Server(id)
		if i < 0 {
			return errors.New("no such server")
		}
		st.Servers = append(st.Servers[:i], st.Servers[i+1:]...)
		if st.SelectedID == id {
			wasSelected = true
			st.SelectedID = ""
			st.Enabled = false
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if wasSelected {
		_ = s.apply()
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleSelect(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.store.Update(func(st *store.State) error {
		if srv, _ := st.Server(id); srv == nil {
			return errors.New("no such server")
		}
		st.SelectedID = id
		st.Enabled = true
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	st := s.store.Get()
	if len(req.IDs) == 0 {
		for _, srv := range st.Servers {
			req.IDs = append(req.IDs, srv.ID)
		}
	}
	s.testMu.Lock()
	var ids []string
	for _, id := range req.IDs {
		if !s.testing[id] {
			s.testing[id] = true
			ids = append(ids, id)
		}
	}
	s.testMu.Unlock()
	go xray.TestMany(context.Background(), s.env, &st, ids, 3, func(id string, d int, err error) {
		if err != nil {
			s.logs.Add(fmt.Sprintf("[w-vpn] test %s: %v", nameOf(&st, id), err))
		}
		// in memory only, like background tests: no flash write per result
		s.store.UpdateQuiet(func(cur *store.State) {
			if srv, _ := cur.Server(id); srv != nil {
				srv.AddDelay(d, time.Now().Unix())
			}
		})
		s.testMu.Lock()
		delete(s.testing, id)
		s.testMu.Unlock()
	})
	writeJSON(w, map[string]any{"started": len(ids)})
}

func nameOf(st *store.State, id string) string {
	if srv, _ := st.Server(id); srv != nil {
		return srv.Name
	}
	return id
}

// --------------------------------------------------------- subscriptions

func (s *Server) handleSubs(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	type subOut struct {
		store.Subscription
		Servers int `json:"servers"`
	}
	out := make([]subOut, 0, len(st.Subscriptions))
	for _, sb := range st.Subscriptions {
		n := 0
		for _, srv := range st.Servers {
			if srv.SubID == sb.ID {
				n++
			}
		}
		out = append(out, subOut{sb, n})
	}
	writeJSON(w, map[string]any{"subscriptions": out})
}

type subInput struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	UserAgent     string `json:"userAgent"`
	AutoUpdate    bool   `json:"autoUpdate"`
	IntervalHours int    `json:"intervalHours"`
}

func (in *subInput) validate() error {
	if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
		return errors.New("subscription URL must start with http:// or https://")
	}
	if in.IntervalHours <= 0 {
		in.IntervalHours = 12
	}
	return nil
}

func (s *Server) handleSubCreate(w http.ResponseWriter, r *http.Request) {
	var in subInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	id := store.NewID()
	_ = s.store.Update(func(st *store.State) error {
		st.Subscriptions = append(st.Subscriptions, store.Subscription{ID: id, Name: in.Name, URL: in.URL,
			UserAgent: in.UserAgent, AutoUpdate: in.AutoUpdate, IntervalHours: in.IntervalHours})
		return nil
	})
	n, err := s.refreshSub(r.Context(), id)
	resp := map[string]any{"id": id, "added": n}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, resp)
}

func (s *Server) handleSubUpdate(w http.ResponseWriter, r *http.Request) {
	var in subInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := in.validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.store.Update(func(st *store.State) error {
		sb, _ := st.Subscription(r.PathValue("id"))
		if sb == nil {
			return errors.New("no such subscription")
		}
		sb.Name, sb.URL, sb.UserAgent = in.Name, in.URL, in.UserAgent
		sb.AutoUpdate, sb.IntervalHours = in.AutoUpdate, in.IntervalHours
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleSubDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var wasSelected bool
	err := s.store.Update(func(st *store.State) error {
		_, i := st.Subscription(id)
		if i < 0 {
			return errors.New("no such subscription")
		}
		st.Subscriptions = append(st.Subscriptions[:i], st.Subscriptions[i+1:]...)
		kept := st.Servers[:0]
		for _, srv := range st.Servers {
			if srv.SubID == id {
				if srv.ID == st.SelectedID {
					wasSelected = true
				}
				continue
			}
			kept = append(kept, srv)
		}
		st.Servers = kept
		if wasSelected {
			st.SelectedID = ""
			st.Enabled = false
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if wasSelected {
		_ = s.apply()
	}
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleSubRefresh(w http.ResponseWriter, r *http.Request) {
	n, err := s.refreshSub(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, map[string]any{"added": n})
}

// refreshSub downloads a subscription and replaces its servers. Servers that
// keep their name keep their id, so the selection and test results survive
// an update; if the selected server changed, Xray is restarted with it.
func (s *Server) refreshSub(ctx context.Context, id string) (int, error) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	st := s.store.Get()
	sb, _ := st.Subscription(id)
	if sb == nil {
		return 0, errors.New("no such subscription")
	}
	ident := sub.Identity{
		UserAgent: st.Settings.UserAgent, SendHWID: st.Settings.SendHWID, HWID: st.Settings.HWID,
		DeviceOS: st.Settings.DeviceOS, OSVersion: st.Settings.OSVersion, DeviceModel: st.Settings.DeviceModel,
	}
	if sb.UserAgent != "" {
		ident.UserAgent = sb.UserAgent
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res, fetchErr := sub.Fetch(ctx, s.client, sb.URL, ident)
	var reapply bool
	err := s.store.Update(func(cur *store.State) error {
		sb, _ := cur.Subscription(id)
		if sb == nil {
			return errors.New("subscription was deleted")
		}
		firstUpdate := sb.Title == "" && sb.Total == 0 && sb.Expire == 0 && sb.Upload+sb.Download == 0
		sb.LastUpdate = time.Now().Unix()
		if fetchErr != nil {
			sb.LastError = fetchErr.Error()
			return nil
		}
		sb.LastError = ""
		m := res.Meta
		sb.Upload, sb.Download, sb.Total, sb.Expire = m.Upload, m.Download, m.Total, m.Expire
		sb.Title, sb.SupportURL, sb.WebPageURL, sb.Announce = m.Title, m.SupportURL, m.WebPageURL, m.Announce
		if sb.Name == "" {
			sb.Name = m.Title
		}
		// the panel's suggested interval, on the first update only, so a
		// value the user set later is kept
		if firstUpdate && m.UpdateIntervalHours > 0 {
			sb.IntervalHours = m.UpdateIntervalHours
		}
		if sb.Name == "" {
			sb.Name = hostOf(sb.URL)
		}

		// Servers are matched by name; a name used twice is told apart by
		// its position among servers of that name.
		old := map[string]store.Server{}
		oldSeen := map[string]int{}
		var insertAt = -1
		kept := make([]store.Server, 0, len(cur.Servers))
		for _, srv := range cur.Servers {
			if srv.SubID == id {
				if insertAt < 0 {
					insertAt = len(kept)
				}
				oldSeen[srv.Name]++
				old[fmt.Sprintf("%s\x00%d", srv.Name, oldSeen[srv.Name])] = srv
				continue
			}
			kept = append(kept, srv)
		}
		fresh := make([]store.Server, 0, len(res.Servers))
		newSeen := map[string]int{}
		for _, srv := range res.Servers {
			srv.SubID = id
			newSeen[srv.Name]++
			key := fmt.Sprintf("%s\x00%d", srv.Name, newSeen[srv.Name])
			if prev, ok := old[key]; ok {
				srv.ID = prev.ID
				srv.Delay, srv.TestedAt, srv.History = prev.Delay, prev.TestedAt, prev.History
				if prev.ID == cur.SelectedID && !sameServer(prev, srv) {
					reapply = true
				}
				delete(old, key)
			}
			fresh = append(fresh, srv)
		}
		for _, gone := range old {
			if gone.ID == cur.SelectedID {
				// the selected server left the subscription: take the first one
				if len(fresh) > 0 {
					cur.SelectedID = fresh[0].ID
				} else {
					cur.SelectedID = ""
					cur.Enabled = false
				}
				reapply = true
			}
		}
		if insertAt < 0 {
			insertAt = len(kept)
		}
		cur.Servers = append(kept[:insertAt], append(fresh, kept[insertAt:]...)...)
		if cur.SelectedID == "" && len(fresh) > 0 {
			cur.SelectedID = fresh[0].ID
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if fetchErr != nil {
		s.logs.Add(fmt.Sprintf("[w-vpn] subscription %s: %v", sb.URL, fetchErr))
		return 0, fetchErr
	}
	format := "share links"
	for _, srv := range res.Servers {
		if srv.Kind == store.KindJSON {
			format = "Xray JSON"
			break
		}
	}
	via := ""
	if res.URL != sb.URL {
		via = " via /json"
	}
	name := sb.URL
	cur := s.store.Get()
	if fresh, _ := cur.Subscription(id); fresh != nil && fresh.Name != "" {
		name = fresh.Name
	}
	s.logs.Add(fmt.Sprintf("[w-vpn] subscription %s: %d servers, %s%s", name, len(res.Servers), format, via))
	for _, e := range res.Errors {
		s.logs.Add("[w-vpn] subscription entry skipped: " + e)
	}
	if reapply {
		if err := s.apply(); err != nil {
			s.logs.Add("[w-vpn] " + err.Error())
		}
	}
	return len(res.Servers), nil
}

func sameServer(a, b store.Server) bool {
	return string(a.Config) == string(b.Config) && string(a.Outbound) == string(b.Outbound)
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	h, _, _ := strings.Cut(u, "/")
	return h
}

func (s *Server) subLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st := s.store.Get()
		now := time.Now().Unix()
		for _, sb := range st.Subscriptions {
			iv := int64(sb.IntervalHours)
			if iv <= 0 {
				iv = 12
			}
			if sb.AutoUpdate && now-sb.LastUpdate >= iv*3600 {
				if _, err := s.refreshSub(ctx, sb.ID); err != nil {
					s.logs.Add(fmt.Sprintf("[w-vpn] auto-update of %s failed: %v", sb.Name, err))
				}
			}
		}
	}
}

// -------------------------------------------------------------- settings

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.store.Get().Settings)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !readJSON(w, r, &in) {
		return
	}
	for name, raw := range map[string]json.RawMessage{"routing": in.LinkRouting, "DNS": in.LinkDNS} {
		if len(raw) > 0 && !json.Valid(raw) {
			writeErr(w, http.StatusBadRequest, name+" is not valid JSON")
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
	err := s.store.Update(func(st *store.State) error {
		st.Settings = in
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, "saved, but Xray did not accept it: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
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

// ------------------------------------------------------------ the rest

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	st := s.store.Get()
	if req.Username != st.Auth.Username || !checkPassword(st.Auth.PasswordHash, req.Password) {
		time.Sleep(700 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	setSession(w, st.Auth.Secret, st.Auth.Username)
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	ok := s.authed(r)
	resp := map[string]any{"authenticated": ok, "version": s.Version}
	if ok {
		resp["username"] = st.Auth.Username
	}
	writeJSON(w, resp)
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
	writeJSON(w, map[string]any{
		"version":     s.Version,
		"xrayVersion": s.env.Version(),
		"lanIface":    s.net.LanIface,
		"containerIp": s.net.ContainerIP(),
		"gateway":     s.net.Gateway(),
		"tun":         s.net.TunName,
		"geo":         geo,
	})
}

func (s *Server) handleGeoUpdate(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	var errs []string
	for name, u := range map[string]string{"geoip.dat": st.Settings.GeoIPURL, "geosite.dat": st.Settings.GeoSiteURL} {
		if u == "" {
			continue
		}
		if err := s.downloadGeo(r.Context(), u, filepath.Join(s.env.AssetDir, name)); err != nil {
			errs = append(errs, name+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		writeErr(w, http.StatusBadGateway, strings.Join(errs, "; "))
		return
	}
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// geoMirror is where runetfreedom keeps the same files in its "release"
// branch. A release of theirs is sometimes published before its files are
// attached, and "releases/latest/download/..." answers 404 until they are.
func geoMirror(u string) string {
	const latest = "https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/"
	if f, ok := strings.CutPrefix(u, latest); ok && f != "" && !strings.Contains(f, "/") {
		return "https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/" + f
	}
	return ""
}

// downloadGeo fetches a geo file, from the mirror if the address fails.
func (s *Server) downloadGeo(ctx context.Context, u, dest string) error {
	err := s.download(ctx, u, dest)
	if err == nil {
		return nil
	}
	if m := geoMirror(u); m != "" {
		s.logs.Add("[w-vpn] " + filepath.Base(dest) + ": " + err.Error() + "; trying " + m)
		if merr := s.download(ctx, m, dest); merr == nil {
			return nil
		}
	}
	return err
}

func (s *Server) download(ctx context.Context, url, dest string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, 512<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if n < 1024 {
		os.Remove(tmp)
		return errors.New("file too small, not a geo file")
	}
	return os.Rename(tmp, dest)
}

type backup struct {
	App           string               `json:"app"`
	Settings      store.Settings       `json:"settings"`
	Subscriptions []store.Subscription `json:"subscriptions"`
	Servers       []store.Server       `json:"servers"`
	SelectedID    string               `json:"selectedId"`
}

func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="w-vpn-backup-%s.json"`, time.Now().Format("20060102-1504")))
	writeJSON(w, backup{App: "w-vpn-mikrotik", Settings: st.Settings, Subscriptions: st.Subscriptions,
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
	_ = s.store.Update(func(st *store.State) error {
		hwid := st.Settings.HWID
		st.Settings = b.Settings
		if st.Settings.HWID == "" {
			st.Settings.HWID = hwid
		}
		st.Subscriptions, st.Servers, st.SelectedID = b.Subscriptions, b.Servers, b.SelectedID
		return nil
	})
	if err := s.apply(); err != nil {
		writeErr(w, http.StatusBadRequest, "restored, but Xray did not start: "+err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ------------------------------------------------------------------- UI

func (s *Server) uiHandler() http.Handler {
	files := http.FileServer(http.FS(s.ui))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(s.ui, p); err == nil {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		// single-page app: every other path gets index.html
		w.Header().Set("Cache-Control", "no-cache")
		data, err := fs.ReadFile(s.ui, "index.html")
		if err != nil {
			http.Error(w, "UI not built", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<20))
	if err := dec.Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return false
	}
	return true
}

// sortedKeys is used by the stats poller for stable output.
func sortedKeys[M ~map[string]V, V any](m M) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
