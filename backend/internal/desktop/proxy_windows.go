package desktop

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	inetKey   = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	backupKey = `Software\w-vpn\ProxyBackup`

	proxyBypass = "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;" +
		"172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;169.254.*;<local>"
)

var proxyStrings = []string{"ProxyServer", "ProxyOverride", "AutoConfigURL"}

// SetUserProxy points the current user's system proxy at addr, or with addr ""
// puts back what the user had. A proxy that somebody changed after us is left
// as it is.
func SetUserProxy(addr string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, inetKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if addr == "" {
		err = restoreProxy(k)
	} else {
		err = takeProxy(k, addr)
	}
	if err != nil {
		return err
	}
	// tell running programs to read the settings again
	set := windows.NewLazySystemDLL("wininet.dll").NewProc("InternetSetOptionW")
	const settingsChanged, refresh = 39, 37
	set.Call(0, settingsChanged, 0, 0)
	set.Call(0, refresh, 0, 0)
	return nil
}

func takeProxy(k registry.Key, addr string) error {
	b, existed, err := registry.CreateKey(registry.CURRENT_USER, backupKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer b.Close()
	if _, _, err := b.GetIntegerValue("Saved"); !existed || err != nil {
		on, _, _ := k.GetIntegerValue("ProxyEnable")
		if err := b.SetDWordValue("ProxyEnable", uint32(on)); err != nil {
			return err
		}
		for _, name := range proxyStrings {
			if v, _, err := k.GetStringValue(name); err == nil {
				if err := b.SetStringValue(name, v); err != nil {
					return err
				}
			}
		}
		if err := b.SetDWordValue("Saved", 1); err != nil { // the backup is whole
			return err
		}
	}
	if err := b.SetStringValue("Ours", addr); err != nil {
		return err
	}
	_ = k.DeleteValue("AutoConfigURL") // it would win over the proxy
	if err := k.SetStringValue("ProxyServer", addr); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyOverride", proxyBypass); err != nil {
		return err
	}
	return k.SetDWordValue("ProxyEnable", 1)
}

func restoreProxy(k registry.Key) error {
	b, err := registry.OpenKey(registry.CURRENT_USER, backupKey, registry.QUERY_VALUE)
	if err != nil {
		return nil // we changed nothing
	}
	defer registry.DeleteKey(registry.CURRENT_USER, backupKey)
	defer b.Close()
	ours, _, _ := b.GetStringValue("Ours")
	now, _, _ := k.GetStringValue("ProxyServer")
	if _, _, err := b.GetIntegerValue("Saved"); err != nil || now != ours {
		return nil
	}
	for _, name := range proxyStrings {
		if v, _, err := b.GetStringValue(name); err == nil {
			if err := k.SetStringValue(name, v); err != nil {
				return err
			}
		} else {
			_ = k.DeleteValue(name)
		}
	}
	on, _, _ := b.GetIntegerValue("ProxyEnable")
	return k.SetDWordValue("ProxyEnable", uint32(on))
}

// ProxyKeeper keeps the system proxy of the signed-in users as want says. The
// setting belongs to a user while the service is SYSTEM, so in a service it
// starts this program in each user's session for a moment.
type ProxyKeeper struct {
	Service bool
	Want    func() string // address, or "" for the user's own setting
	Log     func(string)

	applied map[uint32]string
	failed  string
}

// Run follows Want until ctx ends, then puts the users' settings back.
func (p *ProxyKeeper) Run(ctx context.Context) {
	p.applied = map[uint32]string{}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		p.sync(p.Want())
		select {
		case <-ctx.Done():
			p.sync("")
			return
		case <-t.C:
		}
	}
}

func (p *ProxyKeeper) sync(addr string) {
	seen := map[uint32]bool{}
	for _, id := range p.sessions() {
		seen[id] = true
		// a session not seen before is set even to "": a crash may have left ours
		if was, ok := p.applied[id]; ok && was == addr {
			continue
		}
		if err := p.set(id, addr); err != nil {
			if msg := err.Error(); msg != p.failed {
				p.failed = msg
				p.Log("[w-vpn] system proxy: " + msg)
			}
			continue // again at the next tick
		}
		p.failed = ""
		if addr != "" {
			p.Log("[w-vpn] system proxy set to " + addr)
		} else if p.applied[id] != "" {
			p.Log("[w-vpn] system proxy put back")
		}
		p.applied[id] = addr
	}
	for id := range p.applied {
		if !seen[id] {
			delete(p.applied, id) // signed out
		}
	}
}

// signedIn tells a user who switched away or closed a remote desktop, whose
// programs go on, from a session nobody has signed in to.
func signedIn(session uint32) bool {
	var tok windows.Token
	if windows.WTSQueryUserToken(session, &tok) != nil {
		return false
	}
	tok.Close()
	return true
}

// sessions lists the sessions with a signed-in user.
func (p *ProxyKeeper) sessions() []uint32 {
	if !p.Service {
		return []uint32{0}
	}
	var list *windows.WTS_SESSION_INFO
	var n uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &list, &n); err != nil {
		return nil
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(list)))
	var ids []uint32
	for _, s := range unsafe.Slice(list, n) {
		if s.SessionID != 0 && (s.State == windows.WTSActive || s.State == windows.WTSDisconnected && signedIn(s.SessionID)) {
			ids = append(ids, s.SessionID)
		}
	}
	return ids
}

func (p *ProxyKeeper) set(session uint32, addr string) error {
	if !p.Service {
		return SetUserProxy(addr)
	}
	var tok windows.Token
	if err := windows.WTSQueryUserToken(session, &tok); err != nil {
		return fmt.Errorf("user of session %d: %w", session, err)
	}
	defer tok.Close()
	self, err := os.Executable()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, self, "user-proxy", addr)
	c.SysProcAttr = &syscall.SysProcAttr{Token: syscall.Token(tok), HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_BREAKAWAY_FROM_JOB}
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%w %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
