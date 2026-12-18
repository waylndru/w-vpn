package api

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

// balancerNode is one outbound a balancer chooses from, with the name of the
// server it is: Remnawave builds an AUTO config from copies of the other
// hosts' outbounds and tags them proxy, proxy-2…, which says nothing to a
// person. The name is that of the server in the same subscription whose
// outbound is the same in every field but the tag; empty when none is.
type balancerNode struct {
	Tag  string `json:"tag"`
	Name string `json:"name,omitempty"`
}

type balancerCache struct {
	mu    sync.Mutex
	rev   uint64
	id    string
	nodes []balancerNode
}

// get recomputes only after the state changed or another server was chosen:
// the status is polled every 2 s and the configs can be large.
func (c *balancerCache) get(rev uint64, st *store.State, srv *store.Server) []balancerNode {
	if srv == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id == srv.ID && c.rev == rev {
		return c.nodes
	}
	c.id, c.rev, c.nodes = srv.ID, rev, balancerNodes(st, srv)
	return c.nodes
}

func balancerNodes(st *store.State, srv *store.Server) []balancerNode {
	if srv.Kind != "json" || len(srv.Config) == 0 {
		return nil
	}
	var cfg struct {
		Outbounds   []json.RawMessage `json:"outbounds"`
		Observatory *struct {
			SubjectSelector []string `json:"subjectSelector"`
		} `json:"observatory"`
		Burst *struct {
			SubjectSelector []string `json:"subjectSelector"`
		} `json:"burstObservatory"`
	}
	if json.Unmarshal(srv.Config, &cfg) != nil {
		return nil
	}
	var selectors []string
	if cfg.Observatory != nil {
		selectors = append(selectors, cfg.Observatory.SubjectSelector...)
	}
	if cfg.Burst != nil {
		selectors = append(selectors, cfg.Burst.SubjectSelector...)
	}
	if len(selectors) == 0 {
		return nil
	}

	names := outboundIndex(st, srv)
	var out []balancerNode
	for _, raw := range cfg.Outbounds {
		tag, key := outboundKey(raw)
		if tag == "" || !hasAnyPrefix(tag, selectors) {
			continue
		}
		out = append(out, balancerNode{Tag: tag, Name: names[key]})
	}
	return out
}

// outboundIndex maps every proxy outbound of the subscription's other
// servers, tag left out, to that server's name. A key two servers share is
// ambiguous and is dropped rather than guessed.
func outboundIndex(st *store.State, self *store.Server) map[string]string {
	names := map[string]string{}
	seen := map[string]bool{}
	add := func(raw json.RawMessage, name string) {
		_, key := outboundKey(raw)
		if key == "" {
			return
		}
		if seen[key] && names[key] != name {
			names[key] = ""
			return
		}
		seen[key] = true
		names[key] = name
	}
	for i := range st.Servers {
		s := &st.Servers[i]
		if s.ID == self.ID || s.SubID != self.SubID {
			continue
		}
		if s.Kind == "json" && len(s.Config) > 0 {
			var c struct {
				Outbounds []json.RawMessage `json:"outbounds"`
			}
			if json.Unmarshal(s.Config, &c) == nil {
				for _, o := range c.Outbounds {
					add(o, s.Name)
				}
			}
		} else if len(s.Outbound) > 0 {
			add(s.Outbound, s.Name)
		}
	}
	for k, v := range names {
		if v == "" {
			delete(names, k)
		}
	}
	return names
}

// outboundKey is the outbound's tag and its canonical JSON without the tag;
// the key is empty for outbounds that are not a proxy (direct, block, dns).
func outboundKey(raw json.RawMessage) (tag, key string) {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return "", ""
	}
	tag, _ = m["tag"].(string)
	switch p, _ := m["protocol"].(string); p {
	case "", "freedom", "blackhole", "dns", "loopback":
		return tag, ""
	}
	delete(m, "tag")
	b, err := json.Marshal(m) // map keys come out sorted: canonical
	if err != nil {
		return tag, ""
	}
	return tag, string(b)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
