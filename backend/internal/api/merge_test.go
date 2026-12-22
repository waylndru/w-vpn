package api

import (
	"encoding/json"
	"testing"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

func js(id, sub, name, addr string) store.Server {
	return store.Server{ID: id, SubID: sub, Name: name, Kind: store.KindJSON,
		Config: json.RawMessage(`{"remarks":"` + name + `","outbounds":[{"protocol":"vless","address":"` + addr + `"}]}`)}
}

func TestMergeServers(t *testing.T) {
	renamed := js("c", "s", "C", "3")
	renamed.Rename("Mine")
	all := []store.Server{js("m1", "", "Manual", "0"), js("a", "s", "A", "1"), js("b", "s", "B", "2"), renamed, js("m2", "", "Manual 2", "0")}
	next := []store.Server{js("n1", "", "C", "33"), js("n2", "", "B (90% left)", "2"), js("n3", "", "A", "1"), js("n4", "", "New", "4")}
	merged, fresh := mergeServers(all, "s", next)

	want := []struct{ id, name string }{{"m1", "Manual"}, {"c", "Mine"}, {"b", "B (90% left)"}, {"a", "A"}, {"n4", "New"}, {"m2", "Manual 2"}}
	if len(merged) != len(want) || len(fresh) != 4 {
		t.Fatalf("got %d servers, %d fresh", len(merged), len(fresh))
	}
	for i, w := range want {
		if merged[i].ID != w.id || merged[i].Name != w.name {
			t.Errorf("%d: got %s %q, want %s %q", i, merged[i].ID, merged[i].Name, w.id, w.name)
		}
	}
	if merged[1].SubName != "C" {
		t.Errorf("the original name is lost: %q", merged[1].SubName)
	}
}

func TestMergeSameNameTwice(t *testing.T) {
	all := []store.Server{js("a1", "s", "X", "1"), js("a2", "s", "X", "2")}
	merged, _ := mergeServers(all, "s", []store.Server{js("n1", "", "X", "1"), js("n2", "", "X", "2")})
	if merged[0].ID != "a1" || merged[1].ID != "a2" {
		t.Errorf("got %s, %s", merged[0].ID, merged[1].ID)
	}
}
