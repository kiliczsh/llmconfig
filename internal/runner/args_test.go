package runner

import (
	"slices"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/config"
	"gopkg.in/yaml.v3"
)

func TestBuildArgsServerParallel(t *testing.T) {
	for _, tc := range []struct {
		name, backend, serverYAML, want string
	}{
		{"llama omitted", "llama", "server: {}", ""},
		{"llama zero", "llama", "server: {parallel: 0}", ""},
		{"llama one", "llama", "server: {parallel: 1}", "1"},
		{"llama four", "llama", "server: {parallel: 4}", "4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{Backend: tc.backend}
			if err := yaml.Unmarshal([]byte(tc.serverYAML), cfg); err != nil {
				t.Fatal(err)
			}
			config.ApplyDefaults(cfg)
			args := BuildArgs(&config.RunConfig{
				Config:  cfg,
				Backend: tc.backend,
				Profile: cfg.HardwareProfiles.NVIDIA,
			})
			var parallel string
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "--parallel" {
					parallel = args[i+1]
					break
				}
			}
			if parallel != tc.want {
				t.Fatalf("--parallel = %q, want %q (empty means omitted)", parallel, tc.want)
			}
		})
	}
}

func TestLlamaDRYWindow(t *testing.T) {
	for _, tc := range []struct {
		name string
		yaml string
		want string
	}{
		{"backend default", "", ""},
		{"disabled", "dry_penalty_last_n: 0", "0"},
		{"explicit window", "dry_penalty_last_n: 128", "128"},
		{"full context", "dry_penalty_last_n: -1", "8192"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{}
			data := "context: {n_ctx: 8192}\nsampling:\n  dry_multiplier: 0.8\n  " + tc.yaml
			if err := yaml.Unmarshal([]byte(data), cfg); err != nil {
				t.Fatal(err)
			}
			config.ApplyDefaults(cfg)
			args := BuildArgs(&config.RunConfig{Config: cfg})
			if !slices.Contains(args, "--dry-multiplier") {
				t.Fatal("DRY multiplier omitted")
			}
			i := slices.Index(args, "--dry-penalty-last-n")
			if tc.want == "" {
				if i >= 0 {
					t.Fatal("backend DRY default overridden")
				}
			} else if i < 0 || i+1 >= len(args) || args[i+1] != tc.want {
				t.Fatalf("--dry-penalty-last-n arguments = %v, want %s", args, tc.want)
			}
		})
	}
}

func TestLlamaServerCORSOrigins(t *testing.T) {
	cfg := &config.Config{Server: config.ServerSpec{
		CORSOrigins: []string{"https://example.com", "http://localhost:3000"},
	}}
	config.ApplyDefaults(cfg)
	args := BuildArgs(&config.RunConfig{Config: cfg})
	i := slices.Index(args, "--cors-origins")
	if i < 0 || i+1 >= len(args) || args[i+1] != "https://example.com,http://localhost:3000" {
		t.Fatalf("expected one comma-separated CORS list in %v", args)
	}
	if slices.Contains(args, "--cors") {
		t.Fatal("removed --cors option is still emitted")
	}
}

func TestLlamaInteractiveUsesDefaultConversation(t *testing.T) {
	cfg := &config.Config{Mode: "interactive"}
	config.ApplyDefaults(cfg)
	args := buildInteractiveArgs(&config.RunConfig{Config: cfg, ModelPath: "chat.gguf"})
	if len(args) < 2 || args[0] != "--model" || args[1] != "chat.gguf" {
		t.Fatalf("missing model arguments: %v", args)
	}
	if slices.Contains(args, "--conversation") || slices.Contains(args, "--single-turn") {
		t.Fatalf("interactive mode overrides default chat behavior: %v", args)
	}
}
