package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/launchd"
	"github.com/kiliczsh/llmconfig/internal/runner"
	"github.com/spf13/cobra"
)

// servicePath covers both Homebrew prefixes. launchd's default PATH does not,
// so backends installed with brew would not be found.
const servicePath = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"

func newServiceCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "service",
		Short: "Start models at login and restart them after a crash (macOS)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(newServiceInstallCmd(), newServiceUninstallCmd(), newServiceListCmd())
	return cmd
}

func requireLaunchd() error {
	if runtime.GOOS != "darwin" {
		return errors.New("service uses launchd and is only available on macOS")
	}
	return nil
}

func newServiceInstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "install <name>",
		Short:             "Run a model as a login service and start it now",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeConfigNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireLaunchd(); err != nil {
				return err
			}
			appCtx := appCtxFrom(cmd.Context())
			p, name := appCtx.Printer, args[0]

			// Catch problems here: under launchd they only show up in a log.
			cfg, err := config.Load(name, appCtx.ConfigDir)
			if err != nil {
				return explainMissingConfig(err, name)
			}
			config.ApplyDefaults(cfg)
			if err := config.Validate(cfg); err != nil {
				return err
			}
			if cfg.Mode == "interactive" {
				return fmt.Errorf("%s uses interactive mode — a service needs mode: server", name)
			}
			if _, err := resolveBackendBinary(cfg.Backend); err != nil {
				return err
			}
			ms, err := appCtx.StateStore.Get(name)
			if err != nil {
				return err
			}
			if ms != nil && ms.Status == "running" && runner.New().IsAlive(ms) && !launchd.Loaded(name) {
				return fmt.Errorf("%s is already running — stop it first with: llmconfig down %s", name, name)
			}

			exe, err := os.Executable()
			if err != nil {
				return fmt.Errorf("service: locate llmconfig: %w", err)
			}
			agent := launchd.Agent{
				Name:    name,
				Args:    []string{exe, "up", name, "--foreground", "--no-color"},
				Env:     map[string]string{"PATH": servicePath},
				LogFile: filepath.Join(appCtx.LogDir, name+".service.log"),
			}
			if flagConfigDir != "" {
				dir, err := filepath.Abs(flagConfigDir)
				if err != nil {
					return err
				}
				agent.Args = append(agent.Args, "--config-dir", dir)
			} else if dir := os.Getenv("LLMCONFIG_CONFIG_DIR"); dir != "" {
				dir, err := filepath.Abs(dir)
				if err != nil {
					return err
				}
				agent.Env["LLMCONFIG_CONFIG_DIR"] = dir
			}
			if agent.LogFile, err = filepath.Abs(agent.LogFile); err != nil {
				return err
			}

			path, err := launchd.Install(agent)
			if err != nil {
				return err
			}
			p.Success("%s now starts at login", name)
			p.Info("service: %s", path)
			p.Info("log:     %s", agent.LogFile)
			p.Info("it is loading in the background — check with: llmconfig ps")
			return nil
		},
	}
}

func newServiceUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "uninstall <name>",
		Short:             "Stop a model's service and remove it",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeServices,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireLaunchd(); err != nil {
				return err
			}
			if err := launchd.Uninstall(args[0]); err != nil {
				return err
			}
			appCtxFrom(cmd.Context()).Printer.Success("removed the service for %s", args[0])
			return nil
		},
	}
}

func newServiceListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List installed services",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireLaunchd(); err != nil {
				return err
			}
			appCtx := appCtxFrom(cmd.Context())
			names, err := launchd.List()
			if err != nil {
				return err
			}
			if len(names) == 0 {
				appCtx.Printer.Info("no services installed")
				return nil
			}
			sf, err := reconcileLiveness(appCtx.StateStore, runner.New(), appCtx.Printer)
			if err != nil {
				return err
			}
			rows := make([][]string, len(names))
			for i, name := range names {
				status := "stopped"
				if ms := sf.Models[name]; ms != nil {
					status = ms.Status
				}
				rows[i] = []string{name, status}
			}
			appCtx.Printer.Table([]string{"NAME", "STATUS"}, rows)
			return nil
		},
	}
}

func completeServices(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	names, _ := launchd.List()
	return names, cobra.ShellCompDirectiveNoFileComp
}
