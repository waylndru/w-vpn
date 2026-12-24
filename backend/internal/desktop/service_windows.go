package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	ServiceName = "w-vpn"
	ServiceArg  = "service" // what Windows starts the program with
)

// Files are what the app consists of, relative to its folder.
var Files = []string{serviceExe, windowExe, `xray\xray.exe`, `xray\wintun.dll`}

const (
	serviceExe = "w-vpn-service.exe"
	windowExe  = "w-vpn.exe"
	// the Base Filtering Engine holds the kill switch's filters
	filterService = "BFE"
)

// RunService runs app until Windows stops the service or app returns.
func RunService(app func(context.Context) error) error {
	h := &handler{app: app}
	if err := svc.Run(ServiceName, h); err != nil {
		return err
	}
	return h.err
}

type handler struct {
	app func(context.Context) error
	err error
}

func (h *handler) Execute(_ []string, req <-chan svc.ChangeRequest, st chan<- svc.Status) (bool, uint32) {
	st <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- h.app(ctx) }()
	st <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case h.err = <-done:
			if h.err != nil {
				return true, 1
			}
			return false, 0
		case r := <-req:
			switch r.Cmd {
			case svc.Interrogate:
				st <- r.CurrentStatus
			case svc.Stop, svc.Shutdown:
				st <- svc.Status{State: svc.StopPending, WaitHint: 20000}
				cancel()
				h.err = <-done
				return false, 0
			}
		}
	}
}

// Install copies the app from src to dir and makes it a service that starts
// with Windows; a version already there is replaced. prepare runs while the
// service is stopped.
func Install(src, dir string, prepare func() error) (err error) {
	for _, f := range Files {
		if _, err := os.Stat(filepath.Join(src, f)); err != nil {
			return fmt.Errorf("%s is missing: unpack the whole archive first", f)
		}
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	exists := err == nil
	if exists {
		defer s.Close()
		if err := stop(s); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				_ = s.Start() // a failed update must not leave the PC without its VPN
			}
		}()
	} else if !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return err
	}
	if !strings.EqualFold(filepath.Clean(src), filepath.Clean(dir)) {
		for _, f := range Files {
			if err := copyFile(filepath.Join(src, f), filepath.Join(dir, f)); err != nil {
				return err
			}
		}
	}
	if err := prepare(); err != nil {
		return err
	}
	bin := filepath.Join(dir, serviceExe)
	if exists {
		c, err := s.Config()
		if err != nil {
			return err
		}
		c.BinaryPathName = `"` + bin + `" ` + ServiceArg // it was w-vpn.exe before there was a window
		if !slices.ContainsFunc(c.Dependencies, func(d string) bool { return strings.EqualFold(d, filterService) }) {
			c.Dependencies = append(c.Dependencies, filterService)
		}
		if err := s.UpdateConfig(c); err != nil {
			return err
		}
	} else {
		s, err = m.CreateService(ServiceName, bin, mgr.Config{
			DisplayName:  "w-vpn",
			Description:  "VPN client built on Xray-core.",
			StartType:    mgr.StartAutomatic,
			Dependencies: []string{filterService},
		}, ServiceArg)
		if err != nil {
			return err
		}
		defer s.Close()
	}
	again := mgr.RecoveryAction{Type: mgr.ServiceRestart, Delay: 5 * time.Second}
	if err := s.SetRecoveryActions([]mgr.RecoveryAction{again, again, again}, 3600); err != nil {
		return err
	}
	_ = s.SetRecoveryActionsOnNonCrashFailures(true)
	if err := addShortcut(filepath.Join(dir, windowExe)); err != nil {
		fmt.Fprintln(os.Stderr, "no shortcut in the Start menu:", err)
	}
	for try := 0; ; try++ {
		// locked for a moment while Windows works on its list of services
		err := s.Start()
		if !errors.Is(err, windows.ERROR_SERVICE_DATABASE_LOCKED) || try == 20 {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// Uninstall removes the service. The files stay: this program may be one.
func Uninstall() error {
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(ServiceName)
	if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		return errors.New("the service is not installed")
	}
	if err != nil {
		return err
	}
	defer s.Close()
	if err := stop(s); err != nil {
		return err
	}
	if p, err := shortcutPath(); err == nil {
		_ = os.Remove(p)
	}
	return s.Delete()
}

// ForgetWindow takes the window out of what starts with Windows, for the user
// who runs this.
func ForgetWindow() {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.DeleteValue("w-vpn")
}

func shortcutPath() (string, error) {
	d, err := windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0)
	return filepath.Join(d, "w-vpn.lnk"), err
}

// addShortcut puts the window into the Start menu of all users.
func addShortcut(target string) error {
	p, err := shortcutPath()
	if err != nil {
		return err
	}
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$s = (New-Object -ComObject WScript.Shell).CreateShortcut($env:WVPN_LNK); $s.TargetPath = $env:WVPN_EXE; $s.Save()")
	c.Env = append(os.Environ(), "WVPN_LNK="+p, "WVPN_EXE="+target)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%w %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func stop(s *mgr.Service) error {
	q, err := s.Query()
	if err != nil {
		return err
	}
	if q.State != svc.Stopped && q.State != svc.StopPending {
		if _, err := s.Control(svc.Stop); err != nil && !errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return err
		}
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if q, err = s.Query(); err != nil {
			return err
		}
		if q.State == svc.Stopped {
			return nil
		}
	}
	return errors.New("the running service did not stop in 30 seconds")
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// a window that is open keeps running from the old file under another name;
	// what still runs stays until a later update
	left, _ := filepath.Glob(dst + ".old*")
	for _, f := range left {
		_ = os.Remove(f)
	}
	old := fmt.Sprintf("%s.old%d", dst, time.Now().UnixNano())
	// the process of a service just stopped may hold its file a moment more
	for range 25 {
		moved := os.Rename(dst, old) == nil
		if err = os.Rename(tmp, dst); err == nil {
			_ = os.Remove(old)
			return nil
		}
		if moved {
			_ = os.Rename(old, dst)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}
