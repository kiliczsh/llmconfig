package cmd

import (
	"fmt"
	"os"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
	"github.com/kiliczsh/llmconfig/internal/hardware"
	"github.com/kiliczsh/llmconfig/internal/output"
	"github.com/kiliczsh/llmconfig/pkg/llamacpp"
	"github.com/kiliczsh/llmconfig/pkg/stablediffusioncpp"
	"github.com/kiliczsh/llmconfig/pkg/whispercpp"
	"github.com/mattn/go-isatty"
	"github.com/spf13/cobra"
)

func newInstallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install AI inference binaries (llama, sd, whisper)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newInstallLlamaCmd(),
		newInstallSdCmd(),
		newInstallWhisperCmd(),
	)
	return cmd
}

func newInstallLlamaCmd() *cobra.Command {
	var flagBackend string
	var flagFile string
	var flagVersion string

	cmd := &cobra.Command{
		Use:   "llama",
		Short: "Install llama.cpp (llama-server, llama-cli)",
		RunE: func(cmd *cobra.Command, args []string) error {
			p := appCtxFrom(cmd.Context()).Printer

			if flagFile != "" {
				p.Info("extracting %s...", flagFile)
				p.Info("dest:       %s", llamacpp.BinDir())
				if err := llamacpp.Extract(flagFile); err != nil {
					return err
				}
				p.Success("llama.cpp installed to %s", llamacpp.BinDir())
				p.Success("run: llmconfig llama --version")
				return nil
			}

			backend := resolvedBackend(flagBackend, true)
			p.Info("fetching llama.cpp release info...")
			var (
				rel *llamacpp.GithubRelease
				err error
			)
			if flagVersion != "" {
				rel, err = llamacpp.ReleaseByTag(flagVersion)
			} else {
				rel, err = llamacpp.LatestRelease()
			}
			if err != nil {
				return err
			}
			asset, err := llamacpp.PickAsset(rel, backend)
			if err != nil {
				return err
			}
			p.Info("release: %s", rel.TagName)
			p.Info("asset:   %s (%s)", asset.Name, humanize.Bytes(uint64(asset.Size)))
			p.Info("dest:    %s", llamacpp.BinDir())

			assets := []*llamacpp.GithubAsset{asset}
			if runtime.GOOS == "windows" {
				if _, suffix, ok := strings.Cut(strings.ToLower(asset.Name), "bin-win-cuda-"); ok {
					for i := range rel.Assets {
						name := strings.ToLower(rel.Assets[i].Name)
						if strings.HasPrefix(name, "cudart-") && strings.HasSuffix(name, "bin-win-cuda-"+suffix) {
							assets = append(assets, &rel.Assets[i])
							break
						}
					}
				}
			}
			for _, item := range assets {
				if err := runBinInstallWithProgress(item.Name, item.Size, func(onProgress func(int64, int64)) error {
					return llamacpp.Install(item, onProgress)
				}, func() {}); err != nil {
					return err
				}
			}
			p.Success("llama.cpp installed to %s", llamacpp.BinDir())
			p.Success("run: llmconfig llama --version")
			return nil
		},
	}
	cmd.Flags().StringVar(&flagBackend, "backend", "", "backend: cuda | metal | cpu (default: auto-detect)")
	cmd.Flags().StringVar(&flagFile, "file", "", "install from local zip instead of downloading")
	cmd.Flags().StringVar(&flagVersion, "version", "", "install a specific release tag (default: latest)")
	return cmd
}

func newInstallSdCmd() *cobra.Command {
	var flagBackend string
	var flagFile string
	var flagVersion string

	cmd := &cobra.Command{
		Use:   "sd",
		Short: "Install stable-diffusion.cpp (sd-cli, sd-server)",
		RunE: func(cmd *cobra.Command, args []string) error {
			p := appCtxFrom(cmd.Context()).Printer

			if flagFile != "" {
				p.Info("extracting %s...", flagFile)
				p.Info("dest:       %s", stablediffusioncpp.BinDir())
				if err := stablediffusioncpp.Extract(flagFile); err != nil {
					return err
				}
				p.Success("stable-diffusion.cpp installed to %s", stablediffusioncpp.BinDir())
				p.Success("run: llmconfig sd --version")
				return nil
			}

			backend := resolvedBackend(flagBackend, false)
			p.Info("fetching stable-diffusion.cpp release info...")
			var (
				rel *stablediffusioncpp.GithubRelease
				err error
			)
			if flagVersion != "" {
				rel, err = stablediffusioncpp.ReleaseByTag(flagVersion)
			} else {
				rel, err = stablediffusioncpp.LatestRelease()
			}
			if err != nil {
				return err
			}
			asset, err := stablediffusioncpp.PickAsset(rel, backend)
			if err != nil {
				return err
			}
			p.Info("release: %s", rel.TagName)
			p.Info("asset:   %s (%s)", asset.Name, humanize.Bytes(uint64(asset.Size)))
			p.Info("dest:    %s", stablediffusioncpp.BinDir())

			assets := []*stablediffusioncpp.GithubAsset{asset}
			if runtime.GOOS == "windows" {
				if _, suffix, ok := strings.Cut(strings.ToLower(asset.Name), "bin-win-cuda"); ok {
					for i := range rel.Assets {
						name := strings.ToLower(rel.Assets[i].Name)
						if strings.HasPrefix(name, "cudart-") && strings.HasPrefix(name, "cudart-sd-bin-win-cu"+suffix) {
							assets = append(assets, &rel.Assets[i])
							break
						}
					}
				}
			}
			for _, item := range assets {
				if err := runBinInstallWithProgress(item.Name, item.Size, func(onProgress func(int64, int64)) error {
					return stablediffusioncpp.Install(item, onProgress)
				}, func() {}); err != nil {
					return err
				}
			}
			p.Success("stable-diffusion.cpp installed to %s", stablediffusioncpp.BinDir())
			p.Success("run: llmconfig sd --version")
			return nil
		},
	}
	cmd.Flags().StringVar(&flagBackend, "backend", "", "backend: cuda | metal | cpu (default: auto-detect)")
	cmd.Flags().StringVar(&flagFile, "file", "", "install from local zip instead of downloading")
	cmd.Flags().StringVar(&flagVersion, "version", "", "install a specific release tag (default: latest)")
	return cmd
}

func newInstallWhisperCmd() *cobra.Command {
	var flagBackend string
	var flagFile string
	var flagVersion string
	var flagYes bool

	cmd := &cobra.Command{
		Use:   "whisper",
		Short: "Install whisper.cpp (whisper-cli, whisper-server)",
		RunE: func(cmd *cobra.Command, args []string) error {
			p := appCtxFrom(cmd.Context()).Printer

			if flagFile != "" {
				p.Info("extracting %s...", flagFile)
				p.Info("dest:       %s", whispercpp.BinDir())
				if err := whispercpp.Extract(flagFile); err != nil {
					return err
				}
				p.Success("whisper.cpp installed to %s", whispercpp.BinDir())
				p.Success("run: llmconfig whisper --version")
				return nil
			}

			if runtime.GOOS == "darwin" {
				return installWhisperHomebrew(p, flagBackend, flagVersion, flagYes)
			}

			backend := resolvedBackend(flagBackend, false)
			p.Info("fetching whisper.cpp release info...")
			var (
				rel *whispercpp.GithubRelease
				err error
			)
			if flagVersion != "" {
				rel, err = whispercpp.ReleaseByTag(flagVersion)
			} else {
				rel, err = whispercpp.LatestRelease()
			}
			if err != nil {
				return err
			}
			asset, err := whispercpp.PickAsset(rel, backend)
			if err != nil {
				return err
			}
			p.Info("release: %s", rel.TagName)
			p.Info("asset:   %s (%s)", asset.Name, humanize.Bytes(uint64(asset.Size)))
			p.Info("dest:    %s", whispercpp.BinDir())

			return runBinInstallWithProgress(asset.Name, asset.Size, func(onProgress func(int64, int64)) error {
				return whispercpp.Install(asset, onProgress)
			}, func() {
				p.Success("whisper.cpp installed to %s", whispercpp.BinDir())
				p.Success("run: llmconfig whisper --version")
			})
		},
	}
	cmd.Flags().StringVar(&flagBackend, "backend", "", "backend: cuda | cpu (default: auto-detect)")
	cmd.Flags().StringVar(&flagFile, "file", "", "install from local zip instead of downloading")
	cmd.Flags().StringVar(&flagVersion, "version", "", "install a specific release tag (default: latest)")
	cmd.Flags().BoolVarP(&flagYes, "yes", "y", false, "macOS: run Homebrew without asking")
	return cmd
}

// installWhisperHomebrew handles macOS, where upstream has no executables to
// download. Homebrew changes the system outside ~/.llmconfig, so it asks first.
func installWhisperHomebrew(p *output.Printer, backend, version string, yes bool) error {
	if version != "" || (backend != "" && backend != "metal") {
		return fmt.Errorf("--version and --backend are not supported on macOS: whisper.cpp comes from Homebrew, with Metal enabled")
	}
	if path, err := whispercpp.FindServer(); err == nil {
		p.Success("whisper.cpp is already installed: %s", path)
		p.Info("to update a Homebrew install: brew upgrade %s", whispercpp.HomebrewFormula)
		return nil
	}
	brew, err := whispercpp.FindHomebrew()
	if err != nil {
		return err
	}
	if !yes {
		if !isatty.IsTerminal(os.Stdin.Fd()) {
			return fmt.Errorf("whisper.cpp is installed with Homebrew on macOS — run: brew install %s, or pass --yes", whispercpp.HomebrewFormula)
		}
		confirm := true
		if err := runForm(huh.NewForm(huh.NewGroup(
			huh.NewConfirm().
				Title(fmt.Sprintf("Run `brew install %s`?", whispercpp.HomebrewFormula)).
				Value(&confirm),
		))); err != nil {
			return err
		}
		if !confirm {
			p.Info("cancelled")
			return nil
		}
	}
	if err := whispercpp.InstallHomebrew(brew); err != nil {
		return err
	}
	p.Success("whisper.cpp installed with Homebrew")
	p.Success("run: llmconfig whisper --version")
	return nil
}

// resolvedBackend auto-detects backend when flagBackend is empty.
// withMetal: llama supports Metal on Apple Silicon, sd/whisper do not.
func resolvedBackend(flagBackend string, withMetal bool) string {
	if flagBackend != "" {
		return flagBackend
	}
	hw := hardware.Detect()
	switch hw.Class {
	case hardware.ClassNVIDIA:
		return "cuda"
	case hardware.ClassAppleSilicon:
		if withMetal {
			return "metal"
		}
	}
	return "cpu"
}

// ── Binary install progress TUI ───────────────────────────────────────────────

type binDoneMsg struct{ err error }
type binProgressMsg struct{ downloaded, total int64 }

type binProgressModel struct {
	label      string
	downloaded int64
	total      int64
	done       bool
	err        error
}

func (m binProgressModel) Init() tea.Cmd { return nil }

func (m binProgressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case binProgressMsg:
		m.downloaded = msg.downloaded
		m.total = msg.total
	case binDoneMsg:
		m.err = msg.err
		m.done = true
		return m, tea.Quit
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.err = fmt.Errorf("cancelled")
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m binProgressModel) View() string {
	if m.done {
		if m.err != nil {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render("✗ "+m.err.Error()) + "\n"
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render("✓ installed: "+m.label) + "\n"
	}
	if m.total > 0 {
		pct := float64(m.downloaded) / float64(m.total) * 100
		return fmt.Sprintf("  downloading %s  %.0f%%  %s / %s\n",
			m.label, pct,
			humanize.Bytes(uint64(m.downloaded)),
			humanize.Bytes(uint64(m.total)))
	}
	return fmt.Sprintf("  downloading %s  %s\n", m.label, humanize.Bytes(uint64(m.downloaded)))
}

func runBinInstallWithProgress(label string, size int64, fn func(func(int64, int64)) error, onSuccess func()) error {
	if !isatty.IsTerminal(os.Stdin.Fd()) {
		fmt.Printf("  downloading %s...\n", label)
		if err := fn(func(downloaded, total int64) {}); err != nil {
			return err
		}
		onSuccess()
		return nil
	}

	prog := tea.NewProgram(binProgressModel{label: label, total: size})
	go func() {
		err := fn(func(downloaded, total int64) {
			prog.Send(binProgressMsg{downloaded: downloaded, total: total})
		})
		prog.Send(binDoneMsg{err: err})
	}()
	finalModel, err := prog.Run()
	if err != nil {
		return err
	}
	m := finalModel.(binProgressModel)
	if m.err != nil {
		return m.err
	}
	onSuccess()
	return nil
}
