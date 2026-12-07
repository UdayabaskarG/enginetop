package tui

import (
	"strings"
	"time"

	"github.com/UdayabaskarG/enginetop/internal/config"
	"github.com/UdayabaskarG/enginetop/internal/engine"
	"github.com/UdayabaskarG/enginetop/internal/metrics"
	"github.com/UdayabaskarG/enginetop/internal/process"
	tea "github.com/charmbracelet/bubbletea"
)

const (
	focusGPU = iota
	focusProc
	focusInf
)

// Model is the Bubble Tea dashboard. It only displays engine snapshots.
type Model struct {
	eng *engine.Engine
	cfg config.Config

	width  int
	height int

	snapshot   metrics.Snapshot
	history    *engine.History
	ready      bool
	collecting bool

	gpuSel   int
	overview bool
	focus    int

	sortKey process.Key
	sortAsc bool
	procTop int

	filter    string
	filtering bool
	showHelp  bool
}

type snapshotMsg struct {
	snap    metrics.Snapshot
	elapsed time.Duration
}

type tickMsg struct{}

// Run starts the alternate-screen dashboard.
func Run(cfg config.Config) error {
	if cfg.Interval < 250*time.Millisecond {
		cfg.Interval = time.Second
	}
	m := newModel(engine.New(cfg), cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func newModel(eng *engine.Engine, cfg config.Config) Model {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Second
	}
	return Model{
		eng:        eng,
		cfg:        cfg,
		history:    engine.NewHistory(240),
		collecting: true,
		sortKey:    process.ByCPU,
		focus:      focusGPU,
	}
}

func (m Model) Init() tea.Cmd {
	return collectCmd(m.eng)
}

func collectCmd(eng *engine.Engine) tea.Cmd {
	if eng == nil {
		return nil
	}
	return func() tea.Msg {
		start := time.Now()
		snap := eng.Collect(nil)
		return snapshotMsg{snap: snap, elapsed: time.Since(start)}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case snapshotMsg:
		m.snapshot = msg.snap
		m.ready = true
		m.collecting = false
		if m.history == nil {
			m.history = engine.NewHistory(240)
		}
		m.history.Push(msg.snap)
		m.clampGPU()
		wait := m.cfg.Interval - msg.elapsed
		if wait < 50*time.Millisecond {
			wait = 50 * time.Millisecond
		}
		return m, tea.Tick(wait, func(time.Time) tea.Msg { return tickMsg{} })
	case tickMsg:
		if m.collecting {
			return m, nil
		}
		m.collecting = true
		return m, collectCmd(m.eng)
	case tea.KeyMsg:
		return m.onKey(msg)
	}
	return m, nil
}

func (m Model) onKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == "ctrl+c" {
		return m, tea.Quit
	}
	if m.showHelp {
		switch s {
		case "q":
			return m, tea.Quit
		case "?", "esc":
			m.showHelp = false
		}
		return m, nil
	}
	if m.filtering {
		switch s {
		case "enter":
			m.filtering = false
			m.procTop = 0
		case "esc":
			m.filtering = false
			m.filter = ""
			m.procTop = 0
		case "backspace", "ctrl+h":
			runes := []rune(m.filter)
			if len(runes) == 0 {
				m.filtering = false
			} else {
				m.filter = string(runes[:len(runes)-1])
				m.procTop = 0
			}
		default:
			if s == " " || (msg.Type == tea.KeyRunes && s != "" && !strings.HasPrefix(s, "alt+")) {
				m.filter += s
				m.procTop = 0
			}
		}
		return m, nil
	}

	switch s {
	case "q":
		return m, tea.Quit
	case "?", "f1":
		m.showHelp = true
	case "tab":
		m.focus = (m.focus + 1) % 3
	case "shift+tab":
		m.focus = (m.focus + 2) % 3
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		m.gpuSel = int(s[0] - '1')
		m.overview = false
		m.clampGPU()
	case "0", "a":
		m.overview = true
	case "left", "h":
		m.moveGPU(-1)
	case "right", "l":
		m.moveGPU(1)
	case "c":
		m.setSort(process.ByCPU)
	case "m":
		m.setSort(process.ByMem)
	case "g":
		m.setSort(process.ByGPU)
	case "n":
		m.setSort(process.ByName)
	case "p":
		m.setSort(process.ByPID)
	case "r":
		m.sortAsc = !m.sortAsc
		m.procTop = 0
	case "/":
		m.filtering = true
		m.focus = focusProc
	case "up", "k":
		m.scroll(-1)
	case "down", "j":
		m.scroll(1)
	case "pgup", "ctrl+u":
		m.scroll(-m.page())
	case "pgdown", "ctrl+d":
		m.scroll(m.page())
	case "+", "=":
		m.cfg.Interval = stepInterval(m.cfg.Interval, true)
	case "-", "_":
		m.cfg.Interval = stepInterval(m.cfg.Interval, false)
	case ".":
		if !m.collecting {
			m.collecting = true
			return m, collectCmd(m.eng)
		}
	}
	return m, nil
}

func (m *Model) setSort(k process.Key) {
	if m.sortKey == k {
		m.sortAsc = !m.sortAsc
	} else {
		m.sortKey = k
		m.sortAsc = k == process.ByName || k == process.ByPID
	}
	m.procTop = 0
}

func (m *Model) moveGPU(d int) {
	n := len(m.snapshot.GPUs)
	if n == 0 {
		return
	}
	m.overview = false
	m.gpuSel = (m.gpuSel + d%n + n) % n
}

func (m *Model) clampGPU() {
	n := len(m.snapshot.GPUs)
	if n == 0 {
		return
	}
	if m.gpuSel < 0 {
		m.gpuSel = 0
	}
	if m.gpuSel >= n {
		m.gpuSel = n - 1
	}
}

func (m *Model) scroll(d int) {
	m.procTop += d
	if m.procTop < 0 {
		m.procTop = 0
	}
	_, topMax := m.procBounds()
	if m.procTop > topMax {
		m.procTop = topMax
	}
}

func (m Model) page() int {
	rows, _ := m.procBounds()
	if rows < 1 {
		return 1
	}
	return rows
}

func (m Model) procBounds() (rows, topMax int) {
	rows = 1
	if m.width >= minWidth && m.height >= minHeight {
		rows = m.layout().procRows()
	}
	n := len(process.Filter(m.snapshot.Processes, m.filter))
	topMax = n - rows
	if topMax < 0 {
		topMax = 0
	}
	return rows, topMax
}

func stepInterval(cur time.Duration, faster bool) time.Duration {
	steps := []time.Duration{
		250 * time.Millisecond,
		500 * time.Millisecond,
		time.Second,
		2 * time.Second,
		5 * time.Second,
	}
	if faster {
		for i := len(steps) - 1; i >= 0; i-- {
			if steps[i] < cur {
				return steps[i]
			}
		}
		return steps[0]
	}
	for _, step := range steps {
		if step > cur {
			return step
		}
	}
	return steps[len(steps)-1]
}
