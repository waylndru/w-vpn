package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/fsx"
	"github.com/waylndru/w-vpn-mikrotik/internal/geostore"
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
// with geoip:/geosite: rules without them. It retries until it succeeds; false
// means ctx ended first.
func (s *Server) ensureGeo(ctx context.Context) bool {
	for {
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
			return true
		}
		select {
		case <-ctx.Done():
			return false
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
	// the files subscriptions brought; a restart only for those in use
	st = s.store.Get()
	now, _ := wantedConfig(&st)
	inUse := geostore.AssetsOf(now)
	for _, a := range s.geoAssets(&st) {
		if !slices.Contains(s.geo.Urls(), a.URL) {
			continue // never needed so far
		}
		c, err := s.geo.Fetch(r.Context(), a.Asset)
		if err != nil {
			errs = append(errs, a.File+": "+err.Error())
		}
		changed = changed || c && slices.Contains(inUse, a.Asset)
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
	return fsx.Save(dest, 0o644, &geoReader{r: io.LimitReader(resp.Body, 512<<20)}, minGeoSize)
}

var errNotGeo = errors.New("not a geo file")

// geoReader passes a geo file through and fails on anything else, a web page
// or a file cut short, before it takes the place of a good one. Such a file
// is a list of entries, each a tag, a length and that many bytes.
type geoReader struct {
	r    io.Reader
	left uint64 // bytes until the entry ends
	at   int    // 0: at a tag; else reading the length, from its byte at-1
	len  uint64 // as far as it is read
}

func (g *geoReader) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	for b := p[:n]; len(b) > 0; {
		if g.left > 0 {
			skip := min(g.left, uint64(len(b)))
			g.left -= skip
			b = b[skip:]
			continue
		}
		c := b[0]
		b = b[1:]
		if g.at == 0 {
			if c != 0x0a && c != 0x12 { // an entry, or the mark Xray puts first
				return 0, errNotGeo
			}
			g.at, g.len = 1, 0
			continue
		}
		if g.at > 5 {
			return 0, errNotGeo
		}
		g.len |= uint64(c&0x7f) << (7 * (g.at - 1))
		g.at++
		if c&0x80 == 0 {
			g.left, g.at = g.len, 0
		}
	}
	if err == io.EOF && (g.left > 0 || g.at > 0) {
		return 0, errNotGeo
	}
	return n, err
}

// geoFetching is the background download of files a config lacks.
type geoFetching struct {
	busy atomic.Bool
	last atomic.Int64 // unix time of the last attempt
}

const geoRetry = 10 * time.Minute

func (s *Server) geoLoop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !s.geo.Empty() {
			use := [][]geostore.Asset{geostore.AssetsOf(s.mgr.Config())}
			for _, srv := range s.store.Get().Servers {
				use = append(use, geostore.AssetsOf(srv.Config))
			}
			s.geo.Tidy(use)
		}
		if time.Since(time.Unix(s.geoGet.last.Load(), 0)) > geoRetry {
			st := s.store.Get()
			if want, err := wantedConfig(&st); err == nil && want != nil {
				s.fetchMissingGeo(want)
			}
		}
	}
}

// fetchMissingGeo downloads, in the background, the files of a config that the
// common ones stand in for, and restarts Xray with them.
func (s *Server) fetchMissingGeo(cfg []byte) {
	missing := s.geo.Missing(cfg)
	if len(missing) == 0 || !s.geoGet.busy.CompareAndSwap(false, true) {
		return
	}
	s.geoGet.last.Store(time.Now().Unix())
	go func() {
		defer s.geoGet.busy.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		changed, _ := s.fetchGeo(ctx, missing) // logs its errors
		st := s.store.Get()
		if now, err := wantedConfig(&st); !changed || err != nil || !slices.Equal(geostore.AssetsOf(now), geostore.AssetsOf(cfg)) {
			return
		}
		if err := s.reload(); err != nil {
			s.logs.Add("[w-vpn] " + err.Error())
		}
	}()
}

func (s *Server) fetchGeo(ctx context.Context, assets []geostore.Asset) (changed bool, err error) {
	for _, a := range assets {
		s.logs.Add("[w-vpn] downloading " + a.File + " of the config from " + a.Host())
		c, ferr := s.geo.Fetch(ctx, a)
		if ferr != nil {
			err = fmt.Errorf("%s: %w", a.File, ferr)
			s.logs.Add("[w-vpn] " + err.Error())
		}
		changed = changed || c
	}
	return changed, err
}

// geoAsset is a file that servers ask for, and whose servers they are.
type geoAsset struct {
	geostore.Asset
	From []string
}

func (s *Server) geoAssets(st *store.State) []*geoAsset {
	var out []*geoAsset
	for _, srv := range st.Servers {
		from := srv.Name
		if sb, _ := st.Subscription(srv.SubID); sb != nil {
			from = subLabel(sb)
		}
		for _, a := range geostore.AssetsOf(srv.Config) {
			i := slices.IndexFunc(out, func(g *geoAsset) bool { return g.Asset == a })
			if i < 0 {
				i = len(out)
				out = append(out, &geoAsset{Asset: a})
			}
			if !slices.Contains(out[i].From, from) {
				out[i].From = append(out[i].From, from)
			}
		}
	}
	return out
}
