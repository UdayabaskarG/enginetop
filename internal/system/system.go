// Package system collects host CPU, memory, network, disk, and process stats.
package system

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

const primeGap = 200 * time.Millisecond

// Collector keeps the previous counters used to compute rates.
type Collector struct {
	mu       sync.Mutex
	primedAt time.Time
	primed   bool
	cores    map[string]cpu.TimesStat
	netRx    uint64
	netTx    uint64
	diskR    uint64
	diskW    uint64
	ioAt     time.Time
	procCPU  map[int]procSample
}

type procSample struct {
	user   float64
	system float64
	at     time.Time
}

// New records a baseline so the first collection can produce a CPU percent.
func New() *Collector {
	c := &Collector{
		cores:    map[string]cpu.TimesStat{},
		procCPU:  map[int]procSample{},
		primedAt: time.Now(),
	}
	if times, err := cpu.Times(true); err == nil {
		for _, t := range times {
			c.cores[t.CPU] = t
		}
	}
	c.netRx, c.netTx = readNet()
	c.diskR, c.diskW = readDisk()
	c.ioAt = c.primedAt
	return c
}

// Collect samples the host. The first call waits briefly so CPU and byte
// rates are measured over a real interval instead of reporting zero.
func (c *Collector) Collect(ctx context.Context) (metrics.Host, []metrics.Process, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.primed {
		wait := primeGap - time.Since(c.primedAt)
		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		c.primed = true
	}

	now := time.Now()
	var h metrics.Host
	h.OS = runtime.GOOS
	h.Arch = runtime.GOARCH
	h.Hostname, _ = os.Hostname()

	if info, err := host.InfoWithContext(ctx); err == nil && info != nil {
		if info.Hostname != "" {
			h.Hostname = info.Hostname
		}
		if info.OS != "" {
			h.OS = info.OS
		}
		if info.KernelArch != "" {
			h.Arch = info.KernelArch
		}
		h.Uptime = time.Duration(info.Uptime) * time.Second
	}
	if infos, err := cpu.InfoWithContext(ctx); err == nil && len(infos) > 0 {
		h.CPUModel = strings.TrimSpace(infos[0].ModelName)
	}
	if avg, err := load.AvgWithContext(ctx); err == nil && avg != nil {
		h.Load1, h.Load5, h.Load15 = avg.Load1, avg.Load5, avg.Load15
	}
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		h.MemUsed = vm.Used
		h.MemTotal = vm.Total
		h.MemPercent = vm.UsedPercent
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil && sw != nil {
		h.SwapUsed = sw.Used
		h.SwapTotal = sw.Total
	}

	if times, err := cpu.TimesWithContext(ctx, true); err == nil {
		h.Cores = make([]metrics.Core, 0, len(times))
		var sum float64
		next := make(map[string]cpu.TimesStat, len(times))
		for i, t := range times {
			next[t.CPU] = t
			pct := 0.0
			if prev, ok := c.cores[t.CPU]; ok {
				pct = busyPercent(prev, t)
			}
			id := i
			if n, ok := coreID(t.CPU); ok {
				id = n
			}
			h.Cores = append(h.Cores, metrics.Core{ID: id, Percent: pct})
			sum += pct
		}
		if len(h.Cores) > 0 {
			h.CPUPercent = sum / float64(len(h.Cores))
		}
		c.cores = next
	}

	rx, tx := readNet()
	dr, dw := readDisk()
	if !c.ioAt.IsZero() {
		dt := now.Sub(c.ioAt).Seconds()
		if dt > 0 {
			h.NetRxBps = counterRate(c.netRx, rx, dt)
			h.NetTxBps = counterRate(c.netTx, tx, dt)
			h.NetKnown = true
			h.DiskReadBps = counterRate(c.diskR, dr, dt)
			h.DiskWriteBps = counterRate(c.diskW, dw, dt)
			h.DiskKnown = dr > 0 || dw > 0 || c.diskR > 0 || c.diskW > 0
		}
	}
	c.netRx, c.netTx, c.diskR, c.diskW, c.ioAt = rx, tx, dr, dw, now

	procs := c.processes(ctx, now)
	if h.MemTotal == 0 && len(procs) == 0 {
		return h, nil, fmt.Errorf("host metrics unavailable")
	}
	return h, procs, nil
}

func (c *Collector) processes(ctx context.Context, now time.Time) []metrics.Process {
	list, err := process.ProcessesWithContext(ctx)
	if err != nil {
		return nil
	}
	out := make([]metrics.Process, 0, len(list))
	seen := make(map[int]struct{}, len(list))
	for _, p := range list {
		if ctx.Err() != nil {
			break
		}
		pid := int(p.Pid)
		seen[pid] = struct{}{}
		item := metrics.Process{PID: pid, User: "-"}
		if name, err := p.Name(); err == nil {
			item.Command = name
		}
		if cmd, err := p.Cmdline(); err == nil {
			cmd = strings.Join(strings.Fields(cmd), " ")
			if cmd != "" {
				item.Command = cmd
			}
		}
		if item.Command == "" {
			item.Command = fmt.Sprintf("pid %d", pid)
		}
		if len(item.Command) > 512 {
			item.Command = item.Command[:512]
		}
		if user, err := p.Username(); err == nil && user != "" {
			item.User = user
		}
		if mi, err := p.MemoryInfo(); err == nil && mi != nil {
			item.RSS = mi.RSS
		}
		if mp, err := p.MemoryPercent(); err == nil {
			item.MemPercent = float64(mp)
		}
		if times, err := p.Times(); err == nil && times != nil {
			prev, ok := c.procCPU[pid]
			item.CPU = processCPU(prev, ok, times.User, times.System, now)
			c.procCPU[pid] = procSample{user: times.User, system: times.System, at: now}
		}
		out = append(out, item)
	}
	for pid := range c.procCPU {
		if _, ok := seen[pid]; !ok {
			delete(c.procCPU, pid)
		}
	}
	return out
}

func busyPercent(prev, cur cpu.TimesStat) float64 {
	pb, pt := busyTotal(prev)
	cb, ct := busyTotal(cur)
	dt := ct - pt
	db := cb - pb
	if dt <= 0 || db < 0 {
		return 0
	}
	p := db / dt * 100
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func busyTotal(t cpu.TimesStat) (busy, total float64) {
	// Guest time is already included in User on Linux, so it is not added again.
	// Iowait counts as busy, matching the usual top/btop reading of CPU percent.
	total = t.User + t.System + t.Nice + t.Idle + t.Iowait + t.Irq + t.Softirq + t.Steal
	busy = total - t.Idle
	return busy, total
}

func processCPU(prev procSample, ok bool, user, system float64, now time.Time) float64 {
	if !ok {
		return 0
	}
	dt := now.Sub(prev.at).Seconds()
	if dt <= 0 {
		return 0
	}
	d := (user + system) - (prev.user + prev.system)
	if d < 0 {
		return 0
	}
	return d / dt * 100
}

func counterRate(prev, cur uint64, dt float64) float64 {
	if dt <= 0 || cur < prev {
		return 0
	}
	return float64(cur-prev) / dt
}

func readNet() (rx, tx uint64) {
	counters, err := net.IOCounters(true)
	if err != nil {
		return 0, 0
	}
	for _, n := range counters {
		if n.Name == "lo" || n.Name == "lo0" {
			continue
		}
		rx += n.BytesRecv
		tx += n.BytesSent
	}
	return rx, tx
}

func readDisk() (read, write uint64) {
	counters, err := disk.IOCounters()
	if err != nil {
		return 0, 0
	}
	for _, d := range counters {
		read += d.ReadBytes
		write += d.WriteBytes
	}
	return read, write
}

func coreID(name string) (int, bool) {
	name = strings.TrimPrefix(name, "cpu")
	if name == "" {
		return 0, false
	}
	n := 0
	for _, r := range name {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// PrintSummary writes a one-shot host summary.
func PrintSummary() error {
	h, procs, err := New().Collect(context.Background())
	if err != nil {
		return err
	}
	fmt.Printf("Host: %s\n", h.Hostname)
	fmt.Printf("OS: %s/%s\n", h.OS, h.Arch)
	if h.CPUModel != "" {
		fmt.Printf("CPU: %s\n", h.CPUModel)
	}
	fmt.Printf("CPU usage: %s across %d cores\n", metrics.FormatPct(h.CPUPercent), len(h.Cores))
	fmt.Printf("Load: %.2f %.2f %.2f\n", h.Load1, h.Load5, h.Load15)
	fmt.Printf("Memory: %s (%s)\n", metrics.FormatBytesPair(h.MemUsed, h.MemTotal), metrics.FormatPct(h.MemPercent))
	if h.SwapTotal > 0 {
		fmt.Printf("Swap: %s\n", metrics.FormatBytesPair(h.SwapUsed, h.SwapTotal))
	}
	fmt.Printf("Uptime: %s\n", metrics.FormatUptime(h.Uptime))
	if h.NetKnown {
		fmt.Printf("Network: rx %s  tx %s\n", metrics.FormatRate(h.NetRxBps), metrics.FormatRate(h.NetTxBps))
	}
	if h.DiskKnown {
		fmt.Printf("Disk: read %s  write %s\n", metrics.FormatRate(h.DiskReadBps), metrics.FormatRate(h.DiskWriteBps))
	}
	fmt.Printf("Processes: %d\n", len(procs))
	return nil
}
