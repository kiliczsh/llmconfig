package config

import (
	"os"
	"path/filepath"
	"strings"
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

func TestSDValidationReportsObsoleteSettings(t *testing.T) {
	cfg := &Config{
		Version: 1,
		Name:    "test",
		Backend: "sd",
		Model:   ModelSpec{Source: "huggingface", Repo: "example/model", File: "model.gguf"},
		SD:      SDSpec{Mode: "adetailer", PhotoMaker: "photo.gguf", HighNoiseCFGScale: 5, StreamLayers: true},
	}
	ApplyDefaults(cfg)
	err := Validate(cfg)
	if err == nil {
		t.Fatal("obsolete SD settings were accepted")
	}
	for _, want := range []string{`sd.mode "adetailer"`, "sd.photo_maker", "sd.high_noise_cfg_scale", "DGL", "sd.stream_layers", "sd.max_vram"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("validation error is missing %q: %v", want, err)
		}
	}
	cfg.SD = SDSpec{Mode: "vid_gen", HighNoiseSteps: 4}
	if err := Validate(cfg); err != nil {
		t.Fatalf("supported video settings rejected: %v", err)
	}
}
