# Built-in Templates

llmconfig ships with 26 ready-to-use templates embedded in the binary.
Each template is a YAML config tuned to a specific model with sensible
defaults and commented alternatives for different VRAM budgets.

## Using a template

```bash
llmconfig init --template               # interactive picker (no value)
llmconfig init --template=gemma         # skip picker, use this template
llmconfig init my-name --template=llama # custom config name + template
```

> **Note:** Pass template values with `--template=<name>` (with `=`).
> The bare `--template` form opens the picker by design — a
> space-separated value would be parsed as the positional config name
> instead.

The resulting config is written to
`~/.llmconfig/configs/<name>.llmc` (or
`%USERPROFILE%\.llmconfig\configs\<name>.llmc` on Windows). The default
config name matches the template name unless you override it with a
positional argument. Files are YAML inside; the `.llmc` extension is
the canonical filename for an llmconfig config.

Sizes below are the recommended quantization for ~16 GB VRAM; each
template ships with commented alternatives for other VRAM budgets.
Open the `.llmc` file after `init` to see them.

---

## Text — `llama` backend

| Template | Model | Recommended size |
|----------|-------|------------------|
| `gemma` | Google Gemma 4 E4B Instruct | ~8.7 GB |
| `gemma-4-e4b` | Google Gemma 4 E4B Instruct at Q4 (32K ctx) | ~5.0 GB |
| `gemma-4-12b` | Google Gemma 4 12B Instruct (multimodal, 256K ctx) | ~7.0 GB |
| `ternary-bonsai-2-27b` | Ternary Bonsai 2 27B (Q2_0, llama.cpp b11556+) | ~7.6 GB plus vision projector |
| `llama` | Meta Llama 3.1 8B Instruct | ~10.6 GB |
| `mistral` | Mistral 7B Instruct v0.3 | ~2.4 GB |
| `mistral-small` | Mistral Small 3.2 24B Instruct | ~11.4 GB |
| `phi` | Microsoft Phi-4 Mini Instruct | ~2.3 GB |
| `phi4` | Microsoft Phi-4 (14B) | ~8.4 GB |
| `phi4-reasoning` | Microsoft Phi-4 Reasoning Plus | ~13.1 GB |
| `qwen` | Qwen 2.5 1.5B Instruct | ~1.0 GB |
| `qwen36` | Qwen 3.6 27B | ~14.5 GB |
| `qwen38` | Qwen 3.8 27B (64K ctx) | ~10.9 GB |
| `qwen38-uncensored` | Qwen 3.8 27B Uncensored | ~11.6 GB |
| `qwen38-hauhaucs-iq2` | Qwen 3.8 27B HauhauCS Aggressive (IQ2_M, 128K ctx, MTP off) | ~10.32 GB |
| `qwen3-coder` | Qwen 3 Coder 30B A3B (MoE) | ~17.7 GB |
| `qwen3-vl` | Qwen 3 VL 8B Instruct (vision-language) | ~7.5 GB plus vision projector |
| `smollm` | SmolLM2 1.7B Instruct (interactive) | ~1.1 GB |
| `granite4` | IBM Granite 4.0 H Tiny | ~5.9 GB |
| `deepseek` | DeepSeek R1 0528 Qwen3 8B (reasoning) | ~10.8 GB |
| `gpt-oss` | GPT-OSS 20B | ~11.9 GB |

For measured context and MTP tradeoffs on a 16 GB RTX 5070 Ti, see the
[HauhauCS IQ2_M benchmark](benchmarks/qwen38-hauhaucs-iq2-rtx5070ti.md).

### Choosing for a Mac

On Apple Silicon the GPU shares system memory, and macOS lets it use only part
of it. `llmconfig hardware` shows the exact limit as **Model memory**. The model
file, its KV cache, and about 0.5 GB of buffers all have to fit, and so does
every other app you keep open.

| Mac memory | Good starting points |
|------------|----------------------|
| 16 GB | `gemma-4-e4b` (5.0 GB), `granite4` (6.0 GB), `ternary-bonsai-2-27b` (7.6 GB) |
| 24 GB | `gemma` (8.7 GB), `phi4` (9.1 GB), `gpt-oss` (11.9 GB) |
| 32 GB | `gpt-oss` (11.9 GB), `qwen38` with `UD-Q4_K_M` (16.6 GB), `qwen3-coder` (17.7 GB) |
| 48 GB | `qwen38` with `UD-Q6_K` (22.0 GB), `qwen3-coder` with `UD-Q6_K_XL` (26.3 GB) |
| 64 GB | `qwen38` with `Q8_0` (29.0 GB), `qwen3-coder` with `Q8_0` (32.5 GB) |

To use another quantization, change `model.file` in the config. After the
download, `llmconfig compat` checks the whole estimate, including the context
size. Mixture-of-experts models (`gpt-oss`, `qwen3-coder`) generate much faster
than dense models of the same size.

## Image and video — `sd` backend

| Template | Model | Notes |
|----------|-------|-------|
| `sd` | Stable Diffusion 1.5 (RunwayML) | Classic checkpoint, 512×512 |
| `flux-schnell` | Black Forest Labs FLUX.1 Schnell | Distilled, 4 steps, 1024×1024 |
| `flux-dev` | Black Forest Labs FLUX.1 Dev | Higher quality, 20 steps, 1024×1024 |
| `minimax-h3` | MiniMax-H3 | Video with native stereo audio; T2VA/I2VA/FL2VA/Ref2VA |

## Speech — `whisper` backend

| Template | Model | Notes |
|----------|-------|-------|
| `whisper` | OpenAI Whisper (ggml) | Defaults to `base`; pick `medium`, `large-v3-turbo`, etc. |

---

## Adding your own template

Templates are plain YAML files in `templates/` (with the `.llmc`
extension), embedded into the binary via `go:embed`. To add one:

1. Create `templates/<name>.llmc` based on the closest existing template
   (`gemma.llmc` for chat, `flux-schnell.llmc` for image, `whisper.llmc`
   for speech).
2. Start with a 2–3 line header comment describing the model.
3. Use the canonical `hardware_profiles` ordering: `nvidia →
   apple_silicon → cpu`.
4. Rebuild: `go build -o llmconfig .` — the new template is picked up
   automatically.

See [CONTRIBUTING.md → Adding a new model template](../CONTRIBUTING.md#adding-a-new-model-template)
for the full step-by-step guide.
