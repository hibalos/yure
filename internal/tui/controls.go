package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

type barActionKind int

const (
	barActNone barActionKind = iota
	barActModeCompare
	barActModeFreeSway
	barActLangJA
	barActLangEN
	barActVolPrev
	barActVolNext
	barActCond
	barActViewNext
	barActMotionNext
	barActSpeedNext
	barActOpenSettings
)

type barAction struct {
	kind barActionKind
	cond string
}

type barSegment struct {
	plain  string
	styled string
	action barAction
}

type barHit struct {
	x0, x1 int
	action barAction
}

const (
	langBtnWideJAPlain   = "[日本語] EN "
	langBtnWideENPlain   = " 日本語 [EN]"
	langBtnNarrowJAPlain = "[JA] EN "
	langBtnNarrowENPlain = " JA [EN]"
)

var controlBarConditions = []string{
	physics.CondNone,
	physics.CondBra,
	physics.CondBikini,
	physics.CondSports,
}

func bracketedChoice(label string, active bool) string {
	if active {
		return "[" + label + "]"
	}
	return " " + label + " "
}

func (m *LabModel) langButtonPlain(w int) string {
	if w >= wideThreshold {
		if m.isEN() {
			return langBtnWideENPlain
		}
		return langBtnWideJAPlain
	}
	if m.isEN() {
		return langBtnNarrowENPlain
	}
	return langBtnNarrowJAPlain
}

func (m *LabModel) makePlainSeg(text, color string, action barAction) barSegment {
	return barSegment{
		plain:  text,
		styled: m.styleLine(color, text),
		action: action,
	}
}

func (m *LabModel) makeChoiceSeg(label string, active bool, action barAction) barSegment {
	text := bracketedChoice(label, active)
	color := colorMuted
	if active {
		color = colorAccent
	}
	return m.makePlainSeg(text, color, action)
}

func layoutBarSegments(segs []barSegment, maxW int) (rendered string, hits []barHit) {
	if maxW <= 0 {
		return "", nil
	}
	var sb strings.Builder
	x := 0
	for _, seg := range segs {
		sw := lipgloss.Width(seg.plain)
		if sw == 0 {
			continue
		}
		if x+sw > maxW {
			break
		}
		sb.WriteString(seg.styled)
		if seg.action.kind != barActNone {
			hits = append(hits, barHit{x0: x, x1: x + sw, action: seg.action})
		}
		x += sw
	}
	return sb.String(), hits
}

func segmentsWidth(segs []barSegment) int {
	total := 0
	for _, seg := range segs {
		total += lipgloss.Width(seg.plain)
	}
	return total
}

func (m *LabModel) headerLangSegments(w int) []barSegment {
	jaLabel := "JA"
	if w >= wideThreshold {
		jaLabel = "日本語"
	}
	jaActive := !m.isEN()
	return []barSegment{
		m.makeChoiceSeg(jaLabel, jaActive, barAction{kind: barActLangJA}),
		m.makeChoiceSeg("EN", !jaActive, barAction{kind: barActLangEN}),
	}
}

func (m *LabModel) headerModeSegments() []barSegment {
	cmpLabel := m.tr("比較", "Compare")
	freeLabel := m.tr("自由揺れ", "Free")
	return []barSegment{
		m.makePlainSeg("yure ", colorBright, barAction{}),
		m.makeChoiceSeg(cmpLabel, m.mode == modeCompare, barAction{kind: barActModeCompare}),
		m.makeChoiceSeg(freeLabel, m.mode == modeFreeSway, barAction{kind: barActModeFreeSway}),
	}
}

func (m *LabModel) headerInfoText(compact bool) string {
	playSym := "▶"
	if !m.playing {
		playSym = "❚❚"
	}
	if m.mode == modeFreeSway {
		f1 := 0.0
		if m.freeSway != nil {
			f1 = m.freeSway.f1Hz
		}
		if compact {
			return fmt.Sprintf(" %s %.2fHz", playSym, f1)
		}
		return fmt.Sprintf("  %s 60Hz  f₁=%.2f Hz", playSym, f1)
	}
	curT, durT := 0.0, 0.0
	if m.active != nil && len(m.active.Frames) > 0 {
		durT = float64(len(m.active.Frames)) * m.active.DT
		if m.cursor >= 0 && m.cursor < len(m.active.Frames) {
			curT = m.active.Frames[m.cursor].TimeSec
		}
	}
	if compact {
		return fmt.Sprintf(" %s x%.2f %.2f/%.2fs", playSym, labSpeeds[m.speedIdx], curT, durT)
	}
	return fmt.Sprintf("  %s x%.2f  %.2f/%.2f s", playSym, labSpeeds[m.speedIdx], curT, durT)
}

func (m *LabModel) buildHeaderBar(w int) (rendered string, hits []barHit) {
	compact := w < wideThreshold
	leftSegs := m.headerModeSegments()
	langSegs := m.headerLangSegments(w)

	var evText, evColor string
	if m.mode == modeFreeSway {
		evText, evColor = m.freeSwayEvidenceStatusText(compact)
	} else {
		evText, evColor = m.evidenceStatusText(compact)
	}

	var rightSegs []barSegment
	showModified := m.parts != physics.DefaultParts()
	if m.mode == modeCompare {
		_, activeParts := m.compareRefTraceAndParts()
		showModified = activeParts != physics.DefaultParts()
	}
	if showModified {
		badge := m.tr("部品を変更中", "Modified")
		if compact {
			badge = m.tr("改造中", "Mod")
		}
		rightSegs = append(rightSegs, m.makePlainSeg("["+badge+"] ", colorInfo, barAction{}))
	}
	rightSegs = append(rightSegs, m.makePlainSeg(evText+" ", evColor, barAction{}))
	rightSegs = append(rightSegs, langSegs...)

	rightW := segmentsWidth(rightSegs)
	if rightW >= w {
		return layoutBarSegments(langSegs, w)
	}

	leftW := segmentsWidth(leftSegs)
	if leftW+rightW >= w {
		maxLeft := max(0, w-rightW)
		var fitLeft []barSegment
		used := 0
		for _, seg := range leftSegs {
			sw := lipgloss.Width(seg.plain)
			if used+sw > maxLeft {
				break
			}
			fitLeft = append(fitLeft, seg)
			used += sw
		}
		gap := max(0, w-used-rightW)
		fitLeft = append(fitLeft, m.makePlainSeg(strings.Repeat(" ", gap), "", barAction{}))
		fitLeft = append(fitLeft, rightSegs...)
		return layoutBarSegments(fitLeft, w)
	}

	segs := make([]barSegment, 0, len(leftSegs)+len(rightSegs)+2)
	segs = append(segs, leftSegs...)
	availInfo := w - leftW - rightW - 1
	if availInfo >= 4 {
		info := truncateLine(m.headerInfoText(compact), availInfo)
		segs = append(segs, m.makePlainSeg(info, colorText, barAction{}))
	}
	gap := max(1, w-segmentsWidth(segs)-rightW)
	segs = append(segs, m.makePlainSeg(strings.Repeat(" ", gap), "", barAction{}))
	segs = append(segs, rightSegs...)
	return layoutBarSegments(segs, w)
}

func (m *LabModel) renderHeaderLine(w int) string {
	line, _ := m.buildHeaderBar(w)
	return line
}

func (m *LabModel) canStepVolume(delta int) bool {
	if delta < 0 {
		return m.volumeML > physics.MinVolumeML+1e-6
	}
	if delta > 0 {
		return m.volumeML < physics.MaxVolumeML-1e-6
	}
	return false
}

func (m *LabModel) stepDiscreteVolumeClamped(delta int) bool {
	if !m.canStepVolume(delta) {
		return false
	}
	if lo, hi, interp := physics.InterpolationBounds(m.volumeML); interp {
		if delta > 0 {
			m.setVolume(hi)
		} else {
			m.setVolume(lo)
		}
		return true
	}
	nextIdx := m.volIdx + delta
	if nextIdx < 0 || nextIdx >= len(physics.VolumesML) {
		return false
	}
	m.volIdx = nextIdx
	m.volumeML = physics.VolumesML[m.volIdx]
	return true
}

func (m *LabModel) controlBarGroupSegments(compact bool) (vol, garment, view, tail []barSegment) {
	prevColor := colorText
	if !m.canStepVolume(-1) {
		prevColor = colorBorder
	}
	nextColor := colorText
	if !m.canStepVolume(1) {
		nextColor = colorBorder
	}
	volStr := fmt.Sprintf("%6s mL", physics.FormatVolume(m.volumeML))
	vol = []barSegment{
		m.makePlainSeg(" ◀ ", prevColor, barAction{kind: barActVolPrev}),
		m.makePlainSeg(volStr, colorBright, barAction{}),
		m.makePlainSeg(" ▶ ", nextColor, barAction{kind: barActVolNext}),
	}

	curCond := physics.Conditions[m.condIdx]
	highlightCond := m.mode != modeCompare || m.ActiveLens() != render.LensGarment
	garment = make([]barSegment, 0, len(controlBarConditions))
	for _, cond := range controlBarConditions {
		garment = append(garment, m.makeChoiceSeg(m.barCondLabel(cond), highlightCond && cond == curCond, barAction{kind: barActCond, cond: cond}))
	}

	viewText := m.barViewLabel() + " ›"
	view = []barSegment{m.makePlainSeg(viewText, colorText, barAction{kind: barActViewNext})}

	if m.mode == modeFreeSway {
		spdText := fmt.Sprintf("x%.2f ›", freeSpeeds[m.freeSpeedIdx])
		tail = []barSegment{m.makePlainSeg(spdText, colorText, barAction{kind: barActSpeedNext})}
	} else {
		motText := m.barMotionLabel(labMotions[m.motionIdx], compact) + " ›"
		tail = []barSegment{m.makePlainSeg(motText, colorText, barAction{kind: barActMotionNext})}
	}
	return vol, garment, view, tail
}

func (m *LabModel) buildWideControlBar(w int) (string, []barHit) {
	volSegs, garmentSegs, viewSegs, tailSegs := m.controlBarGroupSegments(false)
	tailHead := m.tr("動き ", "Motion ")
	if m.mode == modeFreeSway {
		tailHead = m.tr("速さ ", "Speed ")
	}
	settingsSeg := m.makePlainSeg(m.tr("設定 › ", "Settings › "), colorMuted, barAction{kind: barActOpenSettings})

	gapStr := "   "
	switch {
	case m.isEN() && w < 116:
		gapStr = " "
	case m.isEN(), w < 116:
		gapStr = "  "
	}
	gap := m.makePlainSeg(gapStr, "", barAction{})

	segs := make([]barSegment, 0, 24)
	segs = append(segs, m.makePlainSeg(m.tr(" 体積", " Vol"), colorMuted, barAction{}))
	segs = append(segs, volSegs...)
	segs = append(segs, gap, m.makePlainSeg(m.tr("着衣 ", "Garment "), colorMuted, barAction{}))
	segs = append(segs, garmentSegs...)
	segs = append(segs, gap, m.makePlainSeg(m.tr("図 ", "View "), colorMuted, barAction{}))
	segs = append(segs, viewSegs...)
	segs = append(segs, gap, m.makePlainSeg(tailHead, colorMuted, barAction{}))
	segs = append(segs, tailSegs...)

	leftW := segmentsWidth(segs)
	rightW := lipgloss.Width(settingsSeg.plain)
	if leftW+1+rightW <= w {
		segs = append(segs, m.makePlainSeg(strings.Repeat(" ", w-leftW-rightW), "", barAction{}), settingsSeg)
		return layoutBarSegments(segs, w)
	}
	// Tighten inter-group gaps to 1 space as a safety fallback at minimum wide widths.
	compactGap := m.makePlainSeg(" ", "", barAction{})
	segs = []barSegment{m.makePlainSeg(m.tr(" 体積", " Vol"), colorMuted, barAction{})}
	segs = append(segs, volSegs...)
	segs = append(segs, compactGap, m.makePlainSeg(m.tr("着衣 ", "Garment "), colorMuted, barAction{}))
	segs = append(segs, garmentSegs...)
	segs = append(segs, compactGap, m.makePlainSeg(m.tr("図 ", "View "), colorMuted, barAction{}))
	segs = append(segs, viewSegs...)
	segs = append(segs, compactGap, m.makePlainSeg(tailHead, colorMuted, barAction{}))
	segs = append(segs, tailSegs...)
	leftW = segmentsWidth(segs)
	if leftW+rightW <= w {
		segs = append(segs, m.makePlainSeg(strings.Repeat(" ", max(0, w-leftW-rightW)), "", barAction{}), settingsSeg)
	}
	return layoutBarSegments(segs, w)
}

func (m *LabModel) buildNarrowControlBar(w int) (string, []barHit) {
	volSegs, garmentSegs, viewSegs, tailSegs := m.controlBarGroupSegments(true)
	sp := m.makePlainSeg(" ", "", barAction{})
	segs := make([]barSegment, 0, 16)
	segs = append(segs, volSegs...)
	segs = append(segs, garmentSegs...)
	segs = append(segs, sp)
	segs = append(segs, viewSegs...)
	segs = append(segs, sp)
	segs = append(segs, tailSegs...)
	settingsSeg := m.makePlainSeg(m.tr("設定›", "Set›"), colorMuted, barAction{kind: barActOpenSettings})
	usedW := segmentsWidth(segs)
	setW := lipgloss.Width(settingsSeg.plain)
	if usedW+1+setW <= w {
		segs = append(segs, m.makePlainSeg(strings.Repeat(" ", w-usedW-setW), "", barAction{}), settingsSeg)
	}
	line, hits := layoutBarSegments(segs, w)
	return padStyledRight(line, w), hits
}

func (m *LabModel) buildControlBar(w int) (string, []barHit) {
	if w >= wideThreshold {
		line, hits := m.buildWideControlBar(w)
		return padStyledRight(line, w), hits
	}
	return m.buildNarrowControlBar(w)
}

func (m *LabModel) renderControlBar(w int) string {
	line, _ := m.buildControlBar(w)
	return line
}

func (m *LabModel) setLang(target config.Lang) {
	if target != config.LangEN {
		target = config.LangJA
	}
	if m.lang == target {
		return
	}
	if m.configPath != "" {
		cfg, err := config.Load(m.configPath)
		if err != nil {
			m.setStatusError(m.tr("設定の読込に失敗したため保存を中止しました: ", "Config load failed; save aborted: ") + err.Error())
			return
		}
		cfg.Lang = string(target)
		if err := config.Save(m.configPath, cfg); err != nil {
			m.setStatusError(m.tr("設定の保存に失敗しました: ", "Failed to save config: ") + err.Error())
			return
		}
		m.lang = target
		m.setStatus(m.tr("言語を日本語に保存しました。", "Saved language: English"))
		return
	}
	m.lang = target
	m.setStatus(m.tr("言語を日本語に切り替えました。", "Switched language: English"))
}

func (m *LabModel) notifyLeftGarmentLens(cond string) {
	m.setStatus(m.tr(
		"着衣比較からモデル比較に戻して「"+m.condLabel(cond)+"」を適用しました。",
		"Switched from Garment Compare to Model Compare: "+m.condLabel(cond)+".",
	))
}

func (m *LabModel) selectBarCondition(cond string) {
	idx := slices.Index(physics.Conditions, cond)
	if idx < 0 {
		return
	}
	m.condIdx = idx
	if m.mode == modeCompare && m.ActiveLens() == render.LensGarment {
		m.lensIdx = 0
		m.applyRecompute()
		m.notifyLeftGarmentLens(cond)
		return
	}
	m.applyRecompute()
	m.setStatus(m.tr("着衣: ", "Garment: ") + m.condLabel(cond))
}

func (m *LabModel) cycleBarView() {
	if m.mode == modeFreeSway {
		m.toggleFreeSwayView()
		return
	}
	m.viewIdx = (m.viewIdx + 1) % len(labViews)
	m.setStatus(m.tr("図: ", "View: ") + m.viewLabel(labViews[m.viewIdx]))
}

func (m *LabModel) dispatchBarAction(act barAction) tea.Cmd {
	switch act.kind {
	case barActNone:
		return nil
	case barActModeCompare:
		m.enterCompare()
	case barActModeFreeSway:
		m.enterFreeSway()
	case barActLangJA:
		m.setLang(config.LangJA)
	case barActLangEN:
		m.setLang(config.LangEN)
	case barActVolPrev:
		if m.stepDiscreteVolumeClamped(-1) {
			m.applyRecompute()
			m.setStatus(m.tr("体積: ", "Volume: ") + physics.FormatVolume(m.volumeML) + " mL")
		}
	case barActVolNext:
		if m.stepDiscreteVolumeClamped(1) {
			m.applyRecompute()
			m.setStatus(m.tr("体積: ", "Volume: ") + physics.FormatVolume(m.volumeML) + " mL")
		}
	case barActCond:
		m.selectBarCondition(act.cond)
	case barActViewNext:
		m.cycleBarView()
	case barActMotionNext:
		m.motionIdx = (m.motionIdx + 1) % len(labMotions)
		m.cursor = 0
		m.simTime = 0
		m.applyRecompute()
		m.setStatus(m.tr("動き: ", "Motion: ") + m.motionLabel(labMotions[m.motionIdx]))
	case barActSpeedNext:
		m.freeSpeedIdx = (m.freeSpeedIdx + 1) % len(freeSpeeds)
		m.setStatus(fmt.Sprintf(m.tr("速さ: x%.2f", "Speed: x%.2f"), freeSpeeds[m.freeSpeedIdx]))
	case barActOpenSettings:
		return m.openSettings(settingLens)
	}
	return nil
}

func findBarHit(hits []barHit, x int) (barAction, bool) {
	for _, h := range hits {
		if x >= h.x0 && x < h.x1 {
			return h.action, true
		}
	}
	return barAction{}, false
}

func (m *LabModel) handleHeaderClick(x, w int) tea.Cmd {
	_, hits := m.buildHeaderBar(w)
	act, ok := findBarHit(hits, x)
	if !ok {
		return nil
	}
	if m.focus == focusSettings || m.focus == focusHelp {
		switch act.kind {
		case barActLangJA, barActLangEN:
			return m.dispatchBarAction(act)
		case barActModeCompare, barActModeFreeSway:
			focusCmd := m.closeModal()
			return batchNonNil(focusCmd, m.dispatchBarAction(act))
		case barActNone, barActVolPrev, barActVolNext, barActCond, barActViewNext, barActMotionNext, barActSpeedNext, barActOpenSettings:
			return nil
		}
	}
	return m.dispatchBarAction(act)
}

func (m *LabModel) handleControlBarClick(x, w int) tea.Cmd {
	if m.focus == focusSettings || m.focus == focusHelp {
		return nil
	}
	_, hits := m.buildControlBar(w)
	act, ok := findBarHit(hits, x)
	if !ok {
		return nil
	}
	return m.dispatchBarAction(act)
}
