package cmd

import (
	"fmt"
	"os"

	"github.com/dustin/go-humanize"
	"github.com/kiliczsh/llmconfig/internal/bench"
	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/dirs"
	"github.com/kiliczsh/llmconfig/internal/gguf"
	"github.com/kiliczsh/llmconfig/internal/hardware"
	"github.com/kiliczsh/llmconfig/internal/runner"
	"github.com/spf13/cobra"
)

func newCompatCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compat",
		Short: "Show which models fit in memory and inference speed",
		RunE: func(cmd *cobra.Command, args []string) error {
			appCtx := appCtxFrom(cmd.Context())
			p := appCtx.Printer

			hw := hardware.Detect()
			bwGBs := hw.BandwidthGBs()

			ramLabel := "unknown"
			if hw.RAMBytes > 0 {
				ramLabel = humanize.IBytes(hw.RAMBytes)
			}
			fmt.Printf("Hardware: %s — %s — ~%.0f GB/s\n", hw.GPUName, ramLabel, bwGBs)

			gpuBudget := hardware.ModelMemory(hw, true)
			cpuBudget := hardware.ModelMemory(hw, false)
			if gpuBudget.Bytes > 0 {
				fmt.Printf("Available for models: %s (%s)\n", humanize.IBytes(gpuBudget.Bytes), gpuBudget.Source)
			}

			matches, err := config.ListConfigPaths(appCtx.ConfigDir)
			if err != nil {
				return err
			}

			sf, err := reconcileLiveness(appCtx.StateStore, runner.New(), p)
			if err != nil {
				return err
			}

			type candidate struct {
				name    string
				need    memoryEstimate
				budget  uint64
				running bool
			}
			var candidates []candidate
			var inUse uint64
			for _, path := range matches {
				cfg, err := config.LoadFile(path)
				if err != nil {
					continue
				}
				config.ApplyDefaults(cfg)
				rc, err := config.Resolve(cfg, hw, "")
				if err != nil {
					continue
				}
				c := candidate{name: cfg.Name, need: estimateMemory(rc), budget: gpuBudget.Bytes}
				if rc.Profile.NGPULayers == 0 {
					c.budget = cpuBudget.Bytes
				}
				if ms := sf.Models[cfg.Name]; ms != nil && ms.Status == "running" {
					c.running = true
					inUse += c.need.total
				}
				candidates = append(candidates, c)
			}
			if inUse > 0 {
				fmt.Printf("In use by running models: ~%s\n", humanize.IBytes(inUse))
			}
			fmt.Println()

			rows := make([][]string, 0, len(candidates))
			for _, c := range candidates {
				tps := 0.0
				if c.need.model > 0 {
					tps = bwGBs * 1e9 / float64(c.need.model)
				}

				// Real bench result takes priority; fall back to estimate
				genTPS := "n/a"
				if r, err := bench.Load(dirs.BenchDir(), c.name); err == nil {
					tps = r.AvgGenerateTPS
					genTPS = fmt.Sprintf("%.1f t/s", tps)
				} else if tps > 0 {
					genTPS = fmt.Sprintf("~%.0f t/s", tps)
				}

				size, total := "not cached", "?"
				if c.need.model > 0 {
					size = humanize.IBytes(c.need.model)
					total = "~" + humanize.IBytes(c.need.total)
					if !c.need.complete {
						total = ">" + humanize.IBytes(c.need.total)
					}
				}
				fits, compat := memoryVerdict(c.need, c.budget, tps)
				switch {
				case c.running:
					fits = "running"
				case fits == "yes" && c.need.total+inUse > c.budget:
					fits = "not now"
				}
				rows = append(rows, []string{c.name, size, total, genTPS, fits, compat})
			}

			if len(rows) == 0 {
				p.Info("no model configs yet — %s", createConfigHint)
				return nil
			}

			headers := []string{"NAME", "SIZE", "MEMORY", "GEN TOK/S", "FITS", "COMPATIBLE"}
			p.Table(headers, rows)
			return nil
		},
	}
	return cmd
}

// computeBufferBytes approximates llama.cpp's scratch buffers, which are only
// known exactly once a model is loaded.
const computeBufferBytes = 512 << 20

type memoryEstimate struct {
	model    uint64 // main model file; 0 when not cached
	total    uint64 // everything that could be measured
	complete bool   // false when total is only a lower bound
}

// estimateMemory adds up the files a config loads and, for llama.cpp, its KV
// cache and compute buffers.
func estimateMemory(rc *config.RunConfig) memoryEstimate {
	cfg := rc.Config
	est := memoryEstimate{model: fileSize(rc.ModelPath), complete: true}
	if est.model == 0 {
		return memoryEstimate{}
	}
	est.total = est.model

	extras := []string{rc.MMProjPath, rc.DraftModelPath}
	for _, d := range rc.ExtraDownloads {
		extras = append(extras, d.DestPath)
	}
	for _, path := range extras {
		if path == "" {
			continue
		}
		size := fileSize(path)
		est.total += size
		est.complete = est.complete && size > 0
	}
	if rc.Backend != "llama" {
		return est
	}

	est.total += computeBufferBytes
	opts := gguf.KVCacheOptions{
		NCtx:     cfg.Context.NCtx,
		NUBatch:  cfg.Context.NUBatch,
		Parallel: cfg.Server.Parallel,
		TypeK:    cfg.Context.CacheTypeK,
		TypeV:    cfg.Context.CacheTypeV,
		SWAFull:  cfg.Context.SWAFull,
	}
	addKV := func(path string, opts gguf.KVCacheOptions) {
		meta, err := gguf.ReadFile(path)
		if err != nil {
			est.complete = false
			return
		}
		size, ok := meta.KVCacheBytes(opts)
		est.total += size
		est.complete = est.complete && ok
	}
	addKV(rc.ModelPath, opts)
	if rc.DraftModelPath != "" {
		draft := opts
		draft.TypeK, draft.TypeV = cfg.Model.Draft.CacheTypeK, cfg.Model.Draft.CacheTypeV
		if cfg.Model.Draft.NCtx > 0 {
			draft.NCtx = cfg.Model.Draft.NCtx
		}
		addKV(rc.DraftModelPath, draft)
	}
	return est
}

func memoryVerdict(need memoryEstimate, budget uint64, tps float64) (fits, compat string) {
	switch {
	case need.model == 0 || budget == 0:
		return "?", "?"
	case need.total > budget:
		return "no (OOM)", "NO"
	case !need.complete:
		return "?", "?"
	case tps >= 20:
		return "yes", "YES"
	default:
		return "yes", "slow"
	}
}

func fileSize(path string) uint64 {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return uint64(info.Size())
}
