package cmd

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"
	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/dirs"
	"github.com/kiliczsh/llmconfig/internal/state"
	"github.com/kiliczsh/llmconfig/templates"
	"github.com/spf13/cobra"
)

// escKeyMap returns a huh KeyMap that maps both ctrl+c and esc to quit.
func escKeyMap() *huh.KeyMap {
	km := huh.NewDefaultKeyMap()
	km.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"))
	return km
}

// ErrAborted is returned when the user presses ESC or Ctrl+C to cancel a
// picker or confirmation prompt. main.go treats this as a clean exit (no
// error message, exit code 0).
var ErrAborted = errors.New("")

// abortOnEsc converts huh.ErrUserAborted (ESC / Ctrl+C) into ErrAborted so
// every huh form in the codebase exits cleanly without printing an error.
func abortOnEsc(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, huh.ErrUserAborted) {
		return ErrAborted
	}
	return err
}

// runForm runs a huh form with ESC bound to quit and converts user-abort
// into ErrAborted. All interactive forms should use this instead of
// form.Run() directly.
func runForm(form *huh.Form) error {
	return abortOnEsc(form.WithKeyMap(escKeyMap()).Run())
}

// pickRunningModel returns a model name to operate on.
// If name is non-empty it is returned as-is.
// If there is exactly one running model it is returned automatically.
// Otherwise an interactive selector is shown.
func pickRunningModel(name string, sf *state.StateFile) (string, error) {
	if name != "" {
		return name, nil
	}

	var running []string
	for n, ms := range sf.Models {
		if ms.Status == "running" {
			running = append(running, n)
		}
	}

	switch len(running) {
	case 0:
		return "", fmt.Errorf("no running models")
	case 1:
		return running[0], nil
	}

	var selected string
	opts := make([]huh.Option[string], len(running))
	for i, n := range running {
		ms := sf.Models[n]
		opts[i] = huh.NewOption(fmt.Sprintf("%s  (port %d, PID %d)", n, ms.Port, ms.PID), n)
	}

	if err := runForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Select a running model").
			Options(opts...).
			Value(&selected),
	))); err != nil {
		return "", err
	}
	return selected, nil
}

// createConfigHint follows any message that says there is no config to work on.
const createConfigHint = "create one from a template with: llmconfig init --template"

// explainMissingConfig adds the next step when a named config does not exist,
// which is easy to hit by using a template's name before running init.
func explainMissingConfig(err error, name string) error {
	if !errors.Is(err, config.ErrNotFound) {
		return err
	}
	if _, tmplErr := templates.FS.ReadFile(name + ".llmc"); tmplErr == nil {
		return fmt.Errorf("no config named %q yet — create it from the built-in template with: llmconfig init --template=%s", name, name)
	}
	return fmt.Errorf("no config named %q — see your configs with: llmconfig models, or %s", name, createConfigHint)
}

// pickConfig returns a config name to operate on.
// If name is non-empty it is returned as-is.
// If there is exactly one config it is returned automatically.
// Otherwise an interactive selector is shown.
func pickConfig(name, configDir string) (string, error) {
	if name != "" {
		return name, nil
	}

	names, err := config.ListConfigNames(configDir)
	if err != nil {
		return "", fmt.Errorf("cannot read config dir: %w", err)
	}

	switch len(names) {
	case 0:
		return "", fmt.Errorf("no model configs yet in %s — %s", configDir, createConfigHint)
	case 1:
		return names[0], nil
	}

	var selected string
	opts := make([]huh.Option[string], len(names))
	for i, n := range names {
		opts[i] = huh.NewOption(n, n)
	}

	if err := runForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[string]().
			Title("Select a model config").
			Options(opts...).
			Value(&selected),
	))); err != nil {
		return "", err
	}
	return selected, nil
}

// completeConfigNames is a cobra ValidArgsFunction that completes model config
// names from the default config directory.
func completeConfigNames(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names, err := config.ListConfigNames(dirs.ConfigDir())
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// completeRunningModels is a cobra ValidArgsFunction that completes names of
// currently running models from the state store.
func completeRunningModels(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	sf, err := state.NewStore().Load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for name, ms := range sf.Models {
		if ms.Status == "running" {
			names = append(names, name)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}
