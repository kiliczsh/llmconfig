package whispercpp

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstallHomebrew(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as brew")
	}
	for _, tc := range []struct {
		name, script string
		wantErr      bool
	}{
		{"installs server", `[ "$*" = "install whisper-cpp" ] && : > "${0%/*}/whisper-server" && /bin/chmod +x "${0%/*}/whisper-server"`, false},
		{"brew fails", "exit 1", true},
		{"server missing", "exit 0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			t.Setenv("PATH", dir)
			brew := filepath.Join(dir, "brew")
			if err := os.WriteFile(brew, []byte("#!/bin/sh\n"+tc.script+"\n"), 0755); err != nil {
				t.Fatal(err)
			}
			found, err := FindHomebrew()
			if err != nil || found != brew {
				t.Fatalf("FindHomebrew = %q, %v", found, err)
			}
			if err := InstallHomebrew(brew); (err != nil) != tc.wantErr {
				t.Fatalf("InstallHomebrew error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
