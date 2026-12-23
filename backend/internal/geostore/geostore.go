// Package geostore keeps the geo files that configs ask for in their "geodata"
// section. Each file is kept once, by its content, however many subscriptions
// name it. Xray sees a directory of hard links made for one set of files, so
// it can replace them by itself without touching anybody else's.
package geostore

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/fsx"
)

// Asset is a file a config wants under a name of its choice.
type Asset struct {
	URL  string `json:"url"`
	File string `json:"file"`
}

// Host is what may be shown of the address: the rest can hold a token.
func (a Asset) Host() string {
	u, err := url.Parse(a.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

const (
	// Xray starts the files it downloads with this field: geo readers skip
	// it, and the file cannot be run as a Lua script. We do the same.
	header  = "\x12\x01\x00"
	maxSize = 256 << 20 // Xray's own limit
	// settled: Xray may still take back a file younger than this
	settled = time.Minute
	// young entries are not pruned: their server may not be saved yet
	young = 10 * time.Minute
)

var common = []string{"geoip.dat", "geosite.dat"}

type entry struct {
	Sum  string `json:"sum"`
	Time int64  `json:"time"` // when this content was downloaded
}

type index struct {
	Files map[string]entry   `json:"files"` // by address
	Runs  map[string][]Asset `json:"runs"`  // directories made for Xray
}

// Store is <dir>: the common pair, which it only reads, and in files/ and run/
// what it keeps itself.
type Store struct {
	dir string
	log func(string)

	mu   sync.Mutex
	ix   index
	sums map[string]stamped // of the common files
}

type stamped struct {
	size int64
	time time.Time
	sum  string
}

func Open(dir string, log func(string)) *Store {
	s := &Store{dir: dir, log: log, sums: map[string]stamped{}}
	if data, err := os.ReadFile(s.path("index.json")); err == nil {
		_ = json.Unmarshal(data, &s.ix)
	}
	if s.ix.Files == nil {
		s.ix.Files = map[string]entry{}
	}
	if s.ix.Runs == nil {
		s.ix.Runs = map[string][]Asset{}
	}
	return s
}

func (s *Store) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

func (s *Store) blob(sum string) string { return s.path("files", sum+".dat") }

func (s *Store) save() {
	data, _ := json.Marshal(s.ix)
	if err := fsx.SaveBytes(s.path("index.json"), 0o600, data); err != nil {
		s.log("[w-vpn] geo files: " + err.Error())
	}
}

// AssetsOf lists the files of a config's "geodata" section. What Xray would
// refuse is left out: it says so itself.
func AssetsOf(cfg []byte) []Asset {
	if !bytes.Contains(cfg, []byte(`"geodata"`)) { // most configs
		return nil
	}
	var c struct {
		Geodata struct {
			Assets []Asset `json:"assets"`
		} `json:"geodata"`
	}
	if json.Unmarshal(cfg, &c) != nil {
		return nil
	}
	byFile := map[string]Asset{}
	for _, a := range c.Geodata.Assets {
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			continue
		}
		local, err := filepath.Localize(a.File)
		if err != nil || !strings.EqualFold(filepath.Ext(local), ".dat") {
			continue
		}
		byFile[a.File] = a
	}
	out := make([]Asset, 0, len(byFile))
	for _, a := range byFile {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Asset) int { return strings.Compare(a.File, b.File) })
	return out
}

func runKey(assets []Asset) string {
	data, _ := json.Marshal(assets)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// DirFor is the directory Xray reads geo files from with this config. A file
// that is not here yet is replaced by the common one of the same name.
func (s *Store) DirFor(cfg []byte) string {
	assets := AssetsOf(cfg)
	if len(assets) == 0 {
		return s.dir
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := runKey(assets)
	if _, ok := s.ix.Runs[key]; !ok {
		s.ix.Runs[key] = assets
		s.save()
	}
	s.collect(key)
	s.fill(key)
	return s.path("run", key)
}

// fill puts the links into a directory made for Xray.
func (s *Store) fill(key string) {
	assets, dir := s.ix.Runs[key], s.path("run", key)
	want := map[string]string{}
	for _, name := range common {
		want[name] = s.path(name)
	}
	for _, a := range assets {
		if e, ok := s.ix.Files[a.URL]; ok && isFile(s.blob(e.Sum)) {
			want[a.File] = s.blob(e.Sum)
		} else if base := filepath.Base(a.File); slices.Contains(common, base) {
			want[a.File] = s.path(base)
		}
	}
	for name, src := range want {
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if !isFile(src) || s.updated(assets, name, dst) != nil {
			continue
		}
		if err := place(src, dst); err != nil {
			s.log("[w-vpn] " + name + ": " + err.Error())
		}
	}
}

// commonSum is the hash of a common file, counted once per version of it.
func (s *Store) commonSum(name string) string {
	fi, err := os.Stat(s.path(name))
	if err != nil {
		return ""
	}
	k := s.sums[name]
	if k.size != fi.Size() || !k.time.Equal(fi.ModTime()) {
		sum, err := fileSum(s.path(name))
		if err != nil {
			return ""
		}
		k = stamped{fi.Size(), fi.ModTime(), sum}
		s.sums[name] = k
	}
	return k.sum
}

// share keeps no second copy of a file that is also a common one: some 100 MB
// on a router's flash.
func (s *Store) share() {
	for _, name := range common {
		if len(s.ix.Files) == 0 {
			return
		}
		sum := s.commonSum(name)
		if sum == "" || !isFile(s.blob(sum)) {
			continue
		}
		if err := place(s.path(name), s.blob(sum)); err != nil {
			s.log("[w-vpn] " + name + ": " + err.Error())
		}
	}
}

// updated is the file Xray itself has put at dst, newer than what we have.
func (s *Store) updated(assets []Asset, name, dst string) os.FileInfo {
	i := slices.IndexFunc(assets, func(a Asset) bool { return a.File == name })
	if i < 0 {
		return nil
	}
	fi, err := os.Stat(dst)
	if err != nil || !fi.Mode().IsRegular() || fi.ModTime().Unix() <= s.ix.Files[assets[i].URL].Time || !hasHeader(dst) {
		return nil
	}
	return fi
}

// collect takes over what Xray has downloaded into a directory.
func (s *Store) collect(key string) {
	assets, dirty := s.ix.Runs[key], false
	for _, a := range assets {
		dst := s.path("run", key, filepath.FromSlash(a.File))
		fi := s.updated(assets, a.File, dst)
		if fi == nil || time.Since(fi.ModTime()) < settled {
			continue
		}
		sum, err := fileSum(dst)
		if err != nil {
			continue
		}
		if !isFile(s.blob(sum)) {
			if f, err := os.OpenFile(dst, os.O_RDWR, 0); err == nil {
				_ = f.Sync() // Xray does not
				f.Close()
			}
			err = place(dst, s.blob(sum))
		} else {
			err = place(s.blob(sum), dst)
		}
		if err != nil {
			s.log("[w-vpn] " + a.File + ": " + err.Error())
			continue
		}
		s.ix.Files[a.URL] = entry{Sum: sum, Time: fi.ModTime().Unix()}
		dirty = true
	}
	if dirty {
		s.save()
	}
}

// Missing lists the files of a config that were never downloaded.
func (s *Store) Missing(cfg []byte) []Asset {
	assets := AssetsOf(cfg)
	if len(assets) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(assets, func(a Asset) bool {
		e, ok := s.ix.Files[a.URL]
		return ok && isFile(s.blob(e.Sum))
	})
}

// Info is a stored file: its size and when it was downloaded; zeros if it is
// not here.
func (s *Store) Info(a Asset) (size, modified int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.ix.Files[a.URL]
	if !ok {
		return 0, 0
	}
	fi, err := os.Stat(s.blob(e.Sum))
	if err != nil {
		return 0, 0
	}
	return fi.Size(), e.Time
}

var client = &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if r.URL.Scheme != "https" {
		return errors.New("redirected to an address without https")
	}
	if len(via) >= 10 {
		return errors.New("too many redirects")
	}
	return nil
}}

// Fetch downloads a file now. changed tells whether Xray would read something
// else than before, counting the common file that stood in for it.
func (s *Store) Fetch(ctx context.Context, a Asset) (changed bool, err error) {
	defer func() {
		var ue *url.Error // holds the address
		if errors.As(err, &ue) {
			err = fmt.Errorf("%s: %w", a.Host(), ue.Err)
		}
	}()
	if err := os.MkdirAll(s.path("files"), 0o755); err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address(a.URL), nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("%s: HTTP %d", a.Host(), resp.StatusCode)
	}
	tmp, err := os.CreateTemp(s.path("files"), ".dl-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp.Name())
	err = write(tmp, resp.Body)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	sum, err := fileSum(tmp.Name())
	if err != nil {
		return false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.ix.Files[a.URL]
	if !isFile(s.blob(sum)) {
		if err := os.Rename(tmp.Name(), s.blob(sum)); err != nil {
			return false, err
		}
	}
	s.ix.Files[a.URL] = entry{Sum: sum, Time: time.Now().Unix()}
	s.save()
	s.share()
	if had {
		return old.Sum != sum, nil
	}
	if base := filepath.Base(a.File); slices.Contains(common, base) {
		return s.commonSum(base) != sum, nil
	}
	return true, nil
}

// address: xray-rules-dat gives up its plain files; Xray asks for these too.
func address(u string) string {
	l := strings.ToLower(u)
	if strings.HasSuffix(l, ".dat") && (strings.HasPrefix(l, "https://github.com/xtls/xray-rules-dat/") ||
		strings.HasPrefix(l, "https://raw.githubusercontent.com/xtls/xray-rules-dat/")) {
		return u + ".gz"
	}
	return u
}

func write(w io.Writer, r io.Reader) error {
	br := bufio.NewReader(r)
	if b, _ := br.Peek(2); bytes.Equal(b, []byte{0x1f, 0x8b}) {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return err
		}
		br = bufio.NewReader(zr)
	}
	// a list of entries, not an error page
	if b, err := br.Peek(1); err != nil {
		return errors.New("empty or broken file")
	} else if b[0] != 0x0a && b[0] != header[0] {
		return errors.New("not a geo file")
	}
	if b, _ := br.Peek(len(header)); string(b) != header {
		if _, err := io.WriteString(w, header); err != nil {
			return err
		}
	}
	n, err := io.Copy(w, io.LimitReader(br, maxSize+1))
	if err == nil && n > maxSize {
		err = errors.New("the file is over 256 MB")
	}
	return err
}

// Urls lists the addresses files were downloaded from.
func (s *Store) Urls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.ix.Files))
	for u := range s.ix.Files {
		out = append(out, u)
	}
	return out
}

// Empty tells that there is nothing to tidy.
func (s *Store) Empty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.ix.Files) == 0 && len(s.ix.Runs) == 0
}

// Tidy takes over what Xray has downloaded and deletes the files no config in
// use names any more.
func (s *Store) Tidy(use [][]Asset) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, urls := map[string]bool{}, map[string]bool{}
	for _, assets := range use {
		if len(assets) > 0 {
			keys[runKey(assets)] = true
		}
		for _, a := range assets {
			urls[a.URL] = true
		}
	}
	dirty := false
	s.share()
	for key := range s.ix.Runs {
		dir := s.path("run", key)
		if !keys[key] && !isYoung(dir) {
			if os.RemoveAll(dir) == nil {
				delete(s.ix.Runs, key)
				dirty = true
			}
			continue
		}
		s.collect(key)
		s.fill(key) // links to what has changed
		sweep(dir)
	}
	for u, e := range s.ix.Files {
		if !urls[u] && time.Since(time.Unix(e.Time, 0)) > young {
			delete(s.ix.Files, u)
			dirty = true
		}
	}
	if dirty {
		s.save()
	}
	used := map[string]bool{}
	for _, e := range s.ix.Files {
		used[e.Sum+".dat"] = true
	}
	list, _ := os.ReadDir(s.path("files"))
	for _, f := range list {
		if !used[f.Name()] && !strings.HasPrefix(f.Name(), ".") {
			_ = os.Remove(s.path("files", f.Name()))
		}
	}
	sweep(s.path("files"))
}

// sweep deletes what a download cut short has left.
func sweep(dir string) {
	list, _ := os.ReadDir(dir)
	for _, f := range list {
		if fi, err := f.Info(); err == nil && strings.HasPrefix(f.Name(), ".") && time.Since(fi.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
}

func isYoung(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && time.Since(fi.ModTime()) < young
}

func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular() && fi.Size() > 0
}

// place makes dst the same file as src: a hard link, or a copy with the same
// time where the disk has no links.
func place(src, dst string) error {
	from, err := os.Stat(src)
	if err != nil {
		return err
	}
	if to, err := os.Stat(dst); err == nil &&
		(os.SameFile(from, to) || from.Size() == to.Size() && from.ModTime().Unix() == to.ModTime().Unix()) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(dst), "."+filepath.Base(dst)+".new")
	_ = os.Remove(tmp)
	defer os.Remove(tmp)
	if os.Link(src, tmp) != nil {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		_, err = fsx.Save(tmp, 0o644, in, 1)
		in.Close()
		if err != nil {
			return err
		}
		if err := os.Chtimes(tmp, from.ModTime(), from.ModTime()); err != nil {
			return err
		}
	}
	return os.Rename(tmp, dst)
}

func hasHeader(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, len(header))
	_, err = io.ReadFull(f, b)
	return err == nil && string(b) == header
}

// fileSum is the hash of a file without the header.
func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	if b, _ := br.Peek(len(header)); string(b) == header {
		_, _ = br.Discard(len(header))
	}
	h := sha256.New()
	if _, err := io.Copy(h, br); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
