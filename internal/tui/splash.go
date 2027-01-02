package tui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/updater"
)

// ErrAgeGateDeclined is returned by RunLabWithOptions when the user declines the 18+ age confirmation gate.
var ErrAgeGateDeclined = errors.New("age confirmation declined")

type labStage int

const (
	stageLab labStage = iota
	stageAgeGate
	stageSplash
)

type splashTickMsg time.Time

type autoUpdateDoneMsg struct {
	res updater.AutoUpdateResult
}

type llmWarmupDoneMsg struct {
	client    *ai.Client
	cleanup   func()
	status    string
	ready     bool
	hasModel  bool
	hasServer bool
	err       error
}

type ensureClientFunc func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error)

type llmCleanupGuard struct {
	mu      sync.Mutex
	closed  bool
	cancel  context.CancelFunc
	cleanup func()
}

func (g *llmCleanupGuard) setCancel(cancel context.CancelFunc) {
	if cancel == nil {
		return
	}
	g.mu.Lock()
	alreadyClosed := g.closed
	if !alreadyClosed {
		g.cancel = cancel
	}
	g.mu.Unlock()
	if alreadyClosed {
		cancel()
	}
}

func (g *llmCleanupGuard) registerCleanup(fn func()) bool {
	if fn == nil {
		return true
	}
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		fn()
		return false
	}
	prev := g.cleanup
	g.cleanup = fn
	g.mu.Unlock()
	if prev != nil {
		prev()
	}
	return true
}

func (g *llmCleanupGuard) Close() {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return
	}
	g.closed = true
	cancel := g.cancel
	cleanup := g.cleanup
	g.cancel = nil
	g.cleanup = nil
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cleanup != nil {
		cleanup()
	}
}

const (
	splashHz             = 60.0
	splashFrameCount     = 96
	splashFrameStep      = 2
	splashImpulseSec     = 0.12
	splashImpulseAccMS2  = 18.0
	splashTickInterval   = 33 * time.Millisecond
	splashTrailFrames    = 24
	splashProfileSamples = 10
	splashRibSamples     = 6
	defaultTermWidth     = 80
	defaultTermHeight    = 24
	defaultLabWidth      = 120
	defaultLabHeight     = 34
)

type splashData struct {
	trace         *physics.Trace
	f1Hz          float64
	f1BPM         float64
	maxStrap      float64
	totalStrap    []float64
	maxTotalStrap float64
	bounds        [][][2]float64
}

func initSplashTrace() (*splashData, error) {
	model, err := physics.NewSwayModel(physics.Options{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Adult:     true,
	})
	if err != nil {
		return nil, err
	}

	var restMM [physics.NumPoints]physics.Vec3
	for i := range physics.NumPoints {
		restMM[i] = physics.Vec3{
			model.Rest[i][0] * 1000.0,
			model.Rest[i][1] * 1000.0,
			model.Rest[i][2] * 1000.0,
		}
	}

	dt := 1.0 / splashHz
	frames := make([]physics.FrameData, 0, splashFrameCount)
	totalStrap := make([]float64, 0, splashFrameCount)
	var maxStrap float64
	var maxTotalStrap float64

	for i := range splashFrameCount {
		t := float64(i) * dt
		drive := physics.AtRest
		if i >= 1 && t <= splashImpulseSec {
			drive[1] = -physics.Gravity + splashImpulseAccMS2*math.Sin(math.Pi*t/splashImpulseSec)
		}
		disp, err := model.Step(dt, drive, 0.0)
		if err != nil {
			return nil, err
		}
		var dispMM [physics.NumPoints]physics.Vec3
		for p := range physics.NumPoints {
			dispMM[p] = physics.Vec3{
				disp[p][0] * 1000.0,
				disp[p][1] * 1000.0,
				disp[p][2] * 1000.0,
			}
		}
		straps := model.StrapTensions()
		frameMax := slices.Max(straps[:])
		maxStrap = max(maxStrap, frameMax)
		maxTotalStrap = max(maxTotalStrap, frameMax)
		totalStrap = append(totalStrap, frameMax)
		frames = append(frames, physics.FrameData{
			TimeSec: t,
			Drive:   drive,
			DispMM:  dispMM,
			StateZ:  model.StateZ(),
			StateV:  model.StateV(),
			Straps:  straps,
		})
	}

	var f1Hz, f1BPM float64
	if freqs, nfErr := physics.NaturalFrequencies(physics.ReferenceVolumeML, physics.CondNone); nfErr == nil && len(freqs) > 0 {
		f1Hz = freqs[0]
		f1BPM = physics.HzToBPM(f1Hz)
	}

	tr := &physics.Trace{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		Side:      "L",
		Parts:     physics.DefaultParts(),
		Evidence:  physics.EvidenceModel,
		DT:        dt,
		RestMM:    restMM,
		Frames:    frames,
	}

	return &splashData{
		trace:         tr,
		f1Hz:          f1Hz,
		f1BPM:         f1BPM,
		maxStrap:      maxStrap,
		totalStrap:    totalStrap,
		maxTotalStrap: maxTotalStrap,
		bounds:        buildSplashBounds(tr),
	}, nil
}

func buildSplashBounds(tr *physics.Trace) [][][2]float64 {
	rest := tr.RestMM
	series := [][][2]float64{
		render.CatmullRom(render.SideProfileControlPoints(rest, rest), splashProfileSamples),
	}
	if maxIdx, minIdx, ok := tr.TipExtremes(); ok {
		for _, idx := range []int{maxIdx, minIdx} {
			if surf, sOK := tr.SurfaceMM(idx); sOK {
				series = append(series,
					render.CatmullRom(render.SideProfileControlPoints(rest, surf), splashProfileSamples),
					render.SecondaryRibControlPoints(surf),
				)
			}
		}
	}
	tipTrail := make([][2]float64, 0, len(tr.Frames))
	for i := range tr.Frames {
		if surf, ok := tr.SurfaceMM(i); ok {
			tipTrail = append(tipTrail, [2]float64{surf[physics.TipIndex][2], surf[physics.TipIndex][1]})
		}
	}
	if len(tipTrail) > 0 {
		series = append(series, tipTrail)
	}
	return series
}

func batchNonNil(cmds ...tea.Cmd) tea.Cmd {
	filtered := make([]tea.Cmd, 0, len(cmds))
	for _, c := range cmds {
		if c != nil {
			filtered = append(filtered, c)
		}
	}
	switch len(filtered) {
	case 0:
		return nil
	case 1:
		return filtered[0]
	default:
		return tea.Batch(filtered...)
	}
}

func (m *LabModel) splashTickCmd() tea.Cmd {
	return tea.Tick(splashTickInterval, func(t time.Time) tea.Msg {
		return splashTickMsg(t)
	})
}

func (m *LabModel) startLLMWarmupCmd() tea.Cmd {
	if m.autoClientOpts == nil || m.llmWarmupStarted {
		return nil
	}
	m.llmWarmupStarted = true
	m.llmWarming = true

	opts := *m.autoClientOpts
	ensureFn := m.ensureClient
	if ensureFn == nil {
		ensureFn = ai.EnsureClient
	}
	guard := m.llmGuard

	return func() tea.Msg {
		client, cleanup, note, err := ensureFn(context.Background(), opts)
		status := strings.TrimPrefix(note, "[yure] ")
		ready := false
		if err == nil && client != nil {
			if strings.HasPrefix(status, "auto-started") {
				ready = true
			} else if status == "" {
				probeCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
				ready = client.Healthy(probeCtx)
				cancel()
				if ready && !opts.NoAutoLLM {
					status = "LLM connected (" + config.SanitizeURL(client.BaseURL) + ")"
				}
			}
		}
		var hasModel, hasServer bool
		if !ready {
			_, mpErr := ai.ResolveModelPath(opts.ModelPath)
			hasModel = mpErr == nil
			_, spErr := ai.ResolveLlamaServer(opts.ServerBin)
			hasServer = spErr == nil
		}
		if guard != nil && !guard.registerCleanup(cleanup) {
			return llmWarmupDoneMsg{err: context.Canceled}
		}
		return llmWarmupDoneMsg{
			client:    client,
			cleanup:   cleanup,
			status:    status,
			ready:     ready,
			hasModel:  hasModel,
			hasServer: hasServer,
			err:       err,
		}
	}
}

func (m *LabModel) startAutoUpdateCmd() tea.Cmd {
	if !m.autoUpdate || m.autoUpdateStarted || updater.IsCheckDisabled() {
		return nil
	}
	m.autoUpdateStarted = true
	curVer := m.currentVersion
	fn := m.updateCheckFn
	ctx, cancel := context.WithCancel(context.Background())
	m.updateCancel = cancel
	return func() tea.Msg {
		var res updater.AutoUpdateResult
		if fn != nil {
			res = fn(ctx, curVer)
		} else {
			res = updater.AutoUpdate(ctx, updater.Options{CurrentVersion: curVer})
		}
		return autoUpdateDoneMsg{res: res}
	}
}

func (m *LabModel) handleAutoUpdateDone(msg autoUpdateDoneMsg) {
	notice := m.formatUpdateNotice(msg.res)
	if notice == "" {
		return
	}
	m.updateNotice = notice
	m.setStatus(notice)
}

func (m *LabModel) enterSplash() tea.Cmd {
	if m.splash == nil {
		sp, err := initSplashTrace()
		if err != nil {
			return m.enterLab()
		}
		m.splash = sp
	}
	m.stage = stageSplash
	m.splashFrame = 0
	return batchNonNil(m.splashTickCmd(), m.startLLMWarmupCmd(), m.startAutoUpdateCmd())
}

func (m *LabModel) enterLab() tea.Cmd {
	if m.active == nil {
		m.applyRecompute()
	}
	m.lastTick = time.Time{}
	m.stage = stageLab
	w, _ := m.termSize()
	m.syncInputAppearance(w)
	focusCmd := m.setFocus(focusInput)
	return batchNonNil(m.tickCmd(), m.startLLMWarmupCmd(), m.startAutoUpdateCmd(), focusCmd)
}

func (m *LabModel) acceptAgeGate() tea.Cmd {
	if m.showSplash {
		return m.enterSplash()
	}
	return m.enterLab()
}

func (m *LabModel) declineAgeGate() tea.Cmd {
	m.declinedAgeGate = true
	return tea.Quit
}

func (m *LabModel) handleAgeGateKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case keyLeft, "up":
		m.ageGateAccept = true
		return nil
	case keyRight, keyDown:
		m.ageGateAccept = false
		return nil
	case keyTab:
		m.ageGateAccept = !m.ageGateAccept
		return nil
	case keyEnter:
		if m.ageGateAccept {
			return m.acceptAgeGate()
		}
		return m.declineAgeGate()
	case "y", "Y", "ｙ", "Ｙ":
		return m.acceptAgeGate()
	case "n", "N", "ｎ", "Ｎ", keyEsc, "q", "Q", keyCtrlC:
		return m.declineAgeGate()
	default:
		return nil
	}
}

func (m *LabModel) handleSplashKey(msg tea.KeyPressMsg) tea.Cmd {
	if msg.String() == keyCtrlC {
		return tea.Quit
	}
	return m.enterLab()
}

func (m *LabModel) handleSplashTick() tea.Cmd {
	if m.stage != stageSplash {
		return nil
	}
	if m.splash == nil || len(m.splash.trace.Frames) == 0 {
		return m.enterLab()
	}
	m.splashFrame += splashFrameStep
	if m.splashFrame >= len(m.splash.trace.Frames) {
		return m.enterLab()
	}
	return m.splashTickCmd()
}

func (m *LabModel) handleLLMWarmupDone(msg llmWarmupDoneMsg) {
	m.llmWarming = false
	if msg.err != nil {
		m.llmReady = false
		if m.statusMsg == "" && !errors.Is(msg.err, context.Canceled) {
			m.setStatusError("LLM warmup failed: " + msg.err.Error())
		}
		return
	}
	m.llm = msg.client
	m.cleanup = msg.cleanup
	m.llmReady = msg.ready
	m.installModelFound = msg.hasModel || msg.ready
	m.installServerFound = msg.hasServer || msg.ready
	if msg.status != "" && m.updateNotice == "" {
		m.setStatus(msg.status)
	}
}

func (m *LabModel) termSize() (w, h int) {
	w = m.width
	if w <= 0 {
		w = defaultTermWidth
	}
	h = m.height
	if h <= 0 {
		h = defaultTermHeight
	}
	return w, h
}

func centerPlain(s string, width int) string {
	sw := lipgloss.Width(s)
	if sw >= width {
		return truncateLine(s, width)
	}
	pad := (width - sw) / 2
	return strings.Repeat(" ", pad) + s
}

func centerLinesVertically(lines []string, w, h int) string {
	if h <= 0 {
		return ""
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	topPad := max(0, (h-len(lines))/2)
	out := make([]string, 0, h)
	for range topPad {
		out = append(out, "")
	}
	for _, line := range lines {
		if lipgloss.Width(line) > w {
			line = truncateLine(line, w)
		}
		out = append(out, line)
	}
	padLine := ""
	if w >= 1 {
		padLine = " "
	}
	for len(out) < h {
		if len(out) == h-1 {
			out = append(out, padLine)
		} else {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}

func padRightPlain(s string, width int) string {
	clipped := truncateLine(s, width)
	sw := lipgloss.Width(clipped)
	if sw >= width {
		return clipped
	}
	return clipped + strings.Repeat(" ", width-sw)
}

func (m *LabModel) boxLine(inner string, innerW int, color string) string {
	content := padRightPlain(inner, innerW)
	if color != "" {
		content = m.styleLine(color, content)
	}
	borderL := m.styleLine(colorBorder, "│ ")
	borderR := m.styleLine(colorBorder, " │")
	return borderL + content + borderR
}

func (m *LabModel) formatAgeGateOption(selected bool, text, selColor string) string {
	prefix := "  "
	color := colorMuted
	if selected {
		prefix = "> "
		color = selColor
	}
	return m.styleLine(color, prefix+text)
}

func ageGateBoxMetrics(w int) (boxW, innerW, padLeftW int) {
	boxW = min(72, max(24, w-2))
	innerW = boxW - 4
	padLeftW = max(0, (w-boxW)/2)
	return boxW, innerW, padLeftW
}

func ageGateOptionLayout(w, h int) (boxX0, boxX1, yesY, noY int) {
	boxW, _, padLeftW := ageGateBoxMetrics(w)
	totalLines, yesIdx, noIdx := 13, 9, 10
	if h >= 18 {
		totalLines, yesIdx, noIdx = 18, 13, 14
	}
	visible := min(totalLines, h)
	topPad := max(0, (h-visible)/2)
	yesY, noY = -1, -1
	if yesIdx < visible {
		yesY = topPad + yesIdx
	}
	if noIdx < visible {
		noY = topPad + noIdx
	}
	return padLeftW, padLeftW + boxW, yesY, noY
}

func (m *LabModel) viewAgeGate() string {
	w, h := m.termSize()
	_, innerW, padLeftW := ageGateBoxMetrics(w)
	padLeft := strings.Repeat(" ", padLeftW)

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	addRow := func(text, color string) string {
		return padLeft + m.boxLine(text, innerW, color)
	}
	addStyledRow := func(styled string) string {
		raw := padRightPlain(styled, innerW)
		if !m.useColor {
			return padLeft + m.styleLine(colorBorder, "│ ") + raw + m.styleLine(colorBorder, " │")
		}
		gap := max(0, innerW-lipgloss.Width(styled))
		return padLeft + m.styleLine(colorBorder, "│ ") + styled + strings.Repeat(" ", gap) + m.styleLine(colorBorder, " │")
	}

	spacer := h >= 18
	lines := make([]string, 0, 18)
	lines = append(lines,
		top,
		addRow(centerPlain("Age confirmation / 年齢確認", innerW), colorAccent),
		sep,
	)
	if spacer {
		lines = append(lines, addRow("", ""))
	}
	lines = append(lines,
		addRow("Adult breast soft-tissue biomechanics workbench (NatuPy v0.1.0,", ""),
		addRow("adult=True). Model estimate, not direct human measurement.", colorMuted),
	)
	if spacer {
		lines = append(lines, addRow("", ""))
	}
	lines = append(lines,
		addRow("成人の胸部軟組織の動きを計算する生体力学ワークベンチです", ""),
		addRow("（NatuPy v0.1.0, adult=True）。モデル推定であり人体実測では", colorMuted),
		addRow("ありません。", colorMuted),
	)
	if spacer {
		lines = append(lines, addRow("", ""))
	}
	lines = append(lines, addRow(centerPlain("Are you 18 or older? / あなたは 18 歳以上ですか？", innerW), colorBright))
	if spacer {
		lines = append(lines, addRow("", ""))
	}
	lines = append(lines,
		addStyledRow(m.formatAgeGateOption(m.ageGateAccept, "[ Y ] Yes, continue / はい、続ける", colorOK)),
		addStyledRow(m.formatAgeGateOption(!m.ageGateAccept, "[ N ] No, exit / いいえ、終了する", colorWarn)),
	)
	if spacer {
		lines = append(lines, addRow("", ""))
	}
	lines = append(lines,
		addRow(centerPlain("←/→ or ↑/↓ select • Enter confirm • Y continue • N/Esc/q exit", innerW), colorMuted),
		bot,
	)
	return centerLinesVertically(lines, w, h)
}

var splashWordmark = []string{
	"█   █  █   █  █▀▀▄  █▀▀▀",
	"▀▄▄▄█  █   █  █  ▀  █▀▀ ",
	" ▄▄▄▀   ▀▀▀   ▀     ▀▀▀▀",
}

func splashDots(vp render.Viewport, pts [][2]float64) [][2]int {
	out := make([][2]int, len(pts))
	for i, p := range pts {
		x, y := vp.ToDot(p[0], p[1])
		out[i] = [2]int{x, y}
	}
	return out
}

func (m *LabModel) renderSplashCanvas(canvasW, canvasH, idx int) []string {
	sp := m.splash
	tr := sp.trace
	rest := tr.RestMM
	cv := render.NewBrailleCanvas(canvasW, canvasH)
	vp := render.FitBoundsViewport(canvasW, canvasH, false, sp.bounds...)

	wallX, _ := vp.ToDot(render.ChestWallZ(rest), 0)
	for y := 0; y < cv.HeightDots(); y += 2 {
		cv.SetDot(wallX, y, render.ColorGrid, 1)
	}
	_, restTipY := vp.ToDot(0, rest[physics.TipIndex][1])
	for x := wallX; x < cv.WidthDots(); x += 4 {
		cv.SetDot(x, restTipY, render.ColorGrid, 1)
	}

	restCurve := render.CatmullRom(render.SideProfileControlPoints(rest, rest), splashProfileSamples)
	cv.DrawDashedPolyline(splashDots(vp, restCurve), 3, render.ColorDim, 2)

	startTrail := max(1, idx-splashTrailFrames)
	for i := startTrail; i <= idx && i < len(tr.Frames); i++ {
		s0, ok0 := tr.SurfaceMM(i - 1)
		s1, ok1 := tr.SurfaceMM(i)
		if !ok0 || !ok1 {
			continue
		}
		x0, y0 := vp.ToDot(s0[physics.TipIndex][2], s0[physics.TipIndex][1])
		x1, y1 := vp.ToDot(s1[physics.TipIndex][2], s1[physics.TipIndex][1])
		cv.DrawLine(x0, y0, x1, y1, render.ColorDim, 2)
	}

	if surf, ok := tr.SurfaceMM(idx); ok {
		rib := render.CatmullRom(render.SecondaryRibControlPoints(surf), splashRibSamples)
		cv.DrawDashedPolyline(splashDots(vp, rib), 3, render.ColorDim, 3)
		curve := render.CatmullRom(render.SideProfileControlPoints(rest, surf), splashProfileSamples)
		cv.DrawPolyline(splashDots(vp, curve), render.ColorCyan, 6)
		nx, ny := vp.ToDot(surf[physics.TipIndex][2], surf[physics.TipIndex][1])
		cv.DrawCross(nx, ny, render.ColorWhite, 10)
	}

	return cv.RenderLines(m.useColor)
}

func (m *LabModel) splashLLMStatus() string {
	switch {
	case m.llmWarming:
		return m.tr("起動中…", "warming up...")
	case m.llmReady:
		return m.tr("準備完了", "ready")
	default:
		return m.tr("オフライン", "offline")
	}
}

func (m *LabModel) viewSplash() string {
	w, h := m.termSize()
	if m.splash == nil || len(m.splash.trace.Frames) == 0 {
		return centerLinesVertically([]string{centerPlain(m.tr("物理エンジンを初期化中…", "initializing physics..."), w)}, w, h)
	}

	idx := min(max(0, m.splashFrame), len(m.splash.trace.Frames)-1)
	fr := m.splash.trace.Frames[idx]

	divW := min(68, max(20, w-4))
	divLine := centerPlain(strings.Repeat("─", divW), w)

	canvasW := min(44, max(24, w-16))
	canvasH := min(11, max(4, h-13))
	canvasLines := m.renderSplashCanvas(canvasW, canvasH, idx)
	canvasPad := strings.Repeat(" ", max(0, (w-canvasW)/2))

	strapLabel := "STRAPS(12) ["
	midLabel := fmt.Sprintf("]  t=%.2fs [", fr.TimeSec)
	endLabel := "]"
	fixedW := len(strapLabel) + len(midLabel) + len(endLabel)
	strapW := 24
	timeW := 18
	if fixedW+strapW+timeW > w {
		avail := max(10, w-fixedW)
		strapW = min(strapW, max(6, avail*3/5))
		timeW = min(timeW, max(4, avail-strapW))
	}
	strapBar := render.TensionStrip(fr.Straps[:], m.splash.maxStrap, strapW, -1, m.useColor)
	timeBar := render.TensionStrip(m.splash.totalStrap, m.splash.maxTotalStrap, timeW, idx, m.useColor)
	tensionPlainW := fixedW + strapW + timeW
	tensionPad := strings.Repeat(" ", max(0, (w-tensionPlainW)/2))
	tensionLine := tensionPad + strapLabel + strapBar + midLabel + timeBar + endLabel

	telemetry := fmt.Sprintf("N3 y: %+5.1f mm  |  f₁ = %.2f Hz (%.0f BPM)  |  LLM: %s",
		fr.DispMM[physics.TipIndex][1], m.splash.f1Hz, m.splash.f1BPM, m.splashLLMStatus())
	caption := m.tr(
		"SIDE PROFILE (Z-Y)  743.54 mL / ノーブラ  •  インパルス応答 (60 Hz)",
		"SIDE PROFILE (Z-Y)  743.54 mL / none  •  impulse response (60 Hz)",
	)
	subtitle := "2D Soft-Tissue Biomechanics Workbench  •  NatuPy Go + edama-yure"
	footer := m.tr("[いずれかのキーでスキップ]  [Ctrl+C 終了]", "[press any key to skip]  [Ctrl+C quit]")

	lines := make([]string, 0, canvasH+12)
	for _, wm := range splashWordmark {
		lines = append(lines, m.styleLine(colorAccent, centerPlain(wm, w)))
	}
	lines = append(lines,
		m.styleLine(colorMuted, centerPlain(subtitle, w)),
		m.styleLine(colorBorder, divLine),
		m.styleLine(colorText, centerPlain(caption, w)),
	)
	for _, row := range canvasLines {
		lines = append(lines, canvasPad+row)
	}
	lines = append(lines,
		m.styleLine(colorBorder, divLine),
		tensionLine,
		centerPlain(telemetry, w),
	)
	if h >= 22 {
		lines = append(lines, "")
	}
	lines = append(lines, m.styleLine(colorMuted, centerPlain(footer, w)))
	return centerLinesVertically(lines, w, h)
}
