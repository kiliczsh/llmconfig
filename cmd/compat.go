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
	"github.com/spf13/cobra"
)

func bandwidthGBs(hw *hardware.DetectionResult) float64 {
	switch hw.Class {
	case hardware.ClassAppleSilicon:
		return 200
	case hardware.ClassNVIDIA:
		return 500
	case hardware.ClassAMD:
		return 350
	default:
		return 50
	}
}

func newCompatCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compat",
		Short: "Show which models fit in memory and inference speed",
		RunE: func(cmd *cobra.Command, args []string) error {
			appCtx := appCtxFrom(cmd.Context())
			p := appCtx.Printer

			hw := hardware.Detect()
			bwGBs := bandwidthGBs(hw)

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
			fmt.Println()

			matches, err := config.ListConfigPaths(appCtx.ConfigDir)
			if err != nil {
				return err
			}

			var rows [][]string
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

				budget := gpuBudget
				if rc.Profile.NGPULayers == 0 {
					budget = cpuBudget
				}
				need := estimateMemory(rc)
				estTPS := 0.0
				if need.model > 0 {
					estTPS = bwGBs / (float64(need.model) / (1 << 30))
				}

				// Real bench result takes priority; fall back to estimate
				genTPS := "n/a"
				if r, err := bench.Load(dirs.BenchDir(), cfg.Name); err == nil {
					genTPS = fmt.Sprintf("%.1f t/s", r.AvgGenerateTPS)
				} else if estTPS > 0 {
					genTPS = fmt.Sprintf("~%.0f t/s", estTPS)
				}

				size, total := "not cached", "?"
				if need.model > 0 {
					size = humanize.IBytes(need.model)
					total = "~" + humanize.IBytes(need.total)
					if !need.complete {
						total = ">" + humanize.IBytes(need.total)
					}
				}
				fits, compat := memoryVerdict(need, budget.Bytes, estTPS)
				rows = append(rows, []string{cfg.Name, size, total, genTPS, fits, compat})
			}

			if len(rows) == 0 {
				p.Info("no model configs found")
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

func memoryVerdict(need memoryEstimate, budget uint64, estTPS float64) (fits, compat string) {
	switch {
	case need.model == 0 || budget == 0:
		return "?", "?"
	case need.total > budget:
		return "no (OOM)", "NO"
	case !need.complete:
		return "?", "?"
	case estTPS >= 20:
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
