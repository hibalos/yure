// Package tui implements the interactive Bubble Tea biomechanics workbench.
package tui

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/recipe"
	"github.com/hibalos/yure/internal/render"
	"github.com/mattn/go-runewidth"
	"golang.org/x/text/unicode/norm"
)

func init() {
	runewidth.DefaultCondition.EastAsianWidth = false
}

type focusMode int

const (
	focusInput focusMode = iota
	focusCanvas
	focusSettings
	focusHelp
)

const (
	maxInputHistory  = 100
	inputPromptPlain = "AI › "
	inputPromptWidth = 5
	inputPlaceholder = "質問や操作をどうぞ（例: スポーツブラに替えて）"

	keyCtrlC = "ctrl+c"
	keyEnter = "enter"
	keyEsc   = "esc"
	keyTab   = "tab"
	keyDown  = "down"
	keyLeft  = "left"
	keyRight = "right"
)

var pasteReplacer = strings.NewReplacer(
	"\r\n", " ",
	"\r", " ",
	"\n", " ",
	"\t", " ",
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
	focus            focusMode
	ageGateAccept    bool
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
	lang             config.Lang
	configPath       string
	volumeML         float64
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
	statusErr        bool
	llm              *ai.Client
	input            textinput.Model
	history          []string
	historyIdx       int
	historyDraft     string
	aiReqID          int
	aiLoading        bool
	aiStatus         string
	aiPanelOpen      bool
	aiTitle          string
	aiText           string
	aiScroll         int
	helpScroll       int
	settingsCursor   settingItem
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

func newLabTextInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = ""
	ti.SetVirtualCursor(false)
	ti.CharLimit = 400
	return ti
}

func (m *LabModel) syncInputAppearance(w int) {
	inputW := max(10, w-inputPromptWidth-1)
	m.input.SetWidth(inputW)
	var styles textinput.Styles
	if !m.useColor {
		styles.Focused = textinput.StyleState{
			Text:        lipgloss.NewStyle(),
			Placeholder: lipgloss.NewStyle(),
			Suggestion:  lipgloss.NewStyle(),
			Prompt:      lipgloss.NewStyle(),
		}
		styles.Blurred = styles.Focused
		styles.Cursor = textinput.CursorStyle{
			Shape: tea.CursorBar,
			Blink: true,
		}
		m.input.SetStyles(styles)
		return
	}
	styles = textinput.DefaultDarkStyles()
	styles.Focused.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(colorBright))
	styles.Blurred.Text = lipgloss.NewStyle().Foreground(lipgloss.Color(colorText))
	styles.Focused.Prompt = lipgloss.NewStyle()
	styles.Blurred.Prompt = lipgloss.NewStyle()
	styles.Cursor.Color = lipgloss.Color(colorAccent)
	styles.Cursor.Shape = tea.CursorBar
	styles.Cursor.Blink = true
	m.input.SetStyles(styles)
}

func (m *LabModel) setFocus(mode focusMode) tea.Cmd {
	m.focus = mode
	if mode == focusInput {
		return m.input.Focus()
	}
	m.input.Blur()
	return nil
}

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

func nearestDiscreteVolIdx(vol float64) int {
	bestIdx := 0
	bestDiff := math.Abs(physics.VolumesML[0] - vol)
	for i := 1; i < len(physics.VolumesML); i++ {
		if d := math.Abs(physics.VolumesML[i] - vol); d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	return bestIdx
}

func (m *LabModel) setVolume(vol float64) {
	if valid, err := physics.ValidateVolume(vol); err == nil {
		m.volumeML = valid
	} else {
		m.volumeML = physics.ReferenceVolumeML
	}
	m.volIdx = nearestDiscreteVolIdx(m.volumeML)
}

func (m *LabModel) stepDiscreteVolume(delta int) {
	if lo, hi, interp := physics.InterpolationBounds(m.volumeML); interp {
		if delta > 0 {
			m.setVolume(hi)
		} else {
			m.setVolume(lo)
		}
		return
	}
	m.volIdx = wrapIdx(m.volIdx, delta, len(physics.VolumesML))
	m.volumeML = physics.VolumesML[m.volIdx]
}

func (m *LabModel) nudgeVolume(deltaML float64) {
	next := math.Round((m.volumeML+deltaML)*100.0) / 100.0
	next = min(physics.MaxVolumeML, max(physics.MinVolumeML, next))
	m.setVolume(next)
	m.applyRecompute()
}

// NewLabModelWithOptions creates a LabModel honoring age gate, splash, language, config path, and deferred LLM warmup options.
func NewLabModelWithOptions(opts LabOptions) (*LabModel, error) {
	initVol := opts.VolumeML
	if initVol == 0 {
		initVol = physics.ReferenceVolumeML
	}
	if valid, err := physics.ValidateVolume(initVol); err == nil {
		initVol = valid
	} else {
		initVol = physics.ReferenceVolumeML
	}
	vIdx := nearestDiscreteVolIdx(initVol)
	cIdx := max(0, slices.Index(physics.Conditions, opts.Condition))
	mIdx := max(0, slices.Index(labMotions, opts.Motion))
	viewIdx := max(0, slices.Index(labViews, opts.View))
	lang := opts.Lang
	if lang != config.LangEN {
		lang = config.LangJA
	}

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
		focus:          focusInput,
		ageGateAccept:  false,
		showSplash:     opts.ShowSplash,
		autoClientOpts: autoOpts,
		llmGuard:       &llmCleanupGuard{},
		llmReady:       opts.LLM != nil && autoOpts == nil,
		lang:           lang,
		configPath:     opts.ConfigPath,
		volumeML:       initVol,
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
		input:          newLabTextInput(),
		historyIdx:     -1,
		statusMsg:      opts.InitialStatus,
		useColor:       !render.NoColor(),
		width:          defaultLabWidth,
		height:         defaultLabHeight,
	}
	lm.syncInputAppearance(lm.width)

	switch stage {
	case stageAgeGate:
		// Do not run physics splash, simulation, or LLM warmup before 18+ confirmation.
		lm.width = defaultTermWidth
		lm.height = defaultTermHeight
	case stageSplash:
		sp, err := initSplashTrace()
		if err != nil {
			return nil, err
		}
		lm.splash = sp
	case stageLab:
		lm.input.Focus()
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
	vol := m.volumeML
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

func (m *LabModel) setStatus(msg string) {
	m.statusMsg = msg
	m.statusErr = false
}

func (m *LabModel) setStatusError(msg string) {
	m.statusMsg = msg
	m.statusErr = true
}

func (m *LabModel) clearStatus() {
	m.statusMsg = ""
	m.statusErr = false
}

func (m *LabModel) applyRecompute() {
	if err := m.recompute(); err != nil {
		m.setStatusError(m.tr("計算エラー: ", "Simulation error: ") + err.Error())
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

// Update handles terminal resize, paste events, animation ticks, async AI responses, and keyboard controls.
func (m *LabModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncInputAppearance(m.width)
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
	case tea.PasteMsg:
		return m, m.handlePaste(msg)
	case tea.KeyPressMsg:
		return m, m.handleStageKey(msg)
	}
	return m, nil
}

func (m *LabModel) handleStageKey(msg tea.KeyPressMsg) tea.Cmd {
	switch m.stage {
	case stageAgeGate:
		return m.handleAgeGateKey(msg)
	case stageSplash:
		return m.handleSplashKey(msg)
	case stageLab:
		switch m.focus {
		case focusInput:
			return m.handleInputKey(msg)
		case focusCanvas:
			return m.handleCanvasKey(msg)
		case focusSettings:
			return m.handleSettingsKey(msg)
		case focusHelp:
			return m.handleHelpKey(msg)
		}
	}
	return nil
}

func (m *LabModel) handlePaste(msg tea.PasteMsg) tea.Cmd {
	if m.stage != stageLab || m.focus == focusSettings || m.focus == focusHelp {
		return nil
	}
	var focusCmd tea.Cmd
	if m.focus != focusInput {
		focusCmd = m.setFocus(focusInput)
	}
	cleaned := pasteReplacer.Replace(norm.NFC.String(msg.Content))
	m.historyIdx = -1
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(tea.PasteMsg{Content: cleaned})
	return batchNonNil(focusCmd, cmd)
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
	lang := string(m.lang)
	return func() tea.Msg {
		res := client.ExplainLabStateWithLang(context.Background(), query, snap, lang)
		return labExplainDoneMsg{reqID: reqID, query: query, res: res}
	}
}

func (m *LabModel) explainKnowledgeAsync(reqID int, query string) tea.Cmd {
	client := m.llm
	lang := string(m.lang)
	return func() tea.Msg {
		res := client.ExplainKnowledgeWithLang(context.Background(), query, lang)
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
		m.aiStatus = m.tr("AI: 解説を生成中…", "AI: Generating explanation...")
		if applied != "" {
			m.setStatus(fmt.Sprintf("AI (%s): %s", source, applied))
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
		m.setStatus(fmt.Sprintf("AI (%s): %s", source, applied))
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
	m.aiScroll = 0
	if msg.res.FromLLM {
		m.aiTitle = m.tr("AI / 生き字引 (LLM)", "AI / Knowledge (LLM)")
	} else {
		m.aiTitle = m.tr("AI / 生き字引 (OFFLINE RAG)", "AI / Knowledge (OFFLINE RAG)")
	}
	m.aiText = msg.res.Text
	return nil
}

func (m *LabModel) pushHistory(query string) {
	if query == "" {
		return
	}
	if len(m.history) == 0 || m.history[len(m.history)-1] != query {
		m.history = append(m.history, query)
		if len(m.history) > maxInputHistory {
			m.history = m.history[len(m.history)-maxInputHistory:]
		}
	}
}

func (m *LabModel) historyPrev() {
	if len(m.history) == 0 {
		return
	}
	if m.historyIdx == -1 {
		m.historyDraft = m.input.Value()
		m.historyIdx = len(m.history) - 1
	} else if m.historyIdx > 0 {
		m.historyIdx--
	}
	m.input.SetValue(m.history[m.historyIdx])
	m.input.CursorEnd()
}

func (m *LabModel) historyNext() {
	if m.historyIdx == -1 {
		return
	}
	if m.historyIdx < len(m.history)-1 {
		m.historyIdx++
		m.input.SetValue(m.history[m.historyIdx])
	} else {
		m.historyIdx = -1
		m.input.SetValue(m.historyDraft)
		m.historyDraft = ""
	}
	m.input.CursorEnd()
}

func (m *LabModel) submitInput() tea.Cmd {
	query := strings.TrimSpace(norm.NFC.String(m.input.Value()))
	m.input.Reset()
	m.historyIdx = -1
	m.historyDraft = ""
	if query == "" {
		return nil
	}
	m.pushHistory(query)
	m.aiReqID++
	m.aiLoading = true
	m.aiStatus = m.tr("AI: 質問を読み取っています…", "AI: Parsing prompt...")
	m.aiScroll = 0
	return m.resolveCmdAsync(m.aiReqID, query)
}

func (m *LabModel) cancelAILoading() {
	m.aiReqID++
	m.aiLoading = false
	m.aiStatus = ""
	m.setStatus(m.tr("AI の回答待ちをキャンセルしました。", "Cancelled pending AI response."))
}

func (m *LabModel) closeAI() {
	m.aiReqID++
	m.aiPanelOpen = false
	m.aiLoading = false
	m.aiStatus = ""
	m.aiTitle = ""
	m.aiText = ""
	m.aiScroll = 0
}

func (m *LabModel) stepFrame(delta int) {
	m.playing = false
	if m.active == nil || len(m.active.Frames) == 0 {
		return
	}
	n := len(m.active.Frames)
	m.cursor = (m.cursor + delta + n) % n
	m.simTime = float64(m.cursor) * m.active.DT
}

func isSpaceKey(key string) bool {
	return key == "space" || key == " " || key == "　"
}

func (m *LabModel) handleInputEmptyNav(key string) bool {
	if m.input.Value() != "" {
		return false
	}
	switch {
	case isSpaceKey(key):
		m.playing = !m.playing
		return true
	case key == keyLeft:
		m.stepFrame(-1)
		return true
	case key == keyRight:
		m.stepFrame(1)
		return true
	default:
		return false
	}
}

func (m *LabModel) handleInputKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case keyCtrlC:
		return tea.Quit
	case keyEnter:
		return m.submitInput()
	case keyTab:
		return m.setFocus(focusCanvas)
	case keyEsc:
		if m.aiLoading {
			m.cancelAILoading()
			return nil
		}
		return m.setFocus(focusCanvas)
	case "up":
		m.historyPrev()
		return nil
	case keyDown:
		m.historyNext()
		return nil
	case "pgup":
		m.scrollAI(-3)
		return nil
	case "pgdown":
		m.scrollAI(3)
		return nil
	}
	if m.handleInputEmptyNav(key) {
		return nil
	}
	if m.historyIdx != -1 {
		m.historyIdx = -1
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return cmd
}

func containsNonASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func (m *LabModel) handleCanvasActionKey(key string) (tea.Cmd, bool) {
	switch key {
	case "q", keyCtrlC:
		return tea.Quit, true
	case keyTab, keyEnter, ":":
		return m.setFocus(focusInput), true
	case keyEsc:
		m.dismissAIOnEsc()
		return nil, true
	case "s":
		return m.openSettings(settingLens), true
	case "a":
		return m.openSettings(settingStrap), true
	case "?":
		m.helpScroll = 0
		return m.setFocus(focusHelp), true
	case "x":
		m.closeAI()
		return nil, true
	case "pgup":
		m.scrollAI(-3)
		return nil, true
	case "pgdown":
		m.scrollAI(3)
		return nil, true
	case "p", "b":
		m.pinBaseline()
		return nil, true
	case "P":
		m.pinned = nil
		m.setStatus(m.tr("基準ピンを解除しました。", "Cleared baseline pin."))
		return nil, true
	case "e":
		m.exportSnapshot()
		return nil, true
	default:
		return nil, false
	}
}

func (m *LabModel) dismissAIOnEsc() {
	if m.aiLoading {
		m.cancelAILoading()
		return
	}
	if m.aiPanelOpen {
		m.closeAI()
	}
}

func (m *LabModel) jumpToFEMCase() {
	wasInterpolated := false
	if _, _, interp := physics.InterpolationBounds(m.volumeML); interp {
		wasInterpolated = true
		m.volumeML = physics.VolumesML[m.volIdx]
	}
	curVol := m.volumeML
	curCond := physics.Conditions[m.condIdx]
	curMotion := labMotions[m.motionIdx]
	danceIdx := slices.Index(labMotions, physics.MotionDance)
	runFittedIdx := slices.Index(labMotions, physics.MotionRunFitted)
	refVolIdx := slices.Index(physics.VolumesML, physics.ReferenceVolumeML)

	wasOtherLens := m.lensIdx != 0
	m.lensIdx = 0

	switch {
	case wasOtherLens || wasInterpolated:
		if _, ok := physics.LookupValidationMeta(curVol, curCond, curMotion); !ok && danceIdx >= 0 {
			m.motionIdx = danceIdx
			m.cursor = 0
			m.simTime = 0
		}
	case !m.hasActiveFEM():
		if danceIdx >= 0 {
			m.motionIdx = danceIdx
			m.cursor = 0
			m.simTime = 0
		}
	case curMotion == physics.MotionDance:
		if _, ok := physics.LookupValidationMeta(curVol, curCond, physics.MotionRunFitted); !ok && refVolIdx >= 0 {
			m.volIdx = refVolIdx
			m.volumeML = physics.VolumesML[refVolIdx]
		}
		if runFittedIdx >= 0 {
			m.motionIdx = runFittedIdx
			m.cursor = 0
			m.simTime = 0
		}
	default:
		if danceIdx >= 0 {
			m.motionIdx = danceIdx
			m.cursor = 0
			m.simTime = 0
		}
	}

	m.applyRecompute()
	tag := "[FEM]"
	if m.active != nil && m.active.IsDoubtful() {
		tag = m.tr("[FEM/要確認]", "[FEM/DOUBTFUL]")
	}
	m.setStatus(fmt.Sprintf(
		m.tr("FEM照合ありへ切替: %s mL · %s · %s %s", "Switched to FEM case: %s mL · %s · %s %s"),
		physics.FormatVolume(m.volumeML),
		m.condLabel(physics.Conditions[m.condIdx]),
		m.motionLabel(labMotions[m.motionIdx]),
		tag,
	))
}

func (m *LabModel) handleCanvasKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	m.clearStatus()

	if key == "f" {
		m.jumpToFEMCase()
		return nil
	}
	if m.handlePlaybackKey(key) || m.handleModelKey(key) {
		return nil
	}
	if cmd, handled := m.handleCanvasActionKey(key); handled {
		return cmd
	}
	if containsNonASCII(msg.Text) {
		focusCmd := m.setFocus(focusInput)
		cleaned := pasteReplacer.Replace(norm.NFC.String(msg.Text))
		m.historyIdx = -1
		var inputCmd tea.Cmd
		m.input, inputCmd = m.input.Update(tea.PasteMsg{Content: cleaned})
		return batchNonNil(focusCmd, inputCmd)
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
	valid, err := physics.ValidateVolume(vol)
	if err != nil {
		return "", false
	}
	changed = math.Abs(valid-m.volumeML) > 1e-9
	m.setVolume(valid)
	return "vol=" + physics.FormatVolume(valid), changed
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
		VolumeML:    m.volumeML,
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
	snap.Interpolated = m.active.Interpolated
	snap.InterpLoML = m.active.InterpLoML
	snap.InterpHiML = m.active.InterpHiML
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
	switch {
	case isSpaceKey(key):
		m.playing = !m.playing
	case key == "," || key == keyLeft || key == "h":
		m.stepFrame(-1)
	case key == "." || key == keyRight:
		m.stepFrame(1)
	case key == "[":
		m.speedIdx = max(0, m.speedIdx-1)
	case key == "]":
		m.speedIdx = min(len(labSpeeds)-1, m.speedIdx+1)
	case key == "w":
		m.viewIdx = (m.viewIdx + 1) % len(labViews)
	case key == "g":
		m.showPtMap = !m.showPtMap
	default:
		return false
	}
	return true
}

func (m *LabModel) switchToAblationForParts() {
	if m.lensIdx != 0 {
		m.lensIdx = 0
		m.setStatus(m.tr("部品変更のためモデル比較に切り替えました。", "Switched to Model Compare for part change."))
	}
}

func (m *LabModel) handleModelKey(key string) bool {
	switch key {
	case "l":
		m.lensIdx = (m.lensIdx + 1) % len(labLenses)
		m.setStatus(m.tr("比べかた: ", "Lens: ") + m.lensLabel(labLenses[m.lensIdx]))
	case "v":
		m.stepDiscreteVolume(1)
	case "V":
		m.stepDiscreteVolume(-1)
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
		if m.volumeML == physics.ReferenceVolumeML {
			m.setStatus(m.tr("743.54 mL では速度項・力の項は対象外（n/a）です。", "Velocity and force terms are n/a at 743.54 mL."))
			return true
		}
		m.switchToAblationForParts()
		m.parts.Velocity = !m.parts.Velocity
	case "4":
		if m.volumeML == physics.ReferenceVolumeML {
			m.setStatus(m.tr("743.54 mL では速度項・力の項は対象外（n/a）です。", "Velocity and force terms are n/a at 743.54 mL."))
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
		Label: fmt.Sprintf("%smL/%s/%s strap=%s",
			physics.FormatVolume(m.active.VolumeML),
			m.condLabel(m.active.Condition),
			m.motionLabel(m.active.Motion),
			m.strapLabel(m.parts.Strap)),
		MaxY:   maxY,
		MinY:   minY,
		AI:     physics.AsymmetryIndex(maxY, minY),
		RMSE:   rmse,
		HasFEM: hasFEM,
	}
	m.setStatus(m.tr("現在の状態を比較基準としてピン留めしました。", "Pinned current state as baseline."))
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
		m.setStatusError(m.tr("出力に失敗しました: ", "Export failed: ") + err.Error())
		return
	}
	m.setStatus(fmt.Sprintf(m.tr("出力しました: %s / %s", "Exported: %s / %s"), tomlPath, mdPath))
}

// View renders the active startup stage or workbench frame as a Bubble Tea v2 View.
func (m *LabModel) View() tea.View {
	var content string
	var cur *tea.Cursor
	switch m.stage {
	case stageAgeGate:
		content = m.viewAgeGate()
	case stageSplash:
		content = m.viewSplash()
	case stageLab:
		content, cur = m.viewLab()
	default:
		content, cur = m.viewLab()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.Cursor = cur
	return v
}

// LabOptions configures an interactive yure lab session.
type LabOptions struct {
	VolumeML       float64
	Condition      string
	Motion         physics.MotionPreset
	View           render.ViewSpec
	Lang           config.Lang
	ConfigPath     string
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

	p := tea.NewProgram(m, tea.WithContext(runCtx))
	if _, err := p.Run(); err != nil {
		return err
	}
	if m.DeclinedAgeGate() {
		return ErrAgeGateDeclined
	}
	return nil
}
