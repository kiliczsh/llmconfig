package launchd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlist(t *testing.T) {
	a := Agent{
		Name:    "gemma",
		Args:    []string{"/opt/llmconfig", "up", "a<b>&c", "--foreground"},
		Env:     map[string]string{"PATH": "/usr/bin:/bin"},
		LogFile: "/tmp/gemma.log",
	}
	data := a.Plist()
	if !strings.Contains(string(data), "a&lt;b&gt;&amp;c") {
		t.Fatalf("arguments are not escaped:\n%s", data)
	}
	plutil, err := exec.LookPath("plutil")
	if err != nil {
		t.Skip("plutil is only available on macOS")
	}
	path := filepath.Join(t.TempDir(), "a.plist")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"Label":                    "com.github.kiliczsh.llmconfig.gemma",
		"ProgramArguments.2":       "a<b>&c",
		"RunAtLoad":                "true",
		"KeepAlive.SuccessfulExit": "false",
	} {
		out, err := exec.Command(plutil, "-extract", key, "raw", "-o", "-", path).CombinedOutput()
		if got := strings.TrimSpace(string(out)); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", key, got, err, want)
		}
	}
}

func TestPlistPathRejectsUnsafeNames(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../x", "a/b", ".hidden"} {
		if _, err := plistPath(name); err == nil {
			t.Errorf("plistPath(%q) should fail", name)
		}
	}
}
