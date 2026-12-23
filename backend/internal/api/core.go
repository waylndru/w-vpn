package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// Switching the Xray version: the versions GitHub lists, a check for a newer
// one every hour, and the switch itself (fetch, xray -test with the current
// config, restart).

const coreCheckEvery = time.Hour

// coreNotes keeps the log from repeating itself every hour.
type coreNotes struct {
	mu        sync.Mutex
	announced string // the update last written to the log
	lastErr   string // the check error last written to the log
}

func (s *Server) coreLoop(ctx context.Context) {
	s.announceCoreUpdate() // a new image can bring a newer Xray than the chosen one
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.checkCore(ctx)
		timer.Reset(coreCheckEvery)
	}
}

func (s *Server) checkCore(ctx context.Context) error {
	err := s.cores.CheckReleases(ctx)
	s.coreNotes.mu.Lock()
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if msg != s.coreNotes.lastErr && msg != "" {
		s.logs.Add("[w-vpn] Xray update check failed: " + msg)
	}
	s.coreNotes.lastErr = msg
	s.coreNotes.mu.Unlock()
	s.announceCoreUpdate()
	return err
}

// announceCoreUpdate writes "update available" to the log, once per version.
func (s *Server) announceCoreUpdate() {
	cur, _ := s.cores.Current()
	newest := s.cores.Newest()
	if newest == "" || cur == "" || xray.CompareVersions(newest, cur) <= 0 {
		return
	}
	s.coreNotes.mu.Lock()
	defer s.coreNotes.mu.Unlock()
	if s.coreNotes.announced == newest {
		return
	}
	s.coreNotes.announced = newest
	s.logs.Add("[w-vpn] Xray update available: " + newest + " (running " + cur + "); switch in Settings → Xray version")
}

type coreVersion struct {
	Version    string `json:"version"`
	Prerelease bool   `json:"prerelease,omitempty"`
	Published  int64  `json:"published,omitempty"`
	Current    bool   `json:"current,omitempty"`
	Local      bool   `json:"local,omitempty"` // on the router already, no download
}

func (s *Server) coreView() map[string]any {
	cur, _ := s.cores.Current()
	rel, checkedAt, checkErr := s.cores.Releases()
	newest := s.cores.Newest()

	byVer := map[string]*coreVersion{}
	var list []*coreVersion
	add := func(v string) *coreVersion {
		if v == "" {
			return nil
		}
		if cv, ok := byVer[v]; ok {
			return cv
		}
		cv := &coreVersion{Version: v}
		byVer[v] = cv
		list = append(list, cv)
		return cv
	}
	for _, r := range rel[:min(5, len(rel))] {
		cv := add(r.Version)
		cv.Prerelease, cv.Published = r.Prerelease, r.Published
	}
	for _, v := range s.cores.Downloaded() {
		add(v).Local = true
	}
	if cv := add(s.cores.ImageVersion()); cv != nil {
		cv.Local = true
	}
	if cv := add(cur); cv != nil {
		cv.Current, cv.Local = true, true
	}
	slices.SortFunc(list, func(a, b *coreVersion) int { return xray.CompareVersions(b.Version, a.Version) })

	out := map[string]any{
		"current":         cur,
		"newest":          newest,
		"updateAvailable": newest != "" && cur != "" && xray.CompareVersions(newest, cur) > 0,
		"versions":        list,
		"busy":            s.cores.Busy(),
	}
	if !checkedAt.IsZero() {
		out["checkedAt"] = checkedAt.Unix()
	}
	if checkErr != "" {
		out["checkError"] = checkErr
	}
	return out
}

func (s *Server) handleCore(w http.ResponseWriter, r *http.Request) {
	if _, at, _ := s.cores.Releases(); at.IsZero() {
		s.checkCore(r.Context()) // first visit before the first hourly check
	}
	writeJSON(w, s.coreView())
}

func (s *Server) handleCoreCheck(w http.ResponseWriter, r *http.Request) {
	if err := s.checkCore(r.Context()); err != nil {
		writeErr(w, http.StatusBadGateway, "could not reach GitHub: "+err.Error())
		return
	}
	writeJSON(w, s.coreView())
}

// handleCoreInstall switches Xray to another version. The new binary has to
// accept the current config (xray run -test) first; if it does not, nothing
// changes and the error goes to the log and back to the UI.
func (s *Server) handleCoreInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	v := xray.NormVersion(req.Version)
	if v == "" {
		writeErr(w, http.StatusBadRequest, "not an Xray version: "+req.Version)
		return
	}
	cur, _ := s.cores.Current()
	if v == cur {
		writeErr(w, http.StatusBadRequest, "Xray "+v+" is already running")
		return
	}
	if !s.cores.Begin() {
		writeErr(w, http.StatusConflict, "another Xray version is being installed")
		return
	}
	err := s.switchCore(cur, v)
	s.cores.End()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, s.coreView())
}

// switchCore fetches and tests version v and restarts Xray with it. Errors
// are logged too.
func (s *Server) switchCore(cur, v string) error {
	fail := func(msg string) error {
		s.logs.Add("[w-vpn] Xray " + v + ": " + msg)
		return errors.New("Xray " + v + ": " + msg)
	}
	s.logs.Add("[w-vpn] switching Xray " + cur + " → " + v)
	// not the request's context: a closed tab should not cut a download short
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	bin, fresh, err := s.cores.Fetch(ctx, v)
	if err != nil {
		return fail(err.Error())
	}
	drop := func() {
		if fresh {
			s.cores.Drop(v)
		}
	}
	if got := xray.BinaryVersion(bin); got == "" {
		drop()
		return fail("the binary does not run on this device")
	}
	st := s.store.Get()
	if srv, _ := st.Server(st.SelectedID); srv != nil {
		if cfg, err := xray.Build(&st, srv); err == nil {
			if err := s.env.WithBin(bin).Check(cfg); err != nil {
				drop()
				return fail("rejected the current config: " + err.Error())
			}
		}
	}

	if err := s.cores.SetCurrent(v, cur); err != nil {
		drop()
		return fail(err.Error())
	}
	s.env.SetBin(bin)
	s.logs.Add("[w-vpn] Xray switched to " + v)
	if err := s.reload(); err != nil {
		return fail("switched, but Xray did not start: " + err.Error())
	}
	return nil
}
