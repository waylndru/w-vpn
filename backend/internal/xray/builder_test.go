package xray

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waylndru/w-vpn-mikrotik/internal/links"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/sub"
)

// A client template in the shape Remnawave serves as Xray JSON: local socks
// and http inbounds, a DNS forwarder, rules bound to those inbounds and a
// balancer.
const rwTemplate = `{
  "remarks": "NL balancer",
  "dns": {"servers": ["1.1.1.1"], "tag": "dns-internal"},
  "api": {"tag": "api", "services": ["StatsService"]},
  "inbounds": [
    {"tag": "socks", "protocol": "socks", "listen": "127.0.0.1", "port": 10808,
     "sniffing": {"enabled": true, "destOverride": ["http", "tls"], "routeOnly": false}},
    {"tag": "http", "protocol": "http", "listen": "127.0.0.1", "port": 10809},
    {"tag": "dns-in", "protocol": "dokodemo-door", "port": 53, "settings": {"address": "1.1.1.1", "port": 53, "network": "udp"}}
  ],
  "outbounds": [
    {"tag": "nl-1", "protocol": "vless", "settings": {"address": "a.example.com", "port": 443, "id": "b831381d-6324-4d53-ad4f-8cda48b30811", "encryption": "none", "flow": "xtls-rprx-vision"},
     "streamSettings": {"network": "raw", "security": "reality", "realitySettings": {"serverName": "a.example.com", "publicKey": "Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw", "fingerprint": "chrome", "shortId": "6ba8"}}},
    {"tag": "nl-2", "protocol": "vless", "settings": {"address": "b.example.com", "port": 443, "id": "b831381d-6324-4d53-ad4f-8cda48b30811", "encryption": "none"},
     "streamSettings": {"network": "xhttp", "security": "tls", "tlsSettings": {"serverName": "b.example.com"}, "xhttpSettings": {"path": "/x"}}},
    {"tag": "direct", "protocol": "freedom"},
    {"tag": "block", "protocol": "blackhole"},
    {"tag": "dns-out", "protocol": "dns"}
  ],
  "observatory": {"subjectSelector": ["nl-"], "probeURL": "https://www.gstatic.com/generate_204", "probeInterval": "1m"},
  "routing": {
    "domainStrategy": "IPIfNonMatch",
    "balancers": [{"tag": "bal", "selector": ["nl-"], "strategy": {"type": "leastPing"}, "fallbackTag": "nl-1"}],
    "rules": [
      {"type": "field", "inboundTag": ["dns-in"], "outboundTag": "dns-out"},
      {"type": "field", "inboundTag": ["http"], "domain": ["domain:example.org"], "outboundTag": "direct"},
      {"type": "field", "inboundTag": ["api"], "outboundTag": "api"},
      {"type": "field", "inboundTag": ["dns-internal"], "outboundTag": "nl-1"},
      {"type": "field", "inboundTag": ["socks", "dns-internal"], "domain": ["domain:example.net"], "outboundTag": "direct"},
      {"type": "field", "ip": ["geoip:private"], "outboundTag": "direct"},
      {"type": "field", "inboundTag": ["socks", "http"], "network": "tcp,udp", "balancerTag": "bal"}
    ]
  },
  "remnawave": {"injectHosts": []}
}`

var errSkipPlaceholders = errors.New("template has placeholders")

func testState(dns, proxy bool) *store.State {
	return &store.State{Settings: store.Settings{
		DNSEnabled: dns, DNSPort: 53, ProxyEnabled: proxy, ProxyPort: 10808, MTU: 1500,
		LinkRouting: []byte(DefaultLinkRouting), LinkDNS: []byte(DefaultLinkDNS),
	}}
}

func mustServer(t *testing.T, raw string) *store.Server {
	t.Helper()
	s, err := sub.ServerFromConfig(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAdoptRemnawaveTemplate(t *testing.T) {
	srv := mustServer(t, rwTemplate)
	if srv.Name != "NL balancer" || srv.Protocol != "vless +1" || srv.Address != "a.example.com" {
		t.Errorf("server display fields: %+v", srv)
	}
	cfg, err := Build(testState(true, false), srv)
	if err != nil {
		t.Fatal(err)
	}
	var m obj
	_ = json.Unmarshal(cfg, &m)
	if _, ok := m["remnawave"]; ok {
		t.Error("remnawave directive must be removed")
	}
	ins := m["inbounds"].([]any)
	if len(ins) != 2 || ins[0].(obj)["protocol"] != "tun" || ins[1].(obj)["tag"] != tagDNSIn {
		t.Fatalf("inbounds: %v", ins)
	}
	if s := ins[0].(obj)["sniffing"].(obj); s["routeOnly"] != false {
		t.Errorf("TUN should take the template's sniffing, got %v", s)
	}
	rules := m["routing"].(obj)["rules"].([]any)
	var got []string
	for _, r := range rules {
		b, _ := json.Marshal(r)
		got = append(got, string(b))
	}
	all := strings.Join(got, "\n")
	// our DNS rule first, the template's dns-in rule mapped to our inbound,
	// the api rule dropped, the catch-all moved to the TUN.
	if !strings.Contains(got[0], tagDNSIn) || !strings.Contains(got[0], tagDNSOut) {
		t.Errorf("first rule should be ours: %s", got[0])
	}
	if strings.Contains(all, `"api"`) {
		t.Errorf("api rule should be dropped:\n%s", all)
	}
	if !strings.Contains(got[len(got)-1], `"inboundTag":["tun","mixed"]`) || !strings.Contains(got[len(got)-1], `"balancerTag":"bal"`) {
		t.Errorf("catch-all rule: %s", got[len(got)-1])
	}
	// Xray's own DNS queries keep their rules; a tag of a removed inbound
	// next to one is replaced by ours.
	if !strings.Contains(all, `{"inboundTag":["dns-internal"],"outboundTag":"nl-1","type":"field"}`) {
		t.Errorf("dns-internal rule must be kept:\n%s", all)
	}
	if !strings.Contains(all, `"inboundTag":["tun","mixed","dns-internal"]`) {
		t.Errorf("mixed rule must keep dns-internal and map socks:\n%s", all)
	}
	if len(rules) != 7 {
		t.Errorf("want 7 rules, got %d:\n%s", len(rules), all)
	}
}

func TestDNSDisabledDropsForwarderRule(t *testing.T) {
	cfg, err := Build(testState(false, false), mustServer(t, rwTemplate))
	if err != nil {
		t.Fatal(err)
	}
	s := string(cfg)
	if strings.Contains(s, `"dns-in"`) || strings.Contains(s, tagDNSIn) || strings.Contains(s, tagDNSOut) {
		t.Errorf("no DNS inbound or rule expected when DNS is off")
	}
}

func TestNarrowForTestFindsBalancer(t *testing.T) {
	cfg, err := BuildTest(testState(false, false), mustServer(t, rwTemplate), 12345)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err = narrowForTest(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var m obj
	_ = json.Unmarshal(cfg, &m)
	rules := m["routing"].(obj)["rules"].([]any)
	if len(rules) != 1 || rules[0].(obj)["balancerTag"] != "bal" {
		t.Errorf("rules: %v", rules)
	}
	bal := m["routing"].(obj)["balancers"].([]any)[0].(obj)
	if bal["fallbackTag"] != "nl-1" {
		t.Errorf("test fallback should be the first balanced node: %v", bal)
	}

	// a reserve fallback (existing or not) is not what the test measures
	srv := mustServer(t, strings.Replace(rwTemplate, `"fallbackTag": "nl-1"`, `"fallbackTag": "direct"`, 1))
	cfg, _ = BuildTest(testState(false, false), srv, 12345)
	cfg, _ = narrowForTest(cfg)
	_ = json.Unmarshal(cfg, &m)
	if fb := m["routing"].(obj)["balancers"].([]any)[0].(obj)["fallbackTag"]; fb != "nl-1" {
		t.Errorf("test fallback should become nl-1, got %v", fb)
	}
}

const someOutbounds = `"outbounds": [
  {"tag": "a", "protocol": "socks", "settings": {"address": "a.example.com", "port": 1}},
  {"tag": "b", "protocol": "socks", "settings": {"address": "b.example.com", "port": 1}},
  {"tag": "direct", "protocol": "freedom"}, {"tag": "block", "protocol": "blackhole"}]`

func rulesOf(t *testing.T, cfg []byte, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var m obj
	_ = json.Unmarshal(cfg, &m)
	b, _ := json.Marshal(m["routing"].(obj)["rules"])
	return string(b)
}

func TestInboundTagForms(t *testing.T) {
	for tag, want := range map[string]string{
		`["socks", "http"]`: `["tun","mixed"]`,
		`"socks,http"`:      `["tun","mixed"]`,
		`"http"`:            `["tun","mixed"]`,
		`"dns-q,socks"`:     `["dns-q","tun","mixed"]`,
		`"dns-q,other"`:     `"dns-q,other"`, // nothing of ours in it: as written
		`[]`:                `[]`,
	} {
		cfg, err := Build(testState(false, false), mustServer(t, `{"inbounds": [{"tag": "socks", "protocol": "socks"}, {"tag": "http", "protocol": "http"}],
			`+someOutbounds+`, "routing": {"rules": [{"inboundTag": `+tag+`, "network": "tcp,udp", "outboundTag": "b"}]}}`))
		if got := rulesOf(t, cfg, err); got != `[{"inboundTag":`+want+`,"network":"tcp,udp","outboundTag":"b"}]` {
			t.Errorf("%s: %s", tag, got)
		}
	}
}

func TestNarrowForTestTarget(t *testing.T) {
	to := func(target string) string { return `[{"inboundTag":["tun"],` + target + `,"type":"field"}]` }
	for rules, want := range map[string]string{
		`{"network": "tcp", "outboundTag": "b"}, {"network": "udp", "outboundTag": "block"}`:          to(`"outboundTag":"b"`),
		`{"network": ["udp"], "outboundTag": "block"}, {"network": ["TCP"], "outboundTag": "b"}`:      to(`"outboundTag":"b"`),
		`{"network": "udp", "outboundTag": "block"}`:                                                  `[]`,
		`{"network": "tcp,udp", "outboundTag": "b"}, {"network": "tcp,udp", "outboundTag": "direct"}`: to(`"outboundTag":"b"`),
		`{"port": "0-65535", "balancerTag": "bal"}`:                                                   `[{"balancerTag":"bal","inboundTag":["tun"],"type":"field"}]`,
		`{"port": "1-65535", "outboundTag": "b"}`:                                                     to(`"outboundTag":"b"`),
		`{"port": "443", "outboundTag": "direct"}`:                                                    `[]`,
		`{"port": 443, "outboundTag": "direct"}`:                                                      `[]`,
		`{"inboundTag": [], "network": "tcp", "outboundTag": "b"}`:                                    to(`"outboundTag":"b"`),
		`{"inboundTag": ["other"], "network": "tcp", "outboundTag": "b"}`:                             `[]`,
	} {
		cfg, err := BuildTest(testState(true, true), mustServer(t, `{`+someOutbounds+`, "routing": {
			"balancers": [{"tag": "bal", "selector": ["b"]}], "rules": [`+rules+`]}}`), 12345)
		if err == nil {
			cfg, err = narrowForTest(cfg)
		}
		if got := rulesOf(t, cfg, err); got != want {
			t.Errorf("%s: %s", rules, got)
		}
	}
	// the first outbound has no tag to name in a rule: Xray takes it by itself
	cfg, err := BuildTest(testState(false, false), mustServer(t, `{"outbounds": [
		{"protocol": "socks", "settings": {"address": "a.example.com", "port": 1}}, {"tag": "direct", "protocol": "freedom"}]}`), 12345)
	if err == nil {
		cfg, err = narrowForTest(cfg)
	}
	if got := rulesOf(t, cfg, err); got != `[]` {
		t.Errorf("untagged: %s", got)
	}
}

func TestDelayOfBadAddress(t *testing.T) {
	srv := mustServer(t, `{`+someOutbounds+`}`)
	for _, u := range []string{"1.1.1.1:80", "https://google.com ", "http://a b", "http://[::1", "%zz", "\x7f", "http://h:port"} {
		st := testState(false, false)
		st.Settings.TestURL = u
		if d, err := TestDelay(context.Background(), NewEnv("/no/xray", ""), st, srv); d != -1 || err == nil || !strings.Contains(err.Error(), "address") {
			t.Errorf("%q: %d, %v", u, d, err)
		}
	}
}

// TestXrayAcceptsConfigs runs xray -test on every config we can build: share
// links of each kind, the template above, and any templates in
// $TEMPLATE_DIR. Needs $XRAY_BIN (and geo files next to it).
func TestXrayAcceptsConfigs(t *testing.T) {
	bin := os.Getenv("XRAY_BIN")
	if bin == "" {
		t.Skip("XRAY_BIN not set")
	}
	env := NewEnv(bin, filepath.Dir(bin))
	servers := map[string]*store.Server{"rw-template": mustServer(t, rwTemplate)}
	for name, link := range map[string]string{
		"vless-reality": "vless://b831381d-6324-4d53-ad4f-8cda48b30811@example.com:443?type=tcp&security=reality&pbk=Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw&fp=chrome&sni=www.example.org&sid=6ba85179e30d4fc2&flow=xtls-rprx-vision#r",
		"vless-xhttp":   `vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.2.3.4:443?type=xhttp&security=tls&sni=cdn.example.com&path=%2Fxh&mode=auto&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%7D#x`,
		"vless-ws":      "vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.2.3.4:443?type=ws&security=tls&sni=a.com&host=a.com&path=%2Fws#w",
		"vless-hu":      "vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.2.3.4:443?type=httpupgrade&security=tls&sni=a.com&host=a.com&path=%2Fu#h",
		"vless-grpc-r":  "vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.2.3.4:443?type=grpc&serviceName=g&security=reality&pbk=Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw&sni=a.com#g",
		"vless-kcp":     "vless://b831381d-6324-4d53-ad4f-8cda48b30811@1.2.3.4:443?type=kcp&security=tls&sni=a.com#k",
		"vless-kcp-old": "vless://b831381d-6324-4d53-ad4f-8cda48b30811@10.0.0.5:443?type=kcp&headerType=wechat-video&seed=abc#k",
		"trojan-kcp":    "trojan://secret@t.example.com:443?type=kcp&headerType=dns&security=tls&sni=a.com#k",
		"ss-ws":         "ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@ss.example.com:443?type=ws&security=tls&sni=a.com&path=%2Fw#ss",
		"vless-tcphttp": "vless://b831381d-6324-4d53-ad4f-8cda48b30811@10.0.0.5:80?type=tcp&headerType=http&host=a.com&path=%2F#th",
		"vmess-ws":      "vmess://eyJ2IjoiMiIsInBzIjoidm0iLCJhZGQiOiJ2bS5leGFtcGxlLmNvbSIsInBvcnQiOiI4NDQzIiwiaWQiOiJiODMxMzgxZC02MzI0LTRkNTMtYWQ0Zi04Y2RhNDhiMzA4MTEiLCJhaWQiOiIwIiwic2N5IjoiYXV0byIsIm5ldCI6IndzIiwidHlwZSI6Im5vbmUiLCJob3N0IjoiaC5leGFtcGxlLmNvbSIsInBhdGgiOiIvd3MiLCJ0bHMiOiJ0bHMiLCJzbmkiOiJoLmV4YW1wbGUuY29tIn0=",
		"trojan-grpc":   "trojan://secret@t.example.com:443?type=grpc&serviceName=svc&mode=multi&sni=t.example.com#tr",
		"ss":            "ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@ss.example.com:8388#ss1",
		"ss-2022":       "ss://2022-blake3-aes-128-gcm:MTIzNDU2Nzg5MDEyMzQ1Ng%3D%3D@ss.example.com:8388#ss2022",
		"hy2":           "hysteria2://pass@hy.example.com:443?sni=hy.example.com&obfs=salamander&obfs-password=gecko&mport=20000-30000#hy",
		"socks":         "socks://dXNlcjpwYXNz@s.example.com:1080#s",
	} {
		p, err := links.Parse(link)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		s := sub.FromParsed(p, link)
		servers[name] = &s
	}
	if dir := os.Getenv("TEMPLATE_DIR"); dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, f := range files {
			raw, _ := os.ReadFile(f)
			res, err := sub.ParseBody(raw)
			if err == nil && strings.Contains(string(raw), "<") {
				err = errSkipPlaceholders
			}
			if err != nil {
				t.Logf("skip %s: %v", filepath.Base(f), err)
				continue
			}
			for i := range res.Servers {
				servers[filepath.Base(f)+"#"+res.Servers[i].Name] = &res.Servers[i]
			}
		}
	}
	for name, srv := range servers {
		for _, st := range []*store.State{testState(true, true), testState(false, false)} {
			cfg, err := Build(st, srv)
			if err != nil {
				t.Errorf("%s: build: %v", name, err)
				continue
			}
			if err := env.Check(cfg); err != nil {
				t.Errorf("%s (dns=%v): xray rejected: %v", name, st.Settings.DNSEnabled, err)
			}
		}
		tcfg, err := BuildTest(testState(false, false), srv, 20000)
		if err == nil {
			tcfg, err = narrowForTest(tcfg)
		}
		if err != nil {
			t.Errorf("%s: test config: %v", name, err)
			continue
		}
		if err := env.Check(tcfg); err != nil {
			t.Errorf("%s: xray rejected test config: %v", name, err)
		}
	}
}
