//go:build !windows

package main

import (
	"os"
	"strings"
)

// What defaults fills in on a router.
const (
	hostOS        = "Linux"
	hostModel     = "MikroTik"
	hostMode      = ""
	hostProxyPort = 10808
)

func hostOSVersion() string {
	b, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return strings.TrimSpace(string(b))
}
