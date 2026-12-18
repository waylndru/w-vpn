package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/api"
	"github.com/waylndru/w-vpn-mikrotik/internal/netsetup"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/webui"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	dataDir := env("WVPN_DATA", "/data")
	listen := env("WVPN_LISTEN", ":8080")
	// Xray versions chosen in the UI live in /data/xray; until one is, the
	// binary in the image runs.
	cores := &xray.Cores{Dir: filepath.Join(dataDir, "xray"), ImageBin: env("WVPN_XRAY", "/usr/local/bin/xray")}
	if err := os.MkdirAll(cores.Dir, 0o755); err != nil {
		log.Printf("xray dir: %v", err)
	}
	_, xrayBin := cores.Current()
	xenv := xray.NewEnv(xrayBin, env("WVPN_RUN", "/run/w-vpn"), filepath.Join(dataDir, "geo"))

	st, err := store.Open(dataDir, defaults)
	if err != nil {
		log.Fatalf("state: %v", err)
	}
	seedGeo(xenv.AssetDir, env("WVPN_GEO_BUNDLED", "/usr/local/share/xray"))

	logs := xray.NewLogBuffer(3000)
	logs.Add("[w-vpn] starting " + version)
	ns := &netsetup.Setup{LanIface: netsetup.DetectLan(), TunName: xray.TunName, Log: logs.Add}
	if os.Getenv("WVPN_NO_NET") == "" {
		if err := ns.Prepare(); err != nil {
			logs.Add("[w-vpn] network setup failed: " + err.Error())
		}
	}
	mgr := xray.NewManager(xenv, logs)
	if os.Getenv("WVPN_NO_NET") == "" {
		mgr.OnStarted = ns.AttachTun
	}

	srv := api.New(version, st, xenv, cores, mgr, ns, logs, webui.FS())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if os.Getenv("WVPN_NO_NET") == "" {
		go watchTun(ctx, mgr, ns, logs)
	}
	srv.Start(ctx)

	hs := &http.Server{Addr: listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		logs.Add("[w-vpn] web UI on " + listen)
		if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()
	<-ctx.Done()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = hs.Shutdown(sctx)
	mgr.Stop()
}

// defaults fills what a fresh or older state lacks.
func defaults(s *store.State) {
	if s.Version == 0 {
		s.Version = 1
	}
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
	if cfg.UserAgent == "" {
		cfg.UserAgent = "w-vpn-mikrotik/" + version
	}
	if cfg.HWID == "" {
		cfg.HWID = randHex(8)
		cfg.SendHWID = true
	}
	if cfg.DeviceOS == "" {
		cfg.DeviceOS = "Linux"
	}
	if cfg.OSVersion == "" {
		if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
			cfg.OSVersion = strings.TrimSpace(string(b))
		}
	}
	if cfg.DeviceModel == "" {
		cfg.DeviceModel = "MikroTik"
	}
	if cfg.DNSPort == 0 {
		cfg.DNSPort = 53
	}
	if cfg.ProxyPort == 0 {
		cfg.ProxyPort = 10808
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
	if cfg.TestURL == "" {
		cfg.TestURL = "https://www.gstatic.com/generate_204"
	}
	if cfg.TestTimeout == 0 {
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

// seedGeo copies the geo files shipped in the image to the data volume the
// first time, so later updates from the UI survive container upgrades.
func seedGeo(dir, bundled string) {
	_ = os.MkdirAll(dir, 0o755)
	for _, name := range []string{"geoip.dat", "geosite.dat"} {
		dst := filepath.Join(dir, name)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		in, err := os.Open(filepath.Join(bundled, name))
		if err != nil {
			continue
		}
		out, err := os.Create(dst + ".tmp")
		if err == nil {
			_, err = io.Copy(out, in)
			out.Close()
		}
		in.Close()
		if err == nil {
			_ = os.Rename(dst+".tmp", dst)
		}
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// watchTun puts the route to the TUN back if it is gone while Xray runs (the
// TUN went away and came back, or attaching after a start failed), so a
// missing route does not leave the LAN behind the kill switch.
func watchTun(ctx context.Context, mgr *xray.Manager, ns *netsetup.Setup, logs *xray.LogBuffer) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if !mgr.Status().Running || ns.TunAttached() {
			continue
		}
		logs.Add("[w-vpn] route to " + xray.TunName + " is missing; attaching again")
		if err := ns.AttachTun(); err == nil {
			mgr.ClearNetErr()
		}
	}
}
