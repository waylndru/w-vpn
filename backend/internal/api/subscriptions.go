package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/sub"
)

func (s *Server) handleSubs(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	type subOut struct {
		store.Subscription
		Servers     int `json:"servers"`
		UpdateEvery int `json:"updateEvery"` // hours, the interval in effect
	}
	out := make([]subOut, 0, len(st.Subscriptions))
	for _, sb := range st.Subscriptions {
		n := 0
		for _, srv := range st.Servers {
			if srv.SubID == sb.ID {
				n++
			}
		}
		out = append(out, subOut{sb, n, sb.UpdateEvery()})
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
	in.IntervalHours = max(0, in.IntervalHours) // 0: as the subscription says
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
	err := s.store.Update(func(st *store.State) error {
		st.Subscriptions = append(st.Subscriptions, store.Subscription{ID: id, Name: in.Name, URL: in.URL,
			UserAgent: in.UserAgent, AutoUpdate: in.AutoUpdate, IntervalHours: in.IntervalHours})
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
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
		sb.AutoUpdate = in.AutoUpdate
		if sb.IntervalHours != in.IntervalHours {
			sb.IntervalHours, sb.IntervalUnsure = in.IntervalHours, false
		}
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

// refreshSub downloads a subscription and replaces its servers (see
// mergeServers); if the selected server changed, Xray is restarted with it.
func (s *Server) refreshSub(ctx context.Context, id string) (int, error) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	for {
		n, err := s.refreshOnce(ctx, id)
		if !errors.Is(err, errSubMoved) {
			return n, err
		}
	}
}

// errSubMoved: the user gave the subscription another address during the
// download, and what came from the old one is not its content any more.
var errSubMoved = errors.New("the subscription's address was changed")

func (s *Server) refreshOnce(ctx context.Context, id string) (int, error) {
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
	hadJSON := slices.ContainsFunc(st.Servers, func(srv store.Server) bool {
		return srv.SubID == id && srv.Kind == store.KindJSON
	})
	from := sb.URL
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	res, fetchErr := sub.Fetch(ctx, s.client, sb.URL, ident, hadJSON)
	if fetchErr != nil {
		fetchErr = errors.New(sub.Mask(fetchErr.Error(), sb.URL))
	}
	err := s.store.Update(func(cur *store.State) error {
		sb, _ := cur.Subscription(id)
		if sb == nil {
			return errors.New("subscription was deleted")
		}
		if sb.URL != from {
			return errSubMoved
		}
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
		sb.SetPanelHours(m.UpdateIntervalHours)
		if sb.Name == "" {
			sb.Name = hostOf(sb.URL)
		}

		var fresh []store.Server
		cur.Servers, fresh = mergeServers(cur.Servers, id, res.Servers)
		if sel, _ := cur.Server(cur.SelectedID); sel == nil && cur.SelectedID != "" {
			// the selected server left the subscription: take the first one
			if len(fresh) > 0 {
				cur.SelectedID = fresh[0].ID
			} else {
				cur.SelectedID = ""
				cur.Enabled = false
			}
		}
		if cur.SelectedID == "" && len(fresh) > 0 {
			cur.SelectedID = fresh[0].ID
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if fetchErr != nil {
		s.logs.Add(fmt.Sprintf("[w-vpn] subscription %s: %v", subLabel(sb), fetchErr))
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
	name := subLabel(sb)
	cur := s.store.Get()
	if fresh, _ := cur.Subscription(id); fresh != nil {
		name = subLabel(fresh)
	}
	s.logs.Add(fmt.Sprintf("[w-vpn] subscription %s: %d servers, %s%s", name, len(res.Servers), format, via))
	for _, e := range res.Errors {
		s.logs.Add("[w-vpn] subscription entry skipped: " + e)
	}
	// restarts Xray only if the selected server's config came out different
	if err := s.apply(); err != nil {
		s.logs.Add("[w-vpn] " + err.Error())
	}
	return len(res.Servers), nil
}

// subLabel names a subscription in the log; its address holds the token.
func subLabel(sb *store.Subscription) string {
	if sb.Name != "" {
		return sb.Name
	}
	return hostOf(sb.URL)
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
			if sb.AutoUpdate && now-sb.LastUpdate >= int64(sb.UpdateEvery())*3600 {
				_, _ = s.refreshSub(ctx, sb.ID) // logs its own errors
			}
		}
	}
}
