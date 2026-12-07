package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/metrics"
	"github.com/UdayabaskarG/enginetop/internal/process"
	"github.com/UdayabaskarG/enginetop/internal/version"
	"github.com/charmbracelet/lipgloss"
)

type layout struct {
	topH, gpuH, botH int
	cpuW, memW, netW int
	procW, infW      int
}

func (l layout) procRows() int {
	n := l.botH - 3
	if n < 1 {
		return 1
	}
	return n
}

func (m Model) layout() layout {
	body := m.height - 2
	topH := body * 26 / 100
	gpuH := body * 26 / 100
	if topH < 5 {
		topH = 5
	}
	if gpuH < 5 {
		gpuH = 5
	}
	botH := body - topH - gpuH
	if botH < 5 {
		need := 5 - botH
		botH = 5
		for need > 0 && topH > 5 {
			topH--
			need--
		}
		for need > 0 && gpuH > 5 {
			gpuH--
			need--
		}
	}
	sum := topH + gpuH + botH
	if sum < body {
		botH += body - sum
	} else if sum > body && botH > sum-body {
		botH -= sum - body
	}

	cpuW := m.width / 2
	rest := m.width - cpuW
	memW := rest / 2
	netW := rest - memW

	infW := m.width * 38 / 100
	if infW < 28 {
		infW = 28
	}
	if max := m.width - 36; infW > max {
		infW = max
	}
	if infW < 8 {
		infW = 8
	}
	return layout{
		topH: topH, gpuH: gpuH, botH: botH,
		cpuW: cpuW, memW: memW, netW: netW,
		procW: m.width - infW, infW: infW,
	}
}

func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.showHelp && m.width >= 2 && m.height >= 2 {
		return m.viewHelp()
	}
	if m.width < minWidth || m.height < minHeight {
		return m.viewTooSmall()
	}
	return m.viewDashboard()
}

func (m Model) viewTooSmall() string {
	msg := fmt.Sprintf("Terminal %dx%d is too small. EngineTop needs %dx%d.", m.width, m.height, minWidth, minHeight)
	lines := make([]string, m.height)
	for i := range lines {
		lines[i] = clip("", m.width)
	}
	lines[m.height/2] = clip(fg(colText, msg), m.width)
	return strings.Join(lines, "\n")
}

func (m Model) viewHelp() string {
	lines := []string{
		"q quit                 ? or esc close this help",
		"tab / shift+tab        cycle GPU, processes, inference",
		"1-9                    select a GPU",
		"left right   h l       previous or next GPU",
		"0 or a                 show every GPU",
		"c m g n p              sort by CPU, memory, GPU memory, name, PID",
		"r                      reverse the current sort",
		"/                      filter processes by name or pid",
		"j k   up down          scroll the process list",
		"+ -                    refresh faster or slower",
		".                      refresh now",
		"",
		"SGLang  " + m.cfg.SGLangURL,
		"vLLM    " + m.cfg.VLLMURL,
		"",
		"Both panels read Prometheus /metrics.",
		"Start SGLang with --enable-metrics. vLLM serves /metrics on its HTTP port.",
		"Tokens/s, TTFT, TPOT, and KV cache show when the server exports them.",
	}
	return box("Help", m.width, m.height, true, lines)
}

func (m Model) viewDashboard() string {
	l := m.layout()
	header := clip(m.headerLine(), m.width)
	footer := clip(m.footerLine(), m.width)
	top := lipgloss.JoinHorizontal(lipgloss.Top,
		m.cpuBox(l.cpuW, l.topH),
		m.memBox(l.memW, l.topH),
		m.netBox(l.netW, l.topH),
	)
	gpu := m.gpuBox(m.width, l.gpuH)
	bot := lipgloss.JoinHorizontal(lipgloss.Top,
		m.procBox(l.procW, l.botH),
		m.infBox(l.infW, l.botH),
	)
	return strings.Join([]string{header, top, gpu, bot, footer}, "\n")
}

func (m Model) headerLine() string {
	left := boldfg(colTeal, "EngineTop") + fg(colMuted, " "+version.Version)
	if m.ready {
		h := m.snapshot.Host
		left += fg(colText, fmt.Sprintf("  %s  %s/%s", emptyDash(h.Hostname), emptyDash(h.OS), emptyDash(h.Arch)))
		if h.Uptime > 0 {
			left += fg(colMuted, "  up "+metrics.FormatUptime(h.Uptime))
		}
		left += fg(colMuted, fmt.Sprintf("  load %.2f %.2f %.2f", h.Load1, h.Load5, h.Load15))
	} else {
		left += fg(colMuted, "  collecting")
	}
	right := m.cfg.Interval.String()
	if m.collecting && m.ready {
		right = "… " + right
	}
	right = fg(colMuted, right+"  "+time.Now().Format("15:04:05"))
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) footerLine() string {
	if m.filtering {
		return fg(colTeal, " filter: "+m.filter+"_") + fg(colMuted, "   enter apply    esc clear    backspace")
	}
	hints := "q quit   ? help   tab panel   ←→ gpu   1-9 select   0 all   c/m/g/n/p sort   r reverse   / filter   j/k scroll   +/- rate"
	if m.width < 110 {
		hints = "q quit  ? help  ←→ gpu  1-9 select  c/m/g sort  / filter  j/k scroll  +/- rate"
	}
	return fg(colDim, hints)
}

func (m Model) cpuBox(w, h int) string {
	title := "CPU"
	lines := []string{fg(colMuted, "collecting…")}
	if m.ready {
		host := m.snapshot.Host
		lines = []string{boldfg(meterCol(host.CPUPercent), metrics.FormatPct(host.CPUPercent)) + fg(colMuted, fmt.Sprintf("   load %.2f %.2f %.2f", host.Load1, host.Load5, host.Load15))}
		if host.CPUModel != "" && h >= 7 {
			lines = append(lines, fg(colDim, host.CPUModel))
		}
		lines = append(lines, sparkline(m.seriesCPU(), w-2, 100, colTeal))
		rows := h - 2 - len(lines)
		cores, hottest := coresForDisplay(host.Cores, coreSlots(w-2, rows))
		if hottest {
			title = "CPU  hottest"
		}
		lines = append(lines, coreLines(cores, w-2, rows)...)
		if m.snapshot.HostError != "" {
			lines = append(lines, fg(colYellow, m.snapshot.HostError))
		}
	}
	return box(title, w, h, false, lines)
}

func (m Model) memBox(w, h int) string {
	if !m.ready {
		return box("MEM", w, h, false, []string{fg(colMuted, "collecting…")})
	}
	host := m.snapshot.Host
	lines := []string{
		boldfg(meterCol(host.MemPercent), metrics.FormatPct(host.MemPercent)),
		meter(host.MemPercent, maxInt(1, w-2)),
		fg(colText, metrics.FormatBytesPair(host.MemUsed, host.MemTotal)),
	}
	if host.SwapTotal > 0 {
		lines = append(lines, fg(colMuted, "swap "+metrics.FormatBytesPair(host.SwapUsed, host.SwapTotal)))
	}
	lines = append(lines, sparkline(m.seriesMem(), w-2, 100, colViolet))
	return box("MEM", w, h, false, lines)
}

func (m Model) netBox(w, h int) string {
	if !m.ready {
		return box("NET", w, h, false, []string{fg(colMuted, "collecting…")})
	}
	host := m.snapshot.Host
	rx, tx := "n/a", "n/a"
	if host.NetKnown {
		rx = metrics.FormatRate(host.NetRxBps)
		tx = metrics.FormatRate(host.NetTxBps)
	}
	lines := []string{
		fg(colGreen, "↓ "+rx),
		fg(colBlue, "↑ "+tx),
		sparkline(m.seriesNet(), w-2, 0, colGreen),
	}
	if host.DiskKnown {
		lines = append(lines,
			fg(colMuted, "read  "+metrics.FormatRate(host.DiskReadBps)),
			fg(colMuted, "write "+metrics.FormatRate(host.DiskWriteBps)),
		)
	} else {
		lines = append(lines, fg(colDim, "disk n/a"))
	}
	return box("NET", w, h, false, lines)
}

func (m Model) gpuBox(w, h int) string {
	innerW := w - 2
	gpus := m.snapshot.GPUs
	if !m.ready && len(gpus) == 0 {
		return box("GPU", w, h, m.focus == focusGPU, []string{fg(colMuted, "collecting…")})
	}
	if len(gpus) == 0 {
		msg := "No NVIDIA GPUs found."
		switch {
		case strings.Contains(m.snapshot.GPUError, "not installed"):
			msg = "No NVIDIA GPU detected. nvidia-smi is not installed, so this panel stays empty until EngineTop runs on a machine with an NVIDIA driver."
		case m.snapshot.GPUError != "":
			msg = m.snapshot.GPUError
		}
		return box("GPU", w, h, m.focus == focusGPU, wrapText(msg, innerW))
	}

	sel := m.gpuSel
	if sel < 0 || sel >= len(gpus) {
		sel = 0
	}
	title := "GPUs"
	var lines []string
	if m.overview {
		lines = gpuOverview(gpus, sel, innerW, h-2)
	} else {
		g := gpus[sel]
		title = fmt.Sprintf("GPU %d", g.Index)
		if m.snapshot.GPUError != "" {
			title += "  stale"
		}
		lines = []string{fleetLine(gpus, sel)}
		lines = append(lines, deviceLine(g))
		lines = append(lines, utilLine("UTIL", g.Util, g.UtilKnown, m.seriesGPU(g.Index), 100, colGreen, innerW))
		lines = append(lines, vramLine(g, m.seriesVRAM(g.Index), innerW))
		lines = append(lines, gpuProcLine(g))
		if g.MemControllerKnown {
			lines = append(lines, fg(colDim, fmt.Sprintf("memory controller %s", metrics.FormatPct(g.MemController))))
		}
	}
	return box(title, w, h, m.focus == focusGPU, lines)
}

func gpuOverview(gpus []metrics.GPU, sel, width, rows int) []string {
	start := 0
	if len(gpus) > rows && sel >= rows {
		start = sel - rows + 1
	}
	if start+rows > len(gpus) {
		start = len(gpus) - rows
	}
	if start < 0 {
		start = 0
	}
	var lines []string
	for i := start; i < len(gpus) && len(lines) < rows; i++ {
		g := gpus[i]
		mark := "  "
		if i == sel {
			mark = "▸ "
		}
		util := "  n/a"
		if g.UtilKnown {
			util = fmt.Sprintf("%5.1f%%", g.Util)
		}
		barW := 12
		if width < 60 {
			barW = 8
		}
		nameW := 22
		if width < 70 {
			nameW = 16
		}
		name := truncPlain(g.Name, nameW)
		name = name + strings.Repeat(" ", maxInt(0, nameW-lipgloss.Width(name)))
		temp := "     "
		if g.TempKnown {
			temp = fmt.Sprintf("%4.0f°", g.TempC)
		}
		mem := metrics.FormatBytesPair(g.MemUsed, g.MemTotal)
		text := fmt.Sprintf("%s%d  %s  %s ", mark, g.Index, name, util)
		line := text + meter(g.Util, barW) + "  " + mem + "  " + temp
		if i == sel {
			line = boldfg(colTeal, text) + meter(g.Util, barW) + fg(colText, "  "+mem+"  "+temp)
		}
		lines = append(lines, line)
	}
	return lines
}

func fleetLine(gpus []metrics.GPU, sel int) string {
	var b strings.Builder
	for i, g := range gpus {
		if i > 0 {
			b.WriteString("   ")
		}
		pct := "n/a"
		if g.UtilKnown {
			pct = fmt.Sprintf("%.0f%%", g.Util)
		}
		label := fmt.Sprintf("%d %s", g.Index, pct)
		if i == sel {
			b.WriteString(boldfg(colTeal, "▸ "+label))
		} else if g.UtilKnown {
			b.WriteString(fg(meterCol(g.Util), "  "+label))
		} else {
			b.WriteString(fg(colMuted, "  "+label))
		}
	}
	return b.String()
}

func deviceLine(g metrics.GPU) string {
	parts := []string{g.Name}
	if g.TempKnown {
		parts = append(parts, fmt.Sprintf("%.0f°C", g.TempC))
	}
	if g.PowerKnown && g.PowerLimitKnown {
		parts = append(parts, fmt.Sprintf("%.0f/%.0fW", g.PowerW, g.PowerLimitW))
	} else if g.PowerKnown {
		parts = append(parts, fmt.Sprintf("%.0fW", g.PowerW))
	}
	if g.ClockSMKnown {
		parts = append(parts, fmt.Sprintf("%d MHz", g.ClockSM))
	}
	return fg(colText, strings.Join(parts, "   "))
}

func utilLine(label string, pct float64, known bool, spark []float64, scale float64, color lipgloss.Color, width int) string {
	head := fmt.Sprintf("%-5s %6s ", label, pctText(pct, known))
	headW := lipgloss.Width(head)
	remain := width - headW
	if remain < 4 {
		return fg(colMuted, head)
	}
	barW := remain
	sparkW := 0
	if remain >= 22 {
		sparkW = remain / 2
		barW = remain - sparkW - 1
		if barW < 8 {
			barW = 8
			sparkW = remain - barW - 1
		}
	}
	bar := meter(pct, barW)
	if !known {
		bar = fg(colDim, strings.Repeat("░", barW))
	}
	line := fg(colMuted, head) + bar
	if sparkW > 0 {
		line += " " + sparkline(spark, sparkW, scale, color)
	}
	return line
}

func vramLine(g metrics.GPU, spark []float64, width int) string {
	extra := "  " + metrics.FormatBytesPair(g.MemUsed, g.MemTotal)
	extraW := lipgloss.Width(extra)
	known := g.MemTotal > 0
	if extraW < width/2 {
		return utilLine("VRAM", g.MemPercent(), known, spark, 100, colViolet, width-extraW) + fg(colText, extra)
	}
	return utilLine("VRAM", g.MemPercent(), known, spark, 100, colViolet, width)
}

func gpuProcLine(g metrics.GPU) string {
	if len(g.Processes) == 0 {
		return fg(colDim, "no compute processes")
	}
	parts := make([]string, 0, 3)
	limit := len(g.Processes)
	if limit > 3 {
		limit = 3
	}
	for _, p := range g.Processes[:limit] {
		parts = append(parts, process.BaseCommand(p.Name)+" "+metrics.FormatBytes(p.Memory))
	}
	line := strings.Join(parts, "   ")
	if len(g.Processes) > 3 {
		line += fmt.Sprintf("   +%d", len(g.Processes)-3)
	}
	return fg(colMuted, line)
}

func (m Model) procBox(w, h int) string {
	list, top := m.visibleProcs(maxInt(1, h-3))
	title := m.procTitle(list, top, maxInt(1, h-3))
	if !m.ready {
		return box(title, w, h, m.focus == focusProc, []string{fg(colMuted, "collecting…")})
	}
	spec := measureCols(w - 2)
	lines := []string{spec.header(m.sortKey, m.sortAsc)}
	if len(list) == 0 {
		msg := "no processes"
		if m.filter != "" {
			msg = "no processes match /" + m.filter
		}
		lines = append(lines, fg(colDim, msg))
	}
	for i := top; i < len(list) && len(lines) < h-2; i++ {
		lines = append(lines, spec.row(list[i]))
	}
	return box(title, w, h, m.focus == focusProc, lines)
}

func (m Model) procTitle(list []metrics.Process, top, rows int) string {
	end := top + rows
	if end > len(list) {
		end = len(list)
	}
	span := " 0"
	if len(list) > 0 {
		span = fmt.Sprintf(" %d-%d/%d", top+1, end, len(list))
	}
	filt := ""
	if m.filter != "" || m.filtering {
		filt = "  /" + m.filter
		if m.filtering {
			filt += "_"
		}
	}
	arrow := "↓"
	if m.sortAsc {
		arrow = "↑"
	}
	return "Processes" + span + filt + "  " + m.sortKey.Name() + arrow
}

func (m Model) visibleProcs(rows int) ([]metrics.Process, int) {
	list := process.Filter(m.snapshot.Processes, m.filter)
	process.Sort(list, m.sortKey, m.sortAsc)
	top := m.procTop
	maxTop := len(list) - rows
	if maxTop < 0 {
		maxTop = 0
	}
	if top > maxTop {
		top = maxTop
	}
	if top < 0 {
		top = 0
	}
	return list, top
}

func (m Model) infBox(w, h int) string {
	innerW := w - 2
	innerH := h - 2
	engines := m.snapshot.Engines
	if len(engines) == 0 {
		engines = []metrics.Engine{
			{Kind: "sglang", Name: "SGLang", Status: "collecting…"},
			{Kind: "vllm", Name: "vLLM", Status: "collecting…"},
		}
	}
	sep := 0
	if innerH >= 8 && len(engines) > 1 {
		sep = 1
	}
	topN := innerH
	botN := 0
	if len(engines) > 1 {
		topN = (innerH - sep) / 2
		botN = innerH - sep - topN
		if topN < 1 {
			topN = 1
			botN = maxInt(0, innerH-sep-topN)
		}
	}
	lines := m.engineLines(engines[0], innerW, topN)
	if sep == 1 {
		lines = append(lines, fg(colDim, strings.Repeat("─", maxInt(1, innerW))))
	}
	if len(engines) > 1 && botN > 0 {
		lines = append(lines, m.engineLines(engines[1], innerW, botN)...)
	}
	return box("Inference", w, h, m.focus == focusInf, lines)
}

func (m Model) engineLines(e metrics.Engine, width, n int) []string {
	if n <= 0 {
		return nil
	}
	lines := []string{engineTitle(e)}
	switch {
	case !m.ready && !e.Up && e.Status == "":
		lines = append(lines, fg(colMuted, "collecting…"))
	case !e.Up:
		lines = append(lines,
			fg(colDim, e.Endpoint),
			fg(colYellow, downHint(e)),
			fg(colDim, engineHint(e)),
		)
	case n <= 3:
		lines = append(lines, compactStats(e))
		if n >= 3 {
			lines = append(lines, queueLine(e))
		}
	default:
		lines = append(lines, tokenLine(e))
		if n >= 6 {
			lines = append(lines, sparkline(m.seriesTokens(e.Kind), width, 0, colTeal))
		}
		lines = append(lines, latencyLine(e))
		lines = append(lines, kvLine(e, width))
		if len(lines) < n {
			lines = append(lines, queueLine(e))
		}
	}
	if len(lines) > n {
		lines = lines[:n]
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines
}

func engineTitle(e metrics.Engine) string {
	dot := fg(colRed, "○")
	state := fg(colRed, "down")
	if e.Up {
		dot = fg(colGreen, "●")
		state = fg(colGreen, "live")
	}
	model := ""
	if e.Model != "" {
		model = "  " + fg(colViolet, e.Model)
	}
	return boldfg(colText, e.Name) + "  " + dot + " " + state + model
}

func tokenLine(e metrics.Engine) string {
	tok := "n/a"
	if e.TokensKnown {
		tok = metrics.FormatTok(e.TokensPerSec)
	}
	prompt := ""
	if e.PromptKnown {
		prompt = "   prompt " + metrics.FormatTok(e.PromptPerSec)
	}
	return boldfg(colTeal, tok) + fg(colMuted, " tok/s"+prompt)
}

func compactStats(e metrics.Engine) string {
	return tokenLine(e) + fg(colMuted, "  "+latencyText(e)+"  KV "+pctOrNA(e.KVPercent, e.KVKnown))
}

func latencyLine(e metrics.Engine) string {
	return fg(colText, latencyText(e))
}

func latencyText(e metrics.Engine) string {
	ttft := "n/a"
	tpot := "n/a"
	if e.TTFTKnown {
		ttft = metrics.FormatLatency(e.TTFT)
	}
	if e.TPOTKnown {
		tpot = metrics.FormatLatency(e.TPOT)
	}
	return "TTFT " + ttft + "   TPOT " + tpot
}

func kvLine(e metrics.Engine, width int) string {
	if !e.KVKnown {
		return fg(colMuted, "KV   n/a")
	}
	label := fmt.Sprintf("KV   %6s ", metrics.FormatPct(e.KVPercent))
	barW := width - lipgloss.Width(label)
	if barW < 1 {
		return fg(colMuted, label)
	}
	return fg(colMuted, label) + meter(e.KVPercent, barW)
}

func queueLine(e metrics.Engine) string {
	return fg(colMuted, fmt.Sprintf("run %s   wait %s", countOrNA(e.Running, e.RunningKnown), countOrNA(e.Waiting, e.WaitingKnown)))
}

func downHint(e metrics.Engine) string {
	switch e.Status {
	case "metrics not enabled":
		return "this port has no /metrics yet"
	case "not reachable":
		return "no server is listening here"
	case "host not found":
		return "that host name did not resolve"
	case "timed out":
		return "the server did not answer in time"
	case "":
		return "waiting for a scrape"
	default:
		return e.Status
	}
}

func engineHint(e metrics.Engine) string {
	if e.Kind == "vllm" {
		return "vLLM publishes /metrics on its HTTP port"
	}
	return "start SGLang with --enable-metrics"
}

func (m Model) seriesCPU() []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.CPU()
}

func (m Model) seriesMem() []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.Mem()
}

func (m Model) seriesNet() []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.NetRx()
}

func (m Model) seriesGPU(index int) []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.GPUUtil(index)
}

func (m Model) seriesVRAM(index int) []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.GPUMem(index)
}

func (m Model) seriesTokens(kind string) []float64 {
	if m.history == nil {
		return nil
	}
	return m.history.Tokens(kind)
}

func coresForDisplay(cores []metrics.Core, slots int) ([]metrics.Core, bool) {
	if slots <= 0 || len(cores) == 0 {
		return nil, false
	}
	out := append([]metrics.Core(nil), cores...)
	if len(out) <= slots {
		sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out, false
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Percent == out[j].Percent {
			return out[i].ID < out[j].ID
		}
		return out[i].Percent > out[j].Percent
	})
	return out[:slots], true
}

func coreSlots(width, rows int) int {
	if rows <= 0 {
		return 0
	}
	if width >= 36 {
		return rows * 2
	}
	return rows
}

func coreLines(cores []metrics.Core, width, rows int) []string {
	if rows <= 0 || len(cores) == 0 || width < 10 {
		return nil
	}
	cols := 1
	if width >= 36 {
		cols = 2
	}
	colW := width
	gap := 0
	if cols == 2 {
		gap = 1
		colW = (width - gap) / 2
	}
	var lines []string
	for r := 0; r < rows; r++ {
		parts := make([]string, cols)
		any := false
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if i >= len(cores) {
				parts[c] = strings.Repeat(" ", colW)
				continue
			}
			any = true
			parts[c] = coreCell(cores[i], colW)
		}
		if !any {
			break
		}
		line := parts[0]
		if cols == 2 {
			line += strings.Repeat(" ", width-colW*2) + parts[1]
		}
		lines = append(lines, line)
	}
	return lines
}

func coreCell(c metrics.Core, width int) string {
	id := fmt.Sprintf("%2d ", c.ID)
	pct := fmt.Sprintf("%5.1f%%", c.Percent)
	barW := width - lipgloss.Width(id) - lipgloss.Width(pct)
	if barW < 1 {
		return clip(fg(colMuted, id+pct), width)
	}
	return fg(colMuted, id) + meter(c.Percent, barW) + fg(meterCol(c.Percent), pct)
}

type colSpec struct {
	pid, user, cpu, mem, gpu, vram, cmd int
	userOn, gpuOn                       bool
}

func measureCols(width int) colSpec {
	c := colSpec{pid: 6, cpu: 6, mem: 6, vram: 8}
	gaps := 4
	if width >= 68 {
		c.userOn = true
		c.user = 9
		c.gpuOn = true
		c.gpu = 4
		c.pid = 7
		gaps = 6
	} else if width >= 52 {
		c.userOn = true
		c.user = 8
		gaps = 5
	}
	used := c.pid + c.cpu + c.mem + c.vram + gaps
	if c.userOn {
		used += c.user
	}
	if c.gpuOn {
		used += c.gpu
	}
	c.cmd = width - used
	if c.cmd < 4 && c.gpuOn {
		c.gpuOn = false
		c.cmd += c.gpu + 1
		gaps--
	}
	if c.cmd < 4 && c.userOn {
		c.userOn = false
		c.cmd += c.user + 1
	}
	if c.cmd < 1 {
		c.cmd = 1
	}
	return c
}

func (c colSpec) header(key process.Key, asc bool) string {
	active := "cpu"
	switch key {
	case process.ByMem:
		active = "mem"
	case process.ByGPU:
		active = "vram"
	case process.ByPID:
		active = "pid"
	case process.ByName:
		active = "cmd"
	}
	mark := func(name, id string) string {
		if id != active {
			return name
		}
		if asc {
			return name + "↑"
		}
		return name + "↓"
	}
	cells := []cell{
		{mark("PID", "pid"), c.pid, true, colMuted, false},
	}
	if c.userOn {
		cells = append(cells, cell{"USER", c.user, false, colMuted, false})
	}
	cells = append(cells,
		cell{mark("CPU", "cpu"), c.cpu, true, colMuted, false},
		cell{mark("MEM", "mem"), c.mem, true, colMuted, false},
	)
	if c.gpuOn {
		cells = append(cells, cell{"GPU", c.gpu, true, colMuted, false})
	}
	cells = append(cells,
		cell{mark("VRAM", "vram"), c.vram, true, colMuted, false},
		cell{mark("COMMAND", "cmd"), c.cmd, false, colMuted, false},
	)
	for i := range cells {
		plain := strings.TrimRight(strings.TrimRight(cells[i].text, "↑"), "↓")
		if (active == "pid" && plain == "PID") || (active == "cpu" && plain == "CPU") ||
			(active == "mem" && plain == "MEM") || (active == "vram" && plain == "VRAM") ||
			(active == "cmd" && plain == "COMMAND") {
			cells[i].color = colTeal
			cells[i].bold = true
		}
	}
	return joinCells(cells)
}

func (c colSpec) row(p metrics.Process) string {
	vram := "-"
	vramCol := colDim
	if p.GPUMem() > 0 {
		vram = metrics.FormatBytes(p.GPUMem())
		vramCol = colViolet
	}
	cells := []cell{
		{fmt.Sprintf("%d", p.PID), c.pid, true, colText, false},
	}
	if c.userOn {
		user := p.User
		if user == "" {
			user = "-"
		}
		cells = append(cells, cell{user, c.user, false, colMuted, false})
	}
	cells = append(cells,
		cell{fmt.Sprintf("%.1f", p.CPU), c.cpu, true, meterCol(p.CPU), false},
		cell{fmt.Sprintf("%.1f", p.MemPercent), c.mem, true, meterCol(p.MemPercent), false},
	)
	if c.gpuOn {
		cells = append(cells, cell{process.GPULabel(p), c.gpu, true, colMuted, false})
	}
	cells = append(cells,
		cell{vram, c.vram, true, vramCol, false},
		cell{p.Command, c.cmd, false, colText, false},
	)
	return joinCells(cells)
}

type cell struct {
	text  string
	width int
	right bool
	color lipgloss.Color
	bold  bool
}

func joinCells(cells []cell) string {
	var b strings.Builder
	for i, c := range cells {
		if i > 0 {
			b.WriteByte(' ')
		}
		text := padCell(c.text, c.width, c.right)
		if c.bold {
			b.WriteString(boldfg(c.color, text))
		} else if c.color != "" {
			b.WriteString(fg(c.color, text))
		} else {
			b.WriteString(text)
		}
	}
	return b.String()
}

func pctText(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return fmt.Sprintf("%.1f%%", v)
}

func pctOrNA(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return metrics.FormatPct(v)
}

func countOrNA(n int, known bool) string {
	if !known {
		return "n/a"
	}
	return fmt.Sprintf("%d", n)
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
