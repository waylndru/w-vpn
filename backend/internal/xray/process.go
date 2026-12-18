package xray

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	RunDir   string // where configs are written
	AssetDir string // geoip.dat / geosite.dat
}

func NewEnv(bin, runDir, assetDir string) Env {
	e := Env{RunDir: runDir, AssetDir: assetDir}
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

// Check runs xray -test on a config and returns its complaint, if any.
// cmdConfig runs Xray with its config on stdin. Nothing is written to disk:
// in a RouterOS container the root filesystem, /run included, is on the
// router's USB flash, and a config file per delay test wears it for nothing.
func (e Env) cmdConfig(ctx context.Context, cfg []byte, args ...string) *exec.Cmd {
	c := e.cmd(ctx, append(args, "-format", "json", "-c", "stdin:")...)
	c.Stdin = bytes.NewReader(cfg)
	return c
}

func (e Env) Check(cfg []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	out, err := e.cmdConfig(ctx, cfg, "run", "-test").CombinedOutput()
	if err != nil {
		return errors.New(lastLines(string(out), 6))
	}
	return nil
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
}

func NewManager(env Env, logs *LogBuffer) *Manager {
	return &Manager{env: env, Logs: logs}
}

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

// Apply validates the config and (re)starts Xray with it. On a bad config the
// running instance keeps going and the error is returned.
func (m *Manager) Apply(cfg []byte) error {
	if err := m.env.Check(cfg); err != nil {
		m.setErr("config rejected: " + err.Error())
		return fmt.Errorf("Xray rejected the config: %w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	m.cfg = cfg
	m.want = true
	m.gen++
	return m.startLocked(m.gen)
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
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		m.lastErr = err.Error()
		return err
	}
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			m.Logs.Add(sc.Text())
		}
	}()
	m.cmd = cmd
	m.done = make(chan struct{})
	m.startedAt = time.Now()
	m.lastErr = ""
	done := m.done
	go func() {
		err := cmd.Wait()
		pw.Close()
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
		m.Logs.Add("[w-vpn] " + msg + "; restarting in 3s")
		if m.want && m.gen == gen {
			time.AfterFunc(3*time.Second, func() {
				m.mu.Lock()
				defer m.mu.Unlock()
				if m.want && m.gen == gen && m.cmd == nil {
					_ = m.startLocked(gen)
				}
			})
		}
	}()
	if m.OnStarted != nil {
		hook := m.OnStarted
		go func() {
			if err := hook(); err != nil {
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
	_ = cmd.Process.Signal(os.Interrupt)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

// LogBuffer keeps the last lines of Xray and app output for the UI.
type LogBuffer struct {
	mu    sync.Mutex
	lines []LogLine
	next  int64
	max   int
}

type LogLine struct {
	N    int64  `json:"n"`
	T    int64  `json:"t"`
	Text string `json:"text"`
}

func NewLogBuffer(max int) *LogBuffer { return &LogBuffer{max: max} }

func (b *LogBuffer) Add(text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	// also to stdout, for the container log (RouterOS: logging=yes)
	fmt.Fprintln(os.Stdout, text)
	b.next++
	b.lines = append(b.lines, LogLine{N: b.next, T: time.Now().UnixMilli(), Text: text})
	if len(b.lines) > b.max {
		b.lines = append([]LogLine(nil), b.lines[len(b.lines)-b.max:]...)
	}
}

func (b *LogBuffer) Since(n int64) []LogLine {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []LogLine{}
	for _, l := range b.lines {
		if l.N > n {
			out = append(out, l)
		}
	}
	return out
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	var keep []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "Xray ") || strings.HasPrefix(l, "A unified platform") {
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
		f := strings.Fields(t)
		if in && len(f) == 2 && !slices.Contains(picks, f[1]) {
			if _, err := strconv.Atoi(f[0]); err == nil {
				picks = append(picks, f[1])
			}
		}
	}
	return picks
}
