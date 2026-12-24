package api

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// guardWatch knows how the last call of Server.Guard went. On a router there
// are no such calls, and it stays empty.
type guardWatch struct {
	state   *atomic.Pointer[guardState] // written under applyMu
	retry   chan struct{}
	stopped *atomic.Bool
}

type guardState struct {
	up  bool
	err string // why it is not up although it has to be
}

func newGuardWatch() guardWatch {
	g := guardWatch{state: new(atomic.Pointer[guardState]), retry: make(chan struct{}, 1), stopped: new(atomic.Bool)}
	g.state.Store(&guardState{})
	return g
}

func (g guardWatch) get() guardState { return *g.state.Load() }

func (g guardWatch) set(up bool) { g.state.Store(&guardState{up: up}) }

func (g guardWatch) failed(err error) {
	g.state.Store(&guardState{err: err.Error()})
	select {
	case g.retry <- struct{}{}:
	default:
	}
}

var guardRetryFirst = 2 * time.Second // a variable for the tests

// guardLoop tries again to bring up a kill switch that failed, and Xray after
// it, until that works or the kill switch is not wanted any more.
func (s *Server) guardLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.guard.retry:
		}
		last := ""
		for pause := guardRetryFirst; s.guard.get().err != ""; pause = min(2*pause, 30*time.Second) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
			if s.guard.get().err == "" {
				break // the user was faster
			}
			if err := s.apply(); err == nil {
				st := s.store.Get()
				if xray.Guarded(&st) {
					s.logs.Add("[w-vpn] the kill switch works now")
				}
			} else if err.Error() != last {
				last = err.Error()
				s.logs.Add("[w-vpn] " + last)
			}
		}
	}
}

var errStopping = errors.New("w-vpn is stopping")

// Stop stops Xray for good, on a PC: whatever still wants to apply something
// cannot start it again, past a kill switch that goes down next.
func (s *Server) Stop() {
	s.guard.stopped.Store(true)
	s.mgr.Stop()
	for range 50 { // one may be under way; Windows does not wait long for a service
		if s.applyMu.TryLock() {
			s.applyMu.Unlock()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.mgr.Stop()
}
