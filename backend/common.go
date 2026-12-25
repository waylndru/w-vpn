package main

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"

	"github.com/waylndru/w-vpn-mikrotik/internal/api"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// defaults fills what a fresh or older state lacks.
func defaults(s *store.State) {
	if s.Auth.PasswordHash == "" {
		user := env("WVPN_USER", "admin")
		pass := env("WVPN_PASSWORD", "admin")
		hash, err := api.HashPassword(pass)
		if err != nil {
			log.Fatal(err)
		}
		s.Auth = store.Auth{Username: user, PasswordHash: hash, Secret: randHex(16),
			Default: os.Getenv("WVPN_PASSWORD") == ""}
	}
	cfg := &s.Settings
	cfg.UserAgent = api.OwnUserAgent(cfg.UserAgent, version)
	if cfg.HWID == "" {
		cfg.HWID = randHex(8)
		cfg.SendHWID = true
	}
	if cfg.DeviceOS == "" {
		cfg.DeviceOS = hostOS
	}
	if cfg.OSVersion == "" {
		cfg.OSVersion = hostOSVersion()
	}
	if cfg.DeviceModel == "" {
		cfg.DeviceModel = hostModel
	}
	if cfg.DNSPort == 0 {
		cfg.DNSPort = 53
	}
	if cfg.ProxyPort == 0 {
		cfg.ProxyPort = hostProxyPort
	}
	if cfg.Mode == "" {
		cfg.Mode = hostMode
	}
	if cfg.MTU == 0 {
		cfg.MTU = 1500
	}
	if cfg.LogLevel == "" {
		cfg.LogLevel = "warning"
	}
	if len(cfg.LinkRouting) == 0 {
		cfg.LinkRouting = []byte(xray.DefaultLinkRouting)
	}
	if len(cfg.LinkDNS) == 0 {
		cfg.LinkDNS = []byte(xray.DefaultLinkDNS)
	}
	if !api.ValidTestURL(cfg.TestURL) { // older versions saved anything
		cfg.TestURL = "https://www.gstatic.com/generate_204"
	}
	if cfg.TestTimeout < 1 || cfg.TestTimeout > 300 {
		cfg.TestTimeout = 10
	}
	if cfg.AutoTestMinutes <= 0 {
		cfg.AutoTestMinutes = 1
	}
	if cfg.GeoIPURL == "" {
		cfg.GeoIPURL = "https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geoip.dat"
	}
	if cfg.GeoSiteURL == "" {
		cfg.GeoSiteURL = "https://github.com/runetfreedom/russia-v2ray-rules-dat/releases/latest/download/geosite.dat"
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
