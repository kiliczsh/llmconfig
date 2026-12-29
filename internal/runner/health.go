package runner

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
)

// ServerURL returns the address that clients can use to reach the backend.
func ServerURL(backend string, server config.ServerSpec) string {
	scheme := "http"
	if usesTLS(backend, server) {
		scheme = "https"
	}
	host := server.Host
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(server.Port))
}

func usesTLS(backend string, server config.ServerSpec) bool {
	return backend != "sd" && backend != "whisper" &&
		server.SSLCertFile != "" && server.SSLKeyFile != ""
}

func healthEndpoint(backend string) string {
	switch backend {
	case "sd", "whisper":
		return "/"
	default:
		return "/health"
	}
}

func healthTimeout(backend string, server config.ServerSpec) time.Duration {
	if server.StartupTimeout > 0 {
		return time.Duration(server.StartupTimeout) * time.Second
	}
	switch backend {
	case "sd":
		return 120 * time.Second
	case "whisper":
		return 30 * time.Second
	default:
		return 180 * time.Second
	}
}

// WaitHealthy polls the backend's health endpoint until it is ready or times out.
func WaitHealthy(ctx context.Context, backend string, server config.ServerSpec) error {
	url := ServerURL(backend, server) + healthEndpoint(backend)
	timeout := healthTimeout(backend, server)
	client := &http.Client{Timeout: 3 * time.Second}
	if usesTLS(backend, server) {
		cert, err := os.ReadFile(server.SSLCertFile)
		if err != nil {
			return fmt.Errorf("health check: read TLS certificate: %w", err)
		}
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(cert) {
			return fmt.Errorf("health check: no PEM certificates in %q", server.SSLCertFile)
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{RootCAs: roots}
		client.Transport = transport
		defer transport.CloseIdleConnections()
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastErr error
	for {
		select {
		case <-probeCtx.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if lastErr != nil {
				return fmt.Errorf("health check timed out after %.0fs at %s (raise server.startup_timeout if the model needs longer): %w", timeout.Seconds(), url, lastErr)
			}
			return fmt.Errorf("health check timed out after %.0fs at %s", timeout.Seconds(), url)
		case <-ticker.C:
			resp, err := client.Do(req)
			if err != nil {
				if probeCtx.Err() == nil {
					lastErr = err
				}
				continue
			}
			resp.Body.Close()
			// Authentication errors also indicate that the server is ready.
			if (resp.StatusCode >= 200 && resp.StatusCode < 300) ||
				resp.StatusCode == 401 || resp.StatusCode == 403 {
				return nil
			}
			lastErr = fmt.Errorf("HTTP status %d", resp.StatusCode)
		}
	}
}
