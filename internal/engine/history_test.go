package engine

import (
	"testing"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

func TestHistoryCapsAndRepeats(t *testing.T) {
	h := NewHistory(3)
	for i := 0; i < 5; i++ {
		known := i%2 == 0
		h.Push(metrics.Snapshot{
			Host: metrics.Host{CPUPercent: float64(i + 1), MemPercent: 40, NetRxBps: float64(i) * 100},
			GPUs: []metrics.GPU{{
				Index:     0,
				Util:      float64(10 * (i + 1)),
				UtilKnown: known,
				MemUsed:   50,
				MemTotal:  100,
			}},
			Engines: []metrics.Engine{{
				Kind:         "sglang",
				Up:           true,
				TokensPerSec: float64(100 * (i + 1)),
				TokensKnown:  i != 3,
			}},
		})
	}
	cpu := h.CPU()
	if len(cpu) != 3 || cpu[0] != 3 || cpu[2] != 5 {
		t.Fatalf("cpu %v", cpu)
	}
	util := h.GPUUtil(0)
	// Samples 3 and 4 are i=2 and i=3 and i=4 within the cap window i=2,3,4.
	// i=2 known util 30, i=3 unknown repeats 30, i=4 known util 50.
	if len(util) != 3 || util[1] != util[0] {
		t.Fatalf("util %v", util)
	}
	tok := h.Tokens("sglang")
	if len(tok) != 3 {
		t.Fatalf("tokens %v", tok)
	}
	// i=3 is unknown and repeats i=2 (300). The retained window is i=2,3,4.
	if tok[0] != 300 || tok[1] != 300 || tok[2] != 500 {
		t.Fatalf("token values %v", tok)
	}
}

func TestHistoryDownEngineDropsToZero(t *testing.T) {
	h := NewHistory(4)
	h.Push(metrics.Snapshot{Engines: []metrics.Engine{{
		Kind: "vllm", Up: true, TokensKnown: true, TokensPerSec: 80,
	}}})
	h.Push(metrics.Snapshot{Engines: []metrics.Engine{{
		Kind: "vllm", Up: false,
	}}})
	got := h.Tokens("vllm")
	if len(got) != 2 || got[1] != 0 {
		t.Fatalf("%v", got)
	}
}
