package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir, func(*State) {})
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"remarks":"A & B <x>"}`
	_ = st.Update(func(s *State) error {
		s.Servers = append(s.Servers, Server{ID: "1", Config: json.RawMessage(raw)})
		return nil
	})
	before, _ := os.Stat(filepath.Join(dir, "state.json"))
	again, err := Open(dir, func(*State) {})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(again.Get().Servers[0].Config); got != raw {
		t.Errorf("config came back as %s", got)
	}
	if after, _ := os.Stat(filepath.Join(dir, "state.json")); !os.SameFile(before, after) {
		t.Error("an unchanged state was written again on start")
	}
}

func TestSnapshotsAreIndependent(t *testing.T) {
	st, _ := Open(t.TempDir(), func(s *State) { s.Servers = []Server{{ID: "1"}} })
	add := func(ms int) { st.UpdateQuiet(func(s *State) { s.Servers[0].AddDelay(ms, 1) }) }
	add(1)
	old, rev := st.Get(), st.Rev()
	add(2)
	old.Servers[0].AddDelay(9, 1)
	old.Servers[0].Name = "x"
	now := st.Get().Servers[0]
	if now.Name != "" || len(now.History) != 2 || now.History[1] != 2 {
		t.Errorf("a snapshot reached the state: %+v", now)
	}
	if st.Rev() != rev {
		t.Error("a delay result counted as a change")
	}
}

func TestIntervalMigration(t *testing.T) {
	subs := []Subscription{{IntervalHours: 12}, {IntervalHours: 6}, {IntervalHours: 5}}
	MigrateSubs(1, subs)
	for i, want := range []struct{ first, later int }{{6, 8}, {6, 8}, {5, 5}} {
		subs[i].SetPanelHours(6)
		if got := subs[i].UpdateEvery(); got != want.first {
			t.Errorf("%d: %d h", i, got)
		}
		subs[i].SetPanelHours(8)
		if got := subs[i].UpdateEvery(); got != want.later {
			t.Errorf("%d: later %d h", i, got)
		}
	}
}
