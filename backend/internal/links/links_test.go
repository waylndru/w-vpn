package links

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
)

func get(t *testing.T, m map[string]any, path ...string) any {
	t.Helper()
	var cur any = m
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("path %v: %T is not an object", path, cur)
		}
		cur = mm[p]
	}
	return cur
}

// roundTrip makes numbers float64 and lists []any, as they come out of JSON.
func roundTrip(m map[string]any) map[string]any {
	b, _ := json.Marshal(m)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func TestVLESSRealityVision(t *testing.T) {
	p, err := Parse("vless://b831381d-6324-4d53-ad4f-8cda48b30811@example.com:443?type=tcp&security=reality&pbk=Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw&fp=chrome&sni=www.example.org&sid=6ba85179e30d4fc2&spx=%2F&flow=xtls-rprx-vision&encryption=none#My%20Node%20%F0%9F%87%B3%F0%9F%87%B1")
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if p.Name != "My Node 🇳🇱" {
		t.Errorf("name %q", p.Name)
	}
	if get(t, ob, "settings", "flow") != "xtls-rprx-vision" || get(t, ob, "settings", "port") != 443.0 {
		t.Errorf("settings %v", ob["settings"])
	}
	if get(t, ob, "streamSettings", "network") != "raw" || get(t, ob, "streamSettings", "security") != "reality" {
		t.Errorf("stream %v", ob["streamSettings"])
	}
	if get(t, ob, "streamSettings", "realitySettings", "shortId") != "6ba85179e30d4fc2" {
		t.Errorf("reality %v", get(t, ob, "streamSettings", "realitySettings"))
	}
}

func TestVLESSXHTTPExtra(t *testing.T) {
	p, err := Parse(`vless://id@1.2.3.4:443?type=xhttp&security=tls&sni=cdn.example.com&path=%2Fxh&mode=auto&alpn=h2,http/1.1&extra=%7B%22xPaddingBytes%22%3A%22100-1000%22%7D&flow=xtls-rprx-vision#x`)
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if get(t, ob, "settings", "flow") != nil {
		t.Error("flow must be dropped for xhttp")
	}
	if get(t, ob, "streamSettings", "xhttpSettings", "extra", "xPaddingBytes") != "100-1000" {
		t.Errorf("extra %v", get(t, ob, "streamSettings", "xhttpSettings"))
	}
	if a := get(t, ob, "streamSettings", "tlsSettings", "alpn").([]any); len(a) != 2 {
		t.Errorf("alpn %v", a)
	}
}

func TestVMess(t *testing.T) {
	// {"v":"2","ps":"vm","add":"vm.example.com","port":"8443","id":"uuid-1","aid":"0","scy":"auto","net":"ws","type":"none","host":"h.example.com","path":"/ws","tls":"tls","sni":"h.example.com"}
	p, err := Parse("vmess://eyJ2IjoiMiIsInBzIjoidm0iLCJhZGQiOiJ2bS5leGFtcGxlLmNvbSIsInBvcnQiOiI4NDQzIiwiaWQiOiJ1dWlkLTEiLCJhaWQiOiIwIiwic2N5IjoiYXV0byIsIm5ldCI6IndzIiwidHlwZSI6Im5vbmUiLCJob3N0IjoiaC5leGFtcGxlLmNvbSIsInBhdGgiOiIvd3MiLCJ0bHMiOiJ0bHMiLCJzbmkiOiJoLmV4YW1wbGUuY29tIn0=")
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if p.Name != "vm" || get(t, ob, "settings", "port") != 8443.0 {
		t.Errorf("got %v", ob)
	}
	if get(t, ob, "streamSettings", "wsSettings", "path") != "/ws" || get(t, ob, "streamSettings", "security") != "tls" {
		t.Errorf("stream %v", ob["streamSettings"])
	}
}

func TestTrojanGRPC(t *testing.T) {
	p, err := Parse("trojan://secret@t.example.com:443?type=grpc&serviceName=svc&mode=multi&sni=t.example.com#tr")
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if get(t, ob, "settings", "password") != "secret" || get(t, ob, "streamSettings", "grpcSettings", "multiMode") != true {
		t.Errorf("got %v", ob)
	}
	if get(t, ob, "streamSettings", "security") != "tls" {
		t.Error("trojan defaults to tls")
	}
}

func TestShadowsocks(t *testing.T) {
	cases := []string{
		"ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@ss.example.com:8388#ss1",                          // SIP002 base64 userinfo
		"ss://2022-blake3-aes-128-gcm:a2V5MQ%3D%3D:a2V5Mg%3D%3D@ss.example.com:8388#ss2022", // plain, 2022 with EIH
		"ss://YWVzLTI1Ni1nY206cGFzc3dvcmRAc3MuZXhhbXBsZS5jb206ODM4OA#legacy",                // legacy whole base64
	}
	for _, c := range cases {
		p, err := Parse(c)
		if err != nil {
			t.Fatalf("%s: %v", c, err)
		}
		ob := roundTrip(p.Outbound)
		if get(t, ob, "settings", "address") != "ss.example.com" || get(t, ob, "settings", "port") != 8388.0 {
			t.Errorf("%s: %v", c, ob)
		}
	}
	p, _ := Parse(cases[1])
	if pw := get(t, roundTrip(p.Outbound), "settings", "password"); pw != "a2V5MQ==:a2V5Mg==" {
		t.Errorf("2022 password %v", pw)
	}
}

func TestHysteria2(t *testing.T) {
	p, err := Parse("hysteria2://pass@hy.example.com:443?sni=hy.example.com&obfs=salamander&obfs-password=gecko&mport=20000-30000#hy")
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if get(t, ob, "protocol") != "hysteria" || get(t, ob, "streamSettings", "hysteriaSettings", "auth") != "pass" {
		t.Errorf("got %v", ob)
	}
	masks := get(t, ob, "streamSettings", "finalmask", "udp").([]any)
	if len(masks) != 2 {
		t.Errorf("masks %v", masks)
	}
}

func TestRejects(t *testing.T) {
	for _, c := range []string{
		"vless://id@host:443?security=reality#no-pbk",
		"ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@h:1?plugin=obfs-local#p",
		"tuic://x@h:1",
		"vless://id@host#noport",
	} {
		if _, err := Parse(c); err == nil {
			t.Errorf("%s: expected an error", c)
		}
	}
}

func TestVisionWithEncryption(t *testing.T) {
	const enc = "&encryption=mlkem768x25519plus.native.0rtt.KEY&flow=xtls-rprx-vision"
	for link, want := range map[string]any{
		"vless://id@h.com:443?type=xhttp" + enc:                                 "xtls-rprx-vision",
		"vless://id@h.com:443?type=ws&security=tls" + enc:                       "xtls-rprx-vision",
		"vless://id@h.com:443?type=kcp&security=tls&flow=xtls-rprx-vision":      "xtls-rprx-vision",
		"vless://id@h.com:443?type=kcp&flow=xtls-rprx-vision":                   nil,
		"vless://id@h.com:443?type=xhttp&encryption=none&flow=xtls-rprx-vision": nil,
	} {
		p, err := Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Outbound["settings"].(map[string]any)["flow"]; got != want {
			t.Errorf("%s: flow %v", link, got)
		}
	}
}

func TestKCPMasks(t *testing.T) {
	const (
		plain  = `{"udp":[{"type":"mkcp-legacy"}]}`
		seed   = `{"udp":[{"settings":{"value":"a b"},"type":"mkcp-legacy"}]}`
		header = `{"udp":[{"type":"mkcp-legacy"},{"settings":{"header":"wechat"},"type":"mkcp-legacy"}]}`
		both   = `{"udp":[{"settings":{"value":"a b"},"type":"mkcp-legacy"},{"settings":{"header":"srtp"},"type":"mkcp-legacy"}]}`
		own    = `{"udp":[{"type":"noise"}]}`
	)
	vm := func(s string) string {
		return "vmess://" + base64.StdEncoding.EncodeToString([]byte(`{"add":"h.com","port":1,"id":"x","net":"kcp",`+s+`}`))
	}
	for link, want := range map[string]string{
		"vless://id@h.com:1?type=kcp":                                                           "null", // a server of today without masks
		"vless://id@h.com:1?type=kcp&mtu=1350&tti=20":                                           "null",
		"vless://id@h.com:1?type=kcp&headerType=none":                                           plain,
		"vless://id@h.com:1?type=kcp&headerType=none&seed=":                                     plain,
		"vless://id@h.com:1?type=mkcp&seed=a%20b":                                               seed,
		"trojan://pw@h.com:1?type=kcp&headerType=wechat-video":                                  header,
		"vless://id@h.com:1?type=kcp&headerType=srtp&seed=a%20b":                                both,
		`vless://id@h.com:1?type=kcp&headerType=srtp&seed=x&fm=` + `{"udp":[{"type":"noise"}]}`: own,
		`vless://id@h.com:1?type=kcp&seed=a%20b&fm={"tcp":[]}`:                                  `{"tcp":[],"udp":[{"settings":{"value":"a b"},"type":"mkcp-legacy"}]}`,
		vm(`"type":"none","path":""`):                                                           plain,
		vm(`"type":"none"`):                                                                     plain,
		vm(`"type":"none","mtu":1350,"tti":20`):                                                 "null",
		vm(`"type":"srtp","path":"a b"`):                                                        both,
		vm(`"type":"srtp","path":"x","fm":"{\"udp\":[{\"type\":\"noise\"}]}"`):                  own,
	} {
		p, err := Parse(link)
		if err != nil {
			t.Errorf("%s: %v", link, err)
			continue
		}
		b, _ := json.Marshal(p.Outbound["streamSettings"].(map[string]any)["finalmask"])
		if string(b) != want {
			t.Errorf("%s:\n got %s\nwant %s", link, b, want)
		}
	}
	if _, err := Parse("vless://id@h.com:1?type=kcp&headerType=other"); err == nil {
		t.Error("an unknown header was accepted")
	}
}

func TestShadowsocksTransport(t *testing.T) {
	const ss = "ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@h.com:443"
	settings := map[string]any{"address": "h.com", "port": 443.0, "method": "aes-256-gcm", "password": "password"}
	for _, q := range []string{"", "/?outline=1", "?type=tcp", "?type=tcp&security=none&headerType=none"} {
		p, err := Parse(ss + q + "#n")
		if err != nil {
			t.Fatal(err)
		}
		if ob := roundTrip(p.Outbound); !reflect.DeepEqual(ob, map[string]any{"protocol": "shadowsocks", "settings": settings}) ||
			p.Transport != "raw" || p.Security != "none" {
			t.Errorf("%q: %v", q, p)
		}
	}
	p, err := Parse(ss + "?type=ws&security=tls&host=w.com&path=%2Fx&sni=s.com&alpn=http/1.1&fp=chrome#n")
	if err != nil {
		t.Fatal(err)
	}
	ob := roundTrip(p.Outbound)
	if p.Transport != "ws" || p.Security != "tls" || !reflect.DeepEqual(ob["settings"], settings) ||
		get(t, ob, "streamSettings", "wsSettings", "path") != "/x" || get(t, ob, "streamSettings", "tlsSettings", "serverName") != "s.com" {
		t.Errorf("ws: %v", p)
	}
	for q, want := range map[string]string{
		"?security=tls": "raw", "?type=tcp&headerType=http&host=a.com": "raw", "?type=grpc&serviceName=s": "grpc",
	} {
		if p, err := Parse(ss + q); err != nil || p.Transport != want || p.Outbound["streamSettings"] == nil {
			t.Errorf("%s: %v %v", q, p, err)
		}
	}
}

func TestSocksUser(t *testing.T) {
	for link, want := range map[string][2]string{
		"socks://admin123@h.com:1080":         {"admin123", ""},
		"socks://user@h.com:1080":             {"user", ""},
		"socks://dXNlcjpwYXNz@h.com:1080":     {"user", "pass"},
		"socks://dXNlcjpwYXNz:own@h.com:1080": {"dXNlcjpwYXNz", "own"},
	} {
		p, err := Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		if s := p.Outbound["settings"].(map[string]any); s["user"] != want[0] || s["pass"] != want[1] {
			t.Errorf("%s: %q", link, s)
		}
	}
}

func TestNames(t *testing.T) {
	for _, l := range []string{
		"vless://id@h.com:443", "trojan://pw@h.com:443", "hy2://pw@h.com:443", "socks://h.com:1080",
		"ss://YWVzLTI1Ni1nY206cGFzc3dvcmQ@h.com:8388",
	} {
		for in, want := range map[string]string{
			"#Sale 50% off": "Sale 50% off", "#100%": "100%", "#50%25%20off": "50% off", "#a%20%zz%F0%9F%87%B3": "a %zz\U0001F1F3",
			"#a+b#c": "a+b#c", "#": "h.com", "": "h.com",
		} {
			if p, err := Parse(l + in); err != nil || p.Name != want {
				t.Errorf("%s: %v, %v", l+in, p, err)
			}
		}
	}
}
