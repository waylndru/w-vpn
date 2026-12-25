package api

import (
	"context"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// autoTestLoop tests every server's delay in the background when the setting
// is on: one at a time, so at most one extra Xray runs, starting a round every
// AutoTestMinutes (or right after the previous round, if that took longer).
// Results stay in memory (see store.UpdateQuiet), nothing is written to disk.
// Failures are not logged: a dead server would fill the log.
func (s *Server) autoTestLoop(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var started time.Time // the last round
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		st := s.store.Get()
		// counted anew each time: the interval may have been changed
		every := time.Duration(max(1, st.Settings.AutoTestMinutes)) * time.Minute
		if !st.Settings.AutoTest || time.Since(started) < every {
			continue
		}
		started = time.Now()

		s.testMu.Lock()
		var ids []string
		for _, srv := range st.Servers {
			if !s.testing[srv.ID] { // a test the user started is already on it
				ids = append(ids, srv.ID)
			}
		}
		s.testMu.Unlock()
		xray.TestMany(ctx, s.env, &st, ids, 1, s.slots, func(id string, d int, err error) {
			if ctx.Err() != nil {
				return
			}
			s.store.UpdateQuiet(func(cur *store.State) {
				if srv, _ := cur.Server(id); srv != nil {
					srv.AddDelay(d, time.Now().Unix())
				}
			})
		})
	}
}
