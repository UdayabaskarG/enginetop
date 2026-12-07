package gpu

import (
	"encoding/csv"
	"sort"
	"strconv"
	"strings"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
)

// App is one row from nvidia-smi compute-apps.
type App struct {
	PID    int
	UUID   string
	Memory uint64
	Name   string
}

// ParseGPUCSV parses `nvidia-smi --format=csv` output, with or without a header.
// Memory fields are mebibytes, which is what `--format=csv,nounits` prints.
func ParseGPUCSV(raw string) ([]metrics.GPU, error) {
	rows, err := readCSV(raw)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	header, data := splitHeader(rows, "name")
	out := make([]metrics.GPU, 0, len(data))
	for _, row := range data {
		g, ok := gpuFromRow(header, row)
		if ok {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out, nil
}

// ParseAppsCSV parses `nvidia-smi --query-compute-apps` CSV output.
func ParseAppsCSV(raw string) ([]App, error) {
	rows, err := readCSV(raw)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	header, data := splitHeader(rows, "pid")
	out := make([]App, 0, len(data))
	for _, row := range data {
		pid, ok := atoi(field(header, row, "pid"))
		if !ok || pid <= 0 {
			continue
		}
		mem, _ := atof(field(header, row, "used_gpu_memory"))
		name := field(header, row, "process_name")
		if name == "" {
			name = field(header, row, "process name")
		}
		out = append(out, App{
			PID:    pid,
			UUID:   field(header, row, "gpu_uuid"),
			Memory: mibToBytes(mem),
			Name:   name,
		})
	}
	return out, nil
}

// AttachApps copies compute-app rows onto the matching GPU.
// Matching prefers UUID, then a gpu_index column when present.
func AttachApps(gpus []metrics.GPU, apps []App) []metrics.GPU {
	byUUID := make(map[string]int, len(gpus))
	for i, g := range gpus {
		if g.UUID != "" {
			byUUID[g.UUID] = i
		}
	}
	for _, a := range apps {
		i, ok := byUUID[a.UUID]
		if !ok {
			continue
		}
		gpus[i].Processes = append(gpus[i].Processes, metrics.GPUProc{
			PID:    a.PID,
			Name:   a.Name,
			Memory: a.Memory,
		})
	}
	for i := range gpus {
		procs := gpus[i].Processes
		sort.SliceStable(procs, func(a, b int) bool {
			return procs[a].Memory > procs[b].Memory
		})
		gpus[i].Processes = procs
	}
	return gpus
}

func readCSV(raw string) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(raw))
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r.ReadAll()
}

// splitHeader returns a column map and the data rows.
// When the first row does not contain the marker column, columns are positional
// for the shorter nvidia-smi query used as a fallback.
func splitHeader(rows [][]string, marker string) (map[string]int, [][]string) {
	header := map[string]int{}
	for i, h := range rows[0] {
		header[normHeader(h)] = i
	}
	if _, ok := header[marker]; ok {
		return header, rows[1:]
	}
	return positionalGPUHeader(len(rows[0])), rows
}

func positionalGPUHeader(n int) map[string]int {
	// Matches the shortest fallback query:
	// index, name, utilization.gpu, memory.used, memory.total, temperature.gpu
	names := []string{"index", "name", "utilization.gpu", "memory.used", "memory.total", "temperature.gpu"}
	if n >= 8 {
		names = []string{
			"index", "uuid", "name", "utilization.gpu", "memory.used", "memory.total",
			"temperature.gpu", "power.draw",
		}
	}
	header := map[string]int{}
	for i, name := range names {
		if i >= n {
			break
		}
		header[name] = i
	}
	return header
}

func gpuFromRow(header map[string]int, row []string) (metrics.GPU, bool) {
	name := field(header, row, "name")
	index, indexOK := atoi(field(header, row, "index"))
	if name == "" && !indexOK {
		return metrics.GPU{}, false
	}
	g := metrics.GPU{Index: index, Name: name, UUID: field(header, row, "uuid")}
	if v, ok := atof(field(header, row, "utilization.gpu")); ok {
		g.Util, g.UtilKnown = v, true
	}
	if v, ok := atof(field(header, row, "utilization.memory")); ok {
		g.MemController, g.MemControllerKnown = v, true
	}
	if v, ok := atof(field(header, row, "memory.used")); ok {
		g.MemUsed = mibToBytes(v)
	}
	if v, ok := atof(field(header, row, "memory.total")); ok {
		g.MemTotal = mibToBytes(v)
	}
	if v, ok := atof(field(header, row, "temperature.gpu")); ok {
		g.TempC, g.TempKnown = v, true
	}
	if v, ok := atof(field(header, row, "power.draw")); ok {
		g.PowerW, g.PowerKnown = v, true
	}
	if v, ok := atof(field(header, row, "power.limit")); ok {
		g.PowerLimitW, g.PowerLimitKnown = v, true
	}
	if v, ok := atof(field(header, row, "fan.speed")); ok {
		g.FanPercent, g.FanKnown = v, true
	}
	if v, ok := atoi(field(header, row, "clocks.sm")); ok {
		g.ClockSM, g.ClockSMKnown = v, true
	}
	if v, ok := atoi(field(header, row, "clocks.mem")); ok {
		g.ClockMem, g.ClockMemKnown = v, true
	}
	return g, true
}

func field(header map[string]int, row []string, name string) string {
	i, ok := header[name]
	if !ok || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func normHeader(h string) string {
	h = strings.TrimSpace(strings.ToLower(h))
	if i := strings.IndexByte(h, '['); i >= 0 {
		h = h[:i]
	}
	return strings.TrimSpace(h)
}

func atof(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "[") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func atoi(s string) (int, bool) {
	v, ok := atof(s)
	if !ok {
		return 0, false
	}
	return int(v), true
}

func mibToBytes(mib float64) uint64 {
	if mib <= 0 {
		return 0
	}
	return uint64(mib * 1024 * 1024)
}
