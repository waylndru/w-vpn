package api

import (
	"encoding/json"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

// mergeServers puts the servers a subscription sent (next) in place of the
// ones it had, among all servers. A server that is recognised keeps its id,
// delay history and the name the user gave it, so the selection survives an
// update. It is recognised by its name in the subscription (a name used twice
// is told apart by order), or, if the panel renamed it, by its content.
// It returns all servers and the subscription's own.
func mergeServers(all []store.Server, subID string, next []store.Server) (merged, fresh []store.Server) {
	var old []store.Server
	at := -1 // where the subscription's servers go
	kept := make([]store.Server, 0, len(all))
	for _, srv := range all {
		if srv.SubID != subID {
			kept = append(kept, srv)
			continue
		}
		if at < 0 {
			at = len(kept)
		}
		old = append(old, srv)
	}
	if at < 0 {
		at = len(kept)
	}

	taken := make([]bool, len(old))
	match := make([]int, len(next))
	find := func(same func(prev *store.Server) bool) int {
		for i := range old {
			if !taken[i] && same(&old[i]) {
				taken[i] = true
				return i
			}
		}
		return -1
	}
	for i := range next {
		match[i] = find(func(p *store.Server) bool { return p.NameInSub() == next[i].Name })
	}
	var keys []string // of old servers, made only if some name is new
	for i := range next {
		if match[i] >= 0 {
			continue
		}
		if keys == nil {
			keys = make([]string, len(old))
			for j := range old {
				if !taken[j] {
					keys[j] = contentKey(&old[j])
				}
			}
		}
		key := contentKey(&next[i])
		for j := range old {
			if !taken[j] && keys[j] == key {
				taken[j], match[i] = true, j
				break
			}
		}
	}

	fresh = make([]store.Server, 0, len(next))
	for i, srv := range next {
		srv.SubID = subID
		if match[i] >= 0 {
			prev := &old[match[i]]
			srv.ID, srv.Delay, srv.TestedAt, srv.History = prev.ID, prev.Delay, prev.TestedAt, prev.History
			if prev.SubName != "" {
				srv.Rename(prev.Name)
			}
		}
		fresh = append(fresh, srv)
	}
	merged = make([]store.Server, 0, len(kept)+len(fresh))
	merged = append(merged, kept[:at]...)
	merged = append(merged, fresh...)
	return append(merged, kept[at:]...), fresh
}

// contentKey is what a server is, whatever it is called: its config in a
// canonical form, without the name.
func contentKey(srv *store.Server) string {
	raw := srv.Config
	if srv.Kind == store.KindLink {
		raw = srv.Outbound
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return srv.ID // like nothing else
	}
	delete(m, "remarks")
	b, _ := json.Marshal(m) // map keys come out sorted
	return srv.Kind + string(b)
}
