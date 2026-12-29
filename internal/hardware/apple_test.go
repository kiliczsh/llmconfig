package hardware

import "testing"

func TestAppleBandwidth(t *testing.T) {
	const gib = 1 << 30
	for _, tc := range []struct {
		chip  string
		cores int
		ram   uint64
		want  float64
	}{
		{"Apple M1", 8, 16 * gib, 68},
		{"Apple M4 Max", 16, 64 * gib, 546},
		{"Apple M4 Max", 14, 36 * gib, 410},
		{"Apple M6", 12, 32 * gib, 170},
		{"Apple M6", 12, 16 * gib, 153},
		{"Apple M9 Pro", 20, 64 * gib, 307},
		{"Apple Silicon", 8, 0, 153},
	} {
		hw := &DetectionResult{Class: ClassAppleSilicon, GPUName: tc.chip, CPUCores: tc.cores, RAMBytes: tc.ram}
		if got := hw.BandwidthGBs(); got != tc.want {
			t.Errorf("%s, %d cores, %d bytes: got %v, want %v", tc.chip, tc.cores, tc.ram, got, tc.want)
		}
	}
}

func TestParseAppleSysctl(t *testing.T) {
	chip, ram := parseAppleSysctl("Apple M6\n34359738368\n")
	if chip != "Apple M6" || ram != 32<<30 {
		t.Fatalf("got %q, %d", chip, ram)
	}
	if chip, ram := parseAppleSysctl(""); chip != "" || ram != 0 {
		t.Fatalf("empty output: got %q, %d", chip, ram)
	}
}
