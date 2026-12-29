package cmd

import "testing"

func TestMemoryVerdict(t *testing.T) {
	const gib = 1 << 30
	full := memoryEstimate{model: 10 * gib, total: 12 * gib, complete: true}
	partial := memoryEstimate{model: 10 * gib, total: 12 * gib}
	for _, tc := range []struct {
		name         string
		need         memoryEstimate
		budget       uint64
		tps          float64
		fits, compat string
	}{
		{"fits", full, 25 * gib, 20, "yes", "YES"},
		{"fits but slow", full, 25 * gib, 19, "yes", "slow"},
		{"weights fit, total does not", full, 11 * gib, 20, "no (OOM)", "NO"},
		{"lower bound under budget", partial, 25 * gib, 20, "?", "?"},
		{"lower bound over budget", partial, 11 * gib, 20, "no (OOM)", "NO"},
		{"not cached", memoryEstimate{}, 25 * gib, 0, "?", "?"},
		{"unknown budget", full, 0, 20, "?", "?"},
	} {
		if fits, compat := memoryVerdict(tc.need, tc.budget, tc.tps); fits != tc.fits || compat != tc.compat {
			t.Errorf("%s: got %q, %q; want %q, %q", tc.name, fits, compat, tc.fits, tc.compat)
		}
	}
}
