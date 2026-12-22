package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/fsx"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

var geoFiles = []string{"geoip.dat", "geosite.dat"}

func geoURL(cfg *store.Settings, name string) string {
	if name == "geoip.dat" {
		return cfg.GeoIPURL
	}
	return cfg.GeoSiteURL
}

// haveGeoFile: an empty file is what a power cut left, not a geo file.
func (s *Server) haveGeoFile(name string) bool {
	fi, err := os.Stat(filepath.Join(s.env.AssetDir, name))
	return err == nil && fi.Size() >= minGeoSize
}

func (s *Server) haveGeo() bool {
	return s.haveGeoFile(geoFiles[0]) && s.haveGeoFile(geoFiles[1])
}

const minGeoSize = 1024

// ensureGeo downloads the geo files on first start; Xray refuses configs
// with geoip:/geosite: rules without them. It retries until it succeeds.
func (s *Server) ensureGeo(ctx context.Context) {
	for attempt := 0; ; attempt++ {
		st := s.store.Get()
		missing := false
		for _, name := range geoFiles {
			if s.haveGeoFile(name) {
				continue
			}
			u := geoURL(&st.Settings, name)
			s.logs.Add("[w-vpn] downloading " + name + " from " + u)
			if _, err := s.downloadGeo(ctx, u, name); err != nil {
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

func (s *Server) handleGeoUpdate(w http.ResponseWriter, r *http.Request) {
	st := s.store.Get()
	var errs []string
	changed := false
	for _, name := range geoFiles {
		u := geoURL(&st.Settings, name)
		if u == "" {
			continue
		}
		c, err := s.downloadGeo(r.Context(), u, name)
		if err != nil {
			errs = append(errs, name+": "+err.Error())
		}
		changed = changed || c
	}
	// Xray reads the files at start only; the same files need no restart
	if changed {
		if err := s.reload(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		writeErr(w, http.StatusBadGateway, strings.Join(errs, "; "))
		return
	}
	writeJSON(w, map[string]any{"ok": true, "changed": changed})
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

// downloadGeo fetches a geo file, from the mirror if the address fails, and
// tells whether it differs from the one we had.
func (s *Server) downloadGeo(ctx context.Context, u, name string) (bool, error) {
	s.geoMu.Lock()
	defer s.geoMu.Unlock()
	dest := filepath.Join(s.env.AssetDir, name)
	changed, err := download(ctx, u, dest)
	if err == nil {
		return changed, nil
	}
	if m := geoMirror(u); m != "" {
		s.logs.Add("[w-vpn] " + name + ": " + err.Error() + "; trying " + m)
		if changed, merr := download(ctx, m, dest); merr == nil {
			return changed, nil
		}
	}
	return false, err
}

func download(ctx context.Context, url, dest string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return fsx.Save(dest, 0o644, io.LimitReader(resp.Body, 512<<20), minGeoSize)
}
