package api

import "testing"

func TestGeoMirror(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat": "https://raw.githubusercontent.com/runetfreedom/russia-v2ray-rules-dat/release/geoip.dat",
		"https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/":          "",
		"https://example.com/geoip.dat": "",
	} {
		if got := geoMirror(in); got != want {
			t.Errorf("geoMirror(%q) = %q, want %q", in, got, want)
		}
	}
}
