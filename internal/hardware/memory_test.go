package hardware

import "testing"

func TestMemoryBudgets(t *testing.T) {
	const gib = 1 << 30
	for _, tc := range []struct {
		name string
		got  MemoryBudget
		want uint64
	}{
		{"reported Metal limit", metalBudget(32*gib, 25*gib), 25 * gib},
		{"Metal limit fallback", metalBudget(24*gib, 0), 16 * gib},
		{"RAM keeps a system reserve", ramBudget(32 * gib), 59 * gib / 2},
		{"unknown RAM", ramBudget(0), 0},
		{"RAM below reserve", ramBudget(2 * gib), 0},
	} {
		if tc.got.Bytes != tc.want {
			t.Errorf("%s: got %d, want %d", tc.name, tc.got.Bytes, tc.want)
		}
	}
}
