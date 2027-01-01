// Package tui implements the interactive Bubble Tea biomechanics workbench.
package tui

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/recipe"
	"github.com/hibalos/yure/internal/render"
)

type tickMsg time.Time

type labCmdResolvedMsg struct {
	reqID int
	query string
	res   ai.LabCommandResult
}

type labExplainDoneMsg struct {
	reqID int
	query string
	res   ai.LabExplainResult
}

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
	stage            labStage
	showSplash       bool
	declinedAgeGate  bool
	splash           *splashData
	splashFrame      int
	autoClientOpts   *ai.AutoClientOptions
	ensureClient     ensureClientFunc
	cleanup          func()
	llmGuard         *llmCleanupGuard
	llmWarmupStarted bool
	llmWarming       bool
	llmReady         bool
	volIdx           int
	condIdx          int
	motionIdx        int
	viewIdx          int
	lensIdx          int
	speedIdx         int
	parts            physics.PartsConfig
	softness         float64
	damping          float64
	playing          bool
	cursor           int
	simTime          float64
	lastTick         time.Time
	showPtMap        bool
	active           *physics.Trace
	twin             *physics.Trace
	garmentRes       *physics.GarmentComparisonResult
	fpsRes           *physics.FPSComparisonResult
	physboneRes      *physics.PhysBoneComparisonResult
	pinned           *pinnedSnapshot
	statusMsg        string
	llm              *ai.Client
	cmdMode          bool
	cmdInput         []rune
	aiReqID          int
	aiLoading        bool
	aiStatus         string
	aiPanelOpen      bool
	aiTitle          string
	aiText           string
	width            int
	height           int
	useColor         bool
}

var (
	labMotions = []physics.MotionPreset{
		physics.MotionRunFitted,
		physics.MotionRunUnseen,
		physics.MotionDance,
		physics.MotionSineY,
	}
	labViews  = render.LabViews()
	labLenses = render.LabLenses()
	labSpeeds = []float64{0.1, 0.25, 0.5, 1.0}
)

// NewLabModel creates a LabModel initialized on the requested volume, condition, motion, and view.
func NewLabModel(vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec) (*LabModel, error) {
	return NewLabModelWithLLM(vol, cond, motion, view, ai.NewClient(""))
}

// NewLabModelWithLLM creates a LabModel configured with the given AI client (nil forces offline RAG fallback).
func NewLabModelWithLLM(
	vol float64,
	cond string,
	motion physics.MotionPreset,
	view render.ViewSpec,
	llm *ai.Client,
) (*LabModel, error) {
	return NewLabModelWithOptions(LabOptions{
		VolumeML:  vol,
		Condition: cond,
		Motion:    motion,
		View:      view,
		LLM:       llm,
	})
}

// NewLabModelWithOptions creates a LabModel honoring age gate, splash, and deferred LLM warmup options.
func NewLabModelWithOptions(opts LabOptions) (*LabModel, error) {
	vIdx := slices.Index(physics.VolumesML, opts.VolumeML)
	if vIdx < 0 {
		vIdx = 6 // default 743.54 mL
	}
	cIdx := max(0, slices.Index(physics.Conditions, opts.Condition))
	mIdx := max(0, slices.Index(labMotions, opts.Motion))
	viewIdx := max(0, slices.Index(labViews, opts.View))

	stage := stageLab
	switch {
	case opts.ShowAgeGate:
		stage = stageAgeGate
	case opts.ShowSplash:
		stage = stageSplash
	}

	var autoOpts *ai.AutoClientOptions
	if opts.AutoClientOpts != nil {
		copied := *opts.AutoClientOpts
		autoOpts = &copied
	}

	lm := &LabModel{
		stage:          stage,
		showSplash:     opts.ShowSplash,
		autoClientOpts: autoOpts,
		llmGuard:       &llmCleanupGuard{},
		llmReady:       opts.LLM != nil && autoOpts == nil,
		volIdx:         vIdx,
		condIdx:        cIdx,
		motionIdx:      mIdx,
		viewIdx:        viewIdx,
		speedIdx:       1, // 0.25x slow-motion by default for clear observation
		parts:          physics.DefaultParts(),
		softness:       1.0,
		damping:        1.0,
		playing:        true,
		llm:            opts.LLM,
		statusMsg:      opts.InitialStatus,
		useColor:       !render.NoColor(),
		width:          96,
		height:         32,
	}

	switch stage {
	case stageAgeGate:
		// Do not run physics splash, simulation, or LLM warmup before 18+ confirmation.
		if opts.ShowAgeGate {
			lm.width = defaultTermWidth
			lm.height = defaultTermHeight
		}
	case stageSplash:
		sp, err := initSplashTrace()
		if err != nil {
			return nil, err
		}
		lm.splash = sp
	case stageLab:
		if err := lm.recompute(); err != nil {
			return nil, err
		}
	}
	return lm, nil
}

// DeclinedAgeGate reports whether the user exited by declining the 18+ age confirmation gate.
func (m *LabModel) DeclinedAgeGate() bool {
	return m.declinedAgeGate
}

// Cleanup cancels any in-flight LLM warmup and shuts down any managed sidecar idempotently.
func (m *LabModel) Cleanup() {
	if m.llmGuard != nil {
		m.llmGuard.Close()
	}
	m.cleanup = nil
}

// ActiveView returns the currently selected view specification.
func (m *LabModel) ActiveView() render.ViewSpec {
	return labViews[m.viewIdx]
}

// ActiveLens returns the currently selected comparison lens.
func (m *LabModel) ActiveLens() render.LensMode {
	return labLenses[m.lensIdx]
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
	m.garmentRes = nil
	m.fpsRes = nil
	m.physboneRes = nil

	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		res, err := physics.SimulateGarmentComparison(vol, motion, true)
		if err != nil {
			return err
		}
		m.garmentRes = res
		m.active = res.None
	case render.LensFPS:
		res, err := physics.SimulateFPSComparison(vol, cond, motion, true)
		if err != nil {
			return err
		}
		m.fpsRes = res
		m.active = res.Native
	case render.LensPhysBone:
		res, err := physics.SimulatePhysBoneComparison(vol, cond, motion, true)
		if err != nil {
			return err
		}
		m.physboneRes = res
		m.active = res.NatuPy
	case render.LensAblation:
	}

	if len(m.active.Frames) > 0 && m.active.DT > 0 {
		duration := float64(len(m.active.Frames)) * m.active.DT
		m.simTime = math.Mod(m.simTime, duration)
		if m.simTime < 0 {
			m.simTime += duration
		}
		m.cursor %= len(m.active.Frames)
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

// Init starts the initial stage ticker and deferred LLM warmup when past the age gate.
func (m *LabModel) Init() tea.Cmd {
	switch m.stage {
	case stageAgeGate:
		return nil
	case stageSplash:
		return batchNonNil(m.splashTickCmd(), m.startLLMWarmupCmd())
	case stageLab:
		return batchNonNil(m.tickCmd(), m.startLLMWarmupCmd())
	default:
		return m.tickCmd()
	}
}

func (m *LabModel) handleLabTick(msg tickMsg) tea.Cmd {
	if m.stage != stageLab {
		return nil
	}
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
	return m.tickCmd()
}

// Update handles terminal resize, animation ticks, async AI responses, and keyboard controls.
func (m *LabModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case llmWarmupDoneMsg:
		m.handleLLMWarmupDone(msg)
		return m, nil
	case splashTickMsg:
		return m, m.handleSplashTick()
	case tickMsg:
		return m, m.handleLabTick(msg)
	case labCmdResolvedMsg:
		return m, m.handleCmdResolved(msg)
	case labExplainDoneMsg:
		return m, m.handleExplainDone(msg)
	case tea.KeyMsg:
		switch m.stage {
		case stageAgeGate:
			return m, m.handleAgeGateKey(msg)
		case stageSplash:
			return m, m.handleSplashKey(msg)
		case stageLab:
			if m.cmdMode {
				return m, m.handleCmdModeKey(msg)
			}
			m.statusMsg = ""
			return m, m.handleKey(msg.String())
		}
	}
	return m, nil
}

func (m *LabModel) resolveCmdAsync(reqID int, query string) tea.Cmd {
	client := m.llm
	return func() tea.Msg {
		res := client.ResolveLabCommand(context.Background(), query)
		return labCmdResolvedMsg{reqID: reqID, query: query, res: res}
	}
}

func (m *LabModel) explainStateAsync(reqID int, query string, snap ai.LabSnapshot) tea.Cmd {
	client := m.llm
	return func() tea.Msg {
		res := client.ExplainLabState(context.Background(), query, snap)
		return labExplainDoneMsg{reqID: reqID, query: query, res: res}
	}
}

func (m *LabModel) explainKnowledgeAsync(reqID int, query string) tea.Cmd {
	client := m.llm
	return func() tea.Msg {
		res := client.ExplainKnowledge(context.Background(), query)
		return labExplainDoneMsg{reqID: reqID, query: query, res: res}
	}
}

func (m *LabModel) handleCmdResolved(msg labCmdResolvedMsg) tea.Cmd {
	if msg.reqID != m.aiReqID {
		return nil
	}
	var applied string
	if msg.res.Command.HasControl() {
		applied = m.applyLabCommand(msg.res.Command)
	}
	source := "LLM"
	if !msg.res.FromLLM {
		source = "fallback"
	}
	if msg.res.Command.NeedsExplain() {
		m.aiLoading = true
		m.aiStatus = "AI: generating explanation..."
		if applied != "" {
			m.statusMsg = fmt.Sprintf("AI (%s): %s", source, applied)
		}
		if msg.res.Command.Intent == ai.IntentExplain && !msg.res.Command.HasControl() && ai.IsKnowledgeQuery(msg.query) {
			return m.explainKnowledgeAsync(msg.reqID, msg.query)
		}
		snap := m.buildLabSnapshot()
		return m.explainStateAsync(msg.reqID, msg.query, snap)
	}
	m.aiLoading = false
	m.aiStatus = ""
	if applied != "" {
		m.statusMsg = fmt.Sprintf("AI (%s): %s", source, applied)
	}
	return nil
}

func (m *LabModel) handleExplainDone(msg labExplainDoneMsg) tea.Cmd {
	if msg.reqID != m.aiReqID {
		return nil
	}
	m.aiLoading = false
	m.aiStatus = ""
	m.aiPanelOpen = true
	if msg.res.FromLLM {
		m.aiTitle = "AI / 生き字引 (LLM)"
	} else {
		m.aiTitle = "AI / 生き字引 (OFFLINE RAG)"
	}
	m.aiText = msg.res.Text
	return nil
}

func (m *LabModel) handleCmdModeKey(msg tea.KeyMsg) tea.Cmd {
	if msg.Type == tea.KeyCtrlC {
		return tea.Quit
	}
	if msg.Type == tea.KeyEsc {
		m.cmdMode = false
		m.cmdInput = nil
		return nil
	}
	if msg.Type == tea.KeyEnter {
		query := strings.TrimSpace(string(m.cmdInput))
		m.cmdMode = false
		m.cmdInput = nil
		if query == "" {
			return nil
		}
		m.aiReqID++
		m.aiLoading = true
		m.aiStatus = "AI: resolving command..."
		return m.resolveCmdAsync(m.aiReqID, query)
	}
	if msg.Type == tea.KeyBackspace {
		if len(m.cmdInput) > 0 {
			m.cmdInput = m.cmdInput[:len(m.cmdInput)-1]
		}
		return nil
	}
	if msg.Type == tea.KeyCtrlU {
		m.cmdInput = nil
		return nil
	}
	if msg.Type == tea.KeySpace {
		m.cmdInput = append(m.cmdInput, ' ')
		return nil
	}
	if msg.Type == tea.KeyRunes {
		for _, r := range msg.Runes {
			if r != '\r' && r != '\n' {
				m.cmdInput = append(m.cmdInput, r)
			}
		}
	}
	return nil
}

func (m *LabModel) handleKey(key string) tea.Cmd {
	if m.handlePlaybackKey(key) || m.handleModelKey(key) {
		return nil
	}
	switch key {
	case "q", "ctrl+c", "esc":
		return tea.Quit
	case ":":
		m.cmdMode = true
		m.cmdInput = nil
	case "x":
		m.aiReqID++
		m.aiPanelOpen = false
		m.aiLoading = false
		m.aiStatus = ""
		m.aiTitle = ""
		m.aiText = ""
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

func labViewKey(v render.ViewSpec) string {
	switch v.Mode {
	case render.ViewProfile:
		return ai.LabViewProfile
	case render.ViewMesh:
		return ai.LabViewMesh
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return ai.LabViewOrbitSide
		case render.PlanePhase:
			return ai.LabViewPhase
		case render.PlaneFront:
			return ai.LabViewOrbitFront
		default:
			return ai.LabViewOrbitFront
		}
	default:
		return ai.LabViewProfile
	}
}

func (m *LabModel) applyLabView(view string) bool {
	for i, spec := range labViews {
		if labViewKey(spec) == view {
			m.viewIdx = i
			return true
		}
	}
	return false
}

func (m *LabModel) applyLabStrap(strap string) (applied, changed bool) {
	var mode physics.StrapMode
	switch strap {
	case ai.LabStrapOn:
		mode = physics.StrapFull
	case ai.LabStrapLinear:
		mode = physics.StrapLinear
	case ai.LabStrapOff:
		mode = physics.StrapOff
	default:
		return false, false
	}
	changed = m.parts.Strap != mode
	m.parts.Strap = mode
	return true, changed
}

func (m *LabModel) applyLabSeek(seek string) bool {
	switch seek {
	case ai.LabSeekPlay:
		m.playing = true
		return true
	case ai.LabSeekPause:
		m.playing = false
		return true
	case ai.LabSeekMax:
		m.playing = false
		if m.active != nil {
			if idx, _, ok := m.active.TipExtremes(); ok {
				m.cursor = idx
				m.simTime = float64(idx) * m.active.DT
			}
		}
		return true
	case ai.LabSeekMin:
		m.playing = false
		if m.active != nil {
			if _, idx, ok := m.active.TipExtremes(); ok {
				m.cursor = idx
				m.simTime = float64(idx) * m.active.DT
			}
		}
		return true
	default:
		return false
	}
}

func (m *LabModel) applyLabVolume(vol float64) (label string, changed bool) {
	if vol == 0 {
		return "", false
	}
	idx := slices.Index(physics.VolumesML, vol)
	if idx < 0 {
		return "", false
	}
	changed = idx != m.volIdx
	m.volIdx = idx
	return "vol=" + physics.FormatVolume(vol), changed
}

func (m *LabModel) applyLabCondition(cond string) (label string, changed bool) {
	if cond == "" {
		return "", false
	}
	idx := slices.Index(physics.Conditions, cond)
	if idx < 0 {
		return "", false
	}
	changed = idx != m.condIdx
	m.condIdx = idx
	return "cond=" + cond, changed
}

func (m *LabModel) applyLabMotion(motion string) (label string, changed bool) {
	if motion == "" {
		return "", false
	}
	idx := slices.Index(labMotions, physics.MotionPreset(motion))
	if idx < 0 {
		return "", false
	}
	if idx != m.motionIdx {
		m.motionIdx = idx
		m.cursor = 0
		m.simTime = 0
		changed = true
	}
	return "motion=" + motion, changed
}

func (m *LabModel) applyLabLens(lens string) (applied, changed bool) {
	parsed, err := render.ParseLens(lens)
	if err != nil {
		return false, false
	}
	idx := slices.Index(labLenses, parsed)
	if idx < 0 {
		return false, false
	}
	changed = idx != m.lensIdx
	m.lensIdx = idx
	return true, changed
}

func appendChange(changes []string, need *bool, label string, changed bool) []string {
	if label == "" {
		return changes
	}
	*need = *need || changed
	return append(changes, label)
}

func (m *LabModel) applyLabCommand(cmd ai.LabCommand) string {
	var changes []string
	needRecompute := false

	if cmd.Lens != "" {
		if ok, changed := m.applyLabLens(cmd.Lens); ok {
			changes = appendChange(changes, &needRecompute, "lens="+cmd.Lens, changed)
		}
	}
	label, changed := m.applyLabVolume(cmd.VolumeML)
	changes = appendChange(changes, &needRecompute, label, changed)
	label, changed = m.applyLabCondition(cmd.Condition)
	changes = appendChange(changes, &needRecompute, label, changed)
	label, changed = m.applyLabMotion(cmd.Motion)
	changes = appendChange(changes, &needRecompute, label, changed)
	if cmd.View != "" && m.applyLabView(cmd.View) {
		changes = append(changes, "view="+cmd.View)
	}
	if cmd.Strap != "" {
		if ok, ch := m.applyLabStrap(cmd.Strap); ok {
			changes = appendChange(changes, &needRecompute, "strap="+cmd.Strap, ch)
		}
	}
	if needRecompute {
		m.applyRecompute()
	}
	if cmd.Seek != "" && m.applyLabSeek(cmd.Seek) {
		changes = append(changes, "seek="+cmd.Seek)
	}
	return strings.Join(changes, " ")
}

func (m *LabModel) activeLensSummary() string {
	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		if m.garmentRes != nil {
			return fmt.Sprintf("GARMENT: NONE=%.1fmm BRA=%.1fmm(%+.1f%%) SPORTS=%.1fmm(%+.1f%%)",
				m.garmentRes.NonePtPMM, m.garmentRes.BraPtPMM, m.garmentRes.BraDeltaPct,
				m.garmentRes.SportsPtPMM, m.garmentRes.SportsDeltaPct)
		}
	case render.LensFPS:
		if m.fpsRes != nil {
			return fmt.Sprintf("FPS: Native(%.0ffps)=%.1fmm 60fps=%.1fmm(%+.1f%%) 30fps=%.1fmm(%+.1f%%)",
				m.fpsRes.NativeFPS, m.fpsRes.NativePtPMM, m.fpsRes.FPS60PtPMM, m.fpsRes.Delta60Pct,
				m.fpsRes.FPS30PtPMM, m.fpsRes.Delta30Pct)
		}
	case render.LensPhysBone:
		if m.physboneRes != nil {
			return fmt.Sprintf("PHYSBONE: AMP k=%.1fx lag=%+.0fms PtP=%.0f%% | PHASE k=%.1fx lag=%+.0fms PtP=%.0f%%",
				m.physboneRes.AmpKScale, m.physboneRes.AmpLagMS, m.physboneRes.AmpPtPRatio*100.0,
				m.physboneRes.PhaseKScale, m.physboneRes.PhaseLagMS, m.physboneRes.PhasePtPRatio*100.0)
		}
	case render.LensAblation:
	}
	return ""
}

func (m *LabModel) buildLabSnapshot() ai.LabSnapshot {
	snap := ai.LabSnapshot{
		VolumeML:    physics.VolumesML[m.volIdx],
		Condition:   physics.Conditions[m.condIdx],
		Motion:      string(labMotions[m.motionIdx]),
		View:        labViewKey(labViews[m.viewIdx]),
		Lens:        string(labLenses[m.lensIdx]),
		Parts:       m.parts,
		Playing:     m.playing,
		LensSummary: m.activeLensSummary(),
	}
	if m.active == nil {
		return snap
	}
	aMax, aMin, aPtP := m.active.TipRangeMM()
	aRMSE, hasFEM := m.active.RMSE19MM()
	_, _, fPtP, hasFEMRange := m.active.FEMTipRangeMM()
	topS, _ := m.active.TopActiveStraps(3)
	strapNames := make([]string, len(topS))
	for i, idx := range topS {
		strapNames[i] = fmt.Sprintf("S%02d", idx+1)
	}
	snap.Evidence = m.active.Evidence
	snap.FEMQuality = m.active.FEMQuality
	snap.ValidationRole = m.active.ValidationRole
	snap.N3MaxYMM = aMax
	snap.N3MinYMM = aMin
	snap.AI = physics.AsymmetryIndex(aMax, aMin)
	snap.RMSEMM = aRMSE
	snap.HasFEM = hasFEM
	if hasFEMRange && fPtP > 1e-9 {
		snap.FEMPtPMM = fPtP
		snap.ModelPtPMM = aPtP
		snap.DeltaPtPPct = (aPtP - fPtP) / fPtP * 100.0
	}
	snap.TopStraps = strapNames
	snap.FrameIndex = m.cursor
	snap.TotalFrames = len(m.active.Frames)
	if m.cursor >= 0 && m.cursor < len(m.active.Frames) {
		snap.TimeSec = m.active.Frames[m.cursor].TimeSec
		snap.CurrentN3YMM = m.active.Frames[m.cursor].DispMM[physics.TipIndex][1]
	}
	if m.twin != nil {
		tMax, tMin, _ := m.twin.TipRangeMM()
		tRMSE, _ := m.twin.RMSE19MM()
		snap.LinearMaxYMM = tMax
		snap.LinearMinYMM = tMin
		snap.LinearAI = physics.AsymmetryIndex(tMax, tMin)
		snap.LinearRMSEMM = tRMSE
	}
	return snap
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
	case ".", "right":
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

func (m *LabModel) switchToAblationForParts() {
	if m.lensIdx != 0 {
		m.lensIdx = 0
		m.statusMsg = "Switched to ABLATION lens for part toggle."
	}
}

func (m *LabModel) handleModelKey(key string) bool {
	switch key {
	case "l":
		m.lensIdx = (m.lensIdx + 1) % len(labLenses)
		m.statusMsg = "Lens: " + labLenses[m.lensIdx].Label()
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
		m.switchToAblationForParts()
		m.parts.Strap = (m.parts.Strap + 1) % 3
	case "2":
		m.switchToAblationForParts()
		m.parts.Quad = !m.parts.Quad
	case "3":
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "Velocity/Force terms are n/a for 743.54 mL."
			return true
		}
		m.switchToAblationForParts()
		m.parts.Velocity = !m.parts.Velocity
	case "4":
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "Velocity/Force terms are n/a for 743.54 mL."
			return true
		}
		m.switchToAblationForParts()
		m.parts.Force = !m.parts.Force
	case "5":
		m.switchToAblationForParts()
		m.parts.History = !m.parts.History
	case "0":
		m.switchToAblationForParts()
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

func runeDisplayWidth(r rune) int {
	if r >= 0x20 && r <= 0x7e {
		return 1
	}
	return lipgloss.Width(string(r))
}

func truncateLine(s string, maxW int) string {
	if maxW <= 0 || lipgloss.Width(s) <= maxW {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if w+rw > maxW {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

func formatCmdBar(input []rune, maxW int) string {
	const prefix = ": > "
	const cursor = "█"
	full := prefix + string(input) + cursor
	if maxW <= 0 || lipgloss.Width(full) <= maxW {
		return full
	}
	const ellipsis = "…"
	budget := maxW - lipgloss.Width(prefix) - lipgloss.Width(cursor) - lipgloss.Width(ellipsis)
	if budget <= 0 {
		return truncateLine(full, maxW)
	}
	tail := make([]rune, 0, len(input))
	w := 0
	for _, r := range slices.Backward(input) {
		rw := runeDisplayWidth(r)
		if w+rw > budget {
			break
		}
		tail = append(tail, r)
		w += rw
	}
	slices.Reverse(tail)
	return prefix + ellipsis + string(tail) + cursor
}

func wrapText(text string, maxW, maxLines int) []string {
	if maxLines <= 0 {
		return nil
	}
	maxW = max(2, maxW)
	var lines []string
	for raw := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		var cur strings.Builder
		w := 0
		for _, r := range trimmed {
			rw := runeDisplayWidth(r)
			if w > 0 && w+rw > maxW {
				lines = append(lines, cur.String())
				cur.Reset()
				w = 0
				if r == ' ' {
					continue
				}
			}
			cur.WriteRune(r)
			w += rw
		}
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
		}
	}
	if len(lines) <= maxLines {
		return lines
	}
	out := lines[:maxLines]
	const ellipsis = "…"
	ellW := lipgloss.Width(ellipsis)
	out[maxLines-1] = truncateLine(out[maxLines-1], max(1, maxW-ellW)) + ellipsis
	return out
}

func (m *LabModel) styleLine(color, s string) string {
	if !m.useColor {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(s)
}

func (m *LabModel) panelLayout() (colW, colH int, aiLines []string) {
	colW = min(34, max(16, (m.width-6)/3))
	topStraps, _ := m.active.TopActiveStraps(4)
	strapLines := max(1, len(topStraps))
	nonAIOverhead := 9 + strapLines + 2 // figure non-canvas (incl. PtP row) + PARTS + help
	if m.height > 26 {
		nonAIOverhead++
	}
	if m.pinned != nil {
		nonAIOverhead++
	}
	if m.statusMsg != "" {
		nonAIOverhead++
	}
	if m.cmdMode || m.aiLoading {
		nonAIOverhead++
	}
	if m.showPtMap {
		nonAIOverhead += 7
	}

	if m.aiPanelOpen && m.aiText != "" {
		availForAI := max(2, m.height-nonAIOverhead-4)
		aiMaxLines := min(5, availForAI)
		title := m.aiTitle
		if title == "" {
			title = "AI / 生き字引"
		}
		header := truncateLine("── "+title+" ([x] close) ──", m.width)
		bodyWidth := max(10, m.width-2)
		if m.width <= 0 {
			bodyWidth = 78
		}
		wrapped := wrapText(m.aiText, bodyWidth, aiMaxLines-1)
		aiLines = make([]string, 0, 1+len(wrapped))
		aiLines = append(aiLines, header)
		for _, l := range wrapped {
			aiLines = append(aiLines, "  "+l)
		}
		overhead := nonAIOverhead + len(aiLines)
		colH = min(16, max(4, m.height-overhead))
		return colW, colH, aiLines
	}

	minH := 6
	if m.cmdMode || m.aiLoading {
		minH = 4
	}
	colH = min(16, max(minH, m.height-nonAIOverhead))
	return colW, colH, nil
}

// View renders the active startup stage or the interactive workbench frame.
func (m *LabModel) View() string {
	switch m.stage {
	case stageAgeGate:
		return m.viewAgeGate()
	case stageSplash:
		return m.viewSplash()
	case stageLab:
		return m.viewLab()
	default:
		return m.viewLab()
	}
}

func (m *LabModel) viewLab() string {
	if m.active == nil {
		return "loading..."
	}

	colW, colH, aiLines := m.panelLayout()
	opts := render.FigureOptions{
		View:     labViews[m.viewIdx],
		Cursor:   m.cursor,
		ColW:     colW,
		ColH:     colH,
		MaxWidth: m.width,
		UseColor: m.useColor,
	}
	var fig string
	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		if m.garmentRes != nil {
			fig = render.FigureGarment(m.garmentRes, opts)
		} else {
			fig = render.Figure(m.active, m.twin, opts)
		}
	case render.LensFPS:
		if m.fpsRes != nil {
			fig = render.FigureFPS(m.fpsRes, opts)
		} else {
			fig = render.Figure(m.active, m.twin, opts)
		}
	case render.LensPhysBone:
		if m.physboneRes != nil {
			fig = render.FigurePhysBone(m.physboneRes, opts)
		} else {
			fig = render.Figure(m.active, m.twin, opts)
		}
	case render.LensAblation:
		fig = render.Figure(m.active, m.twin, opts)
	}
	var sb strings.Builder
	sb.WriteString(fig)

	if m.showPtMap && m.cursor < len(m.active.Frames) {
		sb.WriteString("\n")
		sb.WriteString(render.PointMap19(m.active.Frames[m.cursor], m.useColor))
	}

	m.writeFooter(&sb, aiLines)
	return sb.String()
}

func (m *LabModel) writeAIPanelLines(sb *strings.Builder, aiLines []string) {
	for i, line := range aiLines {
		color := "252"
		if i == 0 {
			color = "45"
		}
		sb.WriteString(m.styleLine(color, truncateLine(line, m.width)) + "\n")
	}
}

func (m *LabModel) writeCmdOrLoadingBar(sb *strings.Builder) {
	if m.cmdMode {
		sb.WriteString(m.styleLine("228", formatCmdBar(m.cmdInput, m.width)) + "\n")
		return
	}
	if !m.aiLoading {
		return
	}
	msg := m.aiStatus
	if msg == "" {
		msg = "AI: resolving command..."
	}
	sb.WriteString(m.styleLine("117", truncateLine(msg, m.width)) + "\n")
}

func (m *LabModel) writeFooter(sb *strings.Builder, aiLines []string) {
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

	partsLine := fmt.Sprintf("PARTS  [1]strap:%s  [2]quad:%s  [3]vel:%s  [4]force:%s  [5]hist:%s  [0]reset  |  %s x%.2f  |  %s  |  %s",
		m.parts.Strap.String(), boolTag(m.parts.Quad), velStr, forceStr, boolTag(m.parts.History),
		playState, labSpeeds[m.speedIdx], labLenses[m.lensIdx].Label(), labViews[m.viewIdx].ShortLabel())
	if m.width > 0 && m.width < 110 {
		partsLine = fmt.Sprintf("1:%s 2:%s 3:%s 4:%s 5:%s | %s x%.2f | %s | %s",
			m.parts.Strap.String(), boolTag(m.parts.Quad), velStr, forceStr, boolTag(m.parts.History),
			playState, labSpeeds[m.speedIdx], strings.ToUpper(string(labLenses[m.lensIdx])), labViews[m.viewIdx].ShortLabel())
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
		sb.WriteString(m.styleLine("214", truncateLine(deltaLine, m.width)) + "\n")
	}

	m.writeAIPanelLines(sb, aiLines)
	m.writeCmdOrLoadingBar(sb)

	help := "[Space] play  [,/.] step  [[/]] speed  [Tab] view  [l] lens  [g] 19pt-map  [v] vol  [c] cond  [m] motion  [p] pin  [e] export  [:] AI cmd  [x] close AI  [q] quit"
	if m.width > 0 && m.width < 150 {
		help = "[Spc]play [,/.]step [Tab]view [l]lens [g]map [v/c/m] [p]pin [:]AI [x]cls [q]quit"
	}
	sb.WriteString(m.styleLine("244", truncateLine(help, m.width)) + "\n")
	if m.statusMsg != "" {
		sb.WriteString(m.styleLine("48", truncateLine("→ "+m.statusMsg, m.width)) + "\n")
	}
}

// LabOptions configures an interactive yure lab session.
type LabOptions struct {
	VolumeML       float64
	Condition      string
	Motion         physics.MotionPreset
	View           render.ViewSpec
	LLM            *ai.Client
	InitialStatus  string
	ShowAgeGate    bool
	ShowSplash     bool
	AutoClientOpts *ai.AutoClientOptions
}

// RunLab launches the interactive Bubble Tea 2D biomechanics workbench.
func RunLab(vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec) error {
	return RunLabWithLLM(vol, cond, motion, view, ai.NewClient(""))
}

// RunLabWithLLM launches the interactive workbench with the supplied AI client.
func RunLabWithLLM(vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec, llm *ai.Client) error {
	return RunLabWithOptions(context.Background(), LabOptions{
		VolumeML:  vol,
		Condition: cond,
		Motion:    motion,
		View:      view,
		LLM:       llm,
	})
}

// RunLabWithOptions launches the interactive workbench with context cancellation,
// optional age confirmation gate, physics-driven splash, and deferred LLM sidecar cleanup.
func RunLabWithOptions(ctx context.Context, opts LabOptions) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	m, err := NewLabModelWithOptions(opts)
	if err != nil {
		return err
	}
	m.llmGuard.setCancel(cancel)
	m.ensureClient = func(_ context.Context, ao ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		return ai.EnsureClient(runCtx, ao)
	}
	defer m.Cleanup()

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(runCtx))
	if _, err := p.Run(); err != nil {
		return err
	}
	if m.DeclinedAgeGate() {
		return ErrAgeGateDeclined
	}
	return nil
}
