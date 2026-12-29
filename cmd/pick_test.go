package cmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/kiliczsh/llmconfig/internal/config"
)

func TestMissingConfigMessages(t *testing.T) {
	dir := t.TempDir()
	if _, err := pickConfig("", dir); err == nil || !strings.Contains(err.Error(), "llmconfig init --template") {
		t.Errorf("empty config dir: %v", err)
	}
	for name, want := range map[string]string{
		"gpt-oss":  "llmconfig init --template=gpt-oss",
		"my-model": "llmconfig models",
	} {
		_, err := config.Load(name, dir)
		if err = explainMissingConfig(err, name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want a mention of %q", name, err, want)
		}
	}
	other := errors.New("parse error")
	if got := explainMissingConfig(other, "gpt-oss"); got != other {
		t.Errorf("unrelated error was changed to %v", got)
	}
}
