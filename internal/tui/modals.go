package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

type settingItem int

const (
	settingLens settingItem = iota
	settingView
	settingVolume
	settingCondition
	settingMotion
	settingSpeed
	settingLang
	settingLocalLLM
	settingStrap
	settingQuad
	settingVelocity
	settingForce
	settingHistory
	settingCount
)

type settingsRowHit struct {
	y      int
	item   settingItem
	rowX0  int
	rowX1  int
	prevX0 int
	prevX1 int
	nextX0 int
	nextX1 int
}

const modalCloseLabel = "[×]"

type modalBounds struct {
	boxX0, boxX1     int
	boxY0, boxY1     int
	closeX0, closeX1 int
	closeY           int
}

func (b modalBounds) isOutside(x, y int) bool {
	return b.boxX1 > b.boxX0 && (x < b.boxX0 || x >= b.boxX1 || y < b.boxY0 || y >= b.boxY1)
}

func (b modalBounds) isCloseHit(x, y int) bool {
	return b.closeX1 > b.closeX0 && y == b.closeY && x >= b.closeX0 && x < b.closeX1
}

func formatModalTitleWithClose(title string, innerW int) (text string, closeOffset, closeW int) {
	closeW = lipgloss.Width(modalCloseLabel)
	if innerW <= closeW+1 {
		return truncateLine(title, innerW), -1, 0
	}
	availTitle := innerW - closeW
	centered := padRightPlain(centerPlain(title, availTitle), availTitle)
	return centered + modalCloseLabel, availTitle, closeW
}

func settingsItemRowIndex(item settingItem) int {
	if item >= settingStrap {
		return int(item) + 1
	}
	return int(item)
}

func settingsVisibleRows(h int) int {
	availH := max(0, h-4)
	switch {
	case availH >= 7:
		return availH - 6
	case availH >= 3:
		return availH - 3
	default:
		return availH
	}
}

func (m *LabModel) saveModalReturnFocus() {
	if m.focus != focusSettings && m.focus != focusHelp {
		m.prevFocus = m.focus
	}
}

func (m *LabModel) closeModal() tea.Cmd {
	target := m.prevFocus
	if target != focusInput && target != focusCanvas {
		target = focusCanvas
	}
	return m.setFocus(target)
}

func (m *LabModel) ensureSettingsCursorVisible() {
	_, h := m.termSize()
	vis := settingsVisibleRows(h)
	total := int(settingCount) + 1
	if vis <= 0 {
		m.settingsScroll = 0
		return
	}
	row := settingsItemRowIndex(m.settingsCursor)
	if row < m.settingsScroll {
		m.settingsScroll = row
	} else if row >= m.settingsScroll+vis {
		m.settingsScroll = row - vis + 1
	}
	maxOff := max(0, total-vis)
	m.settingsScroll = min(maxOff, max(0, m.settingsScroll))
}

func (m *LabModel) scrollSettings(delta int) {
	_, h := m.termSize()
	vis := settingsVisibleRows(h)
	total := int(settingCount) + 1
	maxOff := max(0, total-vis)
	m.settingsManualScroll = true
	m.settingsScroll = min(maxOff, max(0, m.settingsScroll+delta))
}

func (m *LabModel) openSettings(start settingItem) tea.Cmd {
	m.releaseDrag(false)
	m.saveModalReturnFocus()
	m.settingsManualScroll = false
	m.settingsCursor = start
	m.ensureSettingsCursorVisible()
	return m.setFocus(focusSettings)
}

func (m *LabModel) openHelp() tea.Cmd {
	m.releaseDrag(false)
	m.saveModalReturnFocus()
	m.helpScroll = 0
	return m.setFocus(focusHelp)
}

func (m *LabModel) handleVolumeNudgeKey(key string) bool {
	if m.settingsCursor != settingVolume {
		return false
	}
	switch key {
	case "+", "=", "]":
		m.nudgeVolume(10.0)
		return true
	case "-", "[":
		m.nudgeVolume(-10.0)
		return true
	default:
		return false
	}
}

func (m *LabModel) handleSettingsKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch key {
	case keyCtrlC:
		return tea.Quit
	case keyEsc, "s":
		return m.closeModal()
	case "up", "k":
		m.settingsCursor = (m.settingsCursor - 1 + settingCount) % settingCount
		m.settingsManualScroll = false
		m.ensureSettingsCursorVisible()
	case keyDown, "j":
		m.settingsCursor = (m.settingsCursor + 1) % settingCount
		m.settingsManualScroll = false
		m.ensureSettingsCursorVisible()
	case keyLeft, "h":
		return m.adjustSetting(-1)
	case keyRight, "l", keyEnter, "space", " ", "　":
		return m.adjustSetting(1)
	case "0":
		m.switchToAblationForParts()
		m.parts = physics.DefaultParts()
		m.applyRecompute()
		m.setStatus(m.tr("モデルの部品を標準にリセットしました。", "Reset model parts to defaults."))
	default:
		m.handleVolumeNudgeKey(key)
	}
	return nil
}

func wrapIdx(idx, delta, n int) int {
	return (idx + delta + n) % n
}

func (m *LabModel) toggleLang() {
	nextLang := config.LangEN
	if m.lang == config.LangEN {
		nextLang = config.LangJA
	}
	m.setLang(nextLang)
}

func (m *LabModel) adjustPartSetting(item settingItem, delta int) bool {
	switch item {
	case settingStrap:
		m.switchToAblationForParts()
		m.parts.Strap = physics.StrapMode(wrapIdx(int(m.parts.Strap), delta, 3))
	case settingQuad:
		m.switchToAblationForParts()
		m.parts.Quad = !m.parts.Quad
	case settingVelocity:
		if m.volumeML == physics.ReferenceVolumeML {
			m.setStatus(m.tr("743.54 mL では速度項は対象外（n/a）です。", "Velocity term is n/a at 743.54 mL."))
			return false
		}
		m.switchToAblationForParts()
		m.parts.Velocity = !m.parts.Velocity
	case settingForce:
		if m.volumeML == physics.ReferenceVolumeML {
			m.setStatus(m.tr("743.54 mL では力の項は対象外（n/a）です。", "Force term is n/a at 743.54 mL."))
			return false
		}
		m.switchToAblationForParts()
		m.parts.Force = !m.parts.Force
	case settingHistory:
		m.switchToAblationForParts()
		m.parts.History = !m.parts.History
	case settingLens, settingView, settingVolume, settingCondition, settingMotion, settingSpeed, settingLang, settingLocalLLM, settingCount:
		return false
	}
	return true
}

func (m *LabModel) adjustSettingNoRecompute(delta int) (handled bool) {
	switch m.settingsCursor {
	case settingView:
		if m.mode == modeFreeSway {
			m.toggleFreeSwayView()
			return true
		}
		m.viewIdx = wrapIdx(m.viewIdx, delta, len(labViews))
		return true
	case settingSpeed:
		m.adjustSpeedByKey(delta)
		return true
	case settingLang:
		m.toggleLang()
		return true
	case settingLocalLLM, settingCount:
		return true
	case settingLens, settingVolume, settingCondition, settingMotion, settingStrap, settingQuad, settingVelocity, settingForce, settingHistory:
		return false
	}
	return false
}

func (m *LabModel) adjustSetting(delta int) tea.Cmd {
	if m.settingsCursor == settingLocalLLM {
		return m.triggerInstallFromSettings()
	}
	if m.adjustSettingNoRecompute(delta) {
		return nil
	}
	switch m.settingsCursor {
	case settingLens:
		if m.mode == modeFreeSway {
			m.enterCompare()
		}
		m.lensIdx = wrapIdx(m.lensIdx, delta, len(labLenses))
	case settingVolume:
		m.stepDiscreteVolume(delta)
	case settingCondition:
		m.condIdx = wrapIdx(m.condIdx, delta, len(physics.Conditions))
		if m.mode == modeCompare && m.ActiveLens() == render.LensGarment {
			m.lensIdx = 0
			m.applyRecompute()
			m.notifyLeftGarmentLens(physics.Conditions[m.condIdx])
			return nil
		}
	case settingMotion:
		if m.mode == modeFreeSway {
			m.enterCompare()
		}
		m.motionIdx = wrapIdx(m.motionIdx, delta, len(labMotions))
		m.cursor = 0
		m.simTime = 0
	case settingStrap, settingQuad, settingVelocity, settingForce, settingHistory:
		if !m.adjustPartSetting(m.settingsCursor, delta) {
			return nil
		}
	case settingView, settingSpeed, settingLang, settingLocalLLM, settingCount:
		return nil
	}
	m.applyRecompute()
	return nil
}

func boolLabelJP(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func femBadgeSuffix(hasFEM bool) string {
	if hasFEM {
		return " ★FEM"
	}
	return ""
}

func (m *LabModel) settingViewValue() string {
	if m.mode == modeFreeSway {
		if m.freeSway != nil && m.freeSway.view == render.ViewMesh {
			return m.tr("正面格子 (X-Y)", "Front Mesh (X-Y)")
		}
		return m.tr("側面断面 (Z-Y)", "Side Profile (Z-Y)")
	}
	return m.viewLabel(labViews[m.viewIdx])
}

func (m *LabModel) settingMotionValue(hasFEM bool) string {
	base := m.motionLabel(labMotions[m.motionIdx])
	if m.mode == modeFreeSway {
		return base
	}
	return base + femBadgeSuffix(hasFEM)
}

func (m *LabModel) settingSpeedValue() string {
	if m.mode == modeFreeSway {
		return fmt.Sprintf("%.2fx", freeSpeeds[m.freeSpeedIdx])
	}
	return fmt.Sprintf("%.2fx", labSpeeds[m.speedIdx])
}

func (m *LabModel) settingBoolValue(b bool) string {
	if m.volumeML == physics.ReferenceVolumeML {
		return "n/a (743.54 mL)"
	}
	return boolLabelJP(b)
}

func (m *LabModel) settingPartLabelValue(item settingItem) (label, value string) {
	switch item {
	case settingStrap:
		return m.tr("ストラップ", "Strap"), m.strapLabel(m.parts.Strap)
	case settingQuad:
		return m.tr("2次項", "Quadratic"), boolLabelJP(m.parts.Quad)
	case settingVelocity:
		return m.tr("速度項", "Velocity"), m.settingBoolValue(m.parts.Velocity)
	case settingForce:
		return m.tr("力の項", "Force"), m.settingBoolValue(m.parts.Force)
	case settingHistory:
		return m.tr("履歴項", "History"), boolLabelJP(m.parts.History)
	case settingLens, settingView, settingVolume, settingCondition, settingMotion, settingSpeed, settingLang, settingLocalLLM, settingCount:
		return "", ""
	}
	return "", ""
}

func (m *LabModel) settingLabelValue(item settingItem) (label, value string) {
	hasFEM := false
	if m.mode == modeCompare {
		_, hasFEM = physics.LookupValidationMeta(m.volumeML, physics.Conditions[m.condIdx], labMotions[m.motionIdx])
	}
	switch item {
	case settingLens:
		return m.tr("比べかた", "Lens"), m.lensLabel(labLenses[m.lensIdx])
	case settingView:
		return m.tr("図の種類", "View"), m.settingViewValue()
	case settingVolume:
		return m.tr("体積", "Volume"), physics.FormatVolume(m.volumeML) + " mL" + m.volumeBadgeSuffix(hasFEM)
	case settingCondition:
		return m.tr("衣服", "Condition"), m.condLabel(physics.Conditions[m.condIdx])
	case settingMotion:
		return m.tr("動き", "Motion"), m.settingMotionValue(hasFEM)
	case settingSpeed:
		return m.tr("再生速度", "Speed"), m.settingSpeedValue()
	case settingLang:
		return "言語 / Language", m.langDisplayValue()
	case settingLocalLLM:
		return m.tr("ローカルLLM", "Local LLM"), m.settingsLocalLLMValue()
	case settingStrap, settingQuad, settingVelocity, settingForce, settingHistory:
		return m.settingPartLabelValue(item)
	case settingCount:
		return "", ""
	}
	return "", ""
}

const settingsValueSlotW = 28

func (m *LabModel) renderSettingsRow(item settingItem, padLeftW, innerW int) (rendered string, hit settingsRowHit) {
	label, val := m.settingLabelValue(item)
	selected := m.settingsCursor == item
	marker := "  "
	if selected {
		marker = "▸ "
	}
	labelPad := padRightPlain(label, 16)
	const prefixW = 2 + 16 + 4 // marker(2) + labelPad(16) + "  ‹ "(4)
	valSlotW := min(settingsValueSlotW, max(1, innerW-prefixW-2))
	valStr := padRightPlain(truncateLine(val, valSlotW), valSlotW)
	row := fmt.Sprintf("%s%s  ‹ %s ›", marker, labelPad, valStr)
	if item == settingLocalLLM && !m.canTriggerLocalLLMInstall() {
		row = fmt.Sprintf("%s%s    %s  ", marker, labelPad, valStr)
	}
	color := ""
	if selected {
		color = colorAccent
	}
	contentX0 := padLeftW + 2 // border "│ " is 2 columns
	hit = settingsRowHit{
		item:   item,
		rowX0:  contentX0,
		rowX1:  contentX0 + innerW,
		prevX0: contentX0 + 19,
		prevX1: contentX0 + 22,
		nextX0: contentX0 + prefixW + valSlotW,
		nextX1: contentX0 + prefixW + valSlotW + 3,
	}
	return strings.Repeat(" ", padLeftW) + m.boxLine(row, innerW, color), hit
}

func sliceModalInnerRows(rows []string, focusIdx, maxRows int) []string {
	if maxRows <= 0 {
		return nil
	}
	if len(rows) <= maxRows {
		return rows
	}
	start := focusIdx - maxRows/2
	start = max(0, min(start, len(rows)-maxRows))
	return rows[start : start+maxRows]
}

func (m *LabModel) wrapOverlayFrame(w, h int, boxLines []string) string {
	if h <= 2 {
		lines := []string{m.renderBottomDivider(w), m.renderFooterLine(w)}
		if h < len(lines) {
			return strings.Join(lines[len(lines)-max(0, h):], "\n")
		}
		return strings.Join(lines, "\n")
	}
	if h == 3 {
		return strings.Join([]string{m.renderHeaderLine(w), m.renderBottomDivider(w), m.renderFooterLine(w)}, "\n")
	}
	availH := h - 4
	if len(boxLines) > availH {
		boxLines = boxLines[:availH]
	}
	topPad := max(0, (availH-len(boxLines))/2)
	lines := make([]string, 0, h)
	lines = append(lines, m.renderHeaderLine(w))
	lines = append(lines, m.styleLine(colorBorder, strings.Repeat("─", w)))
	for range topPad {
		lines = append(lines, "")
	}
	lines = append(lines, boxLines...)
	for len(lines) < h-2 {
		lines = append(lines, "")
	}
	lines = append(lines, m.renderBottomDivider(w))
	lines = append(lines, m.renderFooterLine(w))
	return strings.Join(lines, "\n")
}

func (m *LabModel) settingsInnerRows(padLeftW, innerW int) (rows []string, rawHits []settingsRowHit, focusIdx int) {
	padLeft := strings.Repeat(" ", padLeftW)
	rows = make([]string, 0, settingCount+1)
	rawHits = make([]settingsRowHit, 0, settingCount+1)
	for item := settingLens; item <= settingLocalLLM; item++ {
		if item == m.settingsCursor {
			focusIdx = len(rows)
		}
		r, h := m.renderSettingsRow(item, padLeftW, innerW)
		rows = append(rows, r)
		rawHits = append(rawHits, h)
	}
	rows = append(rows, padLeft+m.boxLine(m.tr("── モデルの部品 (a で直接開く / 0 で標準リセット) ──", "── Model parts (a opens here / 0 resets) ──"), innerW, colorMuted))
	rawHits = append(rawHits, settingsRowHit{item: settingCount})
	for item := settingStrap; item <= settingHistory; item++ {
		if item == m.settingsCursor {
			focusIdx = len(rows)
		}
		r, h := m.renderSettingsRow(item, padLeftW, innerW)
		rows = append(rows, r)
		rawHits = append(rawHits, h)
	}
	return rows, rawHits, focusIdx
}

func (m *LabModel) settingsModalLayout(w, h int) (box []string, hits []settingsRowHit, bounds modalBounds) {
	boxW := min(68, max(32, w-4))
	innerW := boxW - 4
	padLeftW := max(0, (w-boxW)/2)
	padLeft := strings.Repeat(" ", padLeftW)

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	innerRows, rawHits, focusIdx := m.settingsInnerRows(padLeftW, innerW)
	availH := max(0, h-4)
	titleText, closeOff, closeW := formatModalTitleWithClose(m.tr("設定 (s / a)", "Settings (s / a)"), innerW)
	titleRow := padLeft + m.boxLine(titleText, innerW, colorAccent)
	hint := m.tr("↑↓ 移動 • ←→ 変更 • +/- ±10mL • 0 戻す • Esc 閉じる", "↑↓ Move • ←→ Change • +/- ±10mL • 0 Reset • Esc Close")
	hintRow := padLeft + m.boxLine(centerPlain(hint, innerW), innerW, colorMuted)

	maxInner := settingsVisibleRows(h)
	maxOff := max(0, len(innerRows)-maxInner)
	startIdx := min(maxOff, max(0, m.settingsScroll))
	if !m.settingsManualScroll && maxInner > 0 {
		if focusIdx < startIdx {
			startIdx = focusIdx
		} else if focusIdx >= startIdx+maxInner {
			startIdx = focusIdx - maxInner + 1
		}
		startIdx = min(maxOff, max(0, startIdx))
	}
	m.settingsScroll = startIdx
	endIdx := min(len(innerRows), startIdx+max(0, maxInner))
	visible := innerRows[startIdx:endIdx]

	var boxOffset int
	switch {
	case availH >= 7:
		boxOffset = 3
		box = make([]string, 0, len(visible)+6)
		box = append(box, top, titleRow, sep)
		box = append(box, visible...)
		box = append(box, sep, hintRow, bot)
	case availH >= 3:
		boxOffset = 2
		box = make([]string, 0, len(visible)+3)
		box = append(box, top, titleRow)
		box = append(box, visible...)
		box = append(box, bot)
	default:
		box = visible
	}
	if h <= 3 || len(box) > availH {
		return box, nil, modalBounds{}
	}
	topPad := max(0, (availH-len(box))/2)
	bounds = modalBounds{
		boxX0: padLeftW,
		boxX1: padLeftW + boxW,
		boxY0: 2 + topPad,
		boxY1: 2 + topPad + len(box),
	}
	if availH >= 3 && closeOff >= 0 {
		bounds.closeX0 = padLeftW + 2 + closeOff
		bounds.closeX1 = bounds.closeX0 + closeW
		bounds.closeY = bounds.boxY0 + 1
	}
	hits = make([]settingsRowHit, 0, len(visible))
	for i := range visible {
		rh := rawHits[startIdx+i]
		if rh.item >= settingCount {
			continue
		}
		rh.y = 2 + topPad + boxOffset + i
		hits = append(hits, rh)
	}
	return box, hits, bounds
}

func (m *LabModel) handleSettingsClick(msg tea.MouseClickMsg) tea.Cmd {
	w, h := m.termSize()
	_, hits, bounds := m.settingsModalLayout(w, h)
	if bounds.isCloseHit(msg.X, msg.Y) || bounds.isOutside(msg.X, msg.Y) {
		return m.closeModal()
	}
	for _, rh := range hits {
		if msg.Y != rh.y {
			continue
		}
		if rh.item == settingLocalLLM && msg.X >= rh.rowX0 && msg.X < rh.rowX1 {
			m.settingsCursor = rh.item
			return m.triggerInstallFromSettings()
		}
		if msg.X >= rh.prevX0 && msg.X < rh.prevX1 {
			m.settingsCursor = rh.item
			return m.adjustSetting(-1)
		}
		if msg.X >= rh.nextX0 && msg.X < rh.nextX1 {
			m.settingsCursor = rh.item
			return m.adjustSetting(1)
		}
		if msg.X >= rh.rowX0 && msg.X < rh.rowX1 {
			m.settingsCursor = rh.item
			return nil
		}
	}
	return nil
}

func (m *LabModel) renderSettingsOverlay(w, h int) string {
	box, _, _ := m.settingsModalLayout(w, h)
	return m.wrapOverlayFrame(w, h, box)
}

func (m *LabModel) handleHelpKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case key == keyCtrlC:
		return tea.Quit
	case key == "up" || key == "k":
		m.helpScroll = max(0, m.helpScroll-1)
		return nil
	case key == keyDown || key == "j":
		m.helpScroll++
		return nil
	case key == keyEsc || key == "?" || key == "q" || key == keyEnter || isSpaceKey(key):
		return m.closeModal()
	default:
		return nil
	}
}

func (m *LabModel) helpInnerRows(padLeft, sep string, innerW int) []string {
	_, sections, _ := m.helpOverlayLines()
	var rows []string
	for si, sec := range sections {
		if si > 0 {
			rows = append(rows, sep)
		}
		for i, line := range sec {
			color := ""
			switch {
			case i == 0:
				color = colorBright
			case strings.Contains(line, "[f]"):
				color = colorOK
			case strings.HasPrefix(line, "  空欄時:") || strings.HasPrefix(line, "  Empty:"):
				color = colorMuted
			case line == "近道キー（図操作中）" || line == "Shortcuts (on Canvas)":
				color = colorBright
			}
			rows = append(rows, padLeft+m.boxLine(line, innerW, color))
		}
	}
	return rows
}

func (m *LabModel) helpModalLayout(w, h int) (box []string, bounds modalBounds) {
	boxW := min(76, max(36, w-4))
	innerW := boxW - 4
	padLeftW := max(0, (w-boxW)/2)
	padLeft := strings.Repeat(" ", padLeftW)

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	title, _, tip := m.helpOverlayLines()
	titleText, closeOff, closeW := formatModalTitleWithClose(title, innerW)
	titleRow := padLeft + m.boxLine(titleText, innerW, colorAccent)
	tipRow := padLeft + m.boxLine(centerPlain(tip, innerW), innerW, colorMuted)
	innerRows := m.helpInnerRows(padLeft, sep, innerW)
	availH := max(0, h-4)

	switch {
	case availH >= 7:
		maxInner := availH - 6
		maxOff := max(0, len(innerRows)-maxInner)
		m.helpScroll = min(maxOff, max(0, m.helpScroll))
		visible := innerRows[m.helpScroll:min(len(innerRows), m.helpScroll+maxInner)]
		box = make([]string, 0, len(visible)+6)
		box = append(box, top, titleRow, sep)
		box = append(box, visible...)
		box = append(box, sep, tipRow, bot)
	case availH >= 3:
		maxInner := availH - 3
		maxOff := max(0, len(innerRows)-maxInner)
		m.helpScroll = min(maxOff, max(0, m.helpScroll))
		visible := innerRows[m.helpScroll:min(len(innerRows), m.helpScroll+maxInner)]
		box = make([]string, 0, len(visible)+3)
		box = append(box, top, titleRow)
		box = append(box, visible...)
		box = append(box, bot)
	default:
		box = sliceModalInnerRows(innerRows, m.helpScroll, availH)
	}
	if h <= 3 || len(box) > availH {
		return box, modalBounds{}
	}
	topPad := max(0, (availH-len(box))/2)
	bounds = modalBounds{
		boxX0: padLeftW,
		boxX1: padLeftW + boxW,
		boxY0: 2 + topPad,
		boxY1: 2 + topPad + len(box),
	}
	if availH >= 3 && closeOff >= 0 {
		bounds.closeX0 = padLeftW + 2 + closeOff
		bounds.closeX1 = bounds.closeX0 + closeW
		bounds.closeY = bounds.boxY0 + 1
	}
	return box, bounds
}

func (m *LabModel) handleHelpClick(msg tea.MouseClickMsg) tea.Cmd {
	w, h := m.termSize()
	_, bounds := m.helpModalLayout(w, h)
	if bounds.isCloseHit(msg.X, msg.Y) || bounds.isOutside(msg.X, msg.Y) {
		return m.closeModal()
	}
	return nil
}

func (m *LabModel) renderHelpOverlay(w, h int) string {
	box, _ := m.helpModalLayout(w, h)
	return m.wrapOverlayFrame(w, h, box)
}
