package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/config"
	"github.com/UdayabaskarG/enginetop/internal/engine"
	"github.com/UdayabaskarG/enginetop/internal/metrics"
	"github.com/UdayabaskarG/enginetop/internal/process"
	tea "github.com/charmbracelet/bubbletea"
)

func TestDashboardFits(t *testing.T) {
	for _, sz := range [][2]int{{64, 18}, {80, 24}, {120, 40}, {160, 50}} {
		m := fixtureModel(sz[0], sz[1])
		assertFrame(t, m.View(), sz[0], sz[1])
		m.showHelp = true
		assertFrame(t, m.View(), sz[0], sz[1])
		m.showHelp = false
		m.overview = true
		assertFrame(t, m.View(), sz[0], sz[1])
	}
	small := fixtureModel(40, 10)
	assertFrame(t, small.View(), 40, 10)
}

func TestDashboardShowsGPUProcessesAndInference(t *testing.T) {
	m := fixtureModel(120, 40)
	plain := stripANSI(m.View())
	for _, want := range []string{
		"EngineTop", "0.3.0", "H100", "highcpu-worker", "SGLang", "vLLM",
		"TTFT", "TPOT", "KV", "qwen/qwen2.5-0.5b", "280/700W",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q\n%s", want, plain)
		}
	}
	if strings.Index(plain, "highcpu-worker") > strings.Index(plain, "highmem-server") {
		t.Fatal("CPU sort should list highcpu-worker first")
	}

	next, _ := m.Update(runeKey("2"))
	m = next.(Model)
	plain = stripANSI(m.View())
	if strings.Contains(plain, "280/700W") || !strings.Contains(plain, "120/400W") {
		t.Fatal("GPU 2 should show the A100")
	}

	next, _ = m.Update(runeKey("m"))
	m = next.(Model)
	plain = stripANSI(m.View())
	if strings.Index(plain, "highmem-server") > strings.Index(plain, "highcpu-worker") {
		t.Fatal("memory sort should list highmem-server first")
	}

	for _, r := range []string{"/", "h", "i", "g", "h", "c", "p", "u"} {
		next, _ = m.Update(runeKey(r))
		m = next.(Model)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	plain = stripANSI(m.View())
	if strings.Contains(plain, "highmem-server") || !strings.Contains(plain, "highcpu-worker") {
		t.Fatal("filter should keep only highcpu-worker")
	}
	assertFrame(t, m.View(), 120, 40)
}

func TestIntervalSteps(t *testing.T) {
	if got := stepInterval(time.Second, true); got != 500*time.Millisecond {
		t.Fatalf("faster %s", got)
	}
	if got := stepInterval(time.Second, false); got != 2*time.Second {
		t.Fatalf("slower %s", got)
	}
	m := fixtureModel(80, 24)
	next, _ := m.Update(runeKey("+"))
	if next.(Model).cfg.Interval != 500*time.Millisecond {
		t.Fatalf("interval %s", next.(Model).cfg.Interval)
	}
}

func fixtureModel(width, height int) Model {
	snap := metrics.Snapshot{
		Host: metrics.Host{
			Hostname:   "gpu-box",
			OS:         "linux",
			Arch:       "amd64",
			CPUModel:   "AMD EPYC 9654",
			CPUPercent: 37.5,
			Cores: []metrics.Core{
				{ID: 0, Percent: 80},
				{ID: 1, Percent: 12},
				{ID: 2, Percent: 55},
				{ID: 3, Percent: 4},
			},
			MemUsed:      40 << 30,
			MemTotal:     128 << 30,
			MemPercent:   31.2,
			Load1:        2.1,
			Load5:        1.4,
			Load15:       0.9,
			NetRxBps:     12 << 20,
			NetTxBps:     1 << 20,
			NetKnown:     true,
			DiskReadBps:  80 << 20,
			DiskWriteBps: 4 << 20,
			DiskKnown:    true,
			Uptime:       5 * time.Hour,
		},
		GPUs: []metrics.GPU{
			{
				Index: 0, Name: "NVIDIA H100 80GB HBM3", UUID: "GPU-abc",
				Util: 64, UtilKnown: true,
				MemUsed: 38 << 30, MemTotal: 80 << 30,
				TempC: 62, TempKnown: true,
				PowerW: 280, PowerKnown: true, PowerLimitW: 700, PowerLimitKnown: true,
				ClockSM: 1980, ClockSMKnown: true,
				Processes: []metrics.GPUProc{{PID: 4321, Name: "python", Memory: 18 << 30}},
			},
			{
				Index: 1, Name: "NVIDIA A100 80GB", UUID: "GPU-def",
				Util: 12, UtilKnown: true,
				MemUsed: 4 << 30, MemTotal: 80 << 30,
				TempC: 41, TempKnown: true,
				PowerW: 120, PowerKnown: true, PowerLimitW: 400, PowerLimitKnown: true,
			},
		},
		Processes: []metrics.Process{
			{PID: 4321, User: "trainer", CPU: 90, MemPercent: 4, RSS: 2 << 30, Command: "highcpu-worker", GPUs: []metrics.GPUUse{{Index: 0, Memory: 18 << 30}}},
			{PID: 200, User: "web", CPU: 3, MemPercent: 55, RSS: 20 << 30, Command: "highmem-server"},
			{PID: 7, User: "root", CPU: 1, MemPercent: 0.2, Command: "systemd"},
		},
		Engines: []metrics.Engine{
			{
				Kind: "sglang", Name: "SGLang", Endpoint: "http://127.0.0.1:30000/metrics",
				Model: "qwen/qwen2.5-0.5b", Up: true, Status: "live",
				TokensPerSec: 128.4, TokensKnown: true, PromptPerSec: 40, PromptKnown: true,
				TTFT: 42 * time.Millisecond, TTFTKnown: true,
				TPOT: 18 * time.Millisecond, TPOTKnown: true,
				KVPercent: 78, KVKnown: true, Running: 3, RunningKnown: true, Waiting: 1, WaitingKnown: true,
			},
			{
				Kind: "vllm", Name: "vLLM", Endpoint: "http://127.0.0.1:8000/metrics",
				Model: "meta-llama/Llama-3.1-8B", Up: true, Status: "live",
				TokensPerSec: 86, TokensKnown: true,
				TTFT: 120 * time.Millisecond, TTFTKnown: true,
				TPOT: 22 * time.Millisecond, TPOTKnown: true,
				KVPercent: 33, KVKnown: true, Running: 4, RunningKnown: true, WaitingKnown: true,
			},
		},
	}
	hist := engine.NewHistory(32)
	for i := 0; i < 16; i++ {
		sample := snap
		sample.Host.CPUPercent = float64(20 + i)
		sample.GPUs = append([]metrics.GPU(nil), snap.GPUs...)
		sample.GPUs[0].Util = float64(40 + i)
		sample.Engines = append([]metrics.Engine(nil), snap.Engines...)
		sample.Engines[0].TokensPerSec = float64(80 + i*3)
		hist.Push(sample)
	}
	return Model{
		cfg: config.Config{
			SGLangURL: "http://127.0.0.1:30000",
			VLLMURL:   "http://127.0.0.1:8000",
			Interval:  time.Second,
		},
		width:    width,
		height:   height,
		snapshot: snap,
		history:  hist,
		ready:    true,
		sortKey:  process.ByCPU,
		focus:    focusGPU,
	}
}

func runeKey(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}
