package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

// geoFile looks like one: two entries, after the mark Xray puts first.
func geoFile() []byte {
	entry := append([]byte{0x0a, 0x80, 0x08}, make([]byte, 1024)...)
	return append([]byte{0x12, 0x01, 0x00}, append(entry, entry...)...)
}

func TestGeoReader(t *testing.T) {
	good := geoFile()
	page := []byte("\n\n<!doctype html>" + strings.Repeat("<p>not found</p>\n", 200))
	for name, c := range map[string]struct {
		data []byte
		ok   bool
	}{
		"geo file": {good, true}, "without the mark": {good[3:], true},
		"page": {page, false}, "cut in an entry": {good[:len(good)-1], false},
		"cut in a length": {append(bytes.Clone(good), 0x0a, 0x80), false}, "endless length": {[]byte("\x0a\xff\xff\xff\xff\xff\xff\xff\xff\xff"), false},
	} {
		for _, r := range []io.Reader{bytes.NewReader(c.data), iotest.OneByteReader(bytes.NewReader(c.data)), iotest.DataErrReader(bytes.NewReader(c.data))} {
			got, err := io.ReadAll(&geoReader{r: r})
			if (err == nil) != c.ok || c.ok && !bytes.Equal(got, c.data) {
				t.Errorf("%s: %d of %d bytes, %v", name, len(got), len(c.data), err)
			}
		}
	}
}

// The files Xray really uses have to pass; GEO_DIR has them.
func TestGeoReaderOnRealFiles(t *testing.T) {
	dir := os.Getenv("GEO_DIR")
	if dir == "" {
		dir = filepath.Dir(os.Getenv("XRAY_BIN"))
	}
	for _, name := range geoFiles {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Skip("no geo files")
		}
		defer f.Close()
		if _, err := io.Copy(io.Discard, &geoReader{r: f}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestGeoDownloadKeepsTheGoodFile(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("<html>\n"), 1000))
	}))
	defer h.Close()
	dest := filepath.Join(t.TempDir(), "geoip.dat")
	_ = os.WriteFile(dest, geoFile(), 0o644)
	if _, err := download(context.Background(), h.URL, dest); err == nil {
		t.Error("a web page was taken for a geo file")
	}
	if b, _ := os.ReadFile(dest); !bytes.Equal(b, geoFile()) {
		t.Error("the good file is gone")
	}
}

func TestGeoMirror(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat": "https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geoip.dat",
		"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/":          "",
		"https://example.com/geoip.dat": "",
	} {
		if got := geoMirror(in); got != want {
			t.Errorf("geoMirror(%q) = %q, want %q", in, got, want)
		}
	}
}
