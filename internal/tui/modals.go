package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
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
	settingStrap
	settingQuad
	settingVelocity
	settingForce
	settingHistory
	settingCount
)

func (m *LabModel) openSettings(start settingItem) tea.Cmd {
	m.settingsCursor = start
	return m.setFocus(focusSettings)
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
		return m.setFocus(focusCanvas)
	case "up", "k":
		m.settingsCursor = (m.settingsCursor - 1 + settingCount) % settingCount
	case keyDown, "j":
		m.settingsCursor = (m.settingsCursor + 1) % settingCount
	case keyLeft, "h":
		m.adjustSetting(-1)
	case keyRight, "l", keyEnter, "space", " ", "　":
		m.adjustSetting(1)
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
	if m.configPath != "" {
		cfg, err := config.Load(m.configPath)
		if err != nil {
			m.setStatusError(m.tr("設定の読込に失敗したため保存を中止しました: ", "Config load failed; save aborted: ") + err.Error())
			return
		}
		nextLang := config.LangEN
		if m.lang == config.LangEN {
			nextLang = config.LangJA
		}
		cfg.Lang = string(nextLang)
		if err := config.Save(m.configPath, cfg); err != nil {
			m.setStatusError(m.tr("設定の保存に失敗しました: ", "Failed to save config: ") + err.Error())
			return
		}
		m.lang = nextLang
		m.setStatus(m.tr("言語を日本語に保存しました。", "Saved language: English"))
		return
	}
	if m.lang == config.LangEN {
		m.lang = config.LangJA
	} else {
		m.lang = config.LangEN
	}
	m.setStatus(m.tr("言語を日本語に切り替えました。", "Switched language: English"))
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
	case settingLens, settingView, settingVolume, settingCondition, settingMotion, settingSpeed, settingLang, settingCount:
		return false
	}
	return true
}

func (m *LabModel) adjustSetting(delta int) {
	switch m.settingsCursor {
	case settingLens:
		m.lensIdx = wrapIdx(m.lensIdx, delta, len(labLenses))
	case settingView:
		m.viewIdx = wrapIdx(m.viewIdx, delta, len(labViews))
		return
	case settingVolume:
		m.stepDiscreteVolume(delta)
	case settingCondition:
		m.condIdx = wrapIdx(m.condIdx, delta, len(physics.Conditions))
	case settingMotion:
		m.motionIdx = wrapIdx(m.motionIdx, delta, len(labMotions))
		m.cursor = 0
		m.simTime = 0
	case settingSpeed:
		m.speedIdx = min(len(labSpeeds)-1, max(0, m.speedIdx+delta))
		return
	case settingLang:
		m.toggleLang()
		return
	case settingStrap, settingQuad, settingVelocity, settingForce, settingHistory:
		if !m.adjustPartSetting(m.settingsCursor, delta) {
			return
		}
	case settingCount:
		return
	}
	m.applyRecompute()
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

func (m *LabModel) settingLabelValue(item settingItem) (label, value string) {
	velVal, forceVal := "n/a (743.54 mL)", "n/a (743.54 mL)"
	if m.volumeML != physics.ReferenceVolumeML {
		velVal = boolLabelJP(m.parts.Velocity)
		forceVal = boolLabelJP(m.parts.Force)
	}
	_, hasFEM := physics.LookupValidationMeta(m.volumeML, physics.Conditions[m.condIdx], labMotions[m.motionIdx])
	switch item {
	case settingLens:
		return m.tr("比べかた", "Lens"), m.lensLabel(labLenses[m.lensIdx])
	case settingView:
		return m.tr("図の種類", "View"), m.viewLabel(labViews[m.viewIdx])
	case settingVolume:
		return m.tr("体積", "Volume"), physics.FormatVolume(m.volumeML) + " mL" + m.volumeBadgeSuffix(hasFEM)
	case settingCondition:
		return m.tr("衣服", "Condition"), m.condLabel(physics.Conditions[m.condIdx])
	case settingMotion:
		return m.tr("動き", "Motion"), m.motionLabel(labMotions[m.motionIdx]) + femBadgeSuffix(hasFEM)
	case settingSpeed:
		return m.tr("再生速度", "Speed"), fmt.Sprintf("%.2fx", labSpeeds[m.speedIdx])
	case settingLang:
		return "言語 / Language", m.langDisplayValue()
	case settingStrap:
		return m.tr("ストラップ", "Strap"), m.strapLabel(m.parts.Strap)
	case settingQuad:
		return m.tr("2次項", "Quadratic"), boolLabelJP(m.parts.Quad)
	case settingVelocity:
		return m.tr("速度項", "Velocity"), velVal
	case settingForce:
		return m.tr("力の項", "Force"), forceVal
	case settingHistory:
		return m.tr("履歴項", "History"), boolLabelJP(m.parts.History)
	case settingCount:
		return "", ""
	}
	return "", ""
}

func (m *LabModel) renderSettingsRow(item settingItem, innerW int) string {
	label, val := m.settingLabelValue(item)
	selected := m.settingsCursor == item
	marker := "  "
	if selected {
		marker = "▸ "
	}
	labelPad := padRightPlain(label, 16)
	row := fmt.Sprintf("%s%s  ◀ %s ▶", marker, labelPad, val)
	color := ""
	if selected {
		color = colorAccent
	}
	return m.boxLine(row, innerW, color)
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

func (m *LabModel) settingsInnerRows(padLeft string, innerW int) (rows []string, focusIdx int) {
	rows = make([]string, 0, settingCount+1)
	for item := settingLens; item <= settingLang; item++ {
		if item == m.settingsCursor {
			focusIdx = len(rows)
		}
		rows = append(rows, padLeft+m.renderSettingsRow(item, innerW))
	}
	rows = append(rows, padLeft+m.boxLine(m.tr("── モデルの部品 (a で直接開く / 0 で標準リセット) ──", "── Model parts (a opens here / 0 resets) ──"), innerW, colorMuted))
	for item := settingStrap; item <= settingHistory; item++ {
		if item == m.settingsCursor {
			focusIdx = len(rows)
		}
		rows = append(rows, padLeft+m.renderSettingsRow(item, innerW))
	}
	return rows, focusIdx
}

func (m *LabModel) renderSettingsOverlay(w, h int) string {
	boxW := min(68, max(32, w-4))
	innerW := boxW - 4
	padLeft := strings.Repeat(" ", max(0, (w-boxW)/2))

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	innerRows, focusIdx := m.settingsInnerRows(padLeft, innerW)
	availH := max(0, h-4)
	titleRow := padLeft + m.boxLine(centerPlain(m.tr("設定 (s / a)", "Settings (s / a)"), innerW), innerW, colorAccent)
	hint := m.tr("↑↓ 移動 • ←→ 変更 • +/- ±10mL • 0 戻す • Esc 閉じる", "↑↓ Move • ←→ Change • +/- ±10mL • 0 Reset • Esc Close")
	hintRow := padLeft + m.boxLine(centerPlain(hint, innerW), innerW, colorMuted)

	var box []string
	switch {
	case availH >= 7:
		visible := sliceModalInnerRows(innerRows, focusIdx, availH-6)
		box = make([]string, 0, len(visible)+6)
		box = append(box, top, titleRow, sep)
		box = append(box, visible...)
		box = append(box, sep, hintRow, bot)
	case availH >= 3:
		visible := sliceModalInnerRows(innerRows, focusIdx, availH-3)
		box = make([]string, 0, len(visible)+3)
		box = append(box, top, titleRow)
		box = append(box, visible...)
		box = append(box, bot)
	default:
		box = sliceModalInnerRows(innerRows, focusIdx, availH)
	}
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
		return m.setFocus(focusCanvas)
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

func (m *LabModel) renderHelpOverlay(w, h int) string {
	boxW := min(76, max(36, w-4))
	innerW := boxW - 4
	padLeft := strings.Repeat(" ", max(0, (w-boxW)/2))

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	title, _, tip := m.helpOverlayLines()
	titleRow := padLeft + m.boxLine(centerPlain(title, innerW), innerW, colorAccent)
	tipRow := padLeft + m.boxLine(centerPlain(tip, innerW), innerW, colorMuted)
	innerRows := m.helpInnerRows(padLeft, sep, innerW)
	availH := max(0, h-4)

	var box []string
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
	return m.wrapOverlayFrame(w, h, box)
}
