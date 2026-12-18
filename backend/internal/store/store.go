// Package store keeps the whole application state in one JSON file under the
// data directory. Every change goes through Update, which writes the file
// atomically, so a power cut on the router never leaves a half-written state.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const (
	KindLink = "link" // a share link turned into one outbound
	KindJSON = "json" // a complete Xray config (Remnawave Xray JSON or pasted)
)

type Server struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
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

// HistoryLen is how many delay results a server keeps.
const HistoryLen = 16

// AddDelay records a test result as the current delay and in the history.
func (s *Server) AddDelay(ms int, at int64) {
	s.Delay = ms
	s.TestedAt = at
	s.History = append(s.History, ms)
	if n := len(s.History); n > HistoryLen {
		s.History = append([]int(nil), s.History[n-HistoryLen:]...)
	}
}

type Subscription struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	UserAgent     string `json:"userAgent,omitempty"` // overrides Settings.UserAgent
	AutoUpdate    bool   `json:"autoUpdate"`
	IntervalHours int    `json:"intervalHours"`
	LastUpdate    int64  `json:"lastUpdate,omitempty"`
	LastError     string `json:"lastError,omitempty"`
	Upload        int64  `json:"upload,omitempty"`
	Download      int64  `json:"download,omitempty"`
	Total         int64  `json:"total,omitempty"`
	Expire        int64  `json:"expire,omitempty"`
	Title         string `json:"title,omitempty"`
	SupportURL    string `json:"supportUrl,omitempty"`
	WebPageURL    string `json:"webPageUrl,omitempty"`
	Announce      string `json:"announce,omitempty"`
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
	mu    sync.RWMutex
	path  string
	state State
	rev   uint64 // counts changes, so callers can cache what they derive
}

// Rev changes whenever the state does.
func (s *Store) Rev() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rev
}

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
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &s.state); err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return nil, err
	}
	defaults(&s.state)
	return s, s.save()
}

// Get returns a deep copy, so callers may keep or change it freely.
func (s *Store) Get() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.state)
}

// Update applies fn to the state and saves it. If fn returns an error nothing
// is changed.
func (s *Store) Update(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.state)
	if err := fn(&next); err != nil {
		return err
	}
	prev := s.state
	s.state = next
	if err := s.save(); err != nil {
		s.state = prev
		return err
	}
	s.rev++
	return nil
}

// UpdateQuiet changes the state in memory only, with no disk write: for
// delay test results, which are worth nothing after a restart. The state is
// rewritten whole, can be a megabyte with Xray JSON configs, and sits on the
// router's USB flash. (A later Update saves them along, at no extra cost.)
func (s *Store) UpdateQuiet(fn func(*State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.state)
	s.rev++
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func clone(st State) State {
	data, _ := json.Marshal(st)
	var out State
	_ = json.Unmarshal(data, &out)
	if out.Servers == nil {
		out.Servers = []Server{}
	}
	if out.Subscriptions == nil {
		out.Subscriptions = []Subscription{}
	}
	return out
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
