package procmon

import (
	"os"
	"strconv"
	"strings"
)

func readHost() (h hostCounters, ok bool) {
	stat, err := os.ReadFile("/proc/stat")
	if err != nil {
		return h, false
	}
	line, _, _ := strings.Cut(string(stat), "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || fields[0] != "cpu" {
		return h, false
	}
	// user nice system idle iowait irq softirq steal; guest time is in user already.
	for i, f := range fields[1:9] {
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			return h, false
		}
		h.all += n
		if i != 3 && i != 4 {
			h.busy += n
		}
	}
	mem, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return h, false
	}
	var available uint64
	for line := range strings.SplitSeq(string(mem), "\n") {
		key, value, _ := strings.Cut(line, ":")
		if key != "MemTotal" && key != "MemAvailable" {
			continue
		}
		kb, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(value), " kB"), 10, 64)
		if err != nil {
			return h, false
		}
		if key == "MemTotal" {
			h.memTotal = kb * 1024
		} else {
			available = kb * 1024
		}
	}
	h.memUsed = h.memTotal - min(available, h.memTotal)
	return h, h.memTotal > 0
}
