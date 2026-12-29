package cmd

import (
	"fmt"
	"os"
	"runtime"
	"slices"

	"github.com/charmbracelet/huh"
	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/launchd"
	"github.com/kiliczsh/llmconfig/internal/runner"
	"github.com/spf13/cobra"
)

func newRmCmd() *cobra.Command {
	var flagKeepFile bool
	var flagForce bool

	cmd := &cobra.Command{
		Use:               "rm [name]",
		Short:             "Remove a model config and optionally its downloaded file",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeConfigNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			appCtx := appCtxFrom(cmd.Context())
			var nameArg string
			if len(args) > 0 {
				nameArg = args[0]
			}
			name, err := pickConfig(nameArg, appCtx.ConfigDir)
			if err != nil {
				return err
			}
			p := appCtx.Printer
			r := runner.New()

			configPath, err := config.FindConfigInDir(appCtx.ConfigDir, name)
			if err != nil {
				return fmt.Errorf("model %q not found", name)
			}

			cfg, err := config.LoadFile(configPath)
			if err != nil {
				return err
			}
			config.ApplyDefaults(cfg)

			// Check not running
			ms, _ := appCtx.StateStore.Get(name)
			if ms != nil && ms.Status == "running" && r.IsAlive(ms) {
				return fmt.Errorf("model %q is running — stop it first with: llmconfig down %s", name, name)
			}

			// Determine cached file path
			var cachedFile string
			if !flagKeepFile && cfg.Model.Source != "local" && cfg.Model.File != "" {
				cachedFile, err = config.ModelPath(cfg)
				if err != nil {
					return err
				}
				if _, err := os.Stat(cachedFile); os.IsNotExist(err) {
					cachedFile = "" // not cached
				}
			}
			if cachedFile != "" {
				if user, err := otherUser(appCtx.ConfigDir, cachedFile, configPath); err != nil {
					p.Warn("keeping %s: %v", cachedFile, err)
					cachedFile = ""
				} else if user != "" {
					p.Info("keeping %s, which %s also uses", cachedFile, user)
					cachedFile = ""
				}
			}

			// A service left behind would keep trying to start the model.
			hasService := runtime.GOOS == "darwin" && launchd.Installed(name)

			// Confirmation prompt
			if !flagForce {
				msg := fmt.Sprintf("Remove model %q?", name)
				if cachedFile != "" {
					msg = fmt.Sprintf("Remove model %q and its cached GGUF file?", name)
				}
				if hasService {
					msg += " Its login service will be removed too."
				}
				var confirm bool
				if err := runForm(huh.NewForm(huh.NewGroup(
					huh.NewConfirm().
						Title(msg).
						Value(&confirm),
				))); err != nil {
					return err
				}
				if !confirm {
					p.Info("cancelled")
					return nil
				}
			}

			if hasService {
				if err := launchd.Uninstall(name); err != nil {
					return fmt.Errorf("rm: remove service: %w", err)
				}
				p.Success("removed service: %s", name)
			}

			// Remove config
			if err := os.Remove(configPath); err != nil {
				return fmt.Errorf("rm: remove config: %w", err)
			}
			p.Success("removed config: %s", configPath)

			// Remove cached file
			if cachedFile != "" {
				if err := os.Remove(cachedFile); err != nil {
					p.Warn("could not remove cached file %s: %v", cachedFile, err)
				} else {
					p.Success("removed cached file: %s", cachedFile)
				}
			}

			// Remove from state
			if err := appCtx.StateStore.Remove(name); err != nil {
				p.Warn("could not remove %q from state: %v", name, err)
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&flagKeepFile, "keep-file", false, "remove config only, keep the GGUF file in cache")
	cmd.Flags().BoolVarP(&flagForce, "yes", "y", false, "skip confirmation prompt")
	cmd.Flags().BoolVarP(&flagForce, "force", "f", false, "alias for --yes")
	return cmd
}

// otherUser returns the name of a config other than configPath that loads file.
func otherUser(configDir, file, configPath string) (string, error) {
	paths, err := config.ListConfigPaths(configDir)
	if err != nil {
		return "", err
	}
	for _, path := range paths {
		if path == configPath {
			continue
		}
		cfg, err := config.LoadFile(path)
		if err != nil {
			return "", fmt.Errorf("another config cannot be read: %w", err)
		}
		config.ApplyDefaults(cfg)
		files, err := config.ArtifactPaths(cfg)
		if err != nil {
			return "", err
		}
		if slices.Contains(files, file) {
			return cfg.Name, nil
		}
	}
	return "", nil
}
