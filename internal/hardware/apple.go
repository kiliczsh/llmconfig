package hardware

import (
	"os/exec"
	"strconv"
	"strings"
)

// appleBandwidth lists Apple's published memory bandwidth in GB/s. Where a chip
// ships with several memory configurations this is the fastest one; the slower
// ones that can be told apart are handled in appleBandwidthGBs.
var appleBandwidth = map[string]float64{
	"M1": 68, "M1 Pro": 200, "M1 Max": 400, "M1 Ultra": 800,
	"M2": 100, "M2 Pro": 200, "M2 Max": 400, "M2 Ultra": 800,
	"M3": 100, "M3 Pro": 150, "M3 Max": 400, "M3 Ultra": 819,
	"M4": 120, "M4 Pro": 273, "M4 Max": 546,
	"M5": 153, "M5 Pro": 307, "M5 Max": 614, "M5 Ultra": 1200,
	"M6": 170,
}

// BandwidthGBs returns the approximate memory bandwidth, which bounds how fast
// tokens can be generated.
func (r *DetectionResult) BandwidthGBs() float64 {
	switch r.Class {
	case ClassAppleSilicon:
		return appleBandwidthGBs(r)
	case ClassNVIDIA:
		return 500
	case ClassAMD:
		return 350
	default:
		return 50
	}
}

func appleBandwidthGBs(r *DetectionResult) float64 {
	chip := strings.TrimPrefix(r.GPUName, "Apple ")
	switch {
	case chip == "M3 Max" && r.CPUCores == 14:
		return 300
	case chip == "M4 Max" && r.CPUCores == 14:
		return 410
	case chip == "M6" && r.RAMBytes > 0 && r.RAMBytes <= 16<<30:
		return 153
	}
	if bw, ok := appleBandwidth[chip]; ok {
		return bw
	}
	// Newer than this table: assume at least the latest known chip of its tier.
	switch {
	case strings.HasSuffix(chip, " Ultra"):
		return appleBandwidth["M5 Ultra"]
	case strings.HasSuffix(chip, " Max"):
		return appleBandwidth["M5 Max"]
	case strings.HasSuffix(chip, " Pro"):
		return appleBandwidth["M5 Pro"]
	default:
		return appleBandwidth["M5"]
	}
}

// parseAppleSysctl reads the output of
// `sysctl -n machdep.cpu.brand_string hw.memsize`.
func parseAppleSysctl(out string) (chip string, ram uint64) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	chip = strings.TrimSpace(lines[0])
	if len(lines) > 1 {
		ram = parseUint64(strings.TrimSpace(lines[1]))
	}
	return chip, ram
}

// CPUCoreSummary describes the core types of an Apple chip, for example
// "4 Performance, 6 Efficiency". It is empty on other systems.
func CPUCoreSummary(hw *DetectionResult) string {
	if hw.Class != ClassAppleSilicon {
		return ""
	}
	out, err := exec.Command("sysctl", "-n", "hw.nperflevels").Output()
	if err != nil {
		return ""
	}
	var parts []string
	for i := range parseUint64(strings.TrimSpace(string(out))) {
		prefix := "hw.perflevel" + strconv.FormatUint(i, 10)
		out, err := exec.Command("sysctl", "-n", prefix+".physicalcpu", prefix+".name").Output()
		if err != nil {
			return ""
		}
		parts = append(parts, strings.Join(strings.Fields(string(out)), " "))
	}
	return strings.Join(parts, ", ")
}
