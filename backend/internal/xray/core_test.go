package xray

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestNormVersion(t *testing.T) {
	for in, want := range map[string]string{
		"26.11.9":       "v26.11.9",
		" v25.1.30 ":    "v25.1.30",
		"v26.1.1-beta1": "v26.1.1-beta1",
		"v1":            "",
		"../etc":        "",
		"v26.1.1/..":    "",
		"":              "",
	} {
		if got := NormVersion(in); got != want {
			t.Errorf("NormVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v26.11.9", "v26.11.10", -1},
		{"v26.12.1", "v26.11.30", 1},
		{"v26.1", "v26.1.0", 0},
		{"v26.1.1-beta", "v26.1.1", -1},
		{"v26.1.1", "v26.1.1", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestParseDigest(t *testing.T) {
	d := "MD5= 11\nSHA1= 22\nSHA2-256= ABCDEF0123\nSHA2-512= 44\n"
	if got := parseDigest(d); got != "abcdef0123" {
		t.Fatalf("got %q", got)
	}
}

func TestExtractXray(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "x.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{"README.md": "hi", "geoip.dat": "x", "xray": "#!/bin/sh\n"} {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
	dest := filepath.Join(dir, "out")
	if err := extractXray(zp, dest); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dest)
	if err != nil || fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("binary not written executable: %v %v", fi, err)
	}
}

func TestCoresKeepTwo(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "image-xray")
	os.WriteFile(image, []byte("x"), 0o755)
	c := &Cores{Dir: filepath.Join(dir, "data"), ImageBin: image, imageVer: "v26.1.1"}
	for _, v := range []string{"v26.2.1", "v26.3.1", "v26.4.1"} {
		os.MkdirAll(filepath.Join(c.Dir, v), 0o755)
		os.WriteFile(c.binPath(v), []byte("x"), 0o755)
	}

	if v, bin := c.Current(); v != "v26.1.1" || bin != image {
		t.Fatalf("nothing chosen: got %s %s", v, bin)
	}
	if err := c.SetCurrent("v26.4.1", "v26.2.1"); err != nil {
		t.Fatal(err)
	}
	if got := c.Downloaded(); !slices.Equal(got, []string{"v26.4.1", "v26.2.1"}) {
		t.Fatalf("kept %v", got)
	}
	if v, bin := c.Current(); v != "v26.4.1" || bin != c.binPath("v26.4.1") {
		t.Fatalf("current: got %s %s", v, bin)
	}
	// the chosen version gone: back to the image's binary
	os.RemoveAll(filepath.Join(c.Dir, "v26.4.1"))
	if v, _ := c.Current(); v != "v26.1.1" {
		t.Fatalf("after removal: got %s", v)
	}
}

func TestNewest(t *testing.T) {
	c := &Cores{imageVer: "v26.11.9"}
	c.releases = []Release{{Version: "v26.12.2", Prerelease: true}, {Version: "v26.12.1"}}
	if got := c.Newest(); got != "v26.12.1" {
		t.Fatalf("got %s", got)
	}
	c.imageVer = "v27.1.1" // a new image with a newer Xray than GitHub's stable
	if got := c.Newest(); got != "v27.1.1" {
		t.Fatalf("got %s", got)
	}
}

func TestEnvSharesBin(t *testing.T) {
	e := NewEnv("/a", "", "")
	copy := e
	e.SetBin("/b")
	if copy.Bin() != "/b" {
		t.Fatal("copy did not see the new binary")
	}
	other := e.WithBin("/c")
	if e.Bin() != "/b" || other.Bin() != "/c" {
		t.Fatal("WithBin must not touch the original")
	}
}
