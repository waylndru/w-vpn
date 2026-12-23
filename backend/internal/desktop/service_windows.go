package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const (
	ServiceName = "w-vpn"
	ServiceArg  = "service" // what Windows starts the program with
)

// Files are what the app consists of, relative to its folder.
var Files = []string{"w-vpn.exe", `xray\xray.exe`, `xray\wintun.dll`}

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
func Install(src, dir string, prepare func() error) error {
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
	if !exists {
		s, err = m.CreateService(ServiceName, filepath.Join(dir, Files[0]), mgr.Config{
			DisplayName: "w-vpn",
			Description: "VPN client built on Xray-core.",
			StartType:   mgr.StartAutomatic,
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
	return s.Delete()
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
	// the process of a service just stopped may hold its file a moment more
	for range 25 {
		if err = os.Rename(tmp, dst); err == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}
