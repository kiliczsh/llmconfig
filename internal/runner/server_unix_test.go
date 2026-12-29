//go:build !windows

package runner

import (
	"os/exec"
	"testing"
)

func TestStoppedOnRequest(t *testing.T) {
	for script, want := range map[string]bool{
		"exit 0":        true,
		"kill -TERM $$": true,
		"exit 1":        false,
		"kill -KILL $$": false,
	} {
		if got := StoppedOnRequest(exec.Command("/bin/sh", "-c", script).Run()); got != want {
			t.Errorf("%s: got %v, want %v", script, got, want)
		}
	}
}
