package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/sub"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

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
				ID: subID, Name: req.Name, URL: text, AutoUpdate: true,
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
	selected := false
	err = s.store.Update(func(st *store.State) error {
		st.Servers = append(st.Servers, res.Servers...)
		if st.SelectedID == "" && len(res.Servers) > 0 {
			st.SelectedID = res.Servers[0].ID
			selected = true
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if selected { // the VPN may be on and waiting for a server
		if err := s.apply(); err != nil {
			s.logs.Add("[w-vpn] " + err.Error())
		}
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
	err := s.change(func(st *store.State) error {
		srv, _ := st.Server(id)
		if srv == nil {
			return errors.New("no such server")
		}
		if req.Name != nil {
			srv.Rename(strings.TrimSpace(*req.Name))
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
				if ob == nil {
					return errors.New("the outbound must be a JSON object")
				}
				srv.Outbound = compactJSON(req.JSON)
				srv.Link = ""
				sub.Describe(srv, ob)
				if srv.Protocol == "hysteria" {
					srv.Protocol = "hysteria2" // as a link of it is called
				}
				if srv.Security == "" {
					srv.Security = "none"
				}
			}
			srv.Delay = 0
			srv.History = nil
		}
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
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
	err := s.change(func(st *store.State) error {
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
		if srv, _ := st.Server(id); srv != nil && !s.testing[id] {
			s.testing[id] = true
			ids = append(ids, id)
		}
	}
	s.testMu.Unlock()
	go xray.TestMany(context.Background(), s.env, &st, ids, cap(s.slots), s.slots, func(id string, d int, err error) {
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

// compactJSON drops the spaces of an edited config: the state is on flash.
func compactJSON(raw json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}
