package hardware

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// osReserveBytes is left to the system when a model runs from plain RAM.
const osReserveBytes = 5 << 29 // 2.5 GiB

// MemoryBudget is the memory a model can use before it stops fitting.
type MemoryBudget struct {
	Bytes  uint64 // 0 when unknown
	Source string // short description for display
}

// metalLimitScript asks Metal directly. The limit depends on the chip, the
// macOS version and iogpu.wired_limit_mb, so a fixed share of RAM is wrong.
const metalLimitScript = `ObjC.import("Metal"); String($.MTLCreateSystemDefaultDevice().recommendedMaxWorkingSetSize)`

// ModelMemory returns the memory budget for models on this machine. gpu selects
// between GPU offload and CPU-only execution. It may start a subprocess, so it
// is separate from Detect, which runs on every `up`.
func ModelMemory(hw *DetectionResult, gpu bool) MemoryBudget {
	if gpu && hw.Class == ClassAppleSilicon {
		return metalBudget(hw.RAMBytes, readMetalLimit())
	}
	return ramBudget(hw.RAMBytes)
}

func readMetalLimit() uint64 {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", metalLimitScript).Output()
	if err != nil {
		return 0
	}
	return parseUint64(strings.TrimSpace(string(out)))
}

func metalBudget(ram, limit uint64) MemoryBudget {
	if limit > 0 {
		return MemoryBudget{Bytes: limit, Source: "Metal limit"}
	}
	// Two thirds of RAM is the lowest share macOS is known to allow.
	return MemoryBudget{Bytes: ram / 3 * 2, Source: "estimated Metal limit"}
}

func ramBudget(ram uint64) MemoryBudget {
	if ram <= osReserveBytes {
		return MemoryBudget{Source: "RAM"}
	}
	return MemoryBudget{Bytes: ram - osReserveBytes, Source: "RAM"}
}
