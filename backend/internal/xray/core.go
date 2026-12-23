package xray

import (
	"archive/zip"
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/fsx"
)

// Cores keeps downloaded Xray releases in Dir, one folder per version
// (Dir/v26.11.9/xray), and remembers which one runs in Dir/current. Only two
// are kept: the current one and the one before it. Until a version is chosen
// the binary shipped in the image runs.
type Cores struct {
	Dir      string // /data/xray
	ImageBin string // /usr/local/bin/xray

	mu        sync.Mutex
	imageVer  string
	releases  []Release
	checkedAt time.Time
	checkErr  string
	busy      bool
}

type Release struct {
	Version    string `json:"version"`
	Prerelease bool   `json:"prerelease,omitempty"`
	Published  int64  `json:"published,omitempty"`
}

const releasesAPI = "https://api.github.com/repos/XTLS/Xray-core/releases?per_page=15"
const releaseBase = "https://github.com/XTLS/Xray-core/releases/download/"

var versionRe = regexp.MustCompile(`^v\d+(\.\d+){1,3}(-[0-9A-Za-z.]+)?$`)

// NormVersion turns "26.11.9" or "v26.11.9" into "v26.11.9", or "" if it is
// not a version.
func NormVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	if !versionRe.MatchString(v) {
		return ""
	}
	return v
}

// CompareVersions orders "v26.11.9" style versions; a pre-release suffix
// sorts before the same version without one.
func CompareVersions(a, b string) int {
	na, sa := splitVersion(a)
	nb, sb := splitVersion(b)
	for i := 0; i < max(len(na), len(nb)); i++ {
		var x, y int
		if i < len(na) {
			x = na[i]
		}
		if i < len(nb) {
			y = nb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	switch {
	case sa == sb:
		return 0
	case sa == "":
		return 1
	case sb == "":
		return -1
	}
	return strings.Compare(sa, sb)
}

func splitVersion(v string) ([]int, string) {
	v = strings.TrimPrefix(v, "v")
	v, suffix, _ := strings.Cut(v, "-")
	var nums []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(p)
		nums = append(nums, n)
	}
	return nums, suffix
}

// coreFiles is what a release archive holds that we need, the binary first.
// On Windows Xray loads the TUN driver's library from its own folder.
var coreFiles = func() []string {
	if runtime.GOOS == "windows" {
		return []string{"xray.exe", "wintun.dll"}
	}
	return []string{"xray"}
}()

// assetName is the release archive for the machine we run on.
func assetName() (string, error) {
	if runtime.GOOS == "windows" {
		switch runtime.GOARCH {
		case "amd64":
			return "Xray-windows-64.zip", nil
		case "arm64":
			return "Xray-windows-arm64-v8a.zip", nil
		}
		return "", fmt.Errorf("no Xray release for Windows on %s", runtime.GOARCH)
	}
	switch runtime.GOARCH {
	case "amd64":
		return "Xray-linux-64.zip", nil
	case "arm64":
		return "Xray-linux-arm64-v8a.zip", nil
	case "arm":
		return "Xray-linux-arm32-v7a.zip", nil
	}
	return "", fmt.Errorf("no Xray release for %s", runtime.GOARCH)
}

// BinaryVersion runs `xray version` and returns "v26.11.9", or "".
func BinaryVersion(bin string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := (Env{}).WithBin(bin).cmd(ctx, "version").Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(string(out), "\n")
	f := strings.Fields(line)
	if len(f) < 2 {
		return ""
	}
	return NormVersion(f[1])
}

func (c *Cores) binPath(v string) string { return filepath.Join(c.Dir, v, coreFiles[0]) }

// ImageVersion is the version of the binary in the image (cached).
func (c *Cores) ImageVersion() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.imageVer == "" {
		c.imageVer = BinaryVersion(c.ImageBin)
	}
	return c.imageVer
}

// Current returns the chosen version and its binary. With nothing chosen, or
// the chosen one gone, it is the image's binary.
func (c *Cores) Current() (version, bin string) {
	b, err := os.ReadFile(filepath.Join(c.Dir, "current"))
	if v := NormVersion(string(b)); err == nil && v != "" {
		if usable(c.binPath(v)) {
			return v, c.binPath(v)
		}
	}
	return c.ImageVersion(), c.ImageBin
}

// Downloaded lists the versions kept in Dir.
func (c *Cores) Downloaded() []string {
	ents, _ := os.ReadDir(c.Dir)
	var out []string
	for _, e := range ents {
		if v := NormVersion(e.Name()); e.IsDir() && v == e.Name() {
			if usable(c.binPath(v)) {
				out = append(out, v)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int { return CompareVersions(b, a) })
	return out
}

// Begin marks an install as running; only one at a time.
func (c *Cores) Begin() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.busy {
		return false
	}
	c.busy = true
	return true
}

func (c *Cores) End() {
	c.mu.Lock()
	c.busy = false
	c.mu.Unlock()
}

func (c *Cores) Busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.busy
}

// Fetch makes the binary of version v available and returns its path and
// whether it was put there just now (so a failed switch can drop it). The
// image's own version is copied, anything else downloaded from GitHub and
// checked against the release's SHA2-256 digest.
func (c *Cores) Fetch(ctx context.Context, v string) (string, bool, error) {
	dest := c.binPath(v)
	if usable(dest) {
		return dest, false, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", false, err
	}
	var err error
	if v == c.ImageVersion() {
		// the binary last: with it in place the version counts as usable
		for _, f := range slices.Backward(coreFiles) {
			src := filepath.Join(filepath.Dir(c.ImageBin), f)
			if f == coreFiles[0] {
				src = c.ImageBin
			}
			if err = copyFile(src, filepath.Join(filepath.Dir(dest), f)); err != nil {
				break
			}
		}
	} else {
		err = c.download(ctx, v, dest)
	}
	if err != nil {
		os.RemoveAll(filepath.Dir(dest))
		return "", false, err
	}
	return dest, true, nil
}

func (c *Cores) download(ctx context.Context, v, dest string) error {
	asset, err := assetName()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	base := releaseBase + v + "/" + asset

	dgst, err := httpGet(ctx, base+".dgst", 64<<10)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return fmt.Errorf("no Xray %s release for this device (%s)", v, asset)
		}
		return fmt.Errorf("digest: %w", err)
	}
	want := parseDigest(string(dgst))
	if want == "" {
		return errors.New("digest: no SHA2-256 in " + asset + ".dgst")
	}

	// the archive goes to the data disk, not to RAM: routers have little
	zipPath := filepath.Join(c.Dir, "."+v+".zip")
	defer os.Remove(zipPath)
	sum, err := httpSave(ctx, base, zipPath, 256<<20)
	if err != nil {
		return err
	}
	if sum != want {
		return fmt.Errorf("%s: checksum mismatch", asset)
	}
	return extractXray(zipPath, dest)
}

// parseDigest finds the SHA2-256 line of a .dgst file ("SHA2-256= abc…").
func parseDigest(s string) string {
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(strings.ToUpper(line), "SHA2-256") {
			continue
		}
		f := strings.Fields(line)
		if len(f) > 0 {
			return strings.ToLower(f[len(f)-1])
		}
	}
	return ""
}

func extractXray(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, name := range slices.Backward(coreFiles) {
		f, err := zr.Open(name)
		if err != nil {
			return errors.New("no " + name + " in the archive")
		}
		to := dest
		if name != coreFiles[0] {
			to = filepath.Join(filepath.Dir(dest), name)
		}
		err = writeExec(to, io.LimitReader(f, 256<<20))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeExec(dest, f)
}

func writeExec(dest string, r io.Reader) error {
	_, err := fsx.Save(dest, 0o755, r, 1)
	return err
}

// usable tells a real binary from what an older version could leave after a
// power cut: an empty file under the right name.
func usable(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
}

// SetCurrent records v as the running version and removes every downloaded
// version but v and prev (the one that ran before it).
func (c *Cores) SetCurrent(v, prev string) error {
	if _, err := fsx.Save(filepath.Join(c.Dir, "current"), 0o644, strings.NewReader(v+"\n"), 1); err != nil {
		return err
	}
	for _, d := range c.Downloaded() {
		if d != v && d != prev {
			os.RemoveAll(filepath.Join(c.Dir, d))
		}
	}
	return nil
}

// Drop removes a version fetched for a switch that did not happen.
func (c *Cores) Drop(v string) { os.RemoveAll(filepath.Join(c.Dir, v)) }

// ------------------------------------------------------------- releases

// CheckReleases asks GitHub for the recent Xray releases.
func (c *Cores) CheckReleases(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := httpGet(ctx, releasesAPI, 4<<20)
	var list []struct {
		Tag        string    `json:"tag_name"`
		Draft      bool      `json:"draft"`
		Prerelease bool      `json:"prerelease"`
		Published  time.Time `json:"published_at"`
	}
	if err == nil {
		err = json.Unmarshal(body, &list)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checkedAt = time.Now()
	if err != nil {
		c.checkErr = err.Error()
		return err
	}
	var rel []Release
	for _, r := range list {
		if v := NormVersion(r.Tag); v != "" && !r.Draft {
			rel = append(rel, Release{Version: v, Prerelease: r.Prerelease, Published: r.Published.Unix()})
		}
	}
	slices.SortFunc(rel, func(a, b Release) int { return CompareVersions(b.Version, a.Version) })
	c.releases = rel
	c.checkErr = ""
	return nil
}

// Releases returns what the last check found, newest first.
func (c *Cores) Releases() (rel []Release, checkedAt time.Time, checkErr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.releases), c.checkedAt, c.checkErr
}

// Newest is the version to offer as an update: the newest stable release
// GitHub lists, or the image's binary if that is newer (a new image).
func (c *Cores) Newest() string {
	newest := c.ImageVersion()
	rel, _, _ := c.Releases()
	for _, r := range rel {
		if !r.Prerelease {
			if newest == "" || CompareVersions(r.Version, newest) > 0 {
				newest = r.Version
			}
			break
		}
	}
	return newest
}

// ------------------------------------------------------------- http

var httpClient = &http.Client{Timeout: 10 * time.Minute}

func httpGet(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := open(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

// httpSave writes the body to dest and returns its SHA-256.
func httpSave(ctx context.Context, url, dest string, limit int64) (string, error) {
	resp, err := open(ctx, url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	f, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, limit))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func open(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "w-vpn-mikrotik")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return resp, nil
}
