// Package engine assembles one snapshot from the host, GPU, and inference collectors.
// The terminal UI consumes snapshots and does not talk to the system itself.
package engine

import (
	"context"
	"sync"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/config"
	"github.com/UdayabaskarG/enginetop/internal/gpu"
	"github.com/UdayabaskarG/enginetop/internal/inference"
	"github.com/UdayabaskarG/enginetop/internal/metrics"
	"github.com/UdayabaskarG/enginetop/internal/process"
	"github.com/UdayabaskarG/enginetop/internal/system"
)

// Engine is the monitoring core behind the dashboard and the one-shot commands
// that want a combined view. Individual commands can still call collectors directly.
type Engine struct {
	sys *system.Collector
	gpu *gpu.Collector
	inf *inference.Collector
}

// New wires the real collectors. The system collector keeps rate baselines
// across Collect calls.
func New(cfg config.Config) *Engine {
	return &Engine{
		sys: system.New(),
		gpu: gpu.New(),
		inf: inference.New(cfg.SGLangURL, cfg.VLLMURL),
	}
}

// Collect reads every source in parallel. A failure in one source is recorded
// on the snapshot and does not drop the others.
func (e *Engine) Collect(ctx context.Context) metrics.Snapshot {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	var (
		host    metrics.Host
		hostErr error
		procs   []metrics.Process
		gpus    []metrics.GPU
		gpuErr  error
		engines []metrics.Engine
		wg      sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		host, procs, hostErr = e.sys.Collect(ctx)
	}()
	go func() {
		defer wg.Done()
		gpus, gpuErr = e.gpu.Collect(ctx)
	}()
	go func() {
		defer wg.Done()
		engines = e.inf.Collect(ctx)
	}()
	wg.Wait()

	snap := metrics.Snapshot{
		Time:      time.Now(),
		Host:      host,
		GPUs:      gpus,
		Processes: process.Attach(procs, gpus),
		Engines:   engines,
	}
	if hostErr != nil {
		snap.HostError = hostErr.Error()
	}
	if gpuErr != nil {
		snap.GPUError = gpuErr.Error()
	}
	return snap
}
