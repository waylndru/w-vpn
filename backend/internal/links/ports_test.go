package links

import "testing"

func TestHysteriaPorts(t *testing.T) {
	for link, want := range map[string][2]string{
		"hy2://p:1,2-3@h.com:443,20000-30000/?sni=a#n": {"443", "443,20000-30000"},
		"hy2://pw@[::1]:5000-6000#n":                   {"5000", "5000-6000"},
		"hy2://pw@h.com:443?sni=a:1,2":                 {"", ""},
		"hy2://pw@h.com#a:1,2":                         {"", ""},
	} {
		rest, ports := cutPorts(link)
		if ports != want[1] || (ports == "" && rest != link) {
			t.Errorf("%s: ports %q, rest %s", link, ports, rest)
		}
		if _, err := Parse(link); err != nil {
			t.Errorf("%s: %v", link, err)
		}
	}
}

func TestTrojanPasswordWithColon(t *testing.T) {
	p, err := Parse("trojan://pa:ss@h.com:443#n")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Outbound["settings"].(map[string]any)["password"]; got != "pa:ss" {
		t.Errorf("password %q", got)
	}
}
