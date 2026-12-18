package api

import (
	"testing"
	"time"
)

func TestSpeedHistoryKeepsTheWindow(t *testing.T) {
	p := newStatsPoller()
	start := time.Unix(1_000_000, 0)
	for i := 0; i <= 200; i++ { // 400 s of samples every 2 s
		p.addSample(start.Add(time.Duration(i)*2*time.Second), int64(i), 1)
	}
	h := p.history()
	last := start.Add(400 * time.Second).UnixMilli()
	if h[len(h)-1].T != last || h[len(h)-1].Down != 200 {
		t.Fatalf("newest sample: %+v", h[len(h)-1])
	}
	if h[0].T < last-historyWindow.Milliseconds() {
		t.Fatalf("kept a sample older than the window: %+v", h[0])
	}
	if len(h) != 151 {
		t.Fatalf("want 151 samples in 5 min at 2 s, got %d", len(h))
	}
}
