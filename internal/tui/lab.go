// Package tui implements the interactive Bubble Tea biomechanics workbench.
package tui

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/recipe"
	"github.com/hibalos/yure/internal/render"
)

type tickMsg time.Time

type pinnedSnapshot struct {
	Label  string
	MaxY   float64
	MinY   float64
	AI     float64
	RMSE   float64
	HasFEM bool
}

// LabModel holds the state for the interactive yure lab TUI.
type LabModel struct {
	volIdx    int
	condIdx   int
	motionIdx int
	viewIdx   int
	speedIdx  int
	parts     physics.PartsConfig
	softness  float64
	damping   float64
	playing   bool
	cursor    int
	simTime   float64
	lastTick  time.Time
	showPtMap bool
	active    *physics.Trace
	twin      *physics.Trace
	pinned    *pinnedSnapshot
	statusMsg string
	width     int
	height    int
	useColor  bool
}

var (
	labMotions = []physics.MotionPreset{
		physics.MotionRunFitted,
		physics.MotionRunUnseen,
		physics.MotionDance,
		physics.MotionSineY,
	}
	labViews  = render.LabViews()
	labSpeeds = []float64{0.1, 0.25, 0.5, 1.0}
)

// NewLabModel creates a LabModel initialized on the requested volume, condition, motion, and view.
func NewLabModel(vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec) (*LabModel, error) {
	vIdx := slices.Index(physics.VolumesML, vol)
	if vIdx < 0 {
		vIdx = 6 // default 743.54 mL
	}
	cIdx := max(0, slices.Index(physics.Conditions, cond))
	mIdx := max(0, slices.Index(labMotions, motion))
	viewIdx := max(0, slices.Index(labViews, view))

	lm := &LabModel{
		volIdx:    vIdx,
		condIdx:   cIdx,
		motionIdx: mIdx,
		viewIdx:   viewIdx,
		speedIdx:  1, // 0.25x slow-motion by default for clear observation
		parts:     physics.DefaultParts(),
		softness:  1.0,
		damping:   1.0,
		playing:   true,
		useColor:  !render.NoColor(),
		width:     96,
		height:    32,
	}
	if err := lm.recompute(); err != nil {
		return nil, err
	}
	return lm, nil
}

// ActiveView returns the currently selected view specification.
func (m *LabModel) ActiveView() render.ViewSpec {
	return labViews[m.viewIdx]
}

func (m *LabModel) recompute() error {
	vol := physics.VolumesML[m.volIdx]
	cond := physics.Conditions[m.condIdx]
	motion := labMotions[m.motionIdx]
	partsCopy := m.parts

	act, err := physics.SimulatePreset(physics.Options{
		VolumeML:  vol,
		Condition: cond,
		Adult:     true,
		Softness:  m.softness,
		Damping:   m.damping,
		Parts:     new(partsCopy),
	}, motion)
	if err != nil {
		return err
	}

	tw, err := physics.SimulatePreset(physics.Options{
		VolumeML:  vol,
		Condition: cond,
		Adult:     true,
		Softness:  m.softness,
		Damping:   m.damping,
		Parts:     new(physics.LinearTwinParts()),
	}, motion)
	if err != nil {
		return err
	}

	m.active = act
	m.twin = tw
	if len(act.Frames) > 0 && act.DT > 0 {
		duration := float64(len(act.Frames)) * act.DT
		m.simTime = math.Mod(m.simTime, duration)
		if m.simTime < 0 {
			m.simTime += duration
		}
		m.cursor %= len(act.Frames)
	} else {
		m.cursor = 0
		m.simTime = 0
	}
	return nil
}

func (m *LabModel) applyRecompute() {
	if err := m.recompute(); err != nil {
		m.statusMsg = "Simulation error: " + err.Error()
	}
}

func (m *LabModel) tickCmd() tea.Cmd {
	return tea.Tick(33*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Init starts the 30 fps animation ticker.
func (m *LabModel) Init() tea.Cmd {
	return m.tickCmd()
}

// Update handles terminal resize, animation ticks, and keyboard controls.
func (m *LabModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case tickMsg:
		now := time.Time(msg)
		elapsed := 0.033
		if !m.lastTick.IsZero() {
			elapsed = min(0.25, max(0.0, now.Sub(m.lastTick).Seconds()))
		}
		m.lastTick = now
		if m.playing && m.active != nil && len(m.active.Frames) > 0 && m.active.DT > 0 {
			duration := float64(len(m.active.Frames)) * m.active.DT
			m.simTime = math.Mod(m.simTime+elapsed*labSpeeds[m.speedIdx], duration)
			if m.simTime < 0 {
				m.simTime += duration
			}
			m.cursor = int(m.simTime/m.active.DT) % len(m.active.Frames)
		}
		return m, m.tickCmd()
	case tea.KeyMsg:
		m.statusMsg = ""
		return m, m.handleKey(msg.String())
	}
	return m, nil
}

func (m *LabModel) handleKey(key string) tea.Cmd {
	if m.handlePlaybackKey(key) || m.handleModelKey(key) {
		return nil
	}
	switch key {
	case "q", "ctrl+c", "esc":
		return tea.Quit
	case "p", "b":
		m.pinBaseline()
	case "P":
		m.pinned = nil
		m.statusMsg = "Cleared pinned baseline."
	case "e":
		m.exportSnapshot()
	}
	return nil
}

func (m *LabModel) handlePlaybackKey(key string) bool {
	switch key {
	case " ":
		m.playing = !m.playing
	case ",", "left", "h":
		m.playing = false
		if n := len(m.active.Frames); n > 0 {
			m.cursor = (m.cursor - 1 + n) % n
			m.simTime = float64(m.cursor) * m.active.DT
		}
	case ".", "right", "l":
		m.playing = false
		if n := len(m.active.Frames); n > 0 {
			m.cursor = (m.cursor + 1) % n
			m.simTime = float64(m.cursor) * m.active.DT
		}
	case "[":
		m.speedIdx = max(0, m.speedIdx-1)
	case "]":
		m.speedIdx = min(len(labSpeeds)-1, m.speedIdx+1)
	case "tab":
		m.viewIdx = (m.viewIdx + 1) % len(labViews)
	case "g":
		m.showPtMap = !m.showPtMap
	default:
		return false
	}
	return true
}

func (m *LabModel) handleModelKey(key string) bool {
	switch key {
	case "v":
		m.volIdx = (m.volIdx + 1) % len(physics.VolumesML)
	case "V":
		m.volIdx = (m.volIdx - 1 + len(physics.VolumesML)) % len(physics.VolumesML)
	case "c":
		m.condIdx = (m.condIdx + 1) % len(physics.Conditions)
	case "m":
		m.motionIdx = (m.motionIdx + 1) % len(labMotions)
		m.cursor = 0
		m.simTime = 0
	case "1":
		m.parts.Strap = (m.parts.Strap + 1) % 3
	case "2":
		m.parts.Quad = !m.parts.Quad
	case "3":
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "Velocity/Force terms are n/a for 743.54 mL."
			return true
		}
		m.parts.Velocity = !m.parts.Velocity
	case "4":
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "Velocity/Force terms are n/a for 743.54 mL."
			return true
		}
		m.parts.Force = !m.parts.Force
	case "5":
		m.parts.History = !m.parts.History
	case "0":
		m.parts = physics.DefaultParts()
	default:
		return false
	}
	m.applyRecompute()
	return true
}

func (m *LabModel) pinBaseline() {
	maxY, minY, _ := m.active.TipRangeMM()
	rmse, hasFEM := m.active.RMSE19MM()
	m.pinned = &pinnedSnapshot{
		Label: fmt.Sprintf("%smL/%s/%s strap=%s quad=%t hist=%t",
			physics.FormatVolume(m.active.VolumeML), m.active.Condition, m.active.Motion,
			m.parts.Strap.String(), m.parts.Quad, m.parts.History),
		MaxY:   maxY,
		MinY:   minY,
		AI:     physics.AsymmetryIndex(maxY, minY),
		RMSE:   rmse,
		HasFEM: hasFEM,
	}
	m.statusMsg = "Pinned baseline for A/B delta comparison."
}

func (m *LabModel) exportSnapshot() {
	view := labViews[m.viewIdx]
	exp := recipe.Experiment{
		Name:      "yure-lab-snapshot",
		VolumeML:  m.active.VolumeML,
		Condition: m.active.Condition,
		Motion:    m.active.Motion,
		Softness:  m.softness,
		Damping:   m.damping,
		Parts:     m.parts,
		View:      view.Mode,
		Plane:     view.Plane,
	}
	tomlPath, mdPath, err := recipe.ExportBundle("exports", exp, m.active, m.twin, m.cursor)
	if err != nil {
		m.statusMsg = "Export failed: " + err.Error()
		return
	}
	m.statusMsg = fmt.Sprintf("Exported %s & %s", tomlPath, mdPath)
}

func boolTag(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func truncateLine(s string, maxW int) string {
	if maxW <= 0 || lipgloss.Width(s) <= maxW {
		return s
	}
	runes := []rune(s)
	if len(runes) > maxW {
		return string(runes[:maxW])
	}
	return s
}

func (m *LabModel) panelDimensions() (colW, colH int) {
	colW = min(34, max(16, (m.width-6)/3))
	topStraps, _ := m.active.TopActiveStraps(4)
	strapLines := max(1, len(topStraps))
	overhead := 8 + strapLines + 2 // figure non-canvas + PARTS + help
	if m.height > 26 {
		overhead++
	}
	if m.pinned != nil {
		overhead++
	}
	if m.statusMsg != "" {
		overhead++
	}
	if m.showPtMap {
		overhead += 7
	}
	colH = min(16, max(6, m.height-overhead))
	return colW, colH
}

// View renders the interactive workbench frame.
func (m *LabModel) View() string {
	if m.active == nil {
		return "loading..."
	}

	colW, colH := m.panelDimensions()
	var sb strings.Builder
	sb.WriteString(render.Figure(m.active, m.twin, render.FigureOptions{
		View:     labViews[m.viewIdx],
		Cursor:   m.cursor,
		ColW:     colW,
		ColH:     colH,
		MaxWidth: m.width,
		UseColor: m.useColor,
	}))

	if m.showPtMap && m.cursor < len(m.active.Frames) {
		sb.WriteString("\n")
		sb.WriteString(render.PointMap19(m.active.Frames[m.cursor], m.useColor))
	}

	m.writeFooter(&sb)
	return sb.String()
}

func (m *LabModel) writeFooter(sb *strings.Builder) {
	velStr, forceStr := "n/a", "n/a"
	if m.active.VolumeML != physics.ReferenceVolumeML {
		velStr = boolTag(m.parts.Velocity)
		forceStr = boolTag(m.parts.Force)
	}
	playState := "PLAY"
	if !m.playing {
		playState = "PAUSED"
	}
	if m.height > 26 {
		sb.WriteString("\n")
	}

	partsLine := fmt.Sprintf("PARTS  [1]strap:%s  [2]quad:%s  [3]vel:%s  [4]force:%s  [5]hist:%s  [0]reset  |  %s x%.2f  |  %s",
		m.parts.Strap.String(), boolTag(m.parts.Quad), velStr, forceStr, boolTag(m.parts.History),
		playState, labSpeeds[m.speedIdx], labViews[m.viewIdx].ShortLabel())
	if m.width > 0 && m.width < 110 {
		partsLine = fmt.Sprintf("PARTS 1:%s 2:%s 3:%s 4:%s 5:%s | %s x%.2f | %s",
			m.parts.Strap.String(), boolTag(m.parts.Quad), velStr, forceStr, boolTag(m.parts.History),
			playState, labSpeeds[m.speedIdx], labViews[m.viewIdx].ShortLabel())
	}
	sb.WriteString(truncateLine(partsLine, m.width) + "\n")

	if m.pinned != nil {
		aMax, aMin, _ := m.active.TipRangeMM()
		aAI := physics.AsymmetryIndex(aMax, aMin)
		aRMSE, hasFEM := m.active.RMSE19MM()
		deltaLine := fmt.Sprintf("PIN    [%s]  Δupper=%+.1fmm  Δlower=%+.1fmm  ΔAI=%+.3f",
			m.pinned.Label, aMax-m.pinned.MaxY, aMin-m.pinned.MinY, aAI-m.pinned.AI)
		if hasFEM && m.pinned.HasFEM {
			deltaLine += fmt.Sprintf("  ΔRMSE=%+.2fmm", aRMSE-m.pinned.RMSE)
		}
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render(truncateLine(deltaLine, m.width)) + "\n")
	}

	help := "[Space] play  [,/.] step  [[/]] speed  [Tab] view  [g] 19pt-map  [v] vol  [c] cond  [m] motion  [p] pin  [e] export  [q] quit"
	if m.width > 0 && m.width < 125 {
		help = "[Spc]play [,/.]step [[/]]spd [Tab]view [g]map [v/c/m]cfg [p]pin [e]exp [q]quit"
	}
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(truncateLine(help, m.width)) + "\n")
	if m.statusMsg != "" {
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("48")).Render(truncateLine("→ "+m.statusMsg, m.width)) + "\n")
	}
}

// RunLab launches the interactive Bubble Tea 2D biomechanics workbench.
func RunLab(vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec) error {
	m, err := NewLabModel(vol, cond, motion, view)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
