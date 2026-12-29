package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGatewayKey(t *testing.T) {
	dir := t.TempDir()
	good, empty := filepath.Join(dir, "good"), filepath.Join(dir, "empty")
	if err := os.WriteFile(good, []byte("k1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, []byte("\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		host, file, key string
		wantErr         bool
	}{
		{"127.0.0.1", "", "", false},
		{"localhost", "", "", false},
		{"::1", "", "", false},
		{"0.0.0.0", "", "", true},
		{"", "", "", true},
		{"192.168.1.5", "", "", true},
		{"0.0.0.0", good, "k1", false},
		{"0.0.0.0", empty, "", true},
		{"127.0.0.1", filepath.Join(dir, "missing"), "", true},
	} {
		key, err := gatewayKey(tc.host, tc.file)
		if key != tc.key || (err != nil) != tc.wantErr {
			t.Errorf("gatewayKey(%q, %q) = %q, %v", tc.host, tc.file, key, err)
		}
	}
}
