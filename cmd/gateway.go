package cmd

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/kiliczsh/llmconfig/internal/dirs"
	"github.com/kiliczsh/llmconfig/internal/gateway"
	"github.com/spf13/cobra"
)

func newGatewayCmd() *cobra.Command {
	var port int
	var host, apiKeyFile string

	cmd := &cobra.Command{
		Use:   "gateway",
		Short: "Start a unified API gateway for all running models",
		Long: `Start a single OpenAI-compatible endpoint that routes requests
to the correct model based on the "model" parameter.

Example:
  llmconfig gateway --port 4000

It is reachable only from this computer unless --host says otherwise. Opening it
to the network requires --api-key-file.

  curl http://localhost:4000/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d '{"model":"llama3","messages":[{"role":"user","content":"hello"}]}'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			appCtx := appCtxFrom(cmd.Context())
			apiKey, err := gatewayKey(host, apiKeyFile)
			if err != nil {
				return err
			}
			proxy := gateway.New(appCtx.StateStore, apiKey)
			ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
			if err != nil {
				return fmt.Errorf("gateway: %w", err)
			}
			appCtx.Printer.Info("gateway listening on http://%s", ln.Addr())
			return http.Serve(ln, proxy.Handler())
		},
	}

	cmd.Flags().IntVarP(&port, "port", "p", 4000, "port to listen on")
	cmd.Flags().StringVar(&host, "host", "127.0.0.1", "address to listen on (0.0.0.0 for the whole network)")
	cmd.Flags().StringVar(&apiKeyFile, "api-key-file", "", "file with the key clients must send as a bearer token")
	return cmd
}

// gatewayKey reads the API key and refuses to expose the gateway without one.
func gatewayKey(host, keyFile string) (string, error) {
	if keyFile == "" {
		if !isLoopback(host) {
			return "", fmt.Errorf("listening on %q makes every running model available to the network — set --api-key-file as well", host)
		}
		return "", nil
	}
	data, err := os.ReadFile(dirs.ExpandHome(keyFile))
	if err != nil {
		return "", fmt.Errorf("gateway: read API key: %w", err)
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", fmt.Errorf("gateway: %s is empty", keyFile)
	}
	return key, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
