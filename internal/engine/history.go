package engine

import "github.com/UdayabaskarG/enginetop/internal/metrics"

// History keeps the recent samples the dashboard draws as graphs.
// It is fed by the TUI and is not involved in collection.
type History struct {
	max     int
	cpu     []float64
	mem     []float64
	netRx   []float64
	gpus    map[int]*gpuSeries
	engines map[string]*engineSeries
}

type gpuSeries struct {
	util []float64
	vram []float64
}

type engineSeries struct {
	tokens []float64
}

// NewHistory keeps at most n samples per series.
func NewHistory(n int) *History {
	if n < 2 {
		n = 2
	}
	return &History{
		max:     n,
		gpus:    map[int]*gpuSeries{},
		engines: map[string]*engineSeries{},
	}
}

// Push appends one snapshot. Missing values repeat the previous point so a
// gap does not look like a drop to zero. A down inference server does go to zero.
func (h *History) Push(s metrics.Snapshot) {
	if h == nil {
		return
	}
	h.cpu = appendCap(h.cpu, s.Host.CPUPercent, h.max)
	h.mem = appendCap(h.mem, s.Host.MemPercent, h.max)
	h.netRx = appendCap(h.netRx, s.Host.NetRxBps, h.max)
	for _, g := range s.GPUs {
		series := h.gpu(g.Index)
		util := g.Util
		if !g.UtilKnown {
			util = last(series.util)
		}
		series.util = appendCap(series.util, util, h.max)
		series.vram = appendCap(series.vram, g.MemPercent(), h.max)
	}
	for _, e := range s.Engines {
		series := h.engine(e.Kind)
		v := 0.0
		switch {
		case !e.Up:
			v = 0
		case e.TokensKnown:
			v = e.TokensPerSec
		default:
			v = last(series.tokens)
		}
		series.tokens = appendCap(series.tokens, v, h.max)
	}
}

// CPU is the host CPU percent series.
func (h *History) CPU() []float64 {
	return copyOf(nilSafe(h).cpu)
}

// Mem is the host memory percent series.
func (h *History) Mem() []float64 {
	return copyOf(nilSafe(h).mem)
}

// NetRx is received bytes per second.
func (h *History) NetRx() []float64 {
	return copyOf(nilSafe(h).netRx)
}

// GPUUtil is one device's SM utilization.
func (h *History) GPUUtil(index int) []float64 {
	if h == nil {
		return nil
	}
	s := h.gpus[index]
	if s == nil {
		return nil
	}
	return copyOf(s.util)
}

// GPUMem is one device's VRAM percent.
func (h *History) GPUMem(index int) []float64 {
	if h == nil {
		return nil
	}
	s := h.gpus[index]
	if s == nil {
		return nil
	}
	return copyOf(s.vram)
}

// Tokens is generation tokens per second for an engine kind.
func (h *History) Tokens(kind string) []float64 {
	if h == nil {
		return nil
	}
	s := h.engines[kind]
	if s == nil {
		return nil
	}
	return copyOf(s.tokens)
}

func nilSafe(h *History) *History {
	if h == nil {
		return &History{}
	}
	return h
}

func (h *History) gpu(index int) *gpuSeries {
	s := h.gpus[index]
	if s == nil {
		s = &gpuSeries{}
		h.gpus[index] = s
	}
	return s
}

func (h *History) engine(kind string) *engineSeries {
	s := h.engines[kind]
	if s == nil {
		s = &engineSeries{}
		h.engines[kind] = s
	}
	return s
}

func copyOf(s []float64) []float64 {
	if s == nil {
		return nil
	}
	return append([]float64(nil), s...)
}

func appendCap(s []float64, v float64, max int) []float64 {
	s = append(s, v)
	if len(s) > max {
		excess := len(s) - max
		copy(s, s[excess:])
		s = s[:max]
	}
	return s
}

func last(s []float64) float64 {
	if len(s) == 0 {
		return 0
	}
	return s[len(s)-1]
}
