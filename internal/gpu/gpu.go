// Package gpu collects NVIDIA device telemetry through nvidia-smi.
// NVML is intentionally not required so the binary stays free of cgo.
package gpu

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// ErrUnavailable means nvidia-smi is not installed. Callers treat that as an
// empty GPU inventory, not as a host failure.
var ErrUnavailable = errors.New("nvidia-smi is not installed")

// Collector queries the NVIDIA driver. A failed refresh keeps the previous
// sample so a single nvidia-smi timeout does not blank the dashboard.
type Collector struct {
	mu   sync.Mutex
	last []metrics.GPU

	lookPath func(string) (string, error)
	run      func(ctx context.Context, name string, args ...string) (string, error)
}

// New returns a collector that shells out to nvidia-smi.
func New() *Collector {
	return &Collector{
		lookPath: exec.LookPath,
		run:      runCommand,
	}
}

// Collect returns the current devices. ErrUnavailable is returned when the
// tool is missing. A later query error returns the last good sample alongside
// the error so the UI can mark it stale.
func (c *Collector) Collect(ctx context.Context) ([]metrics.GPU, error) {
	if c.lookPath == nil {
		c.lookPath = exec.LookPath
	}
	if c.run == nil {
		c.run = runCommand
	}
	path, err := c.lookPath("nvidia-smi")
	if err != nil {
		return nil, ErrUnavailable
	}
	gpus, err := c.query(ctx, path)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if len(c.last) == 0 {
			return nil, err
		}
		return cloneGPUs(c.last), fmt.Errorf("stale sample: %w", err)
	}
	c.last = cloneGPUs(gpus)
	return gpus, nil
}

func (c *Collector) query(ctx context.Context, path string) ([]metrics.GPU, error) {
	var lastErr error
	for _, fields := range gpuQueries {
		out, err := c.run(ctx, path, "--query-gpu="+fields, "--format=csv,nounits")
		if err != nil {
			lastErr = err
			if noDevices(out) {
				return nil, nil
			}
			continue
		}
		if noDevices(out) {
			return nil, nil
		}
		gpus, perr := ParseGPUCSV(out)
		if perr != nil {
			lastErr = perr
			continue
		}
		if appsOut, aerr := c.run(ctx, path,
			"--query-compute-apps=pid,gpu_uuid,used_gpu_memory,process_name",
			"--format=csv,nounits"); aerr == nil {
			if apps, perr := ParseAppsCSV(appsOut); perr == nil {
				gpus = AttachApps(gpus, apps)
			}
		}
		return gpus, nil
	}
	if lastErr == nil {
		lastErr = errors.New("nvidia-smi returned no data")
	}
	return nil, lastErr
}

var gpuQueries = []string{
	"index,uuid,name,utilization.gpu,utilization.memory,memory.used,memory.total,temperature.gpu,power.draw,power.limit,fan.speed,clocks.sm,clocks.mem",
	"index,uuid,name,utilization.gpu,memory.used,memory.total,temperature.gpu,power.draw",
	"index,name,utilization.gpu,memory.used,memory.total,temperature.gpu",
}

func runCommand(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil {
		msg := firstLine(text)
		if msg == "" {
			msg = err.Error()
		}
		return text, errors.New(msg)
	}
	return text, nil
}

func noDevices(out string) bool {
	s := strings.ToLower(out)
	return strings.Contains(s, "no devices were found") || strings.Contains(s, "failed to initialize nvml") && strings.Contains(s, "no devices")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

func cloneGPUs(in []metrics.GPU) []metrics.GPU {
	out := make([]metrics.GPU, len(in))
	for i, g := range in {
		out[i] = g
		if len(g.Processes) > 0 {
			out[i].Processes = append([]metrics.GPUProc(nil), g.Processes...)
		}
	}
	return out
}

// PrintSummary writes a one-shot GPU table.
func PrintSummary() error {
	gpus, err := New().Collect(context.Background())
	if errors.Is(err, ErrUnavailable) {
		fmt.Println("NVIDIA GPU tooling not detected (nvidia-smi is not in PATH).")
		fmt.Println("Install a supported NVIDIA driver to enable this collector.")
		return nil
	}
	if err != nil && len(gpus) == 0 {
		return err
	}
	if err != nil {
		fmt.Println("warning:", err)
	}
	if len(gpus) == 0 {
		fmt.Println("No NVIDIA GPUs found.")
		return nil
	}
	fmt.Printf("%-4s %-28s %7s %22s %8s %12s\n", "GPU", "NAME", "UTIL", "VRAM", "TEMP", "POWER")
	for _, g := range gpus {
		fmt.Printf("%-4d %-28s %7s %22s %8s %12s\n",
			g.Index,
			trim(g.Name, 28),
			pctOrNA(g.Util, g.UtilKnown),
			metrics.FormatBytesPair(g.MemUsed, g.MemTotal),
			tempOrNA(g),
			powerOrNA(g),
		)
	}
	return nil
}

// PrintProcesses writes compute processes grouped by GPU.
func PrintProcesses() error {
	gpus, err := New().Collect(context.Background())
	if errors.Is(err, ErrUnavailable) {
		fmt.Println("NVIDIA GPU tooling not detected (nvidia-smi is not in PATH).")
		return nil
	}
	if err != nil && len(gpus) == 0 {
		return err
	}
	if len(gpus) == 0 {
		fmt.Println("No NVIDIA GPUs found.")
		return nil
	}
	any := false
	for _, g := range gpus {
		fmt.Printf("GPU %d  %s\n", g.Index, g.Name)
		if len(g.Processes) == 0 {
			fmt.Println("  no compute processes")
			continue
		}
		any = true
		for _, p := range g.Processes {
			fmt.Printf("  pid %-8d %10s  %s\n", p.PID, metrics.FormatBytes(p.Memory), p.Name)
		}
	}
	if !any {
		fmt.Println("No GPU compute processes.")
	}
	return nil
}

func pctOrNA(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return metrics.FormatPct(v)
}

func tempOrNA(g metrics.GPU) string {
	if !g.TempKnown {
		return "n/a"
	}
	return fmt.Sprintf("%.0f°C", g.TempC)
}

func powerOrNA(g metrics.GPU) string {
	if !g.PowerKnown {
		return "n/a"
	}
	if g.PowerLimitKnown {
		return fmt.Sprintf("%.0f/%.0f W", g.PowerW, g.PowerLimitW)
	}
	return fmt.Sprintf("%.0f W", g.PowerW)
}

func trim(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}
