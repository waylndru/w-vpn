package main

import (
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// What defaults fills in on a PC. The proxy port is not the usual 10808, which
// another client may hold.
const (
	hostOS        = "Windows"
	hostModel     = "PC"
	hostMode      = xray.ModeTun
	hostProxyPort = 17881
)

func hostOSVersion() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
