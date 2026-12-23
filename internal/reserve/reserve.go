// Package reserve is what of the machine is kept from work (agents and services), for Iridium
// itself, its tunnel and the system: a number of the machine's own size unless the config gives
// one. All work together has the rest (platform.Limiter).
package reserve

import (
	"github.com/kumoSleeping/iridium/internal/platform"
)

// StepMB is what memory is reserved in.
const StepMB = 512

// Config is the config's "reserve". Nil is of the machine's size (Auto); 0 keeps nothing.
type Config struct {
	MemoryMB *int `json:"memoryMB,omitempty"`
	CPUCores *int `json:"cpuCores,omitempty"`
}

// Amount is a reserve, or the most one may be.
type Amount struct{ MemoryMB, CPUCores int }

// Auto is the reserve of a machine nobody set one for: a quarter of the memory, 2 GB to 6 GB and
// never over half; two cores, of fewer than eight one, of one none. What the machine cannot limit
// (platform.Limiter's Machine: 0) has none.
func Auto(m platform.Limits) Amount {
	total := int(m.Memory >> 20)
	half := total / 2
	a := Amount{MemoryMB: min(max(total/4, 2048), 6144, half)}
	a.MemoryMB = (a.MemoryMB + StepMB/2) / StepMB * StepMB
	switch {
	case m.CPU >= 8:
		a.CPUCores = 2
	case m.CPU >= 2:
		a.CPUCores = 1
	}
	return a
}

// Max is the most that may be kept: half the machine.
func Max(m platform.Limits) Amount {
	half := int(m.Memory >> 21)
	return Amount{MemoryMB: max(half/StepMB*StepMB, Auto(m).MemoryMB), CPUCores: m.CPU / 2}
}

// Of is the reserve c gives on m.
func (c Config) Of(m platform.Limits) Amount {
	a, most := Auto(m), Max(m)
	if c.MemoryMB != nil {
		a.MemoryMB = min(max(*c.MemoryMB, 0), most.MemoryMB)
	}
	if c.CPUCores != nil {
		a.CPUCores = min(max(*c.CPUCores, 0), most.CPUCores)
	}
	return a
}

// Work is what is left of m for work, a kept; where nothing is kept, no limit.
func (a Amount) Work(m platform.Limits) platform.Limits {
	var l platform.Limits
	if a.MemoryMB > 0 {
		l.Memory = m.Memory - int64(a.MemoryMB)<<20
	}
	if a.CPUCores > 0 {
		l.CPU = m.CPU - a.CPUCores
	}
	return l
}
