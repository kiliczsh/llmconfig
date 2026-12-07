package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/state"
)

type interactiveRunner struct{}

// NewInteractive returns a runner that launches llama-cli in the foreground.
func NewInteractive() Runner {
	return &interactiveRunner{}
}

func (r *interactiveRunner) Start(ctx context.Context, rc *config.RunConfig) (*state.ModelState, error) {
	args := buildInteractiveArgs(rc)

	binaryPath := deriveCLIBinary(rc.BinaryPath, rc.Backend)

	cmd := exec.CommandContext(ctx, binaryPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Interactive runs in foreground — block until it exits
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w", binaryPath, err)
	}
	return nil, nil
}

func (r *interactiveRunner) Stop(_ context.Context, _ *state.ModelState, _ time.Duration) error {
	return nil // interactive process blocks; ctrl-c handled by OS
}

func (r *interactiveRunner) IsAlive(_ *state.ModelState) bool {
	return false
}

func buildInteractiveArgs(rc *config.RunConfig) []string {
	switch rc.Backend {
	case "sd":
		return buildSDArgs(rc)
	case "whisper":
		return buildWhisperArgs(rc)
	}

	// Current llama-cli starts a conversation by default.
	return appendSharedArgs([]string{"--model", rc.ModelPath}, rc, true)
}

// FormatInteractiveArgs returns the llama-cli command as a human-readable string.
func FormatInteractiveArgs(cliBin string, rc *config.RunConfig) string {
	args := buildInteractiveArgs(rc)
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, cliBin)
	for _, a := range args {
		if containsSpace(a) {
			parts = append(parts, fmt.Sprintf("%q", a))
		} else {
			parts = append(parts, a)
		}
	}
	return joinArgs(parts)
}

func containsSpace(s string) bool {
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' {
			return true
		}
	}
	return false
}

func joinArgs(parts []string) string {
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += " "
		}
		result += p
	}
	return result
}

// DeriveCLIBinary is the exported version for use in cmd/.
func DeriveCLIBinary(serverBin, backend string) string {
	return deriveCLIBinary(serverBin, backend)
}

// deriveCLIBinary replaces the server binary name with the CLI binary name.
func deriveCLIBinary(serverBin, backend string) string {
	var serverName, cliName string
	switch backend {
	case "whisper":
		serverName = "whisper-server"
		cliName = "whisper-cli"
	case "sd":
		serverName = "sd-server"
		cliName = "sd-cli"
	default:
		serverName = "llama-server"
		cliName = "llama-cli"
	}

	if serverBin == "" || serverBin == serverName {
		if path, err := exec.LookPath(cliName); err == nil {
			return path
		}
		return cliName
	}
	// Replace last segment
	for i := len(serverBin) - 1; i >= 0; i-- {
		if serverBin[i] == '/' || serverBin[i] == '\\' {
			dir := serverBin[:i+1]
			name := serverBin[i+1:]
			if name == serverName || name == serverName+".exe" {
				cli := dir + cliName
				if name == serverName+".exe" {
					cli += ".exe"
				}
				return cli
			}
			break
		}
	}
	if path, err := exec.LookPath(cliName); err == nil {
		return path
	}
	return cliName
}
