package runner

import (
	"errors"
	"net"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/config"
)

func TestCheckPort(t *testing.T) {
	for _, listenOn := range []string{"127.0.0.1:0", ":0"} {
		ln, err := net.Listen("tcp", listenOn)
		if err != nil {
			t.Fatal(err)
		}
		spec := config.ServerSpec{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}
		if err := CheckPort(spec); !errors.Is(err, ErrPortInUse) {
			t.Errorf("listener on %s: got %v, want ErrPortInUse", listenOn, err)
		}
		shared := spec
		shared.ReusePort = true
		if err := CheckPort(shared); err != nil {
			t.Errorf("reuse_port: %v", err)
		}
		ln.Close()
		if err := CheckPort(spec); err != nil {
			t.Errorf("free port: %v", err)
		}
	}
}
