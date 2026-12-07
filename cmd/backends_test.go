package cmd

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/output"
)

func TestRemovedBackendsAreRejected(t *testing.T) {
	for _, backend := range []string{"ik_llama", "prism_llama"} {
		t.Run(backend, func(t *testing.T) {
			install := newInstallCmd()
			install.SetArgs([]string{backend})
			install.SetOut(io.Discard)
			install.SetErr(io.Discard)
			if err := install.Execute(); err == nil || !strings.Contains(err.Error(), "unknown command") {
				t.Fatalf("install %s returned %v, want unknown command", backend, err)
			}

			cfg := &config.Config{
				Version: 1,
				Name:    "test-model",
				Backend: backend,
				Model:   config.ModelSpec{Source: "huggingface", Repo: "example/model", File: "model.gguf"},
			}
			config.ApplyDefaults(cfg)
			if err := config.Validate(cfg); err == nil || !strings.Contains(err.Error(), "backend \""+backend+"\" is invalid") {
				t.Fatalf("validate backend %s returned %v, want invalid backend", backend, err)
			}
		})
	}
}

func TestBonsaiTemplateUsesStockLlama(t *testing.T) {
	const name = "ternary-bonsai-2-27b"
	dir := t.TempDir()
	init := newInitCmd()
	init.SetArgs([]string{"--template=" + name})
	ctx := context.WithValue(context.Background(), contextKey{}, &AppContext{
		ConfigDir: dir,
		Printer:   &output.Printer{NoColor: true},
	})
	if err := init.ExecuteContext(ctx); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.LoadFile(filepath.Join(dir, name+".llmc"))
	if err != nil {
		t.Fatal(err)
	}
	config.ApplyDefaults(cfg)
	if err := config.Validate(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != "llama" || cfg.Model.File != "Ternary-Bonsai-2-27B-Q2_0.gguf" {
		t.Fatalf("Bonsai config selects backend %q and model %q, want stock llama with Q2_0 weights", cfg.Backend, cfg.Model.File)
	}
}
