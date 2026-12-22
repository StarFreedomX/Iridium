package procmon

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultCgroupRoot = "/sys/fs/cgroup"

type cgroupCounters struct {
	cpuNS, mem          uint64
	physRead, physWrite uint64
	hasIO               bool
	pids                []int
}

func (s *Sample) addCgroup(c cgroupCounters, previous map[string]cgroupCounters, key string, seconds float64) {
	s.Procs += len(c.pids)
	s.MemBytes += c.mem
	prev, ok := previous[key]
	if seconds <= 0 || !ok {
		return
	}
	if c.cpuNS > prev.cpuNS {
		s.CPUPercent += float64(c.cpuNS-prev.cpuNS) * 100 / (seconds * 1e9)
	}
	if c.hasIO && prev.hasIO {
		r := rate(c.physRead, prev.physRead, seconds)
		w := rate(c.physWrite, prev.physWrite, seconds)
		s.ReadBPS += r
		s.WriteBPS += w
		s.PhysReadBPS += r
		s.PhysWriteBPS += w
	}
}

// readCgroupDir reads Linux cgroup v2 counters (memory.current less its inactive file
// cache, as docker stats has it, cpu.stat, io.stat, cgroup.procs)
// from dir. Pure file I/O so tests can exercise it against fixture directories on any OS.
func readCgroupDir(dir string) (c cgroupCounters, ok bool) {
	if dir == "" {
		return cgroupCounters{}, false
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "memory.current")); err == nil {
		if n, perr := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); perr == nil {
			c.mem = n
			ok = true
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "memory.stat")); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if rest, cut := strings.CutPrefix(line, "inactive_file "); cut {
				if n, perr := strconv.ParseUint(rest, 10, 64); perr == nil && n < c.mem {
					c.mem -= n
				}
				break
			}
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "cpu.stat")); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			if rest, cut := strings.CutPrefix(strings.TrimSpace(line), "usage_usec "); cut {
				if usec, perr := strconv.ParseUint(strings.TrimSpace(rest), 10, 64); perr == nil {
					c.cpuNS = usec * 1000
					ok = true
				}
				break
			}
		}
	}
	if !ok {
		return cgroupCounters{}, false
	}
	c.pids = cgroupPIDs(dir)
	if raw, err := os.ReadFile(filepath.Join(dir, "io.stat")); err == nil {
		for line := range strings.SplitSeq(string(raw), "\n") {
			for field := range strings.FieldsSeq(line) {
				if v, cut := strings.CutPrefix(field, "rbytes="); cut {
					if n, perr := strconv.ParseUint(v, 10, 64); perr == nil {
						c.physRead += n
						c.hasIO = true
					}
				} else if v, cut := strings.CutPrefix(field, "wbytes="); cut {
					if n, perr := strconv.ParseUint(v, 10, 64); perr == nil {
						c.physWrite += n
						c.hasIO = true
					}
				}
			}
		}
	}
	return c, true
}

// cgroupPIDs lists the processes in dir and the cgroups under it.
func cgroupPIDs(dir string) (pids []int) {
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		raw, _ := os.ReadFile(filepath.Join(path, "cgroup.procs"))
		for field := range strings.FieldsSeq(string(raw)) {
			if pid, err := strconv.Atoi(field); err == nil && pid > 0 {
				pids = append(pids, pid)
			}
		}
		return nil
	})
	return pids
}

// unitCgroup is the cgroup directory of the systemd unit, found through whichever of pids
// runs in it, or "" where none does (no systemd, or started without a unit).
func unitCgroup(procRoot, cgroupRoot, unit string, pids []int) string {
	if unit == "" {
		return ""
	}
	for _, pid := range pids {
		if pid <= 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(procRoot, strconv.Itoa(pid), "cgroup"))
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			if path, cut := strings.CutPrefix(line, "0::"); cut && filepath.Base(path) == unit+".service" {
				return filepath.Join(cgroupRoot, path)
			}
		}
	}
	return ""
}

// readIO fills c's IO counters from a Linux /proc/<pid> directory.
func (c *counters) readIO(dir string) {
	data, err := os.ReadFile(filepath.Join(dir, "io"))
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, _ := strings.Cut(line, ": ")
		n, _ := strconv.ParseUint(value, 10, 64)
		switch key {
		case "rchar":
			c.read = n
		case "wchar":
			c.write = n
		case "read_bytes":
			c.physRead = n
		case "write_bytes":
			c.physWrite = n
		}
	}
	c.hasIO = true
}

func isHexContainerID(s string) bool {
	if len(s) < 12 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}

// ResolveContainerCgroup locates a Docker/containerd cgroup v2 directory under root
// ("" uses /sys/fs/cgroup) for container ID cid.
func ResolveContainerCgroup(root, cid string) string {
	cid = strings.ToLower(strings.TrimSpace(cid))
	if !isHexContainerID(cid) {
		return ""
	}
	if root == "" {
		root = defaultCgroupRoot
	}
	candidates := []string{
		filepath.Join(root, "system.slice", "docker-"+cid+".scope"),
		filepath.Join(root, "docker", cid),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	if len(cid) < 64 {
		for _, pat := range []string{
			filepath.Join(root, "system.slice", "docker-"+cid+"*.scope"),
			filepath.Join(root, "docker", cid+"*"),
		} {
			matches, _ := filepath.Glob(pat)
			for _, m := range matches {
				if st, err := os.Stat(m); err == nil && st.IsDir() {
					return m
				}
			}
		}
	}
	return ""
}

// ResolveCgroupTarget resolves either an absolute cgroup v2 directory path or a hex container ID.
func ResolveCgroupTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if filepath.IsAbs(raw) {
		if st, err := os.Stat(raw); err == nil && st.IsDir() {
			return raw
		}
		return ""
	}
	return ResolveContainerCgroup("", raw)
}
