package xray

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/waylndru/w-vpn-mikrotik/internal/store"
)

const (
	TunName = "xray0"
	// DesktopTunName is the adapter as Windows shows it.
	DesktopTunName = "w-vpn"
	TunGateway     = "198.18.0.1/30"
	MetricsAddr    = "127.0.0.1:11111"
	// APIAddr is Xray's gRPC API, added only to configs with a balancer:
	// it tells which server each balancer picked (xray api bi).
	APIAddr = "127.0.0.1:11112"

	tagTun    = "tun"
	tagMixed  = "mixed"
	tagDNSIn  = "w-dns-in"
	tagDNSOut = "w-dns-out"
	tagProxy  = "proxy"
)

// Default routing and DNS for share-link servers. Xray JSON servers bring
// their own and never see these.
const DefaultLinkRouting = `{
  "domainStrategy": "IPIfNonMatch",
  "rules": [
    {"type": "field", "ip": ["geoip:private"], "outboundTag": "direct"},
    {"type": "field", "domain": ["geosite:private"], "outboundTag": "direct"}
  ]
}`

const DefaultLinkDNS = `{
  "servers": ["https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"],
  "queryStrategy": "UseIPv4"
}`

type obj = map[string]any

var defaultSniffing = obj{
	"enabled":      true,
	"destOverride": []string{"http", "tls", "quic"},
	"routeOnly":    true,
}

// Build makes the config Xray runs with: the server's outbounds and routing,
// with our own inbounds (TUN, optional DNS and mixed proxy) and metrics.
func Build(st *store.State, srv *store.Server) ([]byte, error) {
	return build(st, srv, inboundsFor(st))
}

// BuildTest makes the config for a latency test: the same routing, but a
// socks inbound on a local port carries the TUN's tag instead of the TUN.
func BuildTest(st *store.State, srv *store.Server, port int) ([]byte, error) {
	in := obj{"tag": tagTun, "protocol": "socks", "listen": "127.0.0.1", "port": port,
		"settings": obj{"udp": false}, "sniffing": defaultSniffing}
	cfg, err := build(st, srv, func(sniff any) []any {
		if sniff != nil {
			in["sniffing"] = sniff
		}
		return []any{in}
	})
	if err != nil {
		return nil, err
	}
	var m obj
	_ = json.Unmarshal(cfg, &m)
	delete(m, "metrics")
	delete(m, "api") // the main Xray holds the port
	m["log"] = obj{"loglevel": "none", "access": "none", "dnsLog": false}
	return json.Marshal(m)
}

func build(st *store.State, srv *store.Server, inbounds func(sniff any) []any) ([]byte, error) {
	var cfg obj
	dnsServer := st.Settings.DNSEnabled && Desktop == nil // for a LAN
	switch srv.Kind {
	case store.KindLink:
		var ob obj
		if err := json.Unmarshal(srv.Outbound, &ob); err != nil {
			return nil, fmt.Errorf("server outbound: %w", err)
		}
		if ob == nil { // JSON null
			return nil, errors.New("server outbound is empty")
		}
		ob["tag"] = tagProxy
		var routing, dns obj
		if err := json.Unmarshal(orDefault(st.Settings.LinkRouting, DefaultLinkRouting), &routing); err != nil {
			return nil, fmt.Errorf("routing settings: %w", err)
		}
		if err := json.Unmarshal(orDefault(st.Settings.LinkDNS, DefaultLinkDNS), &dns); err != nil {
			return nil, fmt.Errorf("DNS settings: %w", err)
		}
		cfg = obj{
			"dns":     dns,
			"routing": routing,
			"outbounds": []any{
				ob,
				obj{"tag": "direct", "protocol": "freedom"},
				obj{"tag": "block", "protocol": "blackhole"},
			},
		}
		cfg["inbounds"] = inbounds(nil)
	case store.KindJSON:
		if err := json.Unmarshal(srv.Config, &cfg); err != nil {
			return nil, fmt.Errorf("server config: %w", err)
		}
		if cfg == nil {
			return nil, errors.New("server config is empty")
		}
		sniff, err := adoptJSON(cfg, dnsServer)
		if err != nil {
			return nil, err
		}
		cfg["inbounds"] = inbounds(sniff)
	default:
		return nil, errors.New("unknown server kind")
	}

	if dnsServer {
		addDNSPath(cfg)
	}
	cfg["log"] = logSection(&st.Settings)
	cfg["metrics"] = obj{"tag": "w-metrics", "listen": MetricsAddr}
	cfg["stats"] = obj{}
	enableStatsPolicy(cfg)
	delete(cfg, "remnawave")
	delete(cfg, "remarks")
	delete(cfg, "api") // the template's own: its inbound is gone with the others
	if len(Balancers(cfg)) > 0 {
		cfg["api"] = obj{"tag": "w-api", "listen": APIAddr, "services": []string{"RoutingService"}}
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func tunMTU(st *store.State) int {
	if st.Settings.MTU <= 0 {
		return 1500
	}
	return st.Settings.MTU
}

func inboundsFor(st *store.State) func(sniff any) []any {
	return func(sniff any) []any {
		if sniff == nil {
			sniff = defaultSniffing
		}
		if Desktop != nil {
			return desktopInbounds(st, sniff)
		}
		in := []any{obj{
			"tag": tagTun, "protocol": "tun", "port": 0,
			"settings": obj{"name": TunName, "mtu": tunMTU(st), "gateway": []string{TunGateway}},
			"sniffing": sniff,
		}}
		if st.Settings.ProxyEnabled {
			in = append(in, obj{
				"tag": tagMixed, "protocol": "mixed", "listen": "0.0.0.0", "port": st.Settings.ProxyPort,
				"settings": obj{"udp": true}, "sniffing": sniff,
			})
		}
		if st.Settings.DNSEnabled {
			in = append(in, obj{
				"tag": tagDNSIn, "protocol": "tunnel", "listen": "0.0.0.0", "port": st.Settings.DNSPort,
				"settings": obj{"address": "1.1.1.1", "port": 53, "network": "tcp,udp"},
			})
		}
		return in
	}
}

// adoptJSON prepares a complete client config (Remnawave Xray JSON) to run
// behind our inbounds. Its own inbounds (and its API) go away; routing rules
// that named them are pointed at ours, by what the inbound was: local proxy
// inbounds become the TUN and mixed proxy, DNS forwarders become our DNS
// inbound. A rule left with no inbound is dropped, since it only served
// inbounds that no longer exist. Tags that were not the config's inbounds are
// kept as they are: "dns-internal" and the like name Xray's own DNS queries
// (dns.tag) and still match. It returns the sniffing of the first proxy
// inbound so the TUN behaves like the inbound the template was written for.
func adoptJSON(cfg obj, dnsEnabled bool) (any, error) {
	mapping := map[string][]string{}
	var sniff any
	if list, ok := cfg["inbounds"].([]any); ok {
		for _, x := range list {
			in, ok := x.(obj)
			if !ok {
				continue
			}
			tag, _ := in["tag"].(string)
			proto, _ := in["protocol"].(string)
			if tag != "" {
				mapping[tag] = nil // removed; replaced below if it has a successor
			}
			switch proto {
			case "socks", "http", "mixed", "tun":
				if tag != "" {
					mapping[tag] = []string{tagTun, tagMixed}
				}
				if s, ok := in["sniffing"].(obj); ok && sniff == nil {
					if en, _ := s["enabled"].(bool); en {
						sniff = s
					}
				}
			case "tunnel", "dokodemo-door":
				if tag != "" && dnsEnabled && isDNSForwarder(in) {
					mapping[tag] = []string{tagDNSIn}
				}
			}
		}
	}
	delete(cfg, "inbounds")
	if api, ok := cfg["api"].(obj); ok {
		if tag, _ := api["tag"].(string); tag != "" {
			mapping[tag] = nil
		}
	}

	routing, _ := cfg["routing"].(obj)
	if routing == nil {
		return sniff, nil
	}
	rules, _ := routing["rules"].([]any)
	kept := make([]any, 0, len(rules))
	for _, x := range rules {
		r, ok := x.(obj)
		if !ok {
			continue
		}
		tags := stringList(r["inboundTag"])
		if len(tags) == 0 { // an empty list is no condition
			kept = append(kept, r)
			continue
		}
		var next []string
		seen := map[string]bool{}
		add := func(t string) {
			if !seen[t] {
				seen[t] = true
				next = append(next, t)
			}
		}
		for _, t := range tags {
			succ, removed := mapping[t]
			if !removed {
				add(t)
				continue
			}
			for _, m := range succ {
				add(m)
			}
		}
		if len(next) == 0 {
			continue
		}
		if !slices.Equal(next, tags) {
			r["inboundTag"] = next
		}
		kept = append(kept, r)
	}
	routing["rules"] = kept
	return sniff, nil
}

func isDNSForwarder(in obj) bool {
	if p, ok := in["port"].(float64); ok && p == 53 {
		return true
	}
	if st, ok := in["settings"].(obj); ok {
		if p, ok := st["port"].(float64); ok && p == 53 {
			return true
		}
	}
	return false
}

// addDNSPath sends our DNS inbound to a dns outbound, ahead of every other
// rule, so queries are answered by the config's own "dns" section.
func addDNSPath(cfg obj) {
	outs, _ := cfg["outbounds"].([]any)
	cfg["outbounds"] = append(outs, obj{"tag": tagDNSOut, "protocol": "dns"})
	routing, _ := cfg["routing"].(obj)
	if routing == nil {
		routing = obj{}
		cfg["routing"] = routing
	}
	rules, _ := routing["rules"].([]any)
	rule := obj{"type": "field", "inboundTag": []string{tagDNSIn}, "outboundTag": tagDNSOut}
	routing["rules"] = append([]any{rule}, rules...)
}

func enableStatsPolicy(cfg obj) {
	policy, _ := cfg["policy"].(obj)
	if policy == nil {
		policy = obj{}
		cfg["policy"] = policy
	}
	system, _ := policy["system"].(obj)
	if system == nil {
		system = obj{}
		policy["system"] = system
	}
	for _, k := range []string{"statsInboundUplink", "statsInboundDownlink", "statsOutboundUplink", "statsOutboundDownlink"} {
		system[k] = true
	}
}

func logSection(s *store.Settings) obj {
	level := s.LogLevel
	if level == "" {
		level = "warning"
	}
	access := "none"
	if s.AccessLog {
		access = ""
	}
	return obj{"loglevel": level, "access": access, "dnsLog": false}
}

// stringList reads a list as Xray does: a string is split at its commas.
func stringList(v any) []string {
	switch x := v.(type) {
	case string:
		return strings.Split(x, ",")
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func orDefault(raw json.RawMessage, def string) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return []byte(def)
	}
	return raw
}

// Balancers lists the tags of a config's balancers.
func Balancers(cfg map[string]any) []string {
	routing, _ := cfg["routing"].(obj)
	list, _ := routing["balancers"].([]any)
	var tags []string
	for _, x := range list {
		if b, ok := x.(obj); ok {
			if tag, _ := b["tag"].(string); tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}
