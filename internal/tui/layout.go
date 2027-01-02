package tui

import (
	"fmt"
	"strings"
	"time"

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

	wideThreshold     = 110
	labFixedChrome    = 5  // header + control bar + bottom divider + input + footer
	labPaneFixed      = 10 // subheader + colHeader + 3 metrics + divider + 4 bottom rows
	ptMapExtraRows    = 6
	noFEMNote         = "この条件には FEM の参照データがないため、モデルどうしを比べています。"
	colLabelFEM       = "FEM 参照"
	colLabelNatuPy    = "標準モデル"
	colLabelLinear    = "直線ばね版"
	labelModelCompare = "モデル比較"
	hintTipOrbit      = "先端N3の軌跡"
)

var aiSpinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m *LabModel) formatAILoadingStatus() string {
	msg := m.aiStatus
	if msg == "" {
		msg = m.tr("AI: 回答を作成中…", "AI: Generating response...")
	}
	var elapsed time.Duration
	if !m.aiStartedAt.IsZero() {
		elapsed = max(0, time.Since(m.aiStartedAt))
	}
	frame := aiSpinnerFrames[int(elapsed/(100*time.Millisecond))%len(aiSpinnerFrames)]
	return fmt.Sprintf("%s %s (%ds)", frame, msg, int(elapsed/time.Second))
}

func stripExampleBullet(s string) string {
	trimmed := strings.TrimSpace(s)
	trimmed = strings.TrimPrefix(trimmed, "・")
	trimmed = strings.TrimPrefix(trimmed, "- ")
	return strings.TrimSpace(trimmed)
}

func (m *LabModel) wideExampleAt(w, h, x, y int) (string, bool) {
	if w < wideThreshold || y < 2 || y >= h-3 {
		return "", false
	}
	leftW, rightW := m.widePaneWidths(w)
	rightX0 := leftW + 3
	if x < rightX0 || x >= rightX0+rightW {
		return "", false
	}
	bodyH := max(6, h-labFixedChrome)
	plan := m.rightPanePlan(rightW, bodyH)
	if len(plan.exampleLines) == 0 {
		return "", false
	}
	exStartBodyRow := 2 + plan.aiAreaH
	if len(plan.legendLines) > 0 {
		exStartBodyRow += 2 + len(plan.legendLines)
	}
	exStartBodyRow += 2
	idx := (y - 2) - exStartBodyRow
	if idx < 0 || idx >= len(plan.exampleLines) {
		return "", false
	}
	return stripExampleBullet(plan.exampleLines[idx]), true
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
		return labelModelCompare
	default:
		return labelModelCompare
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

func (m *LabModel) hasActiveFEM() bool {
	ref, _ := m.compareRefTraceAndParts()
	return ref != nil && len(ref.FEMMM) > 0
}

func (m *LabModel) useTwoColumnNoFEM() bool {
	return labLenses[m.lensIdx] == render.LensAblation && !m.hasActiveFEM()
}

func pickColLabel(colW int, candidates ...string) string {
	if len(candidates) == 0 {
		return ""
	}
	if colW <= 0 {
		return candidates[len(candidates)-1]
	}
	for _, c := range candidates {
		if lipgloss.Width(c) <= colW {
			return c
		}
	}
	return candidates[len(candidates)-1]
}

func (m *LabModel) buildLabColumns(colW int) (cols []render.TraceColumn, primaryIdx int, statLabel string) {
	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		if m.garmentRes != nil {
			return m.buildGarmentCols(), 0, m.tr("非対称度", "Asym")
		}
	case render.LensFPS:
		if m.fpsRes != nil {
			return m.buildFPSCols(), 0, m.tr("非対称度", "Asym")
		}
	case render.LensPhysBone:
		if m.physboneRes != nil {
			return m.buildPhysBoneCols(), 0, m.tr("応答差", "Delta")
		}
	case render.LensAblation:
	}
	var natuLabel, linLabel, femLabel string
	if m.isEN() {
		natuLabel = pickColLabel(colW, "Standard (NatuPy, one-sided)", "Standard (NatuPy)")
		linLabel = pickColLabel(colW, "Linear Spring (baseline)", "Linear Spring")
		femLabel = pickColLabel(colW, "FEM Ref (ground truth)", "FEM Ref")
	} else {
		natuLabel = pickColLabel(colW, "標準モデル（NatuPy・片方向ストラップ）", "標準モデル（片方向）", colLabelNatuPy)
		linLabel = pickColLabel(colW, "直線ばね版（普通のバネ比較用）", "直線ばね版（普通バネ）", colLabelLinear)
		femLabel = pickColLabel(colW, "FEM 参照（正解シミュレーション）", "FEM 参照（正解データ）", colLabelFEM)
	}
	if !m.hasActiveFEM() {
		return []render.TraceColumn{
			{Label: natuLabel, Trace: m.active, Color: render.ColorCyan},
			{Label: linLabel, Trace: m.twin, Color: render.ColorAmber},
		}, 0, m.tr("非対称度", "Asym")
	}
	return []render.TraceColumn{
		{Label: femLabel, Trace: m.active, UseFEM: true, Color: render.ColorGreen},
		{Label: natuLabel, Trace: m.active, Color: render.ColorCyan},
		{Label: linLabel, Trace: m.twin, Color: render.ColorAmber},
	}, 1, m.tr("誤差", "Error")
}

func (m *LabModel) buildGarmentCols() []render.TraceColumn {
	res := m.garmentRes
	refTag := m.tr("基準", "ref")
	doubtTag := m.tr("[要確認]", "[DOUBT]")
	makeCol := func(label string, tr *physics.Trace, showDelta bool, col render.ColorCode) render.TraceColumn {
		maxY, minY, ptp := tr.TipRangeMM()
		ptpText := fmt.Sprintf("%.1f mm (%s)", ptp, refTag)
		if showDelta && res.NonePtPMM > 1e-9 {
			delta := (ptp - res.NonePtPMM) / res.NonePtPMM * 100.0
			ptpText = fmt.Sprintf("%.1f mm (%+.1f%%)", ptp, delta)
		}
		asym := physics.AsymmetryIndex(maxY, minY)
		stat := fmt.Sprintf("%+.3f", asym)
		switch {
		case tr.Evidence == physics.EvidenceInterpolated && tr.IsDoubtful():
			stat = fmt.Sprintf("%+.2f [INTERP/DOUBT]", asym)
		case tr.Evidence == physics.EvidenceDoubtful || tr.Evidence == physics.EvidenceDoubtfulModel:
			stat = fmt.Sprintf("%+.2f %s", asym, doubtTag)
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
		makeCol(m.condLabel(physics.CondNone), res.None, false, render.ColorCyan),
		makeCol(m.condLabel(physics.CondBra), res.Bra, true, render.ColorGreen),
		makeCol(m.condLabel(physics.CondSports), res.Sports, true, render.ColorAmber),
	}
}

func (m *LabModel) buildFPSCols() []render.TraceColumn {
	res := m.fpsRes
	refTag := m.tr("基準", "ref")
	makeCol := func(label string, tr *physics.Trace, deltaPct float64, isRef bool, col render.ColorCode) render.TraceColumn {
		maxY, minY, ptp := tr.TipRangeMM()
		ptpText := fmt.Sprintf("%.1f mm (%s)", ptp, refTag)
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
	nativeLabel := fmt.Sprintf(m.tr("元データ(%.0ffps)", "Native(%.0ffps)"), res.NativeFPS)
	return []render.TraceColumn{
		makeCol(nativeLabel, res.Native, 0, true, render.ColorGreen),
		makeCol("60 fps", res.FPS60, res.Delta60Pct, false, render.ColorCyan),
		makeCol("30 fps", res.FPS30, res.Delta30Pct, false, render.ColorAmber),
	}
}

func (m *LabModel) buildPhysBoneCols() []render.TraceColumn {
	res := m.physboneRes
	nMax, nMin, nPtP := res.NatuPy.TipRangeMM()
	_, _, aPtP := res.AmpMatched.TipRangeMM()
	_, _, pPtP := res.PhaseMatched.TipRangeMM()
	refTag := m.tr("基準", "ref")
	lagFmt := m.tr("遅れ %+.0fms", "lag %+.0fms")
	return []render.TraceColumn{
		{
			Label:    m.tr("標準モデル(片方向)", "Standard (NatuPy)"),
			Trace:    res.NatuPy,
			Color:    render.ColorGreen,
			PtPText:  fmt.Sprintf("%.1f mm (%s)", nPtP, refTag),
			StatText: fmt.Sprintf(m.tr("非対称 %+.2f", "Asym %+.2f"), physics.AsymmetryIndex(nMax, nMin)),
		},
		{
			Label:    fmt.Sprintf(m.tr("振幅一致(k=%.1fx)", "Amp Match(k=%.1fx)"), res.AmpKScale),
			Trace:    res.AmpMatched,
			Color:    render.ColorCyan,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", aPtP, res.AmpPtPRatio*100.0),
			StatText: fmt.Sprintf(lagFmt, res.AmpLagMS),
		},
		{
			Label:    fmt.Sprintf(m.tr("位相一致(k=%.1fx)", "Phase Match(k=%.1fx)"), res.PhaseKScale),
			Trace:    res.PhaseMatched,
			Color:    render.ColorAmber,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", pPtP, res.PhasePtPRatio*100.0),
			StatText: fmt.Sprintf(lagFmt, res.PhaseLagMS),
		},
	}
}

func wrapLegendLines(lines []string, maxW int) []string {
	var out []string
	for _, line := range lines {
		if lipgloss.Width(line) <= maxW {
			out = append(out, line)
			continue
		}
		if head, tail, ok := strings.Cut(line, "（"); ok && head != "" {
			tail = "（" + tail
			if lipgloss.Width(head) <= maxW && lipgloss.Width(tail) <= maxW {
				out = append(out, head, tail)
				continue
			}
		}
		out = append(out, wrapJapanese(line, max(8, maxW))...)
	}
	return out
}

func (m *LabModel) widePaneWidths(totalW int) (leftW, rightW int) {
	rightW = 38
	if totalW > 130 {
		rightW = min(44, totalW/3)
	}
	leftW = max(36, totalW-rightW-3)
	return leftW, rightW
}

func (m *LabModel) showWideSummary(w, bodyH int) bool {
	if w < wideThreshold {
		return false
	}
	fixed := labPaneFixed
	if m.showPtMap {
		fixed += ptMapExtraRows
	}
	return bodyH-fixed-1 >= 5
}

func (m *LabModel) canvasHeightFor(bodyH int, withSummary bool) int {
	fixed := labPaneFixed
	if withSummary {
		fixed++
	}
	if m.showPtMap {
		fixed += ptMapExtraRows
	}
	return max(4, bodyH-fixed)
}

func labViewOrientationHints(v render.ViewSpec) (longHint, medHint, shortHint string) {
	switch v.Mode {
	case render.ViewProfile:
		return "横から見た断面（左の縦線＝胸壁｜右が前 +Z｜上が +Y）",
			"横から見た断面（左の縦線=胸壁｜右が前+Z｜上+Y）",
			"左縦線=胸壁|右が前+Z|上+Y"
	case render.ViewMesh:
		return "正面から見た19点メッシュ（左右 X・上下 Y）",
			"正面から見た19点メッシュ（左右 X・上下 Y）",
			"正面19点メッシュ（左右X・上下Y）"
	case render.ViewOrbit:
		switch v.Plane {
		case render.PlaneSide:
			return "先端N3の軌跡（右が前 +Z・上が +Y）",
				"先端N3の軌跡（右が前+Z・上+Y）",
				hintTipOrbit
		case render.PlanePhase:
			return "上下位置 Y × 上下速度 Vy",
				"上下位置 Y × 上下速度 Vy",
				"位置Y × 速度Vy"
		case render.PlaneFront:
			return "先端N3の軌跡（左右 X・上下 Y）",
				hintTipOrbit,
				hintTipOrbit
		default:
			return "先端N3の軌跡（左右 X・上下 Y）",
				hintTipOrbit,
				hintTipOrbit
		}
	default:
		return "横から見た断面（左の縦線＝胸壁｜右が前 +Z｜上が +Y）",
			"横から見た断面（左の縦線=胸壁｜右が前+Z｜上+Y）",
			"左縦線=胸壁|右が前+Z|上+Y"
	}
}

func (m *LabModel) renderLeftSubheader(leftW int, mmPerDot float64) string {
	lens := labLenses[m.lensIdx]
	view := labViews[m.viewIdx]
	lensLabel := m.lensLabel(lens)
	viewLabel := m.viewLabel(view)
	longHint, medHint, shortHint := m.viewOrientationHints(view)

	scale := fmt.Sprintf("%.2f mm/dot", mmPerDot)
	if view.Mode == render.ViewOrbit && view.Plane == render.PlanePhase {
		scale = fmt.Sprintf("y=%.2fmm/dot", mmPerDot)
	}
	maxLeft := max(8, leftW-lipgloss.Width(scale)-2)

	candidates := make([]string, 0, 5)
	candidates = append(candidates, lensLabel+" · "+viewLabel+"  "+longHint)
	if lens == render.LensAblation {
		candidates = append(candidates, viewLabel+"｜"+longHint, viewLabel+"｜"+medHint)
	}
	candidates = append(candidates,
		lensLabel+" · "+viewLabel+"  "+shortHint,
		lensLabel+" · "+viewLabel,
	)

	left := truncateLine(viewLabel, maxLeft)
	for _, c := range candidates {
		if lipgloss.Width(c) <= maxLeft {
			left = c
			break
		}
	}
	gap := max(1, leftW-lipgloss.Width(left)-lipgloss.Width(scale))
	return m.styleLine(colorMuted, truncateLine(left+strings.Repeat(" ", gap)+scale, leftW))
}

func (m *LabModel) ablationSummaryText(leftW int) (text, color string) {
	if m.active == nil {
		return "", colorInfo
	}
	if m.hasActiveFEM() {
		_, _, aPtP := m.active.TipRangeMM()
		_, _, fPtP, hasFEMRange := m.active.FEMTipRangeMM()
		isDoubtful := m.active.Evidence == physics.EvidenceDoubtful || m.active.Evidence == physics.EvidenceDoubtfulModel
		if isDoubtful && hasFEMRange && fPtP > 1e-9 {
			if deltaPct := (aPtP - fPtP) / fPtP * 100.0; deltaPct <= -30.0 {
				return m.tr(
					fmt.Sprintf("▶ 注意: FEM比 %+.1f%% の過小評価（DOUBTFUL・スポーツブラ走行の弱点）", deltaPct),
					fmt.Sprintf("▶ Note: %+.1f%% vs FEM (DOUBTFUL sports bra running case)", deltaPct),
				), colorDanger
			}
		}
		aRMSE, _ := m.active.RMSE19MM()
		var tRMSE float64
		if m.twin != nil {
			tRMSE, _ = m.twin.RMSE19MM()
		}
		long := m.tr(
			fmt.Sprintf("▶ いまの差: FEM誤差 標準 %.2fmm vs 直線ばね %.2fmm（片方向ストラップで下沈み抑制）", aRMSE, tRMSE),
			fmt.Sprintf("▶ Diff: FEM error Std %.2fmm vs Linear %.2fmm (one-sided straps check drop)", aRMSE, tRMSE),
		)
		short := m.tr(
			fmt.Sprintf("▶ いまの差: FEM誤差 標準 %.2fmm vs 直線ばね %.2fmm（片方向で下沈み抑制）", aRMSE, tRMSE),
			fmt.Sprintf("▶ Diff: Std %.2fmm vs Linear %.2fmm vs FEM", aRMSE, tRMSE),
		)
		return pickColLabel(leftW, long, short), colorInfo
	}
	aMax, aMin, _ := m.active.TipRangeMM()
	var tMax, tMin float64
	if m.twin != nil {
		tMax, tMin, _ = m.twin.TipRangeMM()
	}
	long := m.tr(
		fmt.Sprintf("▶ いまの差: 標準 上%+.0f/下%+.0fmm（下で止まる）vs 直線ばね %+.0f/%+.0fmm（対称寄り）", aMax, aMin, tMax, tMin),
		fmt.Sprintf("▶ Diff: Std %+.0f/%+.0fmm (checks drop) vs Linear %+.0f/%+.0fmm (symmetric)", aMax, aMin, tMax, tMin),
	)
	short := m.tr(
		fmt.Sprintf("▶ いまの差: 標準 上%+.0f/下%+.0fmm(下抑制) vs 直線ばね %+.0f/%+.0fmm(対称)", aMax, aMin, tMax, tMin),
		fmt.Sprintf("▶ Diff: Std %+.0f/%+.0f vs Linear %+.0f/%+.0fmm", aMax, aMin, tMax, tMin),
	)
	return pickColLabel(leftW, long, short), colorInfo
}

func (m *LabModel) renderWideSummaryLine(leftW int) string {
	var text string
	color := colorInfo
	switch labLenses[m.lensIdx] {
	case render.LensGarment:
		if m.garmentRes != nil {
			text = m.tr(
				fmt.Sprintf("▶ いまの差: ノーブラ比 ブラ %+.1f%% / スポーツブラ %+.1f%%", m.garmentRes.BraDeltaPct, m.garmentRes.SportsDeltaPct),
				fmt.Sprintf("▶ Diff vs no bra: Bra %+.1f%% / Sports bra %+.1f%%", m.garmentRes.BraDeltaPct, m.garmentRes.SportsDeltaPct),
			)
		}
	case render.LensFPS:
		if m.fpsRes != nil {
			text = m.tr(
				fmt.Sprintf("▶ いまの差: 60fps %+.1f%% / 30fps %+.1f%%（低fpsほど衝撃ピークが縮小）", m.fpsRes.Delta60Pct, m.fpsRes.Delta30Pct),
				fmt.Sprintf("▶ Diff: 60fps %+.1f%% / 30fps %+.1f%% (lower fps attenuates peaks)", m.fpsRes.Delta60Pct, m.fpsRes.Delta30Pct),
			)
		}
	case render.LensPhysBone:
		if m.physboneRes != nil {
			text = m.tr(
				fmt.Sprintf("▶ いまの差: 振幅一致は遅れ %+.0fms / 位相一致(k=%.1fx)は振れ幅 %.0f%% に硬化", m.physboneRes.AmpLagMS, m.physboneRes.PhaseKScale, m.physboneRes.PhasePtPRatio*100.0),
				fmt.Sprintf("▶ Diff: Amp lag %+.0fms / Phase(k=%.1fx) stiffens range to %.0f%%", m.physboneRes.AmpLagMS, m.physboneRes.PhaseKScale, m.physboneRes.PhasePtPRatio*100.0),
			)
		}
	case render.LensAblation:
		text, color = m.ablationSummaryText(leftW)
	}
	return m.styleLine(color, padRightPlain(text, leftW))
}

func (m *LabModel) renderPtMapRows(width int) []string {
	tr := m.stripTrace()
	if !m.showPtMap || tr == nil || m.cursor >= len(tr.Frames) {
		return nil
	}
	raw := strings.TrimSuffix(render.PointMap19(tr.Frames[m.cursor], m.useColor), "\n")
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

func (m *LabModel) renderWideLeftPane(leftW, bodyH int, withSummary bool) []string {
	numCols := 3
	if m.useTwoColumnNoFEM() {
		numCols = 2
	}
	colGap := 2
	colW := max(14, (leftW-colGap*(numCols-1))/numCols)
	cols, primaryIdx, statLabel := m.buildLabColumns(colW)
	if len(cols) > 0 && len(cols) != numCols {
		colW = max(14, (leftW-colGap*(len(cols)-1))/len(cols))
	}
	canvasH := m.canvasHeightFor(bodyH, withSummary)

	fig := render.LabColumns(cols, m.labFigureOptions(colW, canvasH, colGap, primaryIdx, statLabel))

	rows := make([]string, 0, bodyH)
	rows = append(rows, m.renderLeftSubheader(leftW, fig.MMPerDot))
	rows = append(rows, padStyledRight(fig.HeaderRow, leftW))
	for _, line := range fig.CanvasRows {
		rows = append(rows, padStyledRight(line, leftW))
	}
	for _, line := range fig.MetricRows {
		rows = append(rows, padStyledRight(line, leftW))
	}
	if withSummary {
		rows = append(rows, m.renderWideSummaryLine(leftW))
	}
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", leftW)))

	strips := render.LabStripsWithLabels(m.stripTrace(), leftW, m.cursor, m.useColor, m.labStripLabels(true))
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

type rightPaneSpec struct {
	aiAreaH      int
	legendLines  []string
	exampleLines []string
}

func (m *LabModel) rightPanePlan(rightW, bodyH int) rightPaneSpec {
	avail := max(1, bodyH-2)
	wrappedLegend := wrapLegendLines(m.legendLines(), rightW)
	examples := m.exampleQuestions()
	legendFullH := 2 + len(wrappedLegend)
	examplesFullH := 2 + len(examples)

	switch {
	case avail-legendFullH-examplesFullH >= 5:
		return rightPaneSpec{
			aiAreaH:      avail - legendFullH - examplesFullH,
			legendLines:  wrappedLegend,
			exampleLines: examples,
		}
	case avail-legendFullH-3 >= 4:
		exCount := min(len(examples), max(1, avail-legendFullH-4-2))
		ex := examples[:exCount]
		return rightPaneSpec{
			aiAreaH:      avail - legendFullH - (2 + len(ex)),
			legendLines:  wrappedLegend,
			exampleLines: ex,
		}
	case avail-legendFullH >= 4:
		return rightPaneSpec{
			aiAreaH:     avail - legendFullH,
			legendLines: wrappedLegend,
		}
	case avail >= 7:
		legCount := max(1, avail-4-2)
		leg := wrappedLegend[:min(len(wrappedLegend), legCount)]
		return rightPaneSpec{
			aiAreaH:     avail - (2 + len(leg)),
			legendLines: leg,
		}
	default:
		return rightPaneSpec{aiAreaH: avail}
	}
}

func (m *LabModel) aiVisibleLines() (visibleLines int, wrapW int) {
	w, h := m.termSize()
	bodyH := max(6, h-labFixedChrome)
	if w >= wideThreshold {
		_, rightW := m.widePaneWidths(w)
		var aiAreaH int
		if m.mode == modeFreeSway {
			aiAreaH = m.freeRightPanePlan(bodyH).aiAreaH
		} else {
			aiAreaH = m.rightPanePlan(rightW, bodyH).aiAreaH
		}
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

func (m *LabModel) interpHintColor() string {
	ref, _ := m.compareRefTraceAndParts()
	if m.compareRefIsDoubtful(ref) {
		return colorDanger
	}
	return colorInterp
}

func (m *LabModel) appendWrappedStyled(out []string, text, color string, rightW int) []string {
	for _, line := range wrapJapanese(text, max(12, rightW-1)) {
		out = append(out, m.styleLine(color, padRightPlain(line, rightW)))
	}
	return out
}

func (m *LabModel) renderRightDefaultContentWithHit(rightW, aiAreaH, originX, originY int) ([]string, rectHit) {
	out := make([]string, 0, aiAreaH)
	var hit rectHit
	out = append(out, m.styleLine(colorMuted, padRightPlain(m.tr("下の入力欄から質問や操作ができます。", "Use the input bar below to ask."), rightW)))
	if m.canOfferLocalLLMInstall() && aiAreaH >= 2 {
		lbl := m.installButtonLabel(rightW)
		hit = rectHit{x0: originX, x1: originX + lipgloss.Width(lbl), y: originY + len(out), valid: true}
		out = append(out, m.styleLine(colorAccent, padRightPlain(lbl, rightW)))
	}
	if m.mode == modeFreeSway {
		if aiAreaH >= 4 {
			out = append(out, "")
			hint := m.tr("「比較モードに戻して」「ダンスにして」などの指示も送れます。", "Ask physics questions or say 'compare mode' / 'dance'.")
			out = m.appendWrappedStyled(out, hint, colorMuted, rightW)
		}
		return out, hit
	}
	isInterp := m.active != nil && m.active.Interpolated
	if m.useTwoColumnNoFEM() {
		if aiAreaH >= 6 {
			out = append(out, "")
		}
		col := colorWarn
		if isInterp {
			col = m.interpHintColor()
		}
		out = m.appendWrappedStyled(out, m.noFEMHint(), col, rightW)
		if aiAreaH >= 9 && !isInterp {
			noFEM := m.tr(noFEMNote, "No FEM reference for this case; comparing models directly.")
			out = m.appendWrappedStyled(out, noFEM, colorMuted, rightW)
		}
		return out, hit
	}
	if isInterp {
		if aiAreaH >= 6 {
			out = append(out, "")
		}
		out = m.appendWrappedStyled(out, m.interpolatedNote(), m.interpHintColor(), rightW)
	}
	return out, hit
}

func compactAITitle(title string) string {
	switch {
	case strings.Contains(title, "OFFLINE"):
		return "Offline RAG"
	case strings.Contains(title, "LLM"):
		return "AI (LLM)"
	default:
		return "AI"
	}
}

func formatScrollHeader(title, hint string, maxW int) string {
	if hint == "" {
		return truncateLine(title, maxW)
	}
	full := title + " " + hint
	if lipgloss.Width(full) <= maxW {
		return full
	}
	shortTitle := compactAITitle(title)
	hintW := lipgloss.Width(hint)
	if hintW >= maxW {
		return truncateLine(hint, maxW)
	}
	availTitle := maxW - hintW - 1
	if availTitle <= 0 {
		return hint
	}
	if lipgloss.Width(shortTitle) > availTitle {
		shortTitle = truncateLine(shortTitle, availTitle)
	}
	if shortTitle == "" {
		return hint
	}
	return shortTitle + " " + hint
}

func (m *LabModel) renderRightOpenAI(rightW, aiAreaH int) []string {
	title := m.aiTitle
	if title == "" {
		title = m.tr("AI / 生き字引", "AI / Knowledge")
	}
	wrapped := wrapJapanese(m.aiText, max(12, rightW-1))
	vis := max(1, aiAreaH-1)
	maxOff := max(0, len(wrapped)-vis)
	off := min(m.aiScroll, maxOff)
	hdr := title
	if maxOff > 0 {
		hint := fmt.Sprintf("%d/%d · PgUp/PgDn", off+1, len(wrapped))
		hdr = formatScrollHeader(title, hint, rightW)
	}
	out := make([]string, 0, aiAreaH)
	out = append(out, m.styleLine(colorAccent, padRightPlain(hdr, rightW)))
	end := min(len(wrapped), off+vis)
	for _, line := range wrapped[off:end] {
		out = append(out, m.styleLine(colorText, padRightPlain(line, rightW)))
	}
	return out
}

func (m *LabModel) renderRightAIContentWithHit(rightW, aiAreaH, originX, originY int) ([]string, rectHit) {
	var out []string
	var hit rectHit
	switch {
	case m.installActive:
		out = m.renderInstallProgressLines(rightW, aiAreaH)
	case m.installErr != "":
		out, hit = m.renderInstallErrorLines(rightW, aiAreaH, originX, originY)
	case m.aiLoading:
		msg := m.formatAILoadingStatus()
		out = []string{
			m.styleLine(colorInfo, padRightPlain(msg, rightW)),
			m.styleLine(colorMuted, padRightPlain(m.tr("Esc でキャンセルできます。", "Press Esc to cancel."), rightW)),
		}
	case m.aiPanelOpen && m.aiText != "":
		out = m.renderRightOpenAI(rightW, aiAreaH)
	default:
		out, hit = m.renderRightDefaultContentWithHit(rightW, aiAreaH, originX, originY)
	}
	for len(out) < aiAreaH {
		out = append(out, strings.Repeat(" ", rightW))
	}
	return out[:aiAreaH], hit
}

func (m *LabModel) renderWideRightPane(leftW, rightW, bodyH int) []string {
	badgeText, badgeColor := m.llmStatusBadge()
	badge := m.styleLine(badgeColor, badgeText)
	title := m.styleLine(colorBright, m.tr("AI の回答", "AI Response"))
	gap := max(1, rightW-lipgloss.Width(title)-lipgloss.Width(badge))

	plan := m.rightPanePlan(rightW, bodyH)
	rows := make([]string, 0, bodyH)
	rows = append(rows, title+strings.Repeat(" ", gap)+badge)
	rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
	aiRows, hit := m.renderRightAIContentWithHit(rightW, plan.aiAreaH, leftW+3, 4)
	m.installBtnHit = hit
	rows = append(rows, aiRows...)

	if len(plan.legendLines) > 0 {
		rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
		rows = append(rows, m.styleLine(colorAccent, padRightPlain(m.tr("いまの図の読みかた", "Reading this view"), rightW)))
		for _, line := range plan.legendLines {
			rows = append(rows, m.styleLine(colorText, padRightPlain(line, rightW)))
		}
	}
	if len(plan.exampleLines) > 0 {
		rows = append(rows, m.styleLine(colorBorder, strings.Repeat("─", rightW)))
		rows = append(rows, m.styleLine(colorAccent, padRightPlain(m.tr("試せる質問", "Try asking"), rightW)))
		for _, line := range plan.exampleLines {
			rows = append(rows, m.styleLine(colorMuted, padRightPlain(line, rightW)))
		}
	}

	for len(rows) < bodyH {
		rows = append(rows, strings.Repeat(" ", rightW))
	}
	return rows[:bodyH]
}

func (m *LabModel) renderWideBody(w, bodyH int) []string {
	leftW, rightW := m.widePaneWidths(w)
	withSummary := m.showWideSummary(w, bodyH)
	leftRows := m.renderWideLeftPane(leftW, bodyH, withSummary)
	rightRows := m.renderWideRightPane(leftW, rightW, bodyH)
	sep := m.styleLine(colorBorder, " │ ")
	out := make([]string, bodyH)
	for i := range bodyH {
		out[i] = padStyledRight(leftRows[i], leftW) + sep + padStyledRight(rightRows[i], rightW)
	}
	return out
}

func (m *LabModel) renderNarrowGuideColumnWithHit(guideW, totalRows, originX, originY int) ([]string, rectHit) {
	out := make([]string, 0, totalRows)
	var hit rectHit
	out = append(out, m.styleLine(colorAccent, padRightPlain(m.tr("いまの図の読みかた", "Reading this view"), guideW)))
	for _, line := range m.legendLines() {
		for _, wl := range wrapJapanese(line, max(8, guideW)) {
			out = append(out, m.styleLine(colorText, padRightPlain(wl, guideW)))
		}
	}
	if m.useTwoColumnNoFEM() {
		out = append(out, strings.Repeat(" ", guideW))
		note := m.tr("FEM 参照なし（[f]でFEM照合へ）", "No FEM ref ([f] FEM)")
		col := colorWarn
		if m.active != nil && m.active.Interpolated {
			if m.active.IsDoubtful() {
				note = m.tr("補間推定・要確認(DOUBT)", "Interp/DOUBT (no FEM)")
				col = colorDanger
			} else {
				note = m.tr("補間推定・FEM未検証", "Interp (no FEM)")
				col = colorInterp
			}
		}
		for _, wl := range wrapJapanese(note, max(8, guideW)) {
			out = append(out, m.styleLine(col, padRightPlain(wl, guideW)))
		}
	}
	if len(out) < totalRows-1 {
		out = append(out, strings.Repeat(" ", guideW))
		badgeText, badgeColor := m.llmStatusBadge()
		out = append(out, padStyledRight(m.styleLine(badgeColor, "AI "+badgeText), guideW))
	}
	if m.canOfferLocalLLMInstall() && !m.installActive && m.installErr == "" && len(out) < totalRows {
		lbl := m.installButtonLabel(guideW)
		hit = rectHit{x0: originX, x1: originX + lipgloss.Width(lbl), y: originY + len(out), valid: true}
		out = append(out, m.styleLine(colorAccent, padRightPlain(lbl, guideW)))
	}
	for len(out) < totalRows {
		out = append(out, strings.Repeat(" ", guideW))
	}
	return out[:totalRows], hit
}

func (m *LabModel) renderNarrowBottomAI(w int) []string {
	rows := make([]string, 4)
	if m.aiLoading {
		msg := m.formatAILoadingStatus()
		rows[0] = m.styleLine(colorInfo, padRightPlain(m.tr("AI の回答  Esc キャンセル", "AI Response  Esc Cancel"), w))
		rows[1] = m.styleLine(colorText, padRightPlain("  "+msg, w))
		rows[2] = strings.Repeat(" ", w)
		rows[3] = strings.Repeat(" ", w)
		return rows
	}

	wrapped := wrapJapanese(m.aiText, max(12, w-2))
	maxOff := max(0, len(wrapped)-3)
	off := min(m.aiScroll, maxOff)
	hdr := m.tr("AI の回答  Esc 閉じる  PgUp/PgDn 続き", "AI Response  Esc Close  PgUp/PgDn Scroll")
	if maxOff > 0 {
		base := m.tr("AI の回答", "AI Response")
		hint := m.tr(fmt.Sprintf("Esc 閉じる %d/%d · PgUp/PgDn", off+1, len(wrapped)), fmt.Sprintf("Esc Close %d/%d · PgUp/PgDn", off+1, len(wrapped)))
		hdr = formatScrollHeader(base, hint, w)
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
	cols, primaryIdx, statLabel := m.buildLabColumns(0)
	canvasH := m.canvasHeightFor(bodyH, false)
	rows := make([]string, 0, bodyH)

	if len(cols) == 2 {
		colGap := 2
		colW := max(14, (w-5)/3)
		fig := render.LabColumns(cols, m.labFigureOptions(colW, canvasH, colGap, primaryIdx, statLabel))
		guideW := max(10, w-fig.PanelWidth-3)
		guideRows, hit := m.renderNarrowGuideColumnWithHit(guideW, 1+canvasH+3, fig.PanelWidth+3, 3)
		m.installBtnHit = hit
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
		fig := render.LabColumns(cols, m.labFigureOptions(colW, canvasH, colGap, primaryIdx, statLabel))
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
	switch {
	case m.installActive || m.installErr != "":
		bottomRows, hit := m.renderNarrowBottomInstallWithHit(w, 2+len(rows))
		m.installBtnHit = hit
		rows = append(rows, bottomRows...)
	case m.aiLoading || m.aiPanelOpen:
		rows = append(rows, m.renderNarrowBottomAI(w)...)
	default:
		for _, line := range render.LabStripsWithLabels(m.stripTrace(), w, m.cursor, m.useColor, m.labStripLabels(false)) {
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
		msgColor := colorOK
		if m.statusErr {
			msgColor = colorDanger
		}
		return m.styleLine(colorBorder, "──") + m.styleLine(msgColor, msg) + m.styleLine(colorBorder, strings.Repeat("─", fill))
	}
	if m.mode == modeCompare && m.pinned != nil {
		ref, _ := m.compareRefTraceAndParts()
		if ref != nil {
			aMax, aMin, _ := ref.TipRangeMM()
			aAI := physics.AsymmetryIndex(aMax, aMin)
			aRMSE, hasFEM := ref.RMSE19MM()
			delta := fmt.Sprintf(
				m.tr(" PIN Δ上=%+.1f Δ下=%+.1f Δ非対称=%+.3f", " PIN dUp=%+.1f dDown=%+.1f dAsym=%+.3f"),
				aMax-m.pinned.MaxY, aMin-m.pinned.MinY, aAI-m.pinned.AI,
			)
			if hasFEM && m.pinned.HasFEM {
				delta += fmt.Sprintf(m.tr(" Δ誤差=%+.2fmm", " dErr=%+.2fmm"), aRMSE-m.pinned.RMSE)
			}
			delta = truncateLine(delta+" ", max(6, w-4))
			fill := max(0, w-2-lipgloss.Width(delta))
			return m.styleLine(colorBorder, "──") + m.styleLine(colorWarn, delta) + m.styleLine(colorBorder, strings.Repeat("─", fill))
		}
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
		ph := truncateLine(m.inputPlaceholderText(), avail)
		return prompt + m.styleLine(colorMuted, ph)
	}
	return prompt + truncateLine(m.input.View(), max(1, w-inputPromptWidth))
}

func (m *LabModel) renderFooterLine(w int) string {
	return m.styleLine(colorMuted, truncateLine(m.footerText(w), w))
}

func (m *LabModel) viewLab() (string, *tea.Cursor) {
	m.installBtnHit = rectHit{}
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

	bodyH := max(6, h-labFixedChrome)
	var body []string
	switch {
	case m.mode == modeFreeSway && w >= wideThreshold:
		body = m.renderFreeSwayWideBody(w, bodyH)
	case m.mode == modeFreeSway:
		body = m.renderFreeSwayNarrowBody(w, bodyH)
	case w >= wideThreshold:
		body = m.renderWideBody(w, bodyH)
	default:
		body = m.renderNarrowBody(w, bodyH)
	}
	if h >= labFixedChrome && len(body) > h-labFixedChrome {
		body = body[:h-labFixedChrome]
	}

	lines := make([]string, 0, len(body)+labFixedChrome)
	lines = append(lines, m.renderHeaderLine(w))
	lines = append(lines, m.renderControlBar(w))
	lines = append(lines, body...)
	lines = append(lines, m.renderBottomDivider(w))
	inputRow := len(lines)
	lines = append(lines, m.renderInputLine(w))
	lines = append(lines, m.renderFooterLine(w))

	if h > 0 && len(lines) > h {
		keepBottom := min(h, 3)
		trimmed := make([]string, 0, h)
		trimmed = append(trimmed, lines[:max(0, h-keepBottom)]...)
		trimmed = append(trimmed, lines[len(lines)-keepBottom:]...)
		lines = trimmed
		inputRow = max(0, len(lines)-2)
	}

	var cur *tea.Cursor
	if m.focus == focusInput {
		if c := m.input.Cursor(); c != nil {
			c.X = min(max(0, w-1), c.X+inputPromptWidth)
			c.Y += inputRow
			cur = c
		}
	}
	return strings.Join(lines, "\n"), cur
}
