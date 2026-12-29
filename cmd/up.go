package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/dirs"
	"github.com/kiliczsh/llmconfig/internal/downloader"
	"github.com/kiliczsh/llmconfig/internal/hardware"
	"github.com/kiliczsh/llmconfig/internal/output"
	"github.com/kiliczsh/llmconfig/internal/runner"
	"github.com/kiliczsh/llmconfig/internal/state"
	"github.com/kiliczsh/llmconfig/pkg/llamacpp"
	"github.com/kiliczsh/llmconfig/pkg/stablediffusioncpp"
	"github.com/kiliczsh/llmconfig/pkg/whispercpp"
	"github.com/spf13/cobra"
)

func newUpCmd() *cobra.Command {
	var flagPort int
	var flagProfile string
	var flagDryRun bool
	var flagNoDownload bool
	var flagForeground bool

	cmd := &cobra.Command{
		Use:               "up [name]",
		Short:             "Start a model from its config file",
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

			// Load and validate config
			cfg, err := config.Load(name, appCtx.ConfigDir)
			if err != nil {
				return explainMissingConfig(err, name)
			}
			config.ApplyDefaults(cfg)
			if err := config.Validate(cfg); err != nil {
				return err
			}
			warnServerSystemPrompt(cfg, p)

			// Override port if specified
			if flagPort > 0 {
				cfg.Server.Port = flagPort
			}

			// Check already running
			existing, err := appCtx.StateStore.Get(name)
			if err != nil {
				return err
			}
			if existing != nil && existing.Status == "running" {
				r := runner.New()
				if r.IsAlive(existing) {
					p.Success("%s is already running at http://%s:%d (PID %d)", name, existing.Host, existing.Port, existing.PID)
					return nil
				}
			}

			// Detect hardware
			var hw *hardware.DetectionResult
			if flagProfile != "" {
				hw = profileOverride(flagProfile)
			} else {
				hw = hardware.Detect()
			}

			// Select binary based on backend. In dry-run we fall back to a
			// placeholder name so `up --dry-run` still prints a usable
			// command even on machines where the backend isn't installed.
			binaryPath, err := resolveBackendBinary(cfg.Backend)
			if err != nil {
				if !flagDryRun {
					return err
				}
				binaryPath = placeholderBinaryName(cfg.Backend)
			}

			// Resolve config → RunConfig
			rc, err := config.Resolve(cfg, hw, binaryPath)
			if err != nil {
				return err
			}

			// Dry run: print command and exit (no binary or model needed)
			if flagDryRun {
				if cfg.Mode == "interactive" {
					cliBin := runner.DeriveCLIBinary(binaryPath, cfg.Backend)
					fmt.Println(runner.FormatInteractiveArgs(cliBin, rc))
				} else {
					fmt.Println(runner.FormatArgs(binaryPath, rc))
				}
				return nil
			}

			// Serialise concurrent `up <name>` against the same model. Two
			// simultaneous callers could both Get "not running" and both spawn
			// a process; the lock ensures only one proceeds.
			release, err := appCtx.StateStore.LockModel(name)
			if err != nil {
				if errors.Is(err, state.ErrLockHeld) {
					return fmt.Errorf("%s is already being started by another llmconfig process", name)
				}
				return err
			}
			release = sync.OnceFunc(release)
			defer release()

			// Re-check state under the lock — another process may have just
			// finished starting the model between our first Get and the lock.
			if current, _ := appCtx.StateStore.Get(name); current != nil && current.Status == "running" {
				r := runner.New()
				if r.IsAlive(current) {
					p.Success("%s is already running at http://%s:%d (PID %d)", name, current.Host, current.Port, current.PID)
					return nil
				}
			}

			// Check binary exists before trying to start
			if _, err := os.Stat(binaryPath); err != nil {
				return fmt.Errorf("%s not found at %q — run: llmconfig install %s",
					filepath.Base(binaryPath), binaryPath, cfg.Backend)
			}

			if cfg.Mode != "interactive" {
				if err := checkPortFree(appCtx.StateStore, cfg); err != nil {
					return err
				}
			}

			// Download main model + any configured draft / mmproj artifacts
			// that are not already cached.
			for _, art := range neededArtifacts(cfg, rc) {
				if _, statErr := os.Stat(art.destPath); !os.IsNotExist(statErr) {
					continue
				}
				if flagNoDownload {
					hint := "download the model or remove --no-download"
					if art.source == "huggingface" && art.repo != "" {
						hint = fmt.Sprintf("run: llmconfig pull %s", art.repo)
					}
					return fmt.Errorf("%s file not found at %q (--no-download is set) — %s", art.kind, art.destPath, hint)
				}
				if art.source != "huggingface" && art.source != "url" {
					return fmt.Errorf("%s file not found at %q", art.kind, art.destPath)
				}
				if err := downloadArtifact(cmd.Context(), cfg, art, p); err != nil {
					return err
				}
			}

			// Interactive mode: run llama-cli in foreground, no state/health needed
			if cfg.Mode == "interactive" {
				p.Info("starting %s in interactive mode (profile: %s)", name, rc.ProfileName)
				r := runner.NewInteractive()
				_, err := r.Start(cmd.Context(), rc)
				return err
			}

			p.Info("starting %s (profile: %s, port: %d)", name, rc.ProfileName, cfg.Server.Port)

			if flagForeground {
				return runForeground(cmd.Context(), appCtx, rc, release)
			}

			r := runner.New()
			ms, exited, err := runner.StartAttached(context.Background(), rc)
			if err != nil {
				return fmt.Errorf("failed to start %s: %w", name, err)
			}

			// Save state before waiting for health (so ps shows it)
			if err := appCtx.StateStore.Put(ms); err != nil {
				p.Warn("could not save state: %v", err)
			}

			p.Info("waiting for %s to become ready...", name)
			if err := waitForStartedServer(cmd.Context(), appCtx.StateStore, r, ms, cfg, exited); err != nil {
				return fmt.Errorf("%s failed to start: %w", name, err)
			}

			p.Success("%s is ready at %s", name, runner.ServerURL(cfg.Backend, cfg.Server))
			return nil
		},
	}

	cmd.Flags().IntVar(&flagPort, "port", 0, "override config port")
	cmd.Flags().StringVar(&flagProfile, "profile", "", "force hardware profile (apple_silicon | nvidia | amd | cpu)")
	cmd.Flags().BoolVar(&flagDryRun, "dry-run", false, "print llama.cpp command without running")
	cmd.Flags().BoolVar(&flagNoDownload, "no-download", false, "fail if model is not cached")
	cmd.Flags().BoolVar(&flagForeground, "foreground", false, "stay attached until the server exits (for service managers)")
	_ = cmd.RegisterFlagCompletionFunc("profile", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{"apple_silicon", "nvidia", "amd", "intel_gpu", "cpu"}, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

// waitHealthyOrExit waits until the server answers, but gives up as soon as its
// process ends instead of waiting for the health check to time out.
func waitHealthyOrExit(ctx context.Context, ms *state.ModelState, cfg *config.Config, exited <-chan error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	healthy := make(chan error, 1)
	go func() { healthy <- runner.WaitHealthy(ctx, cfg.Backend, cfg.Server) }()

	exitError := func(err error) error {
		if err == nil {
			err = errors.New("exit status 0")
		}
		return fmt.Errorf("the server stopped during startup (%w) — see: llmconfig logs %s", err, ms.Name)
	}
	select {
	case err := <-exited:
		return exitError(err)
	case err := <-healthy:
		select {
		case exitErr := <-exited:
			return exitError(exitErr)
		default:
			return err
		}
	}
}

// checkPortFree reports a port conflict before anything is started, naming the
// model that holds the port when it is one of ours.
func checkPortFree(store *state.Store, cfg *config.Config) error {
	err := runner.CheckPort(cfg.Server)
	if !errors.Is(err, runner.ErrPortInUse) {
		return err
	}
	port := cfg.Server.Port
	if sf, loadErr := store.Load(); loadErr == nil {
		r := runner.New()
		for name, ms := range sf.Models {
			if ms.Port == port && ms.Status == "running" && r.IsAlive(ms) {
				return fmt.Errorf("port %d is already used by %s — stop it with: llmconfig down %s, or set another server.port in the config", port, name, name)
			}
		}
	}
	return fmt.Errorf("port %d is already used by another program — set another server.port in the config", port)
}

// runForeground starts the server and supervises it until it exits. It returns
// nil after a requested stop and an error after a crash, so that a service
// manager restarts the model only in the second case.
func runForeground(ctx context.Context, appCtx *AppContext, rc *config.RunConfig, releaseLock func()) error {
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	p, name := appCtx.Printer, rc.Config.Name

	r := runner.New()
	ms, exited, err := runner.StartAttached(context.Background(), rc)
	if err != nil {
		return fmt.Errorf("failed to start %s: %w", name, err)
	}
	if err := appCtx.StateStore.Put(ms); err != nil {
		p.Warn("could not save state: %v", err)
	}
	defer markStopped(appCtx, ms)

	finish := func(exitErr error) error {
		if runner.StoppedOnRequest(exitErr) {
			p.Info("%s stopped", name)
			return nil
		}
		return fmt.Errorf("%s exited unexpectedly: %w — see %s", name, exitErr, rc.LogFile)
	}
	stop := func() error {
		if err := r.Stop(context.WithoutCancel(ctx), ms, 10*time.Second); err != nil {
			return fmt.Errorf("stop %s: %w", name, err)
		}
		return nil
	}

	healthCtx, cancelHealth := context.WithCancel(ctx)
	defer cancelHealth()
	healthy := make(chan error, 1)
	go func() { healthy <- runner.WaitHealthy(healthCtx, rc.Config.Backend, rc.Config.Server) }()

	select {
	case exitErr := <-exited:
		return finish(exitErr)
	case <-ctx.Done():
		return stop()
	case err := <-healthy:
		if ctx.Err() != nil {
			return stop()
		}
		if err != nil {
			return errors.Join(fmt.Errorf("%s failed to start: %w", name, err), stop())
		}
	}
	releaseLock()
	p.Success("%s is ready at %s", name, runner.ServerURL(rc.Config.Backend, rc.Config.Server))

	select {
	case exitErr := <-exited:
		return finish(exitErr)
	case <-ctx.Done():
		return stop()
	}
}

// markStopped records that the process ended, unless a newer one has already
// taken over the model's entry.
func markStopped(appCtx *AppContext, ms *state.ModelState) {
	err := appCtx.StateStore.Update(func(sf *state.StateFile) error {
		if current := sf.Models[ms.Name]; current != nil && current.PID == ms.PID {
			current.Status = "stopped"
		}
		return nil
	})
	if err != nil {
		appCtx.Printer.Warn("could not save state: %v", err)
	}
}

func waitForStartedServer(ctx context.Context, store *state.Store, r runner.Runner, ms *state.ModelState, cfg *config.Config, exited <-chan error) error {
	err := waitHealthyOrExit(ctx, ms, cfg, exited)
	if err == nil {
		return nil
	}
	// The health check may have failed because the command was canceled.
	// Give the child an independent shutdown window.
	if stopErr := r.Stop(context.WithoutCancel(ctx), ms, 5*time.Second); stopErr != nil {
		return errors.Join(err, fmt.Errorf("stop model after failed startup: %w", stopErr))
	}
	ms.Status = "error"
	if putErr := store.Put(ms); putErr != nil {
		return errors.Join(err, fmt.Errorf("save failed startup state: %w", putErr))
	}
	return err
}

// warnServerSystemPrompt flags chat.system_prompt configs that will silently
// have no effect: llama-server dropped --system-prompt support upstream
// (ggml-org/llama.cpp#9811), so the field only still works in interactive
// mode (llama-cli). Server-mode callers need to send it as a "system" role
// message in their chat completion requests instead.
func warnServerSystemPrompt(cfg *config.Config, p *output.Printer) {
	if cfg.Chat.SystemPrompt == "" || cfg.Mode == "interactive" {
		return
	}
	p.Warn("chat.system_prompt is set but llama-server no longer accepts --system-prompt (removed upstream) — it will NOT be applied. Send it as a \"system\" role message in your /v1/chat/completions requests instead.")
}

func resolveBackendBinary(backend string) (string, error) {
	switch backend {
	case "sd":
		return stablediffusioncpp.FindServer()
	case "whisper":
		return whispercpp.FindServer()
	case "", "llama":
		return llamacpp.FindServer()
	default:
		return "", fmt.Errorf("unsupported backend %q", backend)
	}
}

func profileOverride(name string) *hardware.DetectionResult {
	switch name {
	case "apple_silicon":
		return &hardware.DetectionResult{Class: hardware.ClassAppleSilicon}
	case "nvidia":
		return &hardware.DetectionResult{Class: hardware.ClassNVIDIA}
	case "amd":
		return &hardware.DetectionResult{Class: hardware.ClassAMD}
	case "intel_gpu":
		return &hardware.DetectionResult{Class: hardware.ClassIntelGPU}
	default:
		return &hardware.DetectionResult{Class: hardware.ClassCPU}
	}
}

func placeholderBinaryName(backend string) string {
	switch backend {
	case "sd":
		return "sd-server"
	case "whisper":
		return "whisper-server"
	default:
		return "llama-server"
	}
}

// artifact describes one downloadable file (main model, draft, or mmproj).
type artifact struct {
	kind     string // "model" | "draft" | "mmproj"
	source   string // huggingface | url | local | ""
	repo     string
	file     string
	url      string
	destPath string
	checksum string
}

// neededArtifacts returns every resolvable artifact for the run. Callers
// still must stat each destPath to decide whether to fetch it.
func neededArtifacts(cfg *config.Config, rc *config.RunConfig) []artifact {
	var out []artifact
	if rc.ModelPath != "" {
		out = append(out, artifact{
			kind:     "model",
			source:   cfg.Model.Source,
			repo:     cfg.Model.Repo,
			file:     cfg.Model.File,
			url:      cfg.Model.URL,
			destPath: rc.ModelPath,
			checksum: cfg.Model.Checksum,
		})
	}
	if d := cfg.Model.Draft; d != nil && rc.DraftModelPath != "" {
		out = append(out, artifact{
			kind:     "draft",
			source:   d.Source,
			repo:     d.Repo,
			file:     d.File,
			destPath: rc.DraftModelPath,
		})
	}
	if m := cfg.Model.MMProj; m != nil && rc.MMProjPath != "" {
		out = append(out, artifact{
			kind:     "mmproj",
			source:   m.Source,
			repo:     m.Repo,
			file:     m.File,
			destPath: rc.MMProjPath,
		})
	}
	for _, d := range rc.ExtraDownloads {
		out = append(out, artifact{
			kind:     d.Kind,
			source:   "huggingface",
			repo:     d.Repo,
			file:     d.File,
			destPath: d.DestPath,
		})
	}
	return out
}

func downloadArtifact(ctx context.Context, cfg *config.Config, art artifact, p interface{ Info(string, ...any) }) error {
	p.Info("%s not downloaded — fetching %s...", art.kind, art.file)

	cacheDir := dirs.ExpandHome(cfg.Model.Download.ModelDir)
	if cacheDir == "" {
		cacheDir = dirs.ModelsDir()
	}

	req := &downloader.Request{
		Repo:           art.repo,
		File:           art.file,
		URL:            art.url,
		Token:          resolveToken(""),
		ModelDir:       cacheDir,
		Resume:         *cfg.Model.Download.Resume,
		Connections:    cfg.Model.Download.Connections,
		Checksum:       art.checksum,
		VerifyChecksum: *cfg.Model.Download.VerifyChecksum && art.checksum != "",
	}

	return runDownloadWithProgress(ctx, req, art.file)
}
