// Package desktop is what the Windows app needs from the system: its folders,
// its service, the system proxy and the interface that has the internet.
package desktop

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ProgramDir is C:\Program Files\w-vpn. The service runs as SYSTEM, so its
// files must be where only an administrator can replace them.
func ProgramDir() (string, error) {
	d, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	return filepath.Join(d, "w-vpn"), err
}

// DataDir is C:\ProgramData\w-vpn.
func DataDir() (string, error) {
	d, err := windows.KnownFolderPath(windows.FOLDERID_ProgramData, 0)
	return filepath.Join(d, "w-vpn"), err
}

// SecureDataDir makes the data folder and closes it to everyone but SYSTEM and
// administrators: it holds keys, and Xray versions that run as SYSTEM. By
// default any user may add files under ProgramData.
func SecureDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("O:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		owner, nil, dacl, nil)
}

// Elevated tells whether we run as administrator.
func Elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

// TieChildren makes Windows end our child processes when we end, however that
// happens: an Xray left behind would keep the TUN and its ports.
func TieChildren() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	// breakaway: a helper started in a user's session cannot be in our job
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		return err
	}
	return windows.AssignProcessToJobObject(job, windows.CurrentProcess()) // job stays open until we end
}

// EnsureConsole gives a service a (hidden) console, through which Xray is
// asked to stop; with one already there it changes nothing.
func EnsureConsole() {
	windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call()
}

// Uplink is the connected interface with a default gateway and the lowest
// metric, leaving out our own TUN, and its DNS servers.
func Uplink(tunName string) (string, []string) {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST | windows.GAA_FLAG_SKIP_MULTICAST
	size := uint32(32 << 10)
	var buf []byte
	for range 4 {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(syscall.AF_UNSPEC, flags, 0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		buf = nil
		if err != windows.ERROR_BUFFER_OVERFLOW {
			break
		}
	}
	if buf == nil {
		return "", nil
	}
	var best *windows.IpAdapterAddresses
	for a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || !hasIPv4Gateway(a) ||
			windows.UTF16PtrToString(a.FriendlyName) == tunName {
			continue
		}
		if best == nil || a.Ipv4Metric < best.Ipv4Metric {
			best = a
		}
	}
	if best == nil {
		return "", nil
	}
	var dns []string
	for d := best.FirstDnsServerAddress; d != nil; d = d.Next {
		if ip := d.Address.IP(); ip != nil && ip.To4() != nil && !ip.IsLoopback() {
			dns = append(dns, ip.String())
		}
	}
	return windows.UTF16PtrToString(best.FriendlyName), dns
}

func hasIPv4Gateway(a *windows.IpAdapterAddresses) bool {
	for g := a.FirstGatewayAddress; g != nil; g = g.Next {
		if ip := g.Address.IP(); ip != nil && ip.To4() != nil && !ip.Equal(net.IPv4zero) {
			return true
		}
	}
	return false
}

// ShowError is for errors of a program without a terminal.
func ShowError(text string) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	title, _ := windows.UTF16PtrFromString("w-vpn")
	_, _ = windows.MessageBox(0, t, title, windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
}
