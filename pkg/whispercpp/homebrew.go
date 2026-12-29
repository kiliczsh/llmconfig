package whispercpp

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// HomebrewFormula provides whisper-cli and whisper-server with Metal support.
// Upstream releases contain no macOS executables.
const HomebrewFormula = "whisper-cpp"

// FindHomebrew returns the path to brew, also checking its standard prefixes
// because a fresh install may not be on PATH yet.
func FindHomebrew() (string, error) {
	if path, err := exec.LookPath("brew"); err == nil {
		return path, nil
	}
	for _, path := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", errors.New("whisper.cpp publishes no macOS binaries, so llmconfig installs it with Homebrew, which was not found — install it from https://brew.sh and try again")
}

// InstallHomebrew installs whisper.cpp with brew and confirms that the server
// binary can be found afterwards.
func InstallHomebrew(brew string) error {
	cmd := exec.Command(brew, "install", HomebrewFormula)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("install: brew install %s: %w", HomebrewFormula, err)
	}
	if _, err := FindServer(); err != nil {
		return errors.New("install: Homebrew finished, but whisper-server is not on PATH — run `brew shellenv` and follow its output")
	}
	return nil
}
