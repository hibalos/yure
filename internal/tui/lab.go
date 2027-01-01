package tui

import (
	"fmt"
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

type LabModel struct {
	volIdx     int
	condIdx    int
	motionIdx  int
	planeIdx   int
	speedIdx   int
	parts      physics.PartsConfig
	softness   float64
	damping    float64
	playing    bool
	cursor     int
	showPtMap  bool
	active     *physics.Trace
	twin       *physics.Trace
	pinned     *pinnedSnapshot
	statusMsg  string
	width      int
	height     int
	useColor   bool
}

var (
	labMotions = []physics.MotionPreset{
		physics.MotionRunFitted,
		physics.MotionRunUnseen,
		physics.MotionDance,
		physics.MotionSineY,
	}
	labPlanes = []render.ViewPlane{
		render.PlaneFront,
		render.PlaneSide,
		render.PlanePhase,
	}
	labSpeeds = []float64{0.1, 0.25, 0.5, 1.0}
)

func NewLabModel(vol float64, cond string, motion physics.MotionPreset, plane render.ViewPlane) (*LabModel, error) {
	vIdx := 6 // default 743.54 mL
	for i, v := range physics.VolumesML {
		if v == vol {
			vIdx = i
			break
		}
	}
	cIdx := 0
	for i, c := range physics.Conditions {
		if c == cond {
			cIdx = i
			break
		}
	}
	mIdx := 0
	for i, m := range labMotions {
		if m == motion {
			mIdx = i
			break
		}
	}
	pIdx := 0
	for i, p := range labPlanes {
		if p == plane {
			pIdx = i
			break
		}
	}

	lm := &LabModel{
		volIdx:    vIdx,
		condIdx:   cIdx,
		motionIdx: mIdx,
		planeIdx:  pIdx,
		speedIdx:  1, // 0.25x slow-motion by default for clear observation
		parts:     physics.DefaultParts(),
		softness:  1.0,
		damping:   1.0,
		playing:   true,
		useColor:  !render.NoColor(),
		width:     96,
		height:    30,
	}
	if err := lm.recompute(); err != nil {
		return nil, err
	}
	return lm, nil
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
		Parts:     &partsCopy,
	}, motion)
	if err != nil {
		return err
	}

	linParts := physics.LinearTwinParts()
	tw, err := physics.SimulatePreset(physics.Options{
		VolumeML:  vol,
		Condition: cond,
		Adult:     true,
		Softness:  m.softness,
		Damping:   m.damping,
		Parts:     &linParts,
	}, motion)
	if err != nil {
		return err
	}

	m.active = act
	m.twin = tw
	if len(act.Frames) > 0 {
		m.cursor = m.cursor % len(act.Frames)
	} else {
		m.cursor = 0
	}
	return nil
}

func (m *LabModel) tickCmd() tea.Cmd {
	return tea.Tick(33*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *LabModel) Init() tea.Cmd {
	return m.tickCmd()
}

func (m *LabModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if m.playing && m.active != nil && len(m.active.Frames) > 0 {
			step := int(0.033 * labSpeeds[m.speedIdx] / m.active.DT)
			if step < 1 {
				step = 1
			}
			m.cursor = (m.cursor + step) % len(m.active.Frames)
		}
		return m, m.tickCmd()

	case tea.KeyMsg:
		m.statusMsg = ""
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case " ":
			m.playing = !m.playing
		case ",", "left", "h":
			m.playing = false
			if n := len(m.active.Frames); n > 0 {
				m.cursor = (m.cursor - 1 + n) % n
			}
		case ".", "right", "l":
			m.playing = false
			if n := len(m.active.Frames); n > 0 {
				m.cursor = (m.cursor + 1) % n
			}
		case "[":
			if m.speedIdx > 0 {
				m.speedIdx--
			}
		case "]":
			if m.speedIdx < len(labSpeeds)-1 {
				m.speedIdx++
			}
		case "tab":
			m.planeIdx = (m.planeIdx + 1) % len(labPlanes)
		case "g":
			m.showPtMap = !m.showPtMap
		case "v":
			m.volIdx = (m.volIdx + 1) % len(physics.VolumesML)
			_ = m.recompute()
		case "V":
			m.volIdx = (m.volIdx - 1 + len(physics.VolumesML)) % len(physics.VolumesML)
			_ = m.recompute()
		case "c":
			m.condIdx = (m.condIdx + 1) % len(physics.Conditions)
			_ = m.recompute()
		case "m":
			m.motionIdx = (m.motionIdx + 1) % len(labMotions)
			m.cursor = 0
			_ = m.recompute()
		case "1":
			m.parts.Strap = (m.parts.Strap + 1) % 3
			_ = m.recompute()
		case "2":
			m.parts.Quad = !m.parts.Quad
			_ = m.recompute()
		case "3":
			m.parts.Velocity = !m.parts.Velocity
			_ = m.recompute()
		case "4":
			m.parts.Force = !m.parts.Force
			_ = m.recompute()
		case "5":
			m.parts.History = !m.parts.History
			_ = m.recompute()
		case "0":
			m.parts = physics.DefaultParts()
			_ = m.recompute()
		case "p", "b":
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
		case "P":
			m.pinned = nil
			m.statusMsg = "Cleared pinned baseline."
		case "e":
			exp := recipe.Experiment{
				Name:      "yure-lab-snapshot",
				VolumeML:  m.active.VolumeML,
				Condition: m.active.Condition,
				Motion:    m.active.Motion,
				Softness:  m.softness,
				Damping:   m.damping,
				Parts:     m.parts,
				Plane:     labPlanes[m.planeIdx],
			}
			tomlPath, mdPath, err := recipe.ExportBundle("exports", exp, m.active, m.twin, m.cursor)
			if err != nil {
				m.statusMsg = "Export failed: " + err.Error()
			} else {
				m.statusMsg = fmt.Sprintf("Exported %s & %s", tomlPath, mdPath)
			}
		}
	}
	return m, nil
}

func boolTag(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func (m *LabModel) View() string {
	if m.active == nil {
		return "loading..."
	}

	colW := (m.width - 8) / 3
	if colW < 20 {
		colW = 20
	}
	if colW > 34 {
		colW = 34
	}
	colH := m.height - 16
	if m.showPtMap {
		colH -= 7
	}
	if colH < 8 {
		colH = 8
	}
	if colH > 16 {
		colH = 16
	}

	var sb strings.Builder
	sb.WriteString(render.RenderFig3Col(m.active, m.twin, labPlanes[m.planeIdx], m.cursor, colW, colH, m.useColor))

	if m.showPtMap && m.cursor < len(m.active.Frames) {
		sb.WriteString("\n")
		sb.WriteString(render.RenderPointMap19(m.active.Frames[m.cursor], m.useColor))
	}

	// Parts ablation bar
	vfAvail := m.active.VolumeML != 743.54
	velStr, forceStr := "n/a", "n/a"
	if vfAvail {
		velStr = boolTag(m.parts.Velocity)
		forceStr = boolTag(m.parts.Force)
	}
	playState := "PLAY"
	if !m.playing {
		playState = "PAUSED"
	}
	partsLine := fmt.Sprintf("PARTS  [1]strap:%s  [2]quad:%s  [3]vel:%s  [4]force:%s  [5]hist:%s  [0]reset  |  %s x%.2f",
		m.parts.Strap.String(), boolTag(m.parts.Quad), velStr, forceStr, boolTag(m.parts.History),
		playState, labSpeeds[m.speedIdx])
	sb.WriteString("\n" + partsLine + "\n")

	if m.pinned != nil {
		aMax, aMin, _ := m.active.TipRangeMM()
		aAI := physics.AsymmetryIndex(aMax, aMin)
		aRMSE, hasFEM := m.active.RMSE19MM()
		deltaLine := fmt.Sprintf("PIN    [%s]  Δupper=%+.1fmm  Δlower=%+.1fmm  ΔAI=%+.3f",
			m.pinned.Label, aMax-m.pinned.MaxY, aMin-m.pinned.MinY, aAI-m.pinned.AI)
		if hasFEM && m.pinned.HasFEM {
			deltaLine += fmt.Sprintf("  ΔRMSE=%+.2fmm", aRMSE-m.pinned.RMSE)
		}
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render(deltaLine) + "\n")
	}

	help := "[Space] play  [,/.] step  [[/]] speed  [Tab] plane  [g] 19pt-map  [v] vol  [c] cond  [m] motion  [p] pin  [e] export  [q] quit"
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(help) + "\n")
	if m.statusMsg != "" {
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("48")).Render("→ "+m.statusMsg) + "\n")
	}
	return sb.String()
}

// RunLab launches the interactive Bubble Tea 2D biomechanics workbench.
func RunLab(vol float64, cond string, motion physics.MotionPreset, plane render.ViewPlane) error {
	m, err := NewLabModel(vol, cond, motion, plane)
	if err != nil {
		return err
	}
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}
