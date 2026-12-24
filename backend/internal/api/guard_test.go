package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// guardedServer has a kill switch that fails while broken is set.
func guardedServer(t *testing.T) (s *Server, broken *atomic.Bool, calls *atomic.Int32) {
	t.Helper()
	old := guardRetryFirst
	guardRetryFirst = 10 * time.Millisecond
	s, broken, calls = testServer(t), new(atomic.Bool), new(atomic.Int32)
	s.Guard = func(on bool) error {
		if on {
			calls.Add(1)
			if broken.Load() {
				return errors.New("no filters")
			}
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.guardLoop(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; guardRetryFirst = old })
	_ = s.store.Update(func(st *store.State) error {
		st.Settings.KillSwitch = true
		st.Servers = []store.Server{link("a", "vless")}
		st.SelectedID = "a"
		return nil
	})
	return s, broken, calls
}

func guardStatus(t *testing.T, s *Server) (guarded bool, xst xray.Status) {
	t.Helper()
	var v struct {
		Guarded bool
		Xray    xray.Status
	}
	if err := json.Unmarshal(call(s.handleStatus, "", "").Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v.Guarded, v.Xray
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func TestFailedKillSwitchIsReportedAndRetried(t *testing.T) {
	s, broken, calls := guardedServer(t)
	broken.Store(true)
	if w := call(s.handleConnect, "", `{"enabled":true}`); w.Code == 200 {
		t.Error("no error for the user")
	}
	eventually(t, "a second retry", func() bool { return calls.Load() >= 3 })
	if up, xst := guardStatus(t, s); up || xst.Running || !strings.Contains(xst.LastError, "no filters") {
		t.Errorf("failed: guarded %v, %+v", up, xst)
	}
	broken.Store(false)
	eventually(t, "Xray behind the kill switch", func() bool {
		up, xst := guardStatus(t, s)
		return up && xst.Running && xst.LastError == ""
	})
	if call(s.handleConnect, "", `{"enabled":false}`); s.guard.get() != (guardState{}) {
		t.Errorf("off: %+v", s.guard.get())
	}
}

func TestKillSwitchRetryEndsWhenTurnedOff(t *testing.T) {
	s, broken, calls := guardedServer(t)
	broken.Store(true)
	call(s.handleConnect, "", `{"enabled":true}`)
	if w := call(s.handleConnect, "", `{"enabled":false}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	n := calls.Load()
	time.Sleep(100 * time.Millisecond)
	if up, xst := guardStatus(t, s); up || xst.Running || xst.LastError != "" || calls.Load() != n {
		t.Errorf("guarded %v, %+v, %d more calls", up, xst, calls.Load()-n)
	}
}

func TestNothingStartsAfterStop(t *testing.T) {
	s, _, _ := guardedServer(t)
	call(s.handleConnect, "", `{"enabled":true}`)
	s.Stop()
	if err := s.apply(); !errors.Is(err, errStopping) || s.mgr.Status().Running {
		t.Errorf("%v, Xray %v", err, s.mgr.Status().Running)
	}
}

func TestRestoreWithoutSelectedServer(t *testing.T) {
	defer func() { xray.Desktop = nil }()
	for _, c := range []struct {
		pc       bool
		selected string
		want     bool
	}{{true, "gone", false}, {true, "a", true}, {false, "gone", true}} {
		xray.Desktop = nil
		s := testServer(t)
		_ = s.store.Update(func(st *store.State) error {
			st.Servers, st.SelectedID, st.Enabled = []store.Server{link("a", "vless")}, c.selected, true
			return nil
		})
		b := call(s.handleBackup, "", "").Body.String()
		if c.pc {
			xray.Desktop = &xray.DesktopHost{Uplink: func() (string, []string) { return "", nil }}
		}
		if w := call(s.handleRestore, "", b); w.Code != 200 {
			t.Fatal(w.Body)
		}
		if got := s.store.Get().Enabled; got != c.want {
			t.Errorf("%+v: enabled %v", c, got)
		}
	}
}
