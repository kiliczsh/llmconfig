package runner

import (
	"context"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
)

func TestWaitHealthyHTTPAndHTTPS(t *testing.T) {
	for _, protocol := range []string{"http", "https"} {
		t.Run(protocol, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/health" {
					http.NotFound(w, r)
					return
				}
				w.WriteHeader(http.StatusUnauthorized)
			})
			var server *httptest.Server
			var spec config.ServerSpec
			if protocol == "https" {
				server = httptest.NewTLSServer(handler)
				spec.SSLCertFile = filepath.Join(t.TempDir(), "server.pem")
				spec.SSLKeyFile = "server.key" // The TLS fixture owns the private key.
				cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
				if err := os.WriteFile(spec.SSLCertFile, cert, 0600); err != nil {
					server.Close()
					t.Fatal(err)
				}
			} else {
				server = httptest.NewServer(handler)
			}
			defer server.Close()

			host, port, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			spec.Host = host
			spec.Port, err = strconv.Atoi(port)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := WaitHealthy(ctx, "llama", spec); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWaitHealthyCancelsInFlightProbe(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var firstProbe sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstProbe.Do(func() { close(started) })
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	addr := server.Listener.Addr().(*net.TCPAddr)
	spec := config.ServerSpec{Host: addr.IP.String(), Port: addr.Port}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- WaitHealthy(ctx, "llama", spec) }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("health probe did not reach the server")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("health check returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("health probe did not stop promptly after cancellation")
	}
}

func TestHealthTimeout(t *testing.T) {
	if got := healthTimeout("llama", config.ServerSpec{}); got != 180*time.Second {
		t.Errorf("default = %v", got)
	}
	if got := healthTimeout("llama", config.ServerSpec{StartupTimeout: 600}); got != 10*time.Minute {
		t.Errorf("configured = %v", got)
	}
}
