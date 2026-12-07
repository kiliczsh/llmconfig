package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyCacheDirResolvesModelPath(t *testing.T) {
	for _, tc := range []struct {
		name, override, want string
	}{
		{"legacy path", "", "old-cache"},
		{"canonical path takes precedence", "    model_dir: new-cache\n", "new-cache"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "model.llmc")
			data := "model:\n  source: huggingface\n  file: model.gguf\n  download:\n    cache_dir: old-cache\n" + tc.override
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ApplyDefaults(cfg)
			resolved, err := resolveModelPath(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if want := filepath.Join(tc.want, "model.gguf"); resolved != want {
				t.Fatalf("resolved path = %q, want %q", resolved, want)
			}
		})
	}
}
