// Package process sorts, filters, and attributes GPU memory onto OS processes.
package process

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// Key selects the process table order.
type Key int

const (
	ByCPU Key = iota
	ByMem
	ByGPU
	ByPID
	ByName
)

// Name is the short label used in the dashboard header.
func (k Key) Name() string {
	switch k {
	case ByMem:
		return "MEM"
	case ByGPU:
		return "GPU"
	case ByPID:
		return "PID"
	case ByName:
		return "NAME"
	default:
		return "CPU"
	}
}

// Filter keeps processes whose command contains q. The match is case-insensitive.
func Filter(procs []metrics.Process, q string) []metrics.Process {
	q = strings.TrimSpace(strings.ToLower(q))
	if q == "" {
		out := make([]metrics.Process, len(procs))
		copy(out, procs)
		return out
	}
	out := make([]metrics.Process, 0, len(procs))
	for _, p := range procs {
		if strings.Contains(strings.ToLower(p.Command), q) || strings.Contains(strconv.Itoa(p.PID), q) {
			out = append(out, p)
		}
	}
	return out
}

// Sort orders procs in place. Equal keys fall back to PID so the table is stable.
func Sort(procs []metrics.Process, key Key, asc bool) {
	sort.SliceStable(procs, func(i, j int) bool {
		less := before(procs[i], procs[j], key)
		if asc {
			return less
		}
		if before(procs[j], procs[i], key) {
			return true
		}
		return false
	})
}

func before(a, b metrics.Process, key Key) bool {
	switch key {
	case ByMem:
		if a.MemPercent != b.MemPercent {
			return a.MemPercent < b.MemPercent
		}
	case ByGPU:
		if a.GPUMem() != b.GPUMem() {
			return a.GPUMem() < b.GPUMem()
		}
	case ByPID:
		if a.PID != b.PID {
			return a.PID < b.PID
		}
	case ByName:
		an := strings.ToLower(a.Command)
		bn := strings.ToLower(b.Command)
		if an != bn {
			return an < bn
		}
	default:
		if a.CPU != b.CPU {
			return a.CPU < b.CPU
		}
	}
	return a.PID < b.PID
}

// Attach copies NVIDIA compute-process memory onto the matching OS process.
// A driver-reported PID that is missing from the OS list is added so it stays visible.
func Attach(procs []metrics.Process, gpus []metrics.GPU) []metrics.Process {
	if len(gpus) == 0 {
		return procs
	}
	index := make(map[int]int, len(procs))
	for i, p := range procs {
		index[p.PID] = i
	}
	for _, g := range gpus {
		for _, gp := range g.Processes {
			use := metrics.GPUUse{Index: g.Index, Memory: gp.Memory}
			if i, ok := index[gp.PID]; ok {
				procs[i].GPUs = append(procs[i].GPUs, use)
				continue
			}
			cmd := gp.Name
			if cmd == "" {
				cmd = "gpu process"
			}
			procs = append(procs, metrics.Process{
				PID:     gp.PID,
				User:    "-",
				Command: cmd,
				GPUs:    []metrics.GPUUse{use},
			})
			index[gp.PID] = len(procs) - 1
		}
	}
	return procs
}

// GPULabel renders the device indexes a process is using.
func GPULabel(p metrics.Process) string {
	if len(p.GPUs) == 0 {
		return "-"
	}
	parts := make([]string, len(p.GPUs))
	for i, g := range p.GPUs {
		parts[i] = strconv.Itoa(g.Index)
	}
	return strings.Join(parts, ",")
}

// BaseCommand returns the executable name without its path.
func BaseCommand(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "?"
	}
	return filepath.Base(fields[0])
}
