package desktop

import (
	"net"

	"github.com/Microsoft/go-winio"
)

// PipeName is where the app's window finds the service.
const PipeName = `\\.\pipe\w-vpn`

// ListenPipe opens the pipe for SYSTEM, administrators and whoever is signed
// in at this PC. The latter may talk through it but not open another end of
// it, with which one could pose as the service (0x4 is missing in 12019b).
func ListenPipe() (net.Listener, error) {
	return winio.ListenPipe(PipeName, &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;IU)",
	})
}
