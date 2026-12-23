package reserve

import (
	"testing"

	"github.com/kumoSleeping/iridium/internal/platform"
)

func TestAuto(t *testing.T) {
	for _, c := range []struct {
		totalMB, cores int
		want           Amount
	}{
		{980, 1, Amount{512, 0}},
		{1970, 2, Amount{1024, 1}},
		{5872, 4, Amount{2048, 1}},
		{7900, 4, Amount{2048, 1}},
		{15900, 8, Amount{4096, 2}},
		{32100, 16, Amount{6144, 2}},
		{128000, 64, Amount{6144, 2}},
		{0, 0, Amount{}}, // neither can be limited
	} {
		m := platform.Limits{Memory: int64(c.totalMB) << 20, CPU: c.cores}
		got := Auto(m)
		if got != c.want {
			t.Errorf("%d MB, %d cores: %+v, want %+v", c.totalMB, c.cores, got, c.want)
		}
		if most := Max(m); got.MemoryMB > most.MemoryMB || got.CPUCores > most.CPUCores {
			t.Errorf("%d MB, %d cores: auto %+v over the most %+v", c.totalMB, c.cores, got, most)
		}
	}
}

func TestOf(t *testing.T) {
	m := platform.Limits{Memory: 32000 << 20, CPU: 16}
	n := func(v int) *int { return &v }
	for _, c := range []struct {
		c    Config
		want Amount
		work platform.Limits
	}{
		{Config{}, Amount{6144, 2}, platform.Limits{Memory: (32000 - 6144) << 20, CPU: 14}},
		{Config{MemoryMB: n(3072)}, Amount{3072, 2}, platform.Limits{Memory: (32000 - 3072) << 20, CPU: 14}},
		{Config{MemoryMB: n(0), CPUCores: n(0)}, Amount{}, platform.Limits{}},
		// Set on a bigger machine: half of this one.
		{Config{MemoryMB: n(60000), CPUCores: n(40)}, Amount{15872, 8}, platform.Limits{Memory: (32000 - 15872) << 20, CPU: 8}},
	} {
		got := c.c.Of(m)
		if got != c.want || got.Work(m) != c.work {
			t.Errorf("%+v: %+v, work %+v; want %+v, %+v", c.c, got, got.Work(m), c.want, c.work)
		}
	}
}
