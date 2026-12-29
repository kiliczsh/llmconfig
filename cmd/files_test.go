package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReferencedFiles(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LLMCONFIG_CONFIG_DIR", base)
	configs, models, custom := filepath.Join(base, "configs"), filepath.Join(base, "models"), filepath.Join(base, "custom")

	writeFile(t, filepath.Join(configs, "image.llmc"), `
version: 1
name: image
backend: sd
model: {source: huggingface, repo: a/b, file: main.gguf}
sd: {vae: "hf://a/b/sub/vae.safetensors", t5xxl: "`+filepath.ToSlash(filepath.Join(models, "t5.gguf"))+`"}
`)
	chat := `
version: 1
name: chat
model:
  source: huggingface
  repo: a/b
  file: chat.gguf
  download: {model_dir: "` + filepath.ToSlash(custom) + `"}
`
	writeFile(t, filepath.Join(configs, "chat.llmc"), chat)
	writeFile(t, filepath.Join(custom, "chat.gguf"), "x")

	refs, err := referencedFiles(configs)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		filepath.Join(models, "main.gguf"),
		filepath.Join(models, "sub", "vae.safetensors"),
		filepath.Join(models, "t5.gguf"),
		filepath.Join(custom, "chat.gguf"),
	} {
		if len(refs[want]) == 0 {
			t.Errorf("%s is not marked as used; have %v", want, refs)
		}
	}
	if more, _ := filesElsewhere(refs, models); !slices.ContainsFunc(more, func(e modelFileEntry) bool { return e.path == filepath.Join(custom, "chat.gguf") }) {
		t.Errorf("custom folder is not listed: %v", more)
	}

	file, chatConfig := filepath.Join(custom, "chat.gguf"), filepath.Join(configs, "chat.llmc")
	if user, err := otherUser(configs, file, chatConfig); err != nil || user != "" {
		t.Errorf("otherUser without sharing = %q, %v", user, err)
	}
	writeFile(t, filepath.Join(configs, "copy.llmc"), chat)
	if user, err := otherUser(configs, file, chatConfig); err != nil || user != "chat" {
		t.Errorf("otherUser with sharing = %q, %v", user, err)
	}

	writeFile(t, filepath.Join(configs, "broken.llmc"), "model: [")
	if _, err := referencedFiles(configs); err == nil {
		t.Error("an unreadable config must stop the scan")
	}
}
