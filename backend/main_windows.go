package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"github.com/waylndru/w-vpn-mikrotik/internal/api"
	"github.com/waylndru/w-vpn-mikrotik/internal/desktop"
	"github.com/waylndru/w-vpn-mikrotik/internal/netsetup"
	"github.com/waylndru/w-vpn-mikrotik/internal/store"
	"github.com/waylndru/w-vpn-mikrotik/internal/webui"
	"github.com/waylndru/w-vpn-mikrotik/internal/xray"
)

// The service of the Windows app: the same API as on a router, for the app's
// window over a pipe and for a browser on this PC's loopback.
const listenAddr = "127.0.0.1:17880"

const usage = `w-vpn %s

  w-vpn-service install     install or update the app and start its service
  w-vpn-service uninstall   stop and remove the service; settings are kept
  w-vpn-service run         run here instead of the service (Ctrl+C stops)

All of them need a terminal opened as administrator.
`

func main() {
	xray.Desktop = &xray.DesktopHost{Uplink: func() (string, []string) { return desktop.Uplink(xray.DesktopTunName) }}
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case desktop.ServiceArg: // started by Windows
		serviceMain()
		return
	case "user-proxy": // started by the service in the user's session
		addr := ""
		if len(os.Args) > 2 {
			addr = os.Args[2]
		}
		err = desktop.SetUserProxy(addr)
	case "install", "uninstall", "run":
		if !desktop.Elevated() {
			err = errors.New("open the terminal as administrator and run this again")
			break
		}
		switch cmd {
		case "install":
			err = install()
		case "uninstall":
			if err = desktop.Uninstall(); err == nil {
				// the service puts the proxy back only for who is signed in at a
				// screen, and a restart of the PC leaves it set until then
				if err := desktop.SetUserProxy(""); err != nil {
					fmt.Fprintln(os.Stderr, "the system proxy was not put back:", err)
				}
				dir, _ := desktop.ProgramDir()
				data, _ := desktop.DataDir()
				fmt.Printf("The service is removed. Left on the disk: %s (program), %s (settings and keys).\n", dir, data)
			}
		case "run":
			err = runHere()
		}
	default:
		fmt.Printf(usage, version)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if len(os.Args) > 2 && os.Args[2] == "--window" { // started by the app's window: nobody sees the line above
			desktop.ShowError(err.Error())
		}
		os.Exit(1)
	}
}

func install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := desktop.ProgramDir()
	if err != nil {
		return err
	}
	pw := ""
	err = desktop.Install(filepath.Dir(self), dir, func() error {
		_, p, err := openData()
		pw = p
		return err
	})
	if err != nil {
		if pw != "" { // set already, and never shown again
			printLogin(pw)
		}
		return err
	}
	fmt.Println("w-vpn is installed and running. Open http://" + listenAddr)
	printLogin(pw)
	return nil
}

func printLogin(pw string) {
	if pw == "" {
		fmt.Println("The login is the one you had.")
		return
	}
	fmt.Println("Login: admin   Password: " + pw + "\nWrite it down: it is shown only now. It can be changed in Settings.")
}

// openData opens the state, and on the first start gives it a random password,
// which it returns.
func openData() (st *store.Store, newPassword string, err error) {
	dir, err := desktop.DataDir()
	if err != nil {
		return nil, "", err
	}
	if err := desktop.SecureDataDir(dir); err != nil {
		return nil, "", fmt.Errorf("%s: %w", dir, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); errors.Is(err, os.ErrNotExist) {
		newPassword = randHex(6)
		os.Setenv("WVPN_USER", "admin")
		os.Setenv("WVPN_PASSWORD", newPassword)
	}
	st, err = store.Open(dir, defaults)
	return st, newPassword, err
}

func serviceMain() {
	// a service has no output; this file tells why it did not start
	if dir, err := desktop.DataDir(); err == nil {
		if f, err := os.Create(filepath.Join(dir, "service.log")); err == nil {
			log.SetOutput(f)
		}
	}
	desktop.EnsureConsole()
	if err := desktop.RunService(func(ctx context.Context) error {
		err := app(ctx, true, io.Discard)
		if err != nil {
			log.Print(err)
		}
		return err
	}); err != nil {
		log.Fatal(err)
	}
}

func runHere() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return app(ctx, false, os.Stdout)
}

// app runs until ctx ends and leaves the PC's network as it was.
func app(ctx context.Context, service bool, out io.Writer) error {
	if err := desktop.TieChildren(); err != nil {
		log.Printf("job: %v", err)
	}
	// taken first: a second copy has to stop before it touches anything
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("w-vpn seems to run already: %w", err)
	}
	defer ln.Close()
	st, pw, err := openData()
	if err != nil {
		return err
	}
	data, err := desktop.DataDir()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cores := &xray.Cores{Dir: filepath.Join(data, "xray"), ImageBin: filepath.Join(filepath.Dir(self), "xray", "xray.exe")}
	for _, d := range []string{cores.Dir, filepath.Join(data, "geo")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	_, bin := cores.Current()
	xenv := xray.NewEnv(bin, filepath.Join(data, "geo"))

	logs := xray.NewLogBuffer(3000)
	logs.Add("[w-vpn] starting " + version)
	mgr := xray.NewManager(xenv, logs)
	ns := &netsetup.Setup{TunName: xray.DesktopTunName, Log: logs.Add}
	srv := api.New(version, st, xenv, cores, mgr, ns, logs, webui.FS())
	guard := &desktop.KillSwitch{TUN: netip.MustParsePrefix(xray.TunGateway).Addr(), LAN: xray.LanPrefixes()}
	srv.Guard = func(on bool) error { return guard.Set(on, xenv.Bin(), self) }
	// names are found by Windows, through the VPN. While the VPN is down behind
	// the kill switch its DNS service is blocked, and we still have to find the
	// subscription's address: then we ask the DNS server ourselves. Not always,
	// since Xray's TUN lets nobody else ask past it.
	http.DefaultTransport.(*http.Transport).DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		d := net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		if s := st.Get(); xray.Guarded(&s) && !mgr.Status().Running {
			d.Resolver = &net.Resolver{PreferGo: true}
		}
		return d.DialContext(ctx, network, addr)
	}
	pipe, err := desktop.ListenPipe()
	if err != nil {
		return fmt.Errorf("pipe for the window: %w", err)
	}
	defer pipe.Close()

	// not ctx: the proxy goes back before Xray, which serves it, stops
	pctx, stopProxy := context.WithCancel(context.Background())
	defer stopProxy()
	keeper := &desktop.ProxyKeeper{Service: service, Log: logs.Add, Want: func() string {
		s := st.Get()
		// with the kill switch the proxy stays when Xray is down, so that
		// browsers get nothing rather than the direct internet
		if _, proxy := xray.ModeOf(&s.Settings); !proxy || !s.Enabled || (!mgr.Status().Running && !s.Settings.KillSwitch) {
			return ""
		}
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(s.Settings.ProxyPort))
	}}
	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		keeper.Run(pctx)
	}()

	srv.Start(ctx)
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	local := &http.Server{Handler: srv.WithWebLink(srv.LocalHandler(), "http://"+listenAddr), ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 2)
	go func() { failed <- hs.Serve(ln) }()
	go func() { failed <- local.Serve(pipe) }()
	logs.Add("[w-vpn] API on " + listenAddr)
	fmt.Fprintln(out, "w-vpn runs. Open http://"+listenAddr+"   Ctrl+C stops it.")
	if out != io.Discard {
		printLogin(pw)
	}

	select {
	case <-ctx.Done():
		err = nil
	case err = <-failed:
	}
	stopProxy()
	<-proxyDone
	mgr.Stop()
	sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = hs.Shutdown(sctx)
	_ = local.Close()
	_ = guard.Set(false)
	return err
}
