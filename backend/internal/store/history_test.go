package store

import "testing"

func TestAddDelayKeepsLastResults(t *testing.T) {
	var s Server
	for i := 1; i <= HistoryLen+3; i++ {
		s.AddDelay(i, int64(i))
	}
	if len(s.History) != HistoryLen {
		t.Fatalf("history has %d results, want %d", len(s.History), HistoryLen)
	}
	if s.History[0] != 4 || s.History[HistoryLen-1] != HistoryLen+3 || s.Delay != HistoryLen+3 {
		t.Fatalf("history = %v, delay = %d", s.History, s.Delay)
	}
}
