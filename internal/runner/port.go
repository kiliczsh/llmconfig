package runner

import (
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
)

// ErrPortInUse means that another program already serves the configured port.
var ErrPortInUse = errors.New("port is already in use")

// CheckPort returns ErrPortInUse when the backend could not get its port. The
// health check cannot notice this: the other server would answer it.
func CheckPort(server config.ServerSpec) error {
	if server.ReusePort {
		return nil
	}
	port := strconv.Itoa(server.Port)
	host := server.Host
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	// Dial first: on macOS, listening on 127.0.0.1 succeeds while another
	// program listens on all interfaces.
	if conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), time.Second); err == nil {
		conn.Close()
		return ErrPortInUse
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(server.Host, port))
	if err != nil {
		if isAddrInUse(err) {
			return ErrPortInUse
		}
		return nil // let the backend report anything else itself
	}
	return ln.Close()
}
