package xray

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Paths and environment shared by the main instance and test instances.
// Copies of an Env share the binary, so switching the Xray version (SetBin)
// reaches every user of it.
type Env struct {
	bin      *atomic.Pointer[string]
	AssetDir string // geoip.dat / geosite.dat
	// Assets, if set, is the directory with the geo files of one config.
	Assets func(cfg []byte) string
}

func NewEnv(bin, assetDir string) Env {
	e := Env{AssetDir: assetDir}
	return e.WithBin(bin)
}

// WithBin is a copy of the Env with its own binary, not shared with e.
func (e Env) WithBin(bin string) Env {
	e.bin = new(atomic.Pointer[string])
	e.bin.Store(&bin)
	return e
}

// Bin is the xray binary.
func (e Env) Bin() string {
	if e.bin == nil {
		return ""
	}
	return *e.bin.Load()
}

// SetBin switches the binary for this Env and every copy of it.
func (e Env) SetBin(bin string) { e.bin.Store(&bin) }

func (e Env) cmd(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, e.Bin(), args...)
	ownGroup(c)
	c.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+e.AssetDir)
	return c
}

func (e Env) Version() string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := e.cmd(ctx, "version").Output()
	if err != nil {
		return "unknown"
	}
	line, _, _ := strings.Cut(string(out), "\n")
	f := strings.Fields(line)
	if len(f) >= 2 {
		return f[1]
	}
	return line
}

// cmdConfig runs Xray with its config on stdin. Nothing is written to disk:
// in a RouterOS container the root filesystem, /run included, is on the
// router's USB flash, and a config file per delay test wears it for nothing.
func (e Env) cmdConfig(ctx context.Context, cfg []byte, args ...string) *exec.Cmd {
	c := e.cmd(ctx, append(args, "-format", "json", "-c", "stdin:")...)
	if e.Assets != nil {
		c.Env = append(c.Env, "XRAY_LOCATION_ASSET="+e.Assets(cfg)) // the last one counts
	}
	c.Stdin = bytes.NewReader(cfg)
	return c
}

// Check runs xray -test on a config and returns its complaint, if any.
func (e Env) Check(cfg []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := e.cmdConfig(ctx, cfg, "run", "-test").CombinedOutput()
	if err != nil {
		return errors.New(explain(lastLines(string(out), 6)))
	}
	return nil
}

var (
	noList = regexp.MustCompile(`illegal (?:domain|ip) rule: (\S+) > .*failed to check code \S+ from (\S+)`)
	noFile = regexp.MustCompile(`illegal (?:domain|ip) rule: (\S+) > .*failed to open (\S+)`)
)

// explain says in plain words what is wrong with a rule's geo file: the most
// likely trouble with a provider's config, and the hardest one to read.
func explain(msg string) string {
	const hint = ". Whoever made the config has to name a file that has it in its \"geodata\" section; " +
		"for rules of your own choose other geo files in Settings"
	if m := noList.FindStringSubmatch(msg); m != nil {
		return "a rule needs the list " + m[1] + ", and the geo file " + m[2] + " has no such list" + hint
	}
	if m := noFile.FindStringSubmatch(msg); m != nil {
		return "a rule needs the list " + m[1] + ", and there is no geo file " + m[2] + hint
	}
	return msg
}

// Manager runs the main Xray instance and restarts it if it dies.
type Manager struct {
	env  Env
	Logs *LogBuffer

	// OnStarted runs after every (re)start, once the TUN exists.
	OnStarted func() error

	mu        sync.Mutex
	cmd       *exec.Cmd
	done      chan struct{}
	want      bool
	startedAt time.Time
	lastErr   string
	cfg       []byte // kept in memory, given to Xray on stdin at every (re)start
	gen       int
	fails     int // restarts in a row that did not last, for the backoff
}

func NewManager(env Env, logs *LogBuffer) *Manager {
	return &Manager{env: env, Logs: logs}
}

// Config is what Xray was last started with, nil if it is not wanted.
func (m *Manager) Config() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.want {
		return nil
	}
	return m.cfg
}

// SetAssets is for the time before the first start; see Env.Assets.
func (m *Manager) SetAssets(dir func(cfg []byte) string) { m.env.Assets = dir }

type Status struct {
	Running   bool   `json:"running"`
	StartedAt int64  `json:"startedAt,omitempty"`
	LastError string `json:"lastError,omitempty"`
	Pid       int    `json:"-"`
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Status{Running: m.cmd != nil, LastError: m.lastErr}
	if s.Running {
		s.StartedAt = m.startedAt.Unix()
		if m.cmd.Process != nil {
			s.Pid = m.cmd.Process.Pid
		}
	}
	return s
}

// Apply makes Xray run with cfg. If it already does, nothing happens: a
// restart cuts every connection of the LAN. On a bad config the running
// instance keeps going and the error is returned.
func (m *Manager) Apply(cfg []byte) error {
	if m.keep(cfg) {
		return nil
	}
	return m.Reload(cfg)
}

// keep tells whether Xray runs with cfg already.
func (m *Manager) keep(cfg []byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.want || m.cmd == nil || !bytes.Equal(m.cfg, cfg) {
		return false
	}
	if strings.HasPrefix(m.lastErr, rejected) { // of a config that is not wanted any more
		m.lastErr = ""
	}
	return true
}

const rejected = "config rejected: "

// Reload is Apply that restarts Xray even with the same config: for new geo
// files or another binary.
func (m *Manager) Reload(cfg []byte) error {
	if err := m.env.Check(cfg); err != nil {
		m.setErr(rejected + err.Error())
		return fmt.Errorf("Xray rejected the config: %w", err)
	}
	return m.Start(cfg)
}

// Start (re)starts Xray with a config that Check has passed.
func (m *Manager) Start(cfg []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	m.cfg = cfg
	m.want = true
	m.gen++
	m.fails = 0
	err := m.startLocked(m.gen)
	if err != nil {
		m.retryLocked(m.gen)
	}
	return err
}

// stableAfter: an Xray that ran this long did start; its next crash is news.
const stableAfter = time.Minute

// retryDelay grows from 3 to 30 s: a crash loop on a router should not eat
// its CPU, but the LAN has no internet until Xray is back.
// On a PC the first retry is at once: until then its traffic goes past the VPN.
func retryDelay(fails int) time.Duration {
	if Desktop != nil {
		if fails == 0 {
			return 100 * time.Millisecond
		}
		fails--
	}
	return min(30*time.Second, 3*time.Second<<min(fails, 5))
}

// retryLocked starts Xray again after a pause, for as long as it is wanted.
func (m *Manager) retryLocked(gen int) {
	d := retryDelay(m.fails)
	m.fails++
	m.Logs.Add(fmt.Sprintf("[w-vpn] %s; restarting in %s", m.lastErr, d))
	time.AfterFunc(d, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.want || m.gen != gen || m.cmd != nil {
			return
		}
		if m.startLocked(gen) != nil {
			m.retryLocked(gen)
		}
	})
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.want = false
	m.gen++
	m.stopLocked()
}

// ClearNetErr drops a network setup error once the TUN is attached after all.
func (m *Manager) ClearNetErr() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.HasPrefix(m.lastErr, "network setup") {
		m.lastErr = ""
	}
}

func (m *Manager) setErr(s string) {
	m.mu.Lock()
	m.lastErr = s
	m.mu.Unlock()
	m.Logs.Add("[w-vpn] " + s)
}

func (m *Manager) startLocked(gen int) error {
	cmd := m.env.cmdConfig(context.Background(), m.cfg, "run")
	if Desktop != nil && bytes.Contains(m.cfg, []byte(`"`+DesktopTunName+`"`)) {
		// Xray raises the TUN a moment before it stops asking Windows for its
		// server's address. Asked in between, Windows sends the question into
		// the TUN, which waits for that very address: no names for 12 s.
		cmd.Env = append(cmd.Env, "GODEBUG=netdns=go")
	}
	out := &lineWriter{add: m.Logs.Add}
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 2 * time.Second // do not wait forever for the output to close
	if err := cmd.Start(); err != nil {
		m.lastErr = "Xray did not start: " + err.Error()
		return err
	}
	m.cmd = cmd
	m.done = make(chan struct{})
	m.startedAt = time.Now()
	m.lastErr = ""
	done := m.done
	go func() {
		err := cmd.Wait()
		out.flush()
		close(done)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd != cmd {
			return // stopped on purpose
		}
		m.cmd = nil
		msg := "Xray exited"
		if err != nil {
			msg += ": " + err.Error()
		}
		m.lastErr = msg
		if !m.want || m.gen != gen {
			return
		}
		if time.Since(m.startedAt) >= stableAfter {
			m.fails = 0
		}
		m.retryLocked(gen)
	}()
	if m.OnStarted != nil {
		hook := m.OnStarted
		go func() {
			err := hook()
			m.mu.Lock()
			stale := m.cmd != cmd // stopped or restarted meanwhile: not our news
			m.mu.Unlock()
			if stale {
				return
			}
			if err != nil {
				m.setErr("network setup: " + err.Error())
			} else {
				m.ClearNetErr()
			}
		}()
	}
	return nil
}

func (m *Manager) stopLocked() {
	if m.cmd == nil {
		return
	}
	cmd, done := m.cmd, m.done
	m.cmd = nil
	if interrupt(cmd.Process) != nil {
		_ = cmd.Process.Kill()
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		m.Logs.Add("[w-vpn] Xray did not stop in 5 s and was ended by force")
		_ = cmd.Process.Kill()
		<-done
	}
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	var keep []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "Xray ") || strings.HasPrefix(l, "A unified platform") ||
			strings.Contains(l, " [Info] ") {
			continue
		}
		keep = append(keep, l)
	}
	if len(keep) > n {
		keep = keep[len(keep)-n:]
	}
	return string(bytes.TrimSpace([]byte(strings.Join(keep, "\n"))))
}

// BalancerSelects asks the running Xray (through its API, see APIAddr) which
// outbounds the given balancers pick now; an override set by hand counts as
// a pick too.
func (e Env) BalancerSelects(ctx context.Context, tags []string) ([]string, error) {
	out, err := e.cmd(ctx, append([]string{"api", "bi", "-s", APIAddr, "-t", "2"}, tags...)...).CombinedOutput()
	if err != nil {
		return nil, errors.New(lastLines(string(out), 2))
	}
	return parseBalancerInfo(string(out)), nil
}

// parseBalancerInfo reads `xray api bi` output:
//
//   - Selecting Override:
//     1   proxy-3
//   - Selects:
//     1   proxy-7
func parseBalancerInfo(out string) []string {
	var picks []string
	in := false
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "- ") {
			in = strings.HasPrefix(t, "- Selects") || strings.HasPrefix(t, "- Selecting Override")
			continue
		}
		n, tag, _ := strings.Cut(t, " ")
		tag = strings.TrimSpace(tag) // may have spaces inside
		if in && tag != "" && !slices.Contains(picks, tag) {
			if _, err := strconv.Atoi(n); err == nil {
				picks = append(picks, tag)
			}
		}
	}
	return picks
}
