package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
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

func (m *LabModel) handleSettingsKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case key == keyCtrlC:
		return tea.Quit
	case key == keyEsc || key == "s":
		return m.setFocus(focusCanvas)
	case key == "up" || key == "k":
		m.settingsCursor = (m.settingsCursor - 1 + settingCount) % settingCount
	case key == "down" || key == "j":
		m.settingsCursor = (m.settingsCursor + 1) % settingCount
	case key == keyLeft || key == "h":
		m.adjustSetting(-1)
	case key == keyRight || key == "l" || key == keyEnter || isSpaceKey(key):
		m.adjustSetting(1)
	case key == "0":
		m.switchToAblationForParts()
		m.parts = physics.DefaultParts()
		m.applyRecompute()
		m.statusMsg = "モデルの部品を標準にリセットしました。"
	}
	return nil
}

func wrapIdx(idx, delta, n int) int {
	return (idx + delta + n) % n
}

func (m *LabModel) adjustSetting(delta int) {
	switch m.settingsCursor {
	case settingLens:
		m.lensIdx = wrapIdx(m.lensIdx, delta, len(labLenses))
	case settingView:
		m.viewIdx = wrapIdx(m.viewIdx, delta, len(labViews))
		return
	case settingVolume:
		m.volIdx = wrapIdx(m.volIdx, delta, len(physics.VolumesML))
	case settingCondition:
		m.condIdx = wrapIdx(m.condIdx, delta, len(physics.Conditions))
	case settingMotion:
		m.motionIdx = wrapIdx(m.motionIdx, delta, len(labMotions))
		m.cursor = 0
		m.simTime = 0
	case settingSpeed:
		m.speedIdx = min(len(labSpeeds)-1, max(0, m.speedIdx+delta))
		return
	case settingStrap:
		m.switchToAblationForParts()
		m.parts.Strap = physics.StrapMode(wrapIdx(int(m.parts.Strap), delta, 3))
	case settingQuad:
		m.switchToAblationForParts()
		m.parts.Quad = !m.parts.Quad
	case settingVelocity:
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "743.54 mL では速度項は対象外（n/a）です。"
			return
		}
		m.switchToAblationForParts()
		m.parts.Velocity = !m.parts.Velocity
	case settingForce:
		if physics.VolumesML[m.volIdx] == physics.ReferenceVolumeML {
			m.statusMsg = "743.54 mL では力の項は対象外（n/a）です。"
			return
		}
		m.switchToAblationForParts()
		m.parts.Force = !m.parts.Force
	case settingHistory:
		m.switchToAblationForParts()
		m.parts.History = !m.parts.History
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
	if physics.VolumesML[m.volIdx] != physics.ReferenceVolumeML {
		velVal = boolLabelJP(m.parts.Velocity)
		forceVal = boolLabelJP(m.parts.Force)
	}
	_, hasFEM := physics.LookupValidationMeta(physics.VolumesML[m.volIdx], physics.Conditions[m.condIdx], labMotions[m.motionIdx])
	switch item {
	case settingLens:
		return "比べかた", labLensLabel(labLenses[m.lensIdx])
	case settingView:
		return "図の種類", labViewLabel(labViews[m.viewIdx])
	case settingVolume:
		return "体積", physics.FormatVolume(physics.VolumesML[m.volIdx]) + " mL" + femBadgeSuffix(hasFEM)
	case settingCondition:
		return "衣服", labCondLabel(physics.Conditions[m.condIdx])
	case settingMotion:
		return "動き", labMotionLabel(labMotions[m.motionIdx]) + femBadgeSuffix(hasFEM)
	case settingSpeed:
		return "再生速度", fmt.Sprintf("%.2fx", labSpeeds[m.speedIdx])
	case settingStrap:
		return "ストラップ", labStrapLabel(m.parts.Strap)
	case settingQuad:
		return "2次項", boolLabelJP(m.parts.Quad)
	case settingVelocity:
		return "速度項", velVal
	case settingForce:
		return "力の項", forceVal
	case settingHistory:
		return "履歴項", boolLabelJP(m.parts.History)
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
	labelPad := padRightPlain(label, 14)
	row := fmt.Sprintf("%s%s  ◀ %s ▶", marker, labelPad, val)
	color := ""
	if selected {
		color = colorAccent
	}
	return m.boxLine(row, innerW, color)
}

func (m *LabModel) wrapOverlayFrame(w, h int, boxLines []string) string {
	bodyH := max(len(boxLines), h-4)
	topPad := max(0, (bodyH-len(boxLines))/2)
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
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func (m *LabModel) renderSettingsOverlay(w, h int) string {
	boxW := min(68, max(32, w-4))
	innerW := boxW - 4
	padLeft := strings.Repeat(" ", max(0, (w-boxW)/2))

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	box := make([]string, 0, 18)
	box = append(box, top)
	box = append(box, padLeft+m.boxLine(centerPlain("設定 (s / a)", innerW), innerW, colorAccent))
	box = append(box, sep)
	for item := settingLens; item <= settingSpeed; item++ {
		box = append(box, padLeft+m.renderSettingsRow(item, innerW))
	}
	box = append(box, padLeft+m.boxLine("── モデルの部品 (a で直接開く / 0 で標準リセット) ──", innerW, colorMuted))
	for item := settingStrap; item <= settingHistory; item++ {
		box = append(box, padLeft+m.renderSettingsRow(item, innerW))
	}
	box = append(box, sep)
	box = append(box, padLeft+m.boxLine(centerPlain("↑↓ 項目移動 • ←→ 値変更 • 0 リセット • Esc/s 閉じる", innerW), innerW, colorMuted))
	box = append(box, bot)
	return m.wrapOverlayFrame(w, h, box)
}

func (m *LabModel) handleHelpKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case key == keyCtrlC:
		return tea.Quit
	case key == keyEsc || key == "?" || key == "q" || key == keyEnter || isSpaceKey(key):
		return m.setFocus(focusCanvas)
	default:
		return nil
	}
}

func (m *LabModel) renderHelpOverlay(w, h int) string {
	boxW := min(76, max(36, w-4))
	innerW := boxW - 4
	padLeft := strings.Repeat(" ", max(0, (w-boxW)/2))

	top := padLeft + m.styleLine(colorBorder, "╭"+strings.Repeat("─", innerW+2)+"╮")
	sep := padLeft + m.styleLine(colorBorder, "├"+strings.Repeat("─", innerW+2)+"┤")
	bot := padLeft + m.styleLine(colorBorder, "╰"+strings.Repeat("─", innerW+2)+"╯")

	var box []string
	add := func(text, color string) {
		box = append(box, padLeft+m.boxLine(text, innerW, color))
	}

	box = append(box, top)
	add(centerPlain("yure lab ヘルプ・ショートカット一覧", innerW), colorAccent)
	box = append(box, sep)
	add("AI 入力欄フォーカス時（起動時デフォルト）", colorBright)
	add("  Enter 送信（入力欄に留まる）   ↑/↓ 履歴（下書き復元）", "")
	add("  Tab   図の操作へ切替           Esc 回答待ち中止 / 図操作へ", "")
	add("  空欄時: Space 再生/停止  ←/→ コマ送り（q でも終了しません）", colorMuted)
	box = append(box, sep)
	add("図の操作フォーカス時（基本 6 操作）", colorBright)
	add("  Space 再生/停止  ←/→ コマ送り  Tab 入力欄へ（Enter / : 可）", "")
	add("  s 設定  ? ヘルプ  q 終了（Ctrl+C はどこでも終了）", "")
	add("近道キー（図操作中）", colorBright)
	add("  w 図の種類   l 比べかた   v/V 体積   c 衣服   m 動き", "")
	add("  g 19点マップ p ピン(P 解除) e 出力   [/] 速度  ,/. コマ送り", "")
	add("  1-5 部品切替 0 標準リセット  a 設定の「モデルの部品」を開く", "")
	add("  [f] FEM 正解データあり条件へ切替（ダンス ⇄ 走行）", colorOK)
	add("  PgUp/PgDn AI 回答スクロール  x / Esc 回答を閉じる", "")
	box = append(box, sep)
	add(centerPlain("日本語の質問は図操作中に入力しても自動で入力欄へ移ります", innerW), colorMuted)
	box = append(box, bot)

	return m.wrapOverlayFrame(w, h, box)
}
