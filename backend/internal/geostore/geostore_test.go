package geostore

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func config(assets ...Asset) []byte {
	var l []string
	for _, a := range assets {
		l = append(l, fmt.Sprintf(`{"url":%q,"file":%q}`, a.URL, a.File))
	}
	return []byte(`{"geodata":{"cron":"0 4 * * *","assets":[` + strings.Join(l, ",") + `]}}`)
}

func setup(t *testing.T) (s *Store, url string) {
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a", "/same":
			fmt.Fprint(w, "\nAAAA")
		case "/b":
			fmt.Fprint(w, "\nBBBB")
		case "/page":
			fmt.Fprint(w, "<html>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(h.Close)
	client.Transport = h.Client().Transport
	dir := t.TempDir()
	for _, f := range common {
		_ = os.WriteFile(filepath.Join(dir, f), []byte("\ncommon"), 0o644)
	}
	return Open(dir, func(l string) { t.Log(l) }), h.URL
}

func read(t *testing.T, s *Store, cfg []byte, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.DirFor(cfg), name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(string(b), header)
}

func blobs(s *Store) int {
	l, _ := os.ReadDir(s.path("files"))
	return len(l)
}

func fetch(t *testing.T, s *Store, a Asset, changed bool) {
	t.Helper()
	if c, err := s.Fetch(context.Background(), a); err != nil || c != changed {
		t.Fatalf("%s: changed %v, %v", a.File, c, err)
	}
}

func TestSharedAndSeparate(t *testing.T) {
	s, u := setup(t)
	one, same, other := Asset{u + "/a", "geosite.dat"}, Asset{u + "/same", "geosite.dat"}, Asset{u + "/b", "geosite.dat"}
	if s.DirFor([]byte(`{}`)) != s.dir {
		t.Error("a config without files of its own left the common directory")
	}
	if got := read(t, s, config(one), "geosite.dat"); got != "\ncommon" {
		t.Errorf("stand-in: %q", got)
	}
	if len(s.Missing(config(one))) != 1 {
		t.Error("not missing")
	}
	fetch(t, s, one, true)
	fetch(t, s, one, false)
	fetch(t, s, same, true)
	if blobs(s) != 1 {
		t.Errorf("equal files stored %d times", blobs(s))
	}
	fetch(t, s, other, true)
	for a, want := range map[Asset]string{one: "\nAAAA", same: "\nAAAA", other: "\nBBBB"} {
		if got := read(t, s, config(a), "geosite.dat"); got != want {
			t.Errorf("%s: %q", a.URL, got)
		}
		if got := read(t, s, config(a), "geoip.dat"); got != "\ncommon" {
			t.Errorf("geoip.dat: %q", got)
		}
	}
	if b, _ := os.ReadFile(s.path("geosite.dat")); string(b) != "\ncommon" {
		t.Errorf("the common file changed: %q", b)
	}

	// a new life of the service, and a subscription deleted
	s = Open(s.dir, func(string) {})
	for u, e := range s.ix.Files {
		e.Time -= 3600
		s.ix.Files[u] = e
	}
	old := time.Now().Add(-time.Hour)
	for k := range s.ix.Runs {
		_ = os.Chtimes(s.path("run", k), old, old)
	}
	s.Tidy([][]Asset{{one}})
	if len(s.ix.Files) != 1 || len(s.ix.Runs) != 1 || blobs(s) != 1 {
		t.Errorf("left: %v, %d blobs", s.ix, blobs(s))
	}
	if got := read(t, s, config(one), "geosite.dat"); got != "\nAAAA" {
		t.Errorf("after tidying: %q", got)
	}
}

func TestTakesWhatXrayDownloaded(t *testing.T) {
	s, u := setup(t)
	a := Asset{u + "/a", "geosite.dat"}
	fetch(t, s, a, true)
	dst := filepath.Join(s.DirFor(config(a)), "geosite.dat")
	put := func(text string, at time.Time) {
		_ = os.Remove(dst)
		_ = os.WriteFile(dst, []byte(header+text), 0o644)
		_ = os.Chtimes(dst, at, at)
	}
	now := time.Now()
	s.ix.Files[a.URL] = entry{Sum: s.ix.Files[a.URL].Sum, Time: now.Unix() - 1000}

	put("\nfresh", now)
	if got := read(t, s, config(a), "geosite.dat"); got != "\nfresh" {
		t.Errorf("a file just downloaded was replaced: %q", got)
	}
	put("\nnew", now.Add(-5*time.Minute))
	s.Tidy([][]Asset{{a}})
	if size, at := s.Info(a); size != int64(len(header)+4) || at != now.Add(-5*time.Minute).Unix() {
		t.Errorf("not taken over: %d bytes of %d", size, at)
	}
	if blobs(s) != 1 {
		t.Errorf("%d blobs", blobs(s))
	}
	put("\nstale", now.Add(-time.Hour))
	if got := read(t, s, config(a), "geosite.dat"); got != "\nnew" {
		t.Errorf("an older file won: %q", got)
	}
}

func TestRefuses(t *testing.T) {
	s, u := setup(t)
	for _, p := range []string{"/page", "/none?token=secret"} {
		if _, err := s.Fetch(context.Background(), Asset{u + p, "x.dat"}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := s.Fetch(context.Background(), Asset{"https://127.0.0.1:1/?token=secret", "x.dat"}); err == nil || strings.Contains(err.Error(), "secret") {
		t.Error(err)
	}
	bad := config(Asset{u + "/a", "../x.dat"}, Asset{u + "/a", "x.exe"}, Asset{"http://h/a", "x.dat"}, Asset{u + "/a", "/x.dat"})
	if got := AssetsOf(bad); len(got) != 0 {
		t.Errorf("accepted %v", got)
	}
}

func TestNoSecondCopyOfACommonFile(t *testing.T) {
	s, u := setup(t)
	_ = os.WriteFile(s.path("geosite.dat"), []byte("\nAAAA"), 0o644)
	a := Asset{u + "/a", "geosite.dat"}
	same := func(what string) {
		t.Helper()
		c, _ := os.Stat(s.path("geosite.dat"))
		for _, p := range []string{s.blob(s.ix.Files[a.URL].Sum), filepath.Join(s.DirFor(config(a)), "geosite.dat")} {
			if f, err := os.Stat(p); err != nil || !os.SameFile(c, f) {
				t.Errorf("%s: another copy at %s", what, p)
			}
		}
	}
	s.DirFor(config(a))
	fetch(t, s, a, false) // nothing new for Xray
	same("downloaded")
	// the common file is replaced by an equal one
	_ = os.Remove(s.path("geosite.dat"))
	_ = os.WriteFile(s.path("geosite.dat"), []byte("\nAAAA"), 0o644)
	_ = os.Chtimes(s.path("geosite.dat"), time.Now(), time.Now().Add(time.Hour))
	s.Tidy([][]Asset{{a}})
	same("replaced")
}
