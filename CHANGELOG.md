# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

_Nothing yet._

## [2.1.0] - 2026-12-29

### Upgrade notes
- `gateway` now accepts connections only from the same computer. To serve other
  devices, start it with `--host 0.0.0.0 --api-key-file <file>` and send the key
  as a bearer token. Earlier versions were open to the whole network without
  authentication.

### Added
- `service install|uninstall|list` runs models at login on macOS and restarts
  them after a crash. `rm` removes a model's service too.
- `up --foreground` stays attached to the server for use with service managers.
- `server.startup_timeout` sets how long to wait for a model to become ready.
- `hardware` shows RAM, the memory available to models, and, on Apple Silicon,
  the chip name, core types, and memory bandwidth.
- `compat` shows which models do not fit next to the ones already running.
- `gemma-4-e4b` template: Gemma 4 E4B at Q4_K_M (5.0 GB) with a 32K context.
- Model recommendations by Mac memory size in `docs/templates.md`.

### Changed
- Model files from Hugging Face and backend archives from GitHub are checked
  against their published SHA-256.
- llama.cpp models get 180 seconds to start by default instead of 60.
- `install whisper` offers to install the Homebrew package on macOS, where it
  previously failed.
- `update` points to `brew upgrade` for a copy managed by Homebrew.
- Messages about a missing model config say how to create one.

### Fixed
- `up` and `restart` detect a port that is already in use, and a server that
  exits during startup. Previously the other server could answer the health check
  and the model was reported as ready.
- `files clean` no longer offers to delete auxiliary image-model files such as the
  VAE and text encoders, and stops if a config cannot be read.
- `rm` keeps a model file that another config still uses.
- `rm`, `models`, `files list`, `archive`, and `compat` honor
  `model.download.model_dir`.
- `pull` and `up` can download models without a terminal, for example from a
  script or a login service.
- `compat` checks models against the Metal memory limit on Apple Silicon instead
  of total RAM, and includes the KV cache, compute buffers, and auxiliary files.
- `compat` bases speed estimates on the detected Apple chip instead of 200 GB/s
  for all of them, and prefers measured `bench` results.
- Corrected the model sizes listed in several templates.

## [2.0.0] - 2026-12-07

### Upgrade notes
- `ik_llama` and `prism_llama` are no longer supported. For models compatible
  with upstream llama.cpp, set `backend: llama` and remove any `ik_llama` block.
- Ternary Bonsai 2 now uses the publisher's `Q2_0` GGUF and requires stock
  llama.cpp build `b11556` or later. Update existing Bonsai configs to reference
  the `Q2_0` file before starting them with the `llama` backend.
- ADetailer, PhotoMaker, timestep shifting, skip-layer guidance, and independent
  high-noise sampling now require running a DGL workflow directly with
  `sd-cli`. Remove the obsolete options from llmconfig-managed SD configs.

### Fixed
- Stop the backend process when startup health checks fail or are canceled.
- Use HTTPS for health checks when the backend is configured with TLS.
- Select Windows llama.cpp packages for the host architecture.
- Fix interactive llama.cpp startup, DRY look-back windows, and server CORS
  origins for current llama.cpp releases.
- Accept the legacy `model.download.cache_dir` setting as an alias for `model_dir`.
- Report obsolete stable-diffusion.cpp options before starting the backend.

### Removed
- Removed the `ik_llama` and `prism_llama` backends and their CLI commands.

## [1.4.0] - 2026-11-11

### Added
- Dedicated `prism_llama` backend and Ternary Bonsai 2 27B template.
- HauhauCS Qwen3.8 IQ2_M template with a tested 128K context profile.

### Fixed
- Prism installers select an archive matching the host architecture.
- Explicit `server.parallel: 1` reaches llama-compatible servers.
- Windows CUDA installs include matching runtime archives when supplied
  by llama.cpp or stable-diffusion.cpp, and recognize current Whisper CUDA package names.
- `llmconfig install llama` now follows a stable llama.cpp release's
  `nightly-tag.txt` pointer to the build release containing platform binaries.
- `llmconfig install whisper` now follows the nightly-build pointer in a stable
  whisper.cpp release to the build release containing platform binaries.

## [1.3.0] - 2026-09-04

### Added
- MiniMax-H3 video generation support for the `sd` backend, including native
  stereo audio, first/last-frame conditioning, repeatable image/video/audio
  references, Hugging Face auxiliary-model downloads, and a built-in
  `minimax-h3` template tuned for 16 GB GPUs.
- Stable Diffusion config fields for prompts, audio VAE, runtime and parameter
  backend assignment, segmented VRAM budgets, and streamed layers.
- Built-in templates for Google Gemma 4 12B multimodal, Qwen 3.8 27B, and
  Qwen 3.8 27B Uncensored. The latter includes tuned self-speculative decoding
  and concurrency profiles for 16 GB GPUs.
- Self-speculative decoding modes such as `draft-mtp` can now run without a
  separate draft model.

### Changed
- Interactive `sd` and `whisper` configs now dispatch to their corresponding
  CLI binaries instead of always using `llama-cli`.
- The Windows installation command is now documented alongside the Unix
  installer in the README.

### Fixed
- Speculative n-gram options now map to the current type-specific llama.cpp
  flags, including `--spec-ngram-mod-n-match`, `-n-min`, and `-n-max`.
- `up`/`restart` no longer pass `--system-prompt` to `llama-server`, which
  dropped the flag upstream (ggml-org/llama.cpp#9811) and rejects it with
  `error: invalid argument: --system-prompt`, failing every start when
  `chat.system_prompt` was set on a `mode: server` config. The flag is still
  sent for `mode: interactive` (llama-cli kept `-sys`/`--system-prompt`). A
  warning is now printed when `chat.system_prompt` is set on a server config,
  since it silently has no effect there — send it as a `"system"` role
  message in `/v1/chat/completions` requests instead.

## [1.2.0] - 2026-05-04

### Added
- `llmconfig update` — self-update command. Downloads the latest
  release from GitHub, verifies its SHA256 against `checksums.txt`,
  and atomically replaces the running binary (the previous binary is
  kept as `<binary>.old`). Flags: `--check` (no install),
  `--version <tag>` (pin a specific release / downgrade), `--force`
  (reinstall on current). Updates the `llmc` alias binary in the
  same operation when present. Refuses to download from anywhere
  outside the official GitHub releases URL.
- `.llmc` is now the canonical extension for config files. New
  templates, `init`, `add`, `pull`, and archive imports all write
  `.llmc`. Built-in templates were renamed (e.g. `templates/gemma.yaml`
  → `templates/gemma.llmc`); files are still YAML inside.
- Auto-migration on first run: existing `~/.llmconfig/configs/*.yaml`
  files are renamed to `*.llmc` with a `*.yaml.bak` backup left
  alongside, gated by a marker file so the scan only runs once.
  Conflicts (both extensions for the same name) are skipped with a
  warning.
- `internal/config` exports `ConfigPath`, `FindConfigInDir`,
  `ListConfigNames`, `ListConfigPaths`, `IsConfigFile`, and
  `TrimConfigExt` so cmd/ doesn't have to repeat extension-aware
  globs.

### Changed
- Loader (`internal/config.Load`) now searches for both `.llmc` and
  `.yaml`, with `.llmc` winning when both exist. Bare-name lookups
  via CLI args resolve transparently to whichever file is present.
- Archive bundles (`.llmcpkg`) now ship configs as
  `configs/<name>.llmc`. Reading still accepts legacy bundles whose
  inner config is `.yaml`; on import the file lands as `.llmc` on
  disk regardless.
- `llmconfig version --check` now points users at `llmconfig update`
  instead of the bootstrap install scripts.

## [1.1.0] - 2026-05-04

### Added
- `ik_llama` backend — drop-in alternative to `llama` that runs the
  [ikawrakow/ik_llama.cpp](https://github.com/ikawrakow/ik_llama.cpp)
  fork (SOTA quants, MLA, fused MoE). Set `backend: ik_llama` in any
  config; ik-only flags live under a new optional `ik_llama` block
  (`rtr`, `mla`, `fmoe`, `ser`, `cuda_graphs`).
- `llmconfig install ik_llama` — clones and cmake-builds ik_llama.cpp
  into `~/.llmconfig/cache/` and installs `llama-server` / `llama-cli`
  into `~/.llmconfig/bin/ik-llama/`. Supports `--backend cpu|cuda`,
  `--ref <tag|commit>`, `--jobs N`, `--verbose`, and `--file <archive>`
  (bring-your-own-binary). Build log lands at
  `~/.llmconfig/logs/install-ik-llama.log`.
- `llmconfig ik_llama` — status command (path, version) mirroring
  `llmconfig llama`.

## [1.0.0] - 2026-05-03

First stable release. The `1.0` line stabilizes the CLI surface
(commands, flags, config schema, on-disk layout) and ships with a
documented contributor workflow. Future breaking changes will go through
a deprecation cycle and a major version bump.

### Added
- `gateway` command — a unified OpenAI-compatible HTTP gateway that routes
  requests to the right running model based on the `"model"` field in the
  request body.
- `state prune` command — marks running entries with dead PIDs as stopped in
  the state file.
- Bare `--template` flag on `init` — running `llmconfig init --template`
  with no value opens an interactive template picker.
- Templates: `flux-schnell`, `flux-dev`, `phi4`, plus seven additional
  unsloth-based templates tuned for 16 GB VRAM. 18 built-in templates
  total.
- Embedded templates (`templates/*.yaml` via `go:embed`) — one source of
  truth for both the picker and `--template=<name>`.
- Interactive pickers and shell autocomplete for every command.
- `LICENSE` (MIT), `CONTRIBUTING.md`, `CHANGELOG.md`, and GitHub issue /
  pull-request templates.
- `docs/` folder with `reference.md` (full reference) and `templates.md`
  (template catalogue).

### Changed
- Cache directory and command renamed: the on-disk directory is now
  `~/.llmconfig/models/` and the management command is `llmconfig files`
  (previously `llmconfig cache`).
- `llmconfig` rebranded from `llamaconfig`. The shorter `llmc` alias works
  everywhere too.
- Documentation reorganized: README slimmed to fit a single screen,
  long-form docs moved into `docs/`. The reference list of templates was
  also corrected to match what actually ships.

### Fixed
- Downloader now writes to `<file>.tmp` and renames to the final filename
  on completion, so an interrupted download is never mistaken for a
  complete one.
- File handle is closed on the early-return path in the downloader.
- Gateway returns clearer errors when no models are running or when the
  requested model is not available.
- ESC binding cancels all `huh` forms cleanly (pickers and confirm prompts).
- Hardware-aware health check accepts `401` and `403` as "ready" for
  auth-protected backends.
- HuggingFace 401/403 errors point at the exact repo page; falls back to
  the `hf` CLI's on-disk token when env vars are unset.
- Concurrency and safety: state-file locking, signal handling, archive
  collision handling.

[Unreleased]: https://github.com/kiliczsh/llmconfig/compare/v2.1.0...HEAD
[2.1.0]: https://github.com/kiliczsh/llmconfig/compare/v2.0.0...v2.1.0
[2.0.0]: https://github.com/kiliczsh/llmconfig/compare/v1.4.0...v2.0.0
[1.4.0]: https://github.com/kiliczsh/llmconfig/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/kiliczsh/llmconfig/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/kiliczsh/llmconfig/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/kiliczsh/llmconfig/compare/v1.0.0...v1.1.0
[1.0.0]: https://github.com/kiliczsh/llmconfig/releases/tag/v1.0.0
