// Package store keeps the whole application state in one JSON file under the
// data directory. Every change goes through Update, which writes the file
// atomically, so a power cut on the router never leaves a half-written state.
//
// The state is copy-on-write: Get hands out a cheap snapshot without a lock or
// a deep copy. The snapshot has its own Servers and Subscriptions slices, but
// raw JSON and History are shared: replace them, never change them in place.
package store

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/waylndru/w-vpn-mikrotik/internal/fsx"
)

const (
	KindLink = "link" // a share link turned into one outbound
	KindJSON = "json" // a complete Xray config (Remnawave Xray JSON or pasted)
)

type Server struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	SubName   string          `json:"subName,omitempty"` // name in the subscription, if the user gave another
	SubID     string          `json:"subId,omitempty"`
	Kind      string          `json:"kind"`
	Link      string          `json:"link,omitempty"`
	Outbound  json.RawMessage `json:"outbound,omitempty"`
	Config    json.RawMessage `json:"config,omitempty"`
	Protocol  string          `json:"protocol"`
	Transport string          `json:"transport,omitempty"`
	Security  string          `json:"security,omitempty"`
	Address   string          `json:"address,omitempty"`
	Port      int             `json:"port,omitempty"`
	Delay     int             `json:"delay"` // ms; 0 = not tested, -1 = failed
	TestedAt  int64           `json:"testedAt,omitempty"`
	// History holds the last delay results, oldest first, in the same units as Delay.
	History []int `json:"history,omitempty"`
}

// NameInSub is what the subscription calls the server.
func (s *Server) NameInSub() string {
	if s.SubName != "" {
		return s.SubName
	}
	return s.Name
}

// Rename gives the server a name of the user's. A subscription's server
// remembers the original, by which updates find it; an empty name restores it.
func (s *Server) Rename(name string) {
	if s.SubID == "" {
		s.Name = name
		return
	}
	orig := s.NameInSub()
	if name == "" {
		name = orig
	}
	s.Name, s.SubName = name, orig
	if name == orig {
		s.SubName = ""
	}
}

// HistoryLen is how many delay results a server keeps.
const HistoryLen = 16

// AddDelay records a test result as the current delay and in the history.
func (s *Server) AddDelay(ms int, at int64) {
	s.Delay = ms
	s.TestedAt = at
	keep := s.History[max(0, len(s.History)-HistoryLen+1):]
	s.History = append(slices.Clone(keep), ms) // snapshots share the old one
}

type Subscription struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	UserAgent     string `json:"userAgent,omitempty"` // overrides Settings.UserAgent
	AutoUpdate    bool   `json:"autoUpdate"`
	IntervalHours int    `json:"intervalHours"`        // set by the user; 0 = as the subscription says
	PanelHours    int    `json:"panelHours,omitempty"` // what the subscription said last, 0 = nothing
	// IntervalUnsure marks an interval kept by a version that did not record
	// who set it; the next update settles it (see SetPanelHours).
	IntervalUnsure bool   `json:"intervalUnsure,omitempty"`
	LastUpdate     int64  `json:"lastUpdate,omitempty"`
	LastError      string `json:"lastError,omitempty"`
	Upload         int64  `json:"upload,omitempty"`
	Download       int64  `json:"download,omitempty"`
	Total          int64  `json:"total,omitempty"`
	Expire         int64  `json:"expire,omitempty"`
	Title          string `json:"title,omitempty"`
	SupportURL     string `json:"supportUrl,omitempty"`
	WebPageURL     string `json:"webPageUrl,omitempty"`
	Announce       string `json:"announce,omitempty"`
}

// DefaultIntervalHours is for subscriptions that suggest no interval.
const DefaultIntervalHours = 12

// UpdateEvery is the interval in effect, in hours.
func (sb *Subscription) UpdateEvery() int {
	switch {
	case sb.IntervalHours > 0:
		return sb.IntervalHours
	case sb.PanelHours > 0:
		return sb.PanelHours
	}
	return DefaultIntervalHours
}

// SetPanelHours records the interval the subscription suggests.
func (sb *Subscription) SetPanelHours(h int) {
	sb.PanelHours = max(0, h)
	if sb.IntervalUnsure && sb.IntervalHours == sb.PanelHours {
		sb.IntervalHours = 0
	}
	sb.IntervalUnsure = false
}

// Version of the state's format.
//
//	2: IntervalHours is only what the user set
const Version = 2

// MigrateSubs brings subscriptions saved by an older version up to date.
func MigrateSubs(from int, subs []Subscription) {
	if from >= 2 {
		return
	}
	for i := range subs {
		sb := &subs[i]
		if sb.IntervalHours <= 0 || sb.IntervalHours == DefaultIntervalHours {
			sb.IntervalHours = 0
		} else {
			sb.IntervalUnsure = true
		}
	}
}

type Settings struct {
	// Subscription request identity (Remnawave picks the response format by
	// User-Agent and enforces its device limit by HWID).
	UserAgent   string `json:"userAgent"`
	SendHWID    bool   `json:"sendHwid"`
	HWID        string `json:"hwid"`
	DeviceOS    string `json:"deviceOs"`
	OSVersion   string `json:"osVersion"`
	DeviceModel string `json:"deviceModel"`

	// Inbounds offered to the LAN besides the TUN.
	DNSEnabled   bool `json:"dnsEnabled"`
	DNSPort      int  `json:"dnsPort"`
	ProxyEnabled bool `json:"proxyEnabled"` // mixed socks/http inbound
	ProxyPort    int  `json:"proxyPort"`

	// Mode of the desktop app: "tun", "proxy" (system proxy) or "both".
	// Empty on a router.
	Mode string `json:"mode,omitempty"`
	// KillSwitch, desktop only: while the VPN is on but down, programs get no
	// internet instead of the direct one.
	KillSwitch bool `json:"killSwitch,omitempty"`

	MTU       int    `json:"mtu"`
	LogLevel  string `json:"logLevel"`
	AccessLog bool   `json:"accessLog"`

	// Used for share-link servers only; Xray JSON servers bring their own.
	LinkRouting json.RawMessage `json:"linkRouting"`
	LinkDNS     json.RawMessage `json:"linkDns"`

	TestURL     string `json:"testUrl"`
	TestTimeout int    `json:"testTimeout"` // seconds

	// Background delay tests: every server, one at a time, every
	// AutoTestMinutes. Each test runs a short-lived Xray, so it costs CPU.
	AutoTest        bool `json:"autoTest"`
	AutoTestMinutes int  `json:"autoTestMinutes"`

	GeoIPURL   string `json:"geoipUrl"`
	GeoSiteURL string `json:"geositeUrl"`
}

type Auth struct {
	Username     string `json:"username"`
	PasswordHash string `json:"passwordHash"`
	Secret       string `json:"secret"`
	Default      bool   `json:"default"` // still the initial password
}

type State struct {
	Version       int            `json:"version"`
	Auth          Auth           `json:"auth"`
	Settings      Settings       `json:"settings"`
	Subscriptions []Subscription `json:"subscriptions"`
	Servers       []Server       `json:"servers"`
	SelectedID    string         `json:"selectedId"`
	Enabled       bool           `json:"enabled"` // user wants the tunnel on
}

type Store struct {
	mu   sync.Mutex // one writer at a time
	path string
	cur  atomic.Pointer[snapshot]
}

type snapshot struct {
	state State
	rev   uint64
}

// Rev changes with every Update, so callers can cache what they derive from
// the state. Delay results (UpdateQuiet) do not count.
func (s *Store) Rev() uint64 { return s.cur.Load().rev }

func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func Open(dir string, defaults func(*State)) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "state.json")}
	var st State
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &st); err != nil {
			return nil, err
		}
		MigrateSubs(st.Version, st.Subscriptions)
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, err
	}
	st.Version = Version
	st.Compact()
	defaults(&st)
	st = clone(st)
	s.cur.Store(&snapshot{state: st})
	// this writes nothing if the file already says the same
	return s, s.save(&st)
}

// Get returns a snapshot of the state.
func (s *Store) Get() State { return clone(s.cur.Load().state) }

// Update applies fn to the state and saves it. If fn returns an error nothing
// is changed. fn must not call the store.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.cur.Load()
	next := clone(cur.state)
	if err := fn(&next); err != nil {
		return err
	}
	next = clone(next)
	if err := s.save(&next); err != nil {
		return err
	}
	s.cur.Store(&snapshot{state: next, rev: cur.rev + 1})
	return nil
}

// UpdateQuiet changes the state in memory only, with no disk write: for
// delay test results, which are worth nothing after a restart. The state is
// rewritten whole, can be a megabyte with Xray JSON configs, and sits on the
// router's USB flash. (A later Update saves them along, at no extra cost.)
func (s *Store) UpdateQuiet(fn func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.cur.Load()
	next := clone(cur.state)
	fn(&next)
	s.cur.Store(&snapshot{state: next, rev: cur.rev})
}

// save writes the state without indentation (it more than doubles the size of
// Xray configs) and without HTML escapes, which would make a stored config
// differ from the same one freshly downloaded.
func (s *Store) save(st *State) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(st); err != nil {
		return err
	}
	return fsx.SaveBytes(s.path, 0o600, buf.Bytes())
}

func clone(st State) State {
	st.Servers = append(make([]Server, 0, len(st.Servers)), st.Servers...)
	st.Subscriptions = append(make([]Subscription, 0, len(st.Subscriptions)), st.Subscriptions...)
	return st
}

// Compact drops the whitespace of embedded JSON (files of older versions and
// hand-edited backups are indented).
func (st *State) Compact() {
	for i := range st.Servers {
		sv := &st.Servers[i]
		sv.Config, sv.Outbound = compact(sv.Config), compact(sv.Outbound)
	}
	st.Settings.LinkRouting = compact(st.Settings.LinkRouting)
	st.Settings.LinkDNS = compact(st.Settings.LinkDNS)
}

func compact(raw json.RawMessage) json.RawMessage {
	var buf bytes.Buffer
	if len(raw) == 0 || json.Compact(&buf, raw) != nil {
		return raw
	}
	return buf.Bytes()
}

func (st *State) Server(id string) (*Server, int) {
	for i := range st.Servers {
		if st.Servers[i].ID == id {
			return &st.Servers[i], i
		}
	}
	return nil, -1
}

func (st *State) Subscription(id string) (*Subscription, int) {
	for i := range st.Subscriptions {
		if st.Subscriptions[i].ID == id {
			return &st.Subscriptions[i], i
		}
	}
	return nil, -1
}
