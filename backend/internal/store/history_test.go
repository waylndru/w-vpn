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

func TestUpdateQuietStaysInMemory(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, func(st *State) {})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Update(func(st *State) error {
		st.Servers = append(st.Servers, Server{ID: "a"})
		return nil
	})
	s.UpdateQuiet(func(st *State) { st.Servers[0].AddDelay(42, 1) })
	if s.Get().Servers[0].Delay != 42 {
		t.Fatal("a quiet change is not seen in memory")
	}
	if again, _ := Open(dir, func(*State) {}); again.Get().Servers[0].Delay != 0 {
		t.Fatal("a quiet change reached the disk")
	}
}
