// Package netsetup on Windows only describes the network: Xray sets up its
// TUN itself there (see xray.desktopInbounds).
package netsetup

type Setup struct {
	LanIface string
	TunName  string
	Log      func(string)
}

func (s *Setup) ContainerIP() string { return "" }

func (s *Setup) Gateway() string { return "" }
