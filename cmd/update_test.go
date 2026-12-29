package cmd

import "testing"

func TestIsHomebrewPath(t *testing.T) {
	for path, want := range map[string]bool{
		"/opt/homebrew/Cellar/llmconfig/2.0.0/bin/llmconfig": true,
		"/usr/local/Cellar/llmconfig/2.0.0/bin/llmconfig":    true,
		"/usr/local/bin/llmconfig":                           false,
		"/Users/me/.local/bin/llmconfig":                     false,
	} {
		if got := isHomebrewPath(path); got != want {
			t.Errorf("isHomebrewPath(%q) = %v, want %v", path, got, want)
		}
	}
}
