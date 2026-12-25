package sub

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func TestJSONURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://sub.example.com/f-gw5L6Gh":       "https://sub.example.com/f-gw5L6Gh/json",
		"https://sub.example.com/api/sub/abc/":    "https://sub.example.com/api/sub/abc/json",
		"https://sub.example.com/abc?token=1&x=2": "https://sub.example.com/abc/json?token=1&x=2",
		"https://sub.example.com/abc/json":        "",
		"https://sub.example.com/abc/mihomo":      "",
		"https://sub.example.com/":                "",
		"https://sub.example.com/a%2Fb/c":         "https://sub.example.com/a%2Fb/c/json",
	} {
		if got := jsonURL(in); got != want {
			t.Errorf("jsonURL(%q) = %q, want %q", in, got, want)
		}
	}
}

const xrayArray = `[{"remarks":"NL","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"address":"a.example.com","port":443,"id":"x","encryption":"none"}}]}]`

var linksB64 = base64.StdEncoding.EncodeToString([]byte("vless://id@b.example.com:443?security=tls&sni=b.example.com#links\n"))

func fetch(t *testing.T, h http.HandlerFunc) (*Result, []string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.Header.Get("x-hwid") != "hw1" || r.Header.Get("User-Agent") != "ua/1" {
			t.Errorf("headers missing: %v", r.Header)
		}
		h(w, r)
	}))
	defer srv.Close()
	res, err := Fetch(context.Background(), srv.Client(), srv.URL+"/sub/abc", Identity{UserAgent: "ua/1", SendHWID: true, HWID: "hw1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return res, paths
}

// Remnawave: /json gives Xray JSON, the base address gives links.
func TestFetchPrefersJSONPath(t *testing.T) {
	res, paths := fetch(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("subscription-userinfo", "upload=1; download=2; total=3; expire=4")
		if r.URL.Path == "/sub/abc/json" {
			w.Write([]byte(xrayArray))
			return
		}
		w.Write([]byte(linksB64))
	})
	if len(paths) != 1 || len(res.Servers) != 1 || res.Servers[0].Kind != store.KindJSON || res.Meta.Total != 3 {
		t.Errorf("paths %v, servers %+v, meta %+v", paths, res.Servers, res.Meta)
	}
}

// Other servers: no /json (404, or the same links) -> the address as given.
func TestFetchFallsBack(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"404": func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/sub/abc" {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(linksB64))
		},
		"same links": func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(linksB64)) },
	} {
		res, paths := fetch(t, h)
		if len(paths) != 2 || paths[1] != "/sub/abc" || len(res.Servers) != 1 || res.Servers[0].Kind != store.KindLink {
			t.Errorf("%s: paths %v, servers %+v", name, paths, res.Servers)
		}
	}
}
