package links

import (
	"encoding/json"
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
