package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

const (
	colorBorder = "240"
	colorMuted  = "244"
	colorText   = "252"
	colorBright = "255"
	colorAccent = "51"
	colorOK     = "48"
	colorWarn   = "214"
	colorDanger = "196"
	colorInfo   = "117"

	wideThreshold  = 110
	labFixedChrome = 5  // header + divider + bottom divider + input + footer
	labPaneFixed   = 10 // subheader + colHeader + 3 metrics + divider + 4 bottom rows
	ptMapExtraRows = 6
	noFEMNote      = "この条件には FEM の参照データがないため、モデルどうしを比べています。"
)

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

func (m *LabModel) styleLine(color, s string) string {
	if !m.useColor || color == "" {
		return s
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(s)
}

func padStyledRight(styled string, width int) string {
	sw := lipgloss.Width(styled)
	if sw >= width {
		return styled
	}
	return styled + strings.Repeat(" ", width-sw)
}

func labCondLabel(cond string) string {
	switch cond {
	case physics.CondNone:
		return "ノーブラ"
	case physics.CondBra:
		return "ブラ"
	case physics.CondBikini:
		return "ビキニ"
	case physics.CondSports:
		return "スポーツブラ"
	default:
		return cond
	}
}

func labMotionLabel(motion physics.MotionPreset) string {
	switch motion {
	case physics.MotionRunFitted:
		return "走行(学習)"
	case physics.MotionRunUnseen:
		return "走行(未学習)"
	case physics.MotionDance:
		return "ダンス"
	case physics.MotionSineY:
		return "正弦波"
	default:
		return string(motion)
	}
}

func labViewLabel(v render.ViewSpec) string {
	switch v.Mode {
	case render.ViewProfile:
		return "側面断面 (Z-Y)"
	case render.ViewMesh:
		return "正面格子 (X-Y)"
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return "側面軌道 (Z-Y)"
		case render.PlanePhase:
			return "位相図 (Y-Vy)"
		case render.PlaneFront:
			return "正面軌道 (X-Y)"
		default:
			return "正面軌道 (X-Y)"
		}
	default:
		return "側面断面 (Z-Y)"
	}
}

func labLensLabel(l render.LensMode) string {
	switch l {
	case render.LensGarment:
		return "着衣比較"
	case render.LensFPS:
		return "FPS 比較"
	case render.LensPhysBone:
		return "PhysBone 比較"
	case render.LensAblation:
		return "モデル比較"
	default:
		return "モデル比較"
	}
}

func labStrapLabel(mode physics.StrapMode) string {
	switch mode {
	case physics.StrapFull:
		return "片方向"
	case physics.StrapLinear:
		return "直線ばね"
	case physics.StrapOff:
		return "停止"
	default:
		return mode.String()
	}
}

func (m *LabModel) evidenceStatusText(compact bool) (text, color string) {
	if m.active == nil {
		return "読込中", colorMuted
	}
	switch m.active.Evidence {
	case physics.EvidenceFEM:
		text = "FEM 照合あり"
		if compact {
			text = "FEM照合あり"
		}
		color = colorOK
	case physics.EvidenceDoubtful, physics.EvidenceDoubtfulModel:
		text = "要確認（DOUBTFUL）"
		if compact {
			text = "要確認"
		}
		color = colorDanger
	case physics.EvidenceModel:
		text = "推定モデル（FEM 照合なし）"
		if compact {
			text = "推定モデル"
		}
		color = colorWarn
	default:
		text = "推定モデル（FEM 照合なし）"
		if compact {
			text = "推定モデル"
		}
		color = colorWarn
	}
	return text, color
}

func (m *LabModel) renderHeaderLine(w int) string {
	volStr := physics.FormatVolume(m.active.VolumeML) + " mL"
	condStr := labCondLabel(m.active.Condition)
	motStr := labMotionLabel(m.active.Motion)

	playSym := "▶"
	if !m.playing {
		playSym = "❚❚"
	}
	curT, durT := 0.0, 0.0
	if len(m.active.Frames) > 0 {
		durT = float64(len(m.active.Frames)) * m.active.DT
		if m.cursor >= 0 && m.cursor < len(m.active.Frames) {
			curT = m.active.Frames[m.cursor].TimeSec
		}
	}

	compact := w < wideThreshold
	left := fmt.Sprintf("yure  %s · %s · %s   %s x%.2f  %.2f/%.2f s",
		volStr, condStr, motStr, playSym, labSpeeds[m.speedIdx], curT, durT)
	if compact {
		left = fmt.Sprintf("yure %smL·%s·%s %s x%.2f %.2f/%.2fs",
			physics.FormatVolume(m.active.VolumeML), condStr, motStr, playSym, labSpeeds[m.speedIdx], curT, durT)
	}

	evText, evColor := m.evidenceStatusText(compact)
	right := m.styleLine(evColor, evText)
	if m.parts != physics.DefaultParts() {
		badge := "部品を変更中"
		if compact {
			badge = "改造中"
		}
		right = m.styleLine(colorInfo, "["+badge+"]") + " " + right
	}

	rightW := lipgloss.Width(right)
	maxLeftW := max(8, w-rightW-2)
	if lipgloss.Width(left) > maxLeftW {
		left = truncateLine(left, maxLeftW)
	}
	gap := max(1, w-lipgloss.Width(left)-rightW)
	return left + strings.Repeat(" ", gap) + right
}

func (m *LabModel) hasActiveFEM() bool {
	return m.active != nil && len(m.active.FEMMM) > 0
}

func (m *LabModel) useTwoColumnNoFEM() bool {
	return labLenses[m.lensIdx] == render.LensAblation && !m.hasActiveFEM()
}

func (m *LabModel) buildLabColumns() (cols []render.TraceColumn, primaryIdx int, statLabel string) {
	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		if m.garmentRes != nil {
			return m.buildGarmentCols(), 0, "非対称度"
		}
	case render.LensFPS:
		if m.fpsRes != nil {
			return m.buildFPSCols(), 0, "非対称度"
		}
	case render.LensPhysBone:
		if m.physboneRes != nil {
			return m.buildPhysBoneCols(), 0, "応答差"
		}
	case render.LensAblation:
	}
	if !m.hasActiveFEM() {
		return []render.TraceColumn{
			{Label: "標準モデル", Trace: m.active, Color: render.ColorCyan},
			{Label: "直線ばね版", Trace: m.twin, Color: render.ColorAmber},
		}, 0, "非対称度"
	}
	return []render.TraceColumn{
		{Label: "FEM 参照", Trace: m.active, UseFEM: true, Color: render.ColorGreen},
		{Label: "標準モデル", Trace: m.active, Color: render.ColorCyan},
		{Label: "直線ばね版", Trace: m.twin, Color: render.ColorAmber},
	}, 1, "誤差"
}

func (m *LabModel) buildGarmentCols() []render.TraceColumn {
	res := m.garmentRes
	makeCol := func(label string, tr *physics.Trace, showDelta bool, col render.ColorCode) render.TraceColumn {
		maxY, minY, ptp := tr.TipRangeMM()
		ptpText := fmt.Sprintf("%.1f mm (基準)", ptp)
		if showDelta && res.NonePtPMM > 1e-9 {
			delta := (ptp - res.NonePtPMM) / res.NonePtPMM * 100.0
			ptpText = fmt.Sprintf("%.1f mm (%+.1f%%)", ptp, delta)
		}
		asym := physics.AsymmetryIndex(maxY, minY)
		stat := fmt.Sprintf("%+.3f", asym)
		if tr.Evidence == physics.EvidenceDoubtful || tr.Evidence == physics.EvidenceDoubtfulModel {
			stat = fmt.Sprintf("%+.2f [要確認]", asym)
		}
		return render.TraceColumn{
			Label:    label,
			Trace:    tr,
			Color:    col,
			PtPText:  ptpText,
			StatText: stat,
		}
	}
	return []render.TraceColumn{
		makeCol("ノーブラ", res.None, false, render.ColorCyan),
		makeCol("ブラ", res.Bra, true, render.ColorGreen),
		makeCol("スポーツブラ", res.Sports, true, render.ColorAmber),
	}
}

func (m *LabModel) buildFPSCols() []render.TraceColumn {
	res := m.fpsRes
	makeCol := func(label string, tr *physics.Trace, deltaPct float64, isRef bool, col render.ColorCode) render.TraceColumn {
		maxY, minY, ptp := tr.TipRangeMM()
		ptpText := fmt.Sprintf("%.1f mm (基準)", ptp)
		if !isRef {
			ptpText = fmt.Sprintf("%.1f mm (%+.1f%%)", ptp, deltaPct)
		}
		return render.TraceColumn{
			Label:    label,
			Trace:    tr,
			Color:    col,
			PtPText:  ptpText,
			StatText: fmt.Sprintf("%+.3f", physics.AsymmetryIndex(maxY, minY)),
		}
	}
	return []render.TraceColumn{
		makeCol(fmt.Sprintf("元データ(%.0ffps)", res.NativeFPS), res.Native, 0, true, render.ColorGreen),
		makeCol("60 fps", res.FPS60, res.Delta60Pct, false, render.ColorCyan),
		makeCol("30 fps", res.FPS30, res.Delta30Pct, false, render.ColorAmber),
	}
}

func (m *LabModel) buildPhysBoneCols() []render.TraceColumn {
	res := m.physboneRes
	nMax, nMin, nPtP := res.NatuPy.TipRangeMM()
	_, _, aPtP := res.AmpMatched.TipRangeMM()
	_, _, pPtP := res.PhaseMatched.TipRangeMM()
	return []render.TraceColumn{
		{
			Label:    "標準モデル(片方向)",
			Trace:    res.NatuPy,
			Color:    render.ColorGreen,
			PtPText:  fmt.Sprintf("%.1f mm (基準)", nPtP),
			StatText: fmt.Sprintf("非対称 %+.2f", physics.AsymmetryIndex(nMax, nMin)),
		},
		{
			Label:    fmt.Sprintf("振幅一致(k=%.1fx)", res.AmpKScale),
			Trace:    res.AmpMatched,
			Color:    render.ColorCyan,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", aPtP, res.AmpPtPRatio*100.0),
			StatText: fmt.Sprintf("遅れ %+.0fms", res.AmpLagMS),
		},
		{
			Label:    fmt.Sprintf("位相一致(k=%.1fx)", res.PhaseKScale),
			Trace:    res.PhaseMatched,
			Color:    render.ColorAmber,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", pPtP, res.PhasePtPRatio*100.0),
			StatText: fmt.Sprintf("遅れ %+.0fms", res.PhaseLagMS),
		},
	}
}

func (m *LabModel) llmStatusBadge() (text, color string) {
	switch {
	case m.llmWarming || m.aiLoading:
		return "● 読込中", colorWarn
	case m.llmReady:
		return "● 準備完了", colorOK
	default:
		return "● オフライン", colorMuted
	}
}

func (m *LabModel) legendLines() []string {
	v := labViews[m.viewIdx]
	switch v.Mode {
	case render.ViewProfile:
		return []string{
			"点線 = 静止時の輪郭",
			"実線 = 現在の断面",
			"＋   = 先端 (N3)",
		}
	case render.ViewMesh:
		return []string{
			"点線 = 静止時の格子",
			"実線 = 現在の 19 点格子",
			"＋   = 先端 (N3)",
		}
	case render.ViewOrbit:
		if v.Plane == render.PlanePhase {
			return []string{
				"横軸 = 上下変位 Y (mm)",
				"縦軸 = 上下速度 Vy (cm/s)",
				"＋   = 現在フレーム",
			}
		}
		return []string{
			"線   = 先端 (N3) の軌跡",
			"濃色 = 直近の動き",
			"＋   = 現在フレーム",
		}
	default:
		return []string{
			"点線 = 静止",
			"実線 = 現在",
			"＋   = 先端 (N3)",
		}
	}
}

func (m *LabModel) widePaneWidths(totalW int) (leftW, rightW int) {
	rightW = 38
	if totalW > 130 {
		rightW = min(44, totalW/3)
	}
	leftW = max(36, totalW-rightW-3)
	return leftW, rightW
}

func (m *LabModel) canvasHeightFor(bodyH int) int {
	fixed := labPaneFixed
	if m.showPtMap {
		fixed += ptMapExtraRows
	}
	return max(5, bodyH-fixed)
}

func (m *LabModel) renderLeftSubheader(leftW int, mmPerDot float64) string {
	left := fmt.Sprintf("%s · %s", labLensLabel(labLenses[m.lensIdx]), labViewLabel(labViews[m.viewIdx]))
	scale := fmt.Sprintf("%.2f mm/dot", mmPerDot)
	if labViews[m.viewIdx].Mode == render.ViewOrbit && labViews[m.viewIdx].Plane == render.PlanePhase {
		scale = fmt.Sprintf("y=%.2fmm/dot", mmPerDot)
	}
	maxLeft := max(8, leftW-lipgloss.Width(scale)-2)
	if lipgloss.Width(left) > maxLeft {
		left = truncateLine(left, maxLeft)
	}
	gap := max(1, leftW-lipgloss.Width(left)-lipgloss.Width(scale))
	return m.styleLine(colorMuted, left+strings.Repeat(" ", gap)+scale)
}

func (m *LabModel) renderPtMapRows(width int) []string {
	if !m.showPtMap || m.active == nil || m.cursor >= len(m.active.Frames) {
		return nil
	}
	raw := strings.TrimSuffix(render.PointMap19(m.active.Frames[m.cursor], m.useColor), "\n")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, ptMapExtraRows)
	for _, line := range lines {
		if len(out) >= ptMapExtraRows {
			break
		}
		out = append(out, padRightPlain(line, width))
	}
	for len(out) < ptMapExtraRows {
		out = append(out, strings.Repeat(" ", width))
	}
	return out
}

func (m *LabModel) renderWideLeftPane(leftW, bodyH int) []string {
	cols, primaryIdx, statLabel := m.buildLabColumns()
	colGap := 2
	colW := max(14, (leftW-colGap*(len(cols)-1))/len(cols))
	canvasH := m.canvasHeightFor(bodyH)

	fig := render.LabColumns(cols, render.LabFigureOptions{
		View:         labViews[m.viewIdx],
		Cursor:       m.cursor,
		ColW:         colW,
		ColH:         canvasH,
		ColGap:       colGap,
		UseColor:     m.useColor,
		PrimaryIndex: primaryIdx,
		StatRowLabel: statLabel,
	})

	rows := make([]string, 0, bodyH)
	rows = append(rows, m.renderLeftSubheader(leftW, fig.MMPerDot))
	rows = append(rows, padStyledRight(fig.HeaderRow, leftW))
	for _, line := range fig.CanvasRows {
		rows = append(rows, padStyledRight(line, leftW))
	}
	for _, line := range fig.MetricRows {
		rows = append(rows, padStyledRight(line, leftW))
	}
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", leftW)))

	strips := render.LabStrips(m.active, leftW, m.cursor, m.useColor)
	for _, line := range strips {
		rows = append(rows, padStyledRight(line, leftW))
	}
	if m.showPtMap {
		rows = append(rows, m.renderPtMapRows(leftW)...)
	}
	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", leftW))
	}
	return rows[:bodyH]
}

func isASCIIWordRune(r rune) bool {
	return (r >= 'a' && r <= 'z') ||
		(r >= 'A' && r <= 'Z') ||
		(r >= '0' && r <= '9') ||
		strings.ContainsRune("_./:+%-", r)
}

func isKinsokuHead(r rune) bool {
	return strings.ContainsRune("。、.,）」』】］！？)", r)
}

func tokenizeForWrap(s string) []string {
	var tokens []string
	var buf strings.Builder
	inWord := false
	for _, r := range s {
		if isASCIIWordRune(r) {
			if !inWord && buf.Len() > 0 {
				tokens = append(tokens, buf.String())
				buf.Reset()
			}
			buf.WriteRune(r)
			inWord = true
			continue
		}
		if inWord {
			tokens = append(tokens, buf.String())
			buf.Reset()
			inWord = false
		}
		tokens = append(tokens, string(r))
	}
	if buf.Len() > 0 {
		tokens = append(tokens, buf.String())
	}
	return tokens
}

func splitOversizedToken(tok string, maxW int) []string {
	var out []string
	var cur strings.Builder
	w := 0
	for _, r := range tok {
		rw := runeDisplayWidth(r)
		if w > 0 && w+rw > maxW {
			out = append(out, cur.String())
			cur.Reset()
			w = 0
		}
		cur.WriteRune(r)
		w += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func popLastToken(s string) (head, tail string) {
	tokens := tokenizeForWrap(s)
	if len(tokens) <= 1 {
		return "", s
	}
	return strings.Join(tokens[:len(tokens)-1], ""), tokens[len(tokens)-1]
}

func wrapJapaneseLine(line string, maxW int) []string {
	if maxW <= 1 {
		return []string{truncateLine(line, max(1, maxW))}
	}
	tokens := tokenizeForWrap(line)
	var out []string
	cur := ""
	curW := 0

	flush := func() {
		if cur != "" {
			out = append(out, cur)
			cur = ""
			curW = 0
		}
	}

	for _, tok := range tokens {
		tw := lipgloss.Width(tok)
		if curW == 0 && tok == " " {
			continue
		}
		if curW+tw <= maxW {
			cur += tok
			curW += tw
			continue
		}
		firstRune := []rune(tok)[0]
		if curW > 0 && isKinsokuHead(firstRune) && tw < maxW {
			if head, tail := popLastToken(cur); head != "" && lipgloss.Width(tail)+tw <= maxW {
				out = append(out, head)
				cur = tail + tok
				curW = lipgloss.Width(cur)
				continue
			}
			// Fall back to keeping the punctuation on the previous line only if wider check fails.
		}
		if curW > 0 {
			flush()
			if tok == " " {
				continue
			}
		}
		if tw > maxW {
			parts := splitOversizedToken(tok, maxW)
			out = append(out, parts[:len(parts)-1]...)
			cur = parts[len(parts)-1]
			curW = lipgloss.Width(cur)
			continue
		}
		cur = tok
		curW = tw
	}
	flush()
	return out
}

// wrapJapanese wraps Japanese and mixed English text to maxW display columns,
// avoiding mid-word splits of ASCII tokens and basic line-start kinsoku punctuation.
func wrapJapanese(text string, maxW int) []string {
	if maxW <= 0 {
		return nil
	}
	var out []string
	for raw := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		out = append(out, wrapJapaneseLine(trimmed, maxW)...)
	}
	return out
}

func (m *LabModel) aiVisibleLines() (visibleLines int, wrapW int) {
	w, h := m.termSize()
	bodyH := max(14, h-labFixedChrome)
	if w >= wideThreshold {
		_, rightW := m.widePaneWidths(w)
		// right pane: title(1) + div(1) + [aiAreaH] + div(1) + legend(4) + div(1) + examples(4)
		aiAreaH := max(4, bodyH-12)
		// Reserve 1 line inside aiArea for status/source header.
		return max(1, aiAreaH-1), max(12, rightW-1)
	}
	// Narrow mode replaces the bottom 4 rows (1 header + 3 content lines).
	return 3, max(12, w-2)
}

func (m *LabModel) maxAIScroll() int {
	if !m.aiPanelOpen || m.aiText == "" {
		return 0
	}
	vis, wrapW := m.aiVisibleLines()
	wrapped := wrapJapanese(m.aiText, wrapW)
	return max(0, len(wrapped)-vis)
}

func (m *LabModel) scrollAI(delta int) {
	if !m.aiPanelOpen || m.aiText == "" {
		return
	}
	limit := m.maxAIScroll()
	m.aiScroll = min(limit, max(0, m.aiScroll+delta))
}

func (m *LabModel) renderRightAIContent(rightW, aiAreaH int) []string {
	out := make([]string, 0, aiAreaH)
	switch {
	case m.aiLoading:
		msg := m.aiStatus
		if msg == "" {
			msg = "AI: 回答を作成中…"
		}
		out = append(out, m.styleLine(colorInfo, padRightPlain(msg, rightW)))
		out = append(out, m.styleLine(colorMuted, padRightPlain("Esc でキャンセルできます。", rightW)))
	case m.aiPanelOpen && m.aiText != "":
		title := m.aiTitle
		if title == "" {
			title = "AI / 生き字引"
		}
		wrapped := wrapJapanese(m.aiText, max(12, rightW-1))
		vis := max(1, aiAreaH-1)
		maxOff := max(0, len(wrapped)-vis)
		off := min(m.aiScroll, maxOff)
		hdr := title
		if maxOff > 0 {
			hdr = fmt.Sprintf("%s (%d/%d PgUp/PgDn)", title, off+1, len(wrapped))
		}
		out = append(out, m.styleLine(colorAccent, padRightPlain(hdr, rightW)))
		end := min(len(wrapped), off+vis)
		for _, line := range wrapped[off:end] {
			out = append(out, m.styleLine(colorText, padRightPlain(line, rightW)))
		}
	default:
		out = append(out, m.styleLine(colorMuted, padRightPlain("下の入力欄から質問や操作ができます。", rightW)))
		if m.useTwoColumnNoFEM() {
			out = append(out, "")
			for _, line := range wrapJapanese(noFEMNote, max(12, rightW-1)) {
				out = append(out, m.styleLine(colorWarn, padRightPlain(line, rightW)))
			}
		}
	}
	for len(out) < aiAreaH {
		out = append(out, strings.Repeat(" ", rightW))
	}
	return out[:aiAreaH]
}

func (m *LabModel) renderWideRightPane(rightW, bodyH int) []string {
	badgeText, badgeColor := m.llmStatusBadge()
	badge := m.styleLine(badgeColor, badgeText)
	title := m.styleLine(colorBright, "AI の回答")
	gap := max(1, rightW-lipgloss.Width(title)-lipgloss.Width(badge))

	rows := make([]string, 0, bodyH)
	rows = append(rows, title+strings.Repeat(" ", gap)+badge)
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))

	legend := m.legendLines()
	examples := []string{
		"・スポーツブラに替えて比較して",
		"・直線ばね版と何が違うの？",
		"・30fps と 60fps を比べて",
	}
	fixedBottom := (1 + len(legend)) + 1 + (1 + len(examples)) + 1
	aiAreaH := max(3, bodyH-2-fixedBottom)
	rows = append(rows, m.renderRightAIContent(rightW, aiAreaH)...)

	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
	rows = append(rows, m.styleLine(colorAccent, padRightPlain("いまの図の読みかた", rightW)))
	for _, line := range legend {
		rows = append(rows, m.styleLine(colorText, padRightPlain(line, rightW)))
	}

	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
	rows = append(rows, m.styleLine(colorAccent, padRightPlain("試せる質問", rightW)))
	for _, line := range examples {
		rows = append(rows, m.styleLine(colorMuted, padRightPlain(line, rightW)))
	}

	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", rightW))
	}
	return rows[:bodyH]
}

func (m *LabModel) renderWideBody(w, bodyH int) []string {
	leftW, rightW := m.widePaneWidths(w)
	leftRows := m.renderWideLeftPane(leftW, bodyH)
	rightRows := m.renderWideRightPane(rightW, bodyH)
	sep := m.styleLine(colorBorder, " │ ")
	out := make([]string, bodyH)
	for i := range bodyH {
		out[i] = padStyledRight(leftRows[i], leftW) + sep + padStyledRight(rightRows[i], rightW)
	}
	return out
}

func (m *LabModel) renderNarrowGuideColumn(guideW, totalRows int) []string {
	out := make([]string, 0, totalRows)
	out = append(out, m.styleLine(colorAccent, padRightPlain("いまの図の読みかた", guideW)))
	for _, line := range m.legendLines() {
		for _, wl := range wrapJapanese(line, max(8, guideW)) {
			out = append(out, m.styleLine(colorText, padRightPlain(wl, guideW)))
		}
	}
	if m.useTwoColumnNoFEM() {
		out = append(out, strings.Repeat(" ", guideW))
		for _, wl := range wrapJapanese("FEM 参照なしのためモデル比較中", max(8, guideW)) {
			out = append(out, m.styleLine(colorWarn, padRightPlain(wl, guideW)))
		}
	}
	if len(out) < totalRows-1 {
		out = append(out, strings.Repeat(" ", guideW))
		badgeText, badgeColor := m.llmStatusBadge()
		out = append(out, padStyledRight(m.styleLine(badgeColor, "AI "+badgeText), guideW))
	}
	for len(out) < totalRows {
		out = append(out, strings.Repeat(" ", guideW))
	}
	return out[:totalRows]
}

func (m *LabModel) renderNarrowBottomAI(w int) []string {
	rows := make([]string, 4)
	if m.aiLoading {
		msg := m.aiStatus
		if msg == "" {
			msg = "AI: 回答を作成中…"
		}
		rows[0] = m.styleLine(colorInfo, padRightPlain("AI の回答  Esc キャンセル", w))
		rows[1] = m.styleLine(colorText, padRightPlain("  "+msg, w))
		rows[2] = strings.Repeat(" ", w)
		rows[3] = strings.Repeat(" ", w)
		return rows
	}

	wrapped := wrapJapanese(m.aiText, max(12, w-2))
	maxOff := max(0, len(wrapped)-3)
	off := min(m.aiScroll, maxOff)
	hdr := "AI の回答  Esc 閉じる  PgUp/PgDn 続き"
	if maxOff > 0 {
		hdr = fmt.Sprintf("%s (%d/%d)", hdr, off+1, len(wrapped))
	}
	rows[0] = m.styleLine(colorAccent, padRightPlain(hdr, w))
	for i := range 3 {
		idx := off + i
		if idx < len(wrapped) {
			rows[i+1] = m.styleLine(colorText, padRightPlain("  "+wrapped[idx], w))
		} else {
			rows[i+1] = strings.Repeat(" ", w)
		}
	}
	return rows
}

func (m *LabModel) renderNarrowBody(w, bodyH int) []string {
	cols, primaryIdx, statLabel := m.buildLabColumns()
	canvasH := m.canvasHeightFor(bodyH)
	rows := make([]string, 0, bodyH)

	if len(cols) == 2 {
		colGap := 2
		colW := max(14, (w-5)/3)
		fig := render.LabColumns(cols, render.LabFigureOptions{
			View:         labViews[m.viewIdx],
			Cursor:       m.cursor,
			ColW:         colW,
			ColH:         canvasH,
			ColGap:       colGap,
			UseColor:     m.useColor,
			PrimaryIndex: primaryIdx,
			StatRowLabel: statLabel,
		})
		guideW := max(10, w-fig.PanelWidth-3)
		guideRows := m.renderNarrowGuideColumn(guideW, 1+canvasH+3)
		sep := m.styleLine(colorBorder, " │ ")

		rows = append(rows, m.renderLeftSubheader(w, fig.MMPerDot))
		rows = append(rows, padStyledRight(fig.HeaderRow, fig.PanelWidth)+sep+guideRows[0])
		for i, line := range fig.CanvasRows {
			rows = append(rows, padStyledRight(line, fig.PanelWidth)+sep+guideRows[1+i])
		}
		for i, line := range fig.MetricRows {
			rows = append(rows, padStyledRight(line, fig.PanelWidth)+sep+guideRows[1+canvasH+i])
		}
	} else {
		colGap := 2
		colW := max(14, (w-colGap*(len(cols)-1))/len(cols))
		fig := render.LabColumns(cols, render.LabFigureOptions{
			View:         labViews[m.viewIdx],
			Cursor:       m.cursor,
			ColW:         colW,
			ColH:         canvasH,
			ColGap:       colGap,
			UseColor:     m.useColor,
			PrimaryIndex: primaryIdx,
			StatRowLabel: statLabel,
		})
		rows = append(rows, m.renderLeftSubheader(w, fig.MMPerDot))
		rows = append(rows, padStyledRight(fig.HeaderRow, w))
		for _, line := range fig.CanvasRows {
			rows = append(rows, padStyledRight(line, w))
		}
		for _, line := range fig.MetricRows {
			rows = append(rows, padStyledRight(line, w))
		}
	}

	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", w)))
	if m.aiLoading || m.aiPanelOpen {
		rows = append(rows, m.renderNarrowBottomAI(w)...)
	} else {
		for _, line := range render.LabStrips(m.active, w, m.cursor, m.useColor) {
			rows = append(rows, padStyledRight(line, w))
		}
	}
	if m.showPtMap {
		rows = append(rows, m.renderPtMapRows(w)...)
	}
	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", w))
	}
	return rows[:bodyH]
}

func (m *LabModel) renderBottomDivider(w int) string {
	if m.statusMsg != "" {
		msg := truncateLine(" "+m.statusMsg+" ", max(6, w-4))
		fill := max(0, w-2-lipgloss.Width(msg))
		return m.styleLine(colorBorder, "──") + m.styleLine(colorOK, msg) + m.styleLine(colorBorder, strings.Repeat("─", fill))
	}
	if m.pinned != nil && m.active != nil {
		aMax, aMin, _ := m.active.TipRangeMM()
		aAI := physics.AsymmetryIndex(aMax, aMin)
		aRMSE, hasFEM := m.active.RMSE19MM()
		delta := fmt.Sprintf(" PIN Δ上=%+.1f Δ下=%+.1f Δ非対称=%+.3f",
			aMax-m.pinned.MaxY, aMin-m.pinned.MinY, aAI-m.pinned.AI)
		if hasFEM && m.pinned.HasFEM {
			delta += fmt.Sprintf(" Δ誤差=%+.2fmm", aRMSE-m.pinned.RMSE)
		}
		delta = truncateLine(delta+" ", max(6, w-4))
		fill := max(0, w-2-lipgloss.Width(delta))
		return m.styleLine(colorBorder, "──") + m.styleLine(colorWarn, delta) + m.styleLine(colorBorder, strings.Repeat("─", fill))
	}
	return m.styleLine(colorBorder, strings.Repeat("─", w))
}

func (m *LabModel) renderInputLine(w int) string {
	var prompt string
	if m.focus == focusInput {
		prompt = m.styleLine(colorText, "AI ") + m.styleLine(colorAccent, "› ")
	} else {
		prompt = m.styleLine(colorMuted, inputPromptPlain)
	}
	avail := max(1, w-inputPromptWidth-1)
	if m.input.Value() == "" {
		ph := truncateLine(inputPlaceholder, avail)
		return prompt + m.styleLine(colorMuted, ph)
	}
	return prompt + truncateLine(m.input.View(), max(1, w-inputPromptWidth))
}

func (m *LabModel) renderFooterLine(w int) string {
	var help string
	switch m.focus {
	case focusInput:
		help = "Enter 送信   ↑↓ 履歴   Tab 図の操作へ   Ctrl+C 終了"
	case focusCanvas:
		help = "Space 再生/停止   ←→ コマ送り   Tab 入力へ   s 設定   ? ヘルプ   q 終了"
	case focusSettings:
		help = "↑↓ 項目   ←→ 変更   0 部品を標準へ   Esc/s 閉じる   Ctrl+C 終了"
	case focusHelp:
		help = "Esc / ? 閉じる   Ctrl+C 終了"
	}
	return m.styleLine(colorMuted, truncateLine(help, w))
}

func (m *LabModel) viewLab() (string, *tea.Cursor) {
	if m.active == nil {
		return "loading...\n", nil
	}
	w, h := m.termSize()
	m.syncInputAppearance(w)

	switch m.focus {
	case focusSettings:
		return m.renderSettingsOverlay(w, h), nil
	case focusHelp:
		return m.renderHelpOverlay(w, h), nil
	case focusInput, focusCanvas:
	}

	bodyH := max(14, h-labFixedChrome)
	var body []string
	if w >= wideThreshold {
		body = m.renderWideBody(w, bodyH)
	} else {
		body = m.renderNarrowBody(w, bodyH)
	}

	lines := make([]string, 0, len(body)+labFixedChrome)
	lines = append(lines, m.renderHeaderLine(w))
	lines = append(lines, m.styleLine(colorBorder, strings.Repeat("─", w)))
	lines = append(lines, body...)
	lines = append(lines, m.renderBottomDivider(w))
	inputRow := len(lines)
	lines = append(lines, m.renderInputLine(w))
	lines = append(lines, m.renderFooterLine(w))

	var cur *tea.Cursor
	if m.focus == focusInput {
		if c := m.input.Cursor(); c != nil {
			c.X = min(max(0, w-1), c.X+inputPromptWidth)
			c.Y += inputRow
			cur = c
		}
	}
	return strings.Join(lines, "\n") + "\n", cur
}
