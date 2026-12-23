package procmon

// Tree is the memory (footprint) of each process under roots, them included, by pid.
func Tree(roots []int) map[int]uint64 {
	mem := map[int]uint64{}
	var r processReader
	for next := append([]int(nil), roots...); len(next) > 0; {
		pid := next[len(next)-1]
		next = next[:len(next)-1]
		if _, seen := mem[pid]; seen {
			continue
		}
		if c, ok := r.read(pid); ok {
			mem[pid] = c.mem
			next = append(next, c.children...)
		}
	}
	return mem
}
