package render

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/physics"
	"github.com/mattn/go-runewidth"
)

func init() {
	runewidth.DefaultCondition.EastAsianWidth = false
}

const (
	runBandLowHz  = 2.70
	runBandHighHz = 3.00
	runTargetHz   = 2.80
	labelNA       = "n/a"
)

// TraceColumn describes one panel inside a 3-column Compare3 scientific figure.
type TraceColumn struct {
	Label    string
	Trace    *physics.Trace
	UseFEM   bool
	Color    ColorCode
	PtPText  string // optional override for the PtP metric row
	StatText string // optional override for the 3rd metric row (RMSE/AI/lag)
}

// FigureOptions configures a 3-column scientific comparison figure.
type FigureOptions struct {
	View         ViewSpec
	Cursor       int    // < 0 for static strobe/full-cycle; >= 0 for live frame
	ColW         int    // character columns per panel (defaults to 24)
	ColH         int    // character rows per panel (defaults to 12)
	MaxWidth     int    // optional max display width for header/subtitle lines (0 = unlimited)
	UseColor     bool   // emit ANSI 256-color escapes
	Title        string // optional custom title override
	LensLabel    string // optional lens badge text
	PrimaryIndex int    // index (0..2) used for timing cursor, header metadata, and strap strips
	StatRowLabel string // label for the 3rd metric row (defaults to "RMSE")
}

func cursorForColumn(col TraceColumn, primary *physics.Trace, cursor int) int {
	if cursor < 0 || col.Trace == nil {
		return cursor
	}
	n := len(col.Trace.Frames)
	if col.UseFEM {
		n = len(col.Trace.FEMMM)
	}
	if n == 0 {
		return -1
	}
	if primary == nil || cursor >= len(primary.Frames) || (len(primary.Frames) == n && col.Trace.DT == primary.DT) {
		return cursor % n
	}
	targetT := primary.Frames[cursor].TimeSec
	if col.UseFEM {
		idx := int(math.Round(targetT / max(col.Trace.DT, 1e-9)))
		return min(max(idx, 0), n-1)
	}
	bestIdx := 0
	bestDiff := math.Inf(1)
	for i, fr := range col.Trace.Frames {
		if d := math.Abs(fr.TimeSec - targetT); d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	return bestIdx
}

func extractOrbitSeries(tr *physics.Trace, plane ViewPlane, useFEM bool) [][2]float64 {
	if tr == nil {
		return nil
	}
	if useFEM {
		if len(tr.FEMMM) == 0 {
			return nil
		}
		out := make([][2]float64, len(tr.FEMMM))
		for i, pt := range tr.FEMMM {
			tip := pt[physics.TipIndex]
			switch plane {
			case PlaneSide:
				out[i] = [2]float64{tip[2], tip[1]}
			case PlanePhase:
				prev := max(0, i-1)
				next := min(len(tr.FEMMM)-1, i+1)
				vy := (tr.FEMMM[next][physics.TipIndex][1] - tr.FEMMM[prev][physics.TipIndex][1]) / (float64(next-prev) * tr.DT)
				out[i] = [2]float64{tip[1], vy / 10.0}
			case PlaneFront:
				out[i] = [2]float64{tip[0], tip[1]}
			}
		}
		return out
	}

	out := make([][2]float64, len(tr.Frames))
	for i, fr := range tr.Frames {
		tip := fr.DispMM[physics.TipIndex]
		switch plane {
		case PlaneSide:
			out[i] = [2]float64{tip[2], tip[1]}
		case PlanePhase:
			out[i] = [2]float64{tip[1], fr.VelYMM / 10.0}
		case PlaneFront:
			out[i] = [2]float64{tip[0], tip[1]}
		}
	}
	return out
}

func orbitCanvases(cols []TraceColumn, primary *physics.Trace, plane ViewPlane, colW, colH, cursor int) (cvs []*BrailleCanvas, vp Viewport) {
	series := make([][][2]float64, len(cols))
	for i, col := range cols {
		series[i] = extractOrbitSeries(col.Trace, plane, col.UseFEM)
	}
	vp = FitUniformViewport(colW, colH, series...)
	cvs = make([]*BrailleCanvas, len(cols))
	for i, col := range cols {
		cv := NewBrailleCanvas(colW, colH)
		vp.DrawAxes(cv)
		if len(series[i]) > 0 && col.Trace != nil {
			cur := cursorForColumn(col, primary, cursor)
			vp.DrawTrajectoryCycle(cv, series[i], col.Color, cur, isCyclicMotion(col.Trace.Motion))
		}
		cvs[i] = cv
	}
	return cvs, vp
}

func orbitCanvases3(cols [3]TraceColumn, opts FigureOptions) (cvs [3]*BrailleCanvas, vp Viewport) {
	list, vp := orbitCanvases(cols[:], cols[opts.PrimaryIndex].Trace, opts.View.Plane, opts.ColW, opts.ColH, opts.Cursor)
	copy(cvs[:], list)
	return cvs, vp
}

func interpHeaderNote(interpolated bool, lo, hi float64) string {
	if !interpolated {
		return ""
	}
	return "  (" + interpRangeTag(true, lo, hi) + ")"
}

func evOrModel(ev physics.EvidenceLevel) physics.EvidenceLevel {
	if ev == "" {
		return physics.EvidenceModel
	}
	return ev
}

func interpRangeTag(interpolated bool, lo, hi float64) string {
	if !interpolated {
		return ""
	}
	return fmt.Sprintf("interp %s–%s mL", physics.FormatVolume(lo), physics.FormatVolume(hi))
}

func traceEvidenceBadge(tr *physics.Trace, useColor bool) string {
	if tr != nil && tr.Evidence == physics.EvidenceInterpolated && tr.IsDoubtful() {
		return colorWrap(ColorRed, "[INTERP/DOUBT]", useColor)
	}
	if tr == nil {
		return evidenceBadge(physics.EvidenceModel, useColor)
	}
	return evidenceBadge(tr.Evidence, useColor)
}

func evidenceBadge(ev physics.EvidenceLevel, useColor bool) string {
	switch ev {
	case physics.EvidenceFEM:
		return colorWrap(ColorGreen, "[FEM]", useColor)
	case physics.EvidenceDoubtful:
		return colorWrap(ColorRed, "[DOUBTFUL]", useColor)
	case physics.EvidenceDoubtfulModel:
		return colorWrap(ColorRed, "[DOUBTFUL FEM + MODEL]", useColor)
	case physics.EvidenceInterpolated:
		return colorWrap(ColorMagenta, "[INTERPOLATED]", useColor)
	case physics.EvidenceModel:
		return colorWrap(ColorAmber, "[MODEL]", useColor)
	default:
		return colorWrap(ColorAmber, "[MODEL]", useColor)
	}
}

func normalizeFigureOptions(opts FigureOptions) FigureOptions {
	if opts.ColW <= 0 {
		opts.ColW = 24
	}
	if opts.ColH <= 0 {
		opts.ColH = 12
	}
	if opts.View.Mode == "" {
		opts.View = DefaultView()
	}
	if opts.View.Mode == ViewOrbit && opts.View.Plane == "" {
		opts.View.Plane = PlaneFront
	}
	if opts.PrimaryIndex < 0 || opts.PrimaryIndex > 2 {
		opts.PrimaryIndex = 0
	}
	if opts.StatRowLabel == "" {
		opts.StatRowLabel = "RMSE"
	}
	return opts
}

func padMetricCell(s string, width int) string {
	if width <= 0 {
		return ""
	}
	clipped := truncatePlain(s, width)
	sw := lipgloss.Width(clipped)
	if sw >= width {
		return clipped
	}
	return clipped + strings.Repeat(" ", width-sw)
}

// Compare3 renders a generic 3-column Braille comparison with shared 1:1 mm/dot scale,
// N3 y range, PtP with vs-FEM % delta, RMSE/stat row, sparkline, and top strap strips.
func Compare3(cols [3]TraceColumn, opts FigureOptions) string {
	opts = normalizeFigureOptions(opts)

	var cvs [3]*BrailleCanvas
	var vp Viewport
	switch opts.View.Mode {
	case ViewMesh:
		cvs, vp = meshCanvases3(cols, opts)
	case ViewOrbit:
		cvs, vp = orbitCanvases3(cols, opts)
	case ViewProfile:
		cvs, vp = profileCanvases3(cols, opts)
	default:
		cvs, vp = profileCanvases3(cols, opts)
	}

	var lines [3][]string
	for i := range 3 {
		lines[i] = cvs[i].RenderLines(opts.UseColor)
	}

	primary := cols[opts.PrimaryIndex].Trace
	var sb strings.Builder
	sep := strings.Repeat("─", opts.ColW*3+6)
	writeCompareHeader(&sb, primary, opts, vp.MMPerDot, sep)

	fmt.Fprintf(&sb, "%s   %s   %s\n",
		padMetricCell(cols[0].Label, opts.ColW),
		padMetricCell(cols[1].Label, opts.ColW),
		padMetricCell(cols[2].Label, opts.ColW),
	)

	for r := range opts.ColH {
		fmt.Fprintf(&sb, "%s   %s   %s\n", lines[0][r], lines[1][r], lines[2][r])
	}

	writeCompareMetrics(&sb, cols, opts.ColW, opts.StatRowLabel, sep)
	if primary != nil {
		writeStrapStrips(&sb, primary, opts.ColW*3-2, opts.Cursor, opts.UseColor)
	}
	return sb.String()
}

// Figure renders the 3-column comparison: FEM reference | Active Model | Linear Twin.
func Figure(active, twin *physics.Trace, opts FigureOptions) string {
	h1 := "FEM REFERENCE"
	if active == nil || len(active.FEMMM) == 0 {
		h1 = "FEM (n/a for combo)"
	}
	opts.PrimaryIndex = 1
	opts.StatRowLabel = "RMSE"
	cols := [3]TraceColumn{
		{Label: h1, Trace: active, UseFEM: true, Color: ColorGreen},
		{Label: "NATUPY (ACTIVE)", Trace: active, Color: ColorCyan},
		{Label: "STRAP LINEARIZED", Trace: twin, Color: ColorAmber},
	}
	return Compare3(cols, opts)
}

func formatGarmentColumn(label string, tr *physics.Trace, basePtP float64, showDelta bool, col ColorCode) TraceColumn {
	_, _, ptp := tr.TipRangeMM()
	ptpText := fmt.Sprintf("%.1f mm (ref)", ptp)
	if showDelta && basePtP > 1e-9 {
		delta := (ptp - basePtP) / basePtP * 100.0
		ptpText = fmt.Sprintf("%.1f mm (%+.1f%%)", ptp, delta)
	}
	maxY, minY, _ := tr.TipRangeMM()
	asym := physics.AsymmetryIndex(maxY, minY)
	var statText string
	switch {
	case tr.Evidence == physics.EvidenceInterpolated && tr.IsDoubtful():
		statText = fmt.Sprintf("AI %+.2f [INTERP/DOUBT]", asym)
	case tr.Evidence == physics.EvidenceDoubtful || tr.Evidence == physics.EvidenceDoubtfulModel:
		statText = fmt.Sprintf("AI %+.2f [DOUBT]", asym)
	default:
		statText = fmt.Sprintf("AI %+.2f [%s]", asym, tr.Evidence)
	}
	return TraceColumn{
		Label:    label,
		Trace:    tr,
		Color:    col,
		PtPText:  ptpText,
		StatText: statText,
	}
}

// FigureGarment renders the 3-column NONE | BRA | SPORTS garment comparison lens.
func FigureGarment(res *physics.GarmentComparisonResult, opts FigureOptions) string {
	opts.PrimaryIndex = 0
	opts.LensLabel = "GARMENT"
	opts.StatRowLabel = "STAT"
	opts.Title = fmt.Sprintf("yure  GARMENT  %s mL / %s  (NONE vs BRA vs SPORTS)",
		physics.FormatVolume(res.VolumeML), res.Motion)
	cols := [3]TraceColumn{
		formatGarmentColumn("NONE", res.None, res.NonePtPMM, false, ColorCyan),
		formatGarmentColumn("BRA", res.Bra, res.NonePtPMM, true, ColorGreen),
		formatGarmentColumn("SPORTS", res.Sports, res.NonePtPMM, true, ColorAmber),
	}
	return Compare3(cols, opts)
}

func formatFPSColumn(label string, tr *physics.Trace, deltaPct float64, isRef bool, col ColorCode) TraceColumn {
	maxY, minY, ptp := tr.TipRangeMM()
	ptpText := fmt.Sprintf("%.1f mm (ref)", ptp)
	if !isRef {
		ptpText = fmt.Sprintf("%.1f mm (%+.1f%%)", ptp, deltaPct)
	}
	return TraceColumn{
		Label:    label,
		Trace:    tr,
		Color:    col,
		PtPText:  ptpText,
		StatText: fmt.Sprintf("AI %+.3f", physics.AsymmetryIndex(maxY, minY)),
	}
}

// FigureFPS renders the 3-column NATIVE | 60 FPS | 30 FPS input-resampling lens.
func FigureFPS(res *physics.FPSComparisonResult, opts FigureOptions) string {
	opts.PrimaryIndex = 0
	opts.LensLabel = "FPS"
	opts.StatRowLabel = "STAT"
	opts.Title = fmt.Sprintf("yure  FPS  %s mL / %s / %s  (%.0f vs 60 vs 30 fps)",
		physics.FormatVolume(res.VolumeML), res.Condition, res.Motion, res.NativeFPS)
	cols := [3]TraceColumn{
		formatFPSColumn(fmt.Sprintf("NATIVE (%.0ffps)", res.NativeFPS), res.Native, 0, true, ColorGreen),
		formatFPSColumn("60 FPS", res.FPS60, res.Delta60Pct, false, ColorCyan),
		formatFPSColumn("30 FPS", res.FPS30, res.Delta30Pct, false, ColorAmber),
	}
	return Compare3(cols, opts)
}

// FigurePhysBone renders the 3-column NatuPy vs amplitude-matched & phase-matched linear spring lens.
func FigurePhysBone(res *physics.PhysBoneComparisonResult, opts FigureOptions) string {
	opts.PrimaryIndex = 0
	opts.LensLabel = "PHYSBONE"
	opts.StatRowLabel = "TIMG"
	opts.Title = fmt.Sprintf("yure  PHYSBONE  %s mL / %s / %s  (AMP vs PHASE)",
		physics.FormatVolume(res.VolumeML), res.Condition, res.Motion)
	nMax, nMin, nPtP := res.NatuPy.TipRangeMM()
	_, _, aPtP := res.AmpMatched.TipRangeMM()
	_, _, pPtP := res.PhaseMatched.TipRangeMM()
	cols := [3]TraceColumn{
		{
			Label:    "NATUPY (ONE-SIDED)",
			Trace:    res.NatuPy,
			Color:    ColorGreen,
			PtPText:  fmt.Sprintf("%.1f mm (ref)", nPtP),
			StatText: fmt.Sprintf("AI %+.3f", physics.AsymmetryIndex(nMax, nMin)),
		},
		{
			Label:    fmt.Sprintf("PB AMP (k=%.1fx)", res.AmpKScale),
			Trace:    res.AmpMatched,
			Color:    ColorCyan,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", aPtP, res.AmpPtPRatio*100.0),
			StatText: fmt.Sprintf("lag %+.0fms", res.AmpLagMS),
		},
		{
			Label:    fmt.Sprintf("PB PHASE (k=%.1fx)", res.PhaseKScale),
			Trace:    res.PhaseMatched,
			Color:    ColorAmber,
			PtPText:  fmt.Sprintf("%.1f mm (%.0f%%)", pPtP, res.PhasePtPRatio*100.0),
			StatText: fmt.Sprintf("lag %+.0fms", res.PhaseLagMS),
		},
	}
	return Compare3(cols, opts)
}

func visibleLen(s string) int {
	return lipgloss.Width(s)
}

func truncatePlain(s string, maxW int) string {
	if maxW <= 0 || lipgloss.Width(s) <= maxW {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > maxW {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String()
}

func formatHeaderTime(primary *physics.Trace, opts FigureOptions) (tStr, shortTStr string) {
	if opts.Cursor < 0 && (opts.View.Mode == ViewProfile || opts.View.Mode == ViewMesh) {
		return "strobe MAX/MIN", "strobe"
	}
	if primary != nil && opts.Cursor >= 0 && opts.Cursor < len(primary.Frames) {
		return fmt.Sprintf("t=%.3fs (%d/%d)", primary.Frames[opts.Cursor].TimeSec, opts.Cursor+1, len(primary.Frames)),
			fmt.Sprintf("%d/%d", opts.Cursor+1, len(primary.Frames))
	}
	return "full-cycle", "cycle"
}

func formatHeaderTitle(primary *physics.Trace, opts FigureOptions, tStr, shortTStr string) string {
	badge := ""
	if primary != nil {
		badge = traceEvidenceBadge(primary, opts.UseColor)
	}
	if opts.Title != "" {
		full := opts.Title
		if badge != "" {
			full += "  " + badge
		}
		full += "  " + tStr
		if opts.MaxWidth > 0 && visibleLen(full) > opts.MaxWidth {
			return truncatePlain(opts.Title+" "+shortTStr, opts.MaxWidth)
		}
		return full
	}
	if primary == nil {
		return ""
	}
	title := fmt.Sprintf("yure  LAB  %s mL / %s / %s  %s  %s",
		physics.FormatVolume(primary.VolumeML), primary.Condition, primary.Motion, badge, tStr)
	if opts.MaxWidth > 0 && visibleLen(title) > opts.MaxWidth {
		return fmt.Sprintf("yure LAB %smL/%s/%s %s %s",
			physics.FormatVolume(primary.VolumeML), primary.Condition, primary.Motion, badge, shortTStr)
	}
	return title
}

func writeCompareHeader(sb *strings.Builder, primary *physics.Trace, opts FigureOptions, mmPerDot float64, sep string) {
	tStr, shortTStr := formatHeaderTime(primary, opts)
	title := formatHeaderTitle(primary, opts, tStr, shortTStr)
	scaleStr := fmt.Sprintf("scale: %.2f mm/dot (1:1 fixed)", mmPerDot)
	if opts.View.Mode == ViewOrbit && opts.View.Plane == PlanePhase {
		scaleStr = fmt.Sprintf("scale: y=%.2f mm/dot, vy=%.1f cm/s/dot", mmPerDot, mmPerDot)
	}
	sub := fmt.Sprintf("%s  |  %s", opts.View.Subtitle(opts.Cursor < 0), scaleStr)
	if primary != nil && primary.Interpolated {
		sub += "  |  " + interpRangeTag(true, primary.InterpLoML, primary.InterpHiML)
	}
	if opts.MaxWidth > 0 && visibleLen(sub) > opts.MaxWidth {
		sub = truncatePlain(fmt.Sprintf("%s | %s", opts.View.ShortLabel(), scaleStr), opts.MaxWidth)
	}
	sb.WriteString(title + "\n")
	sb.WriteString(sub + "\n")
	sb.WriteString(sep + "\n")
}

func formatPtPCell(col TraceColumn, colW int) string {
	if col.PtPText != "" {
		return col.PtPText
	}
	if col.Trace == nil {
		return labelNA
	}
	if col.UseFEM {
		_, _, fPtP, hasFEM := col.Trace.FEMTipRangeMM()
		if !hasFEM {
			return labelNA
		}
		return fmt.Sprintf("%.1f mm (ref)", fPtP)
	}
	_, _, ptp := col.Trace.TipRangeMM()
	_, _, fPtP, hasFEM := col.Trace.FEMTipRangeMM()
	if !hasFEM || fPtP <= 1e-9 {
		return fmt.Sprintf("%.1f mm", ptp)
	}
	delta := (ptp - fPtP) / fPtP * 100.0
	long := fmt.Sprintf("%.1f mm (vs FEM %+.1f%%)", ptp, delta)
	if lipgloss.Width(long) <= colW {
		return long
	}
	return fmt.Sprintf("%.1fmm (FEM %+.1f%%)", ptp, delta)
}

func formatStatCell(col TraceColumn) string {
	if col.StatText != "" {
		return col.StatText
	}
	if col.Trace == nil {
		return labelNA
	}
	if col.UseFEM {
		if len(col.Trace.FEMMM) == 0 {
			return labelNA
		}
		return "reference"
	}
	maxY, minY, _ := col.Trace.TipRangeMM()
	aiVal := physics.AsymmetryIndex(maxY, minY)
	if rmse, hasFEM := col.Trace.RMSE19MM(); hasFEM {
		return fmt.Sprintf("%.2f mm (AI %+.2f)", rmse, aiVal)
	}
	return fmt.Sprintf("AI %+.3f", aiVal)
}

func formatRangeCell(col TraceColumn) string {
	if col.Trace == nil {
		return labelNA
	}
	if col.UseFEM {
		fMax, fMin, _, hasFEM := col.Trace.FEMTipRangeMM()
		if !hasFEM {
			return labelNA
		}
		return fmt.Sprintf("%+.0f / %+.0f mm", fMax, fMin)
	}
	mx, mn, _ := col.Trace.TipRangeMM()
	return fmt.Sprintf("%+.0f / %+.0f mm", mx, mn)
}

func writeCompareMetrics(sb *strings.Builder, cols [3]TraceColumn, colW int, statLabel, sep string) {
	firstW := max(1, colW-7)
	fmt.Fprintf(sb, "N3 y   %s   %s   %s\n",
		padMetricCell(formatRangeCell(cols[0]), firstW),
		padMetricCell(formatRangeCell(cols[1]), colW),
		padMetricCell(formatRangeCell(cols[2]), colW),
	)
	fmt.Fprintf(sb, "PtP    %s   %s   %s\n",
		padMetricCell(formatPtPCell(cols[0], firstW), firstW),
		padMetricCell(formatPtPCell(cols[1], colW), colW),
		padMetricCell(formatPtPCell(cols[2], colW), colW),
	)
	fmt.Fprintf(sb, "%-4s   %s   %s   %s\n",
		statLabel,
		padMetricCell(formatStatCell(cols[0]), firstW),
		padMetricCell(formatStatCell(cols[1]), colW),
		padMetricCell(formatStatCell(cols[2]), colW),
	)
	sb.WriteString(sep + "\n")
}

func writeStrapStrips(sb *strings.Builder, active *physics.Trace, stripW, cursor int, useColor bool) {
	yVals := make([]float64, len(active.Frames))
	for i, fr := range active.Frames {
		yVals[i] = fr.DispMM[physics.TipIndex][1]
	}
	fmt.Fprintf(sb, "N3 y   %s\n", Sparkline(yVals, stripW, cursor, useColor))

	topStraps, peaks := active.TopActiveStraps(4)
	globalMax := slices.Max(peaks[:])
	if len(topStraps) == 0 {
		sb.WriteString("STRAPS (inactive: strap mode = " + active.Parts.Strap.String() + ")\n")
		return
	}
	for _, sIdx := range topStraps {
		sVals := make([]float64, len(active.Frames))
		for i, fr := range active.Frames {
			sVals[i] = fr.Straps[sIdx]
		}
		fmt.Fprintf(sb, "S%02d    %s\n", sIdx+1, TensionStrip(sVals, globalMax, stripW, cursor, useColor))
	}
}

// Fold renders the half-cycle overlay (upward vs mirrored downward) to expose asymmetry directly.
func Fold(res *physics.FoldResult, cols, rows int, useColor bool) string {
	if cols <= 0 {
		cols = 58
	}
	if rows <= 0 {
		rows = 12
	}
	minVal, maxVal := 0.0, 0.0
	for i := range res.UpMM {
		minVal = min(minVal, res.UpMM[i], res.DownMirror[i])
		maxVal = max(maxVal, res.UpMM[i], res.DownMirror[i])
	}
	if maxVal-minVal < 1.0 {
		maxVal = max(maxVal, 1.0)
	}
	pad := 0.1 * (maxVal - minVal)
	if maxVal > 0 {
		maxVal += pad
	}
	if minVal < 0 {
		minVal -= pad
	}
	span := maxVal - minVal

	cv := NewBrailleCanvas(cols, rows)
	wDots := float64(cv.WidthDots() - 2)
	hDots := float64(cv.HeightDots() - 2)
	toXY := func(deg, mm float64) (int, int) {
		x := int(math.Round(1 + (deg/180.0)*wDots))
		y := int(math.Round(1 + ((maxVal-mm)/span)*hDots))
		return x, y
	}
	_, y0 := toXY(0, 0)
	for x := 0; x < cv.WidthDots(); x += 3 {
		cv.SetDot(x, y0, ColorGrid, 1)
	}
	for i := 1; i < len(res.PhaseDeg); i++ {
		x0, ya0 := toXY(res.PhaseDeg[i-1], res.UpMM[i-1])
		x1, ya1 := toXY(res.PhaseDeg[i], res.UpMM[i])
		cv.DrawLine(x0, ya0, x1, ya1, ColorCyan, 4)

		xb0, yb0 := toXY(res.PhaseDeg[i-1], res.DownMirror[i-1])
		xb1, yb1 := toXY(res.PhaseDeg[i], res.DownMirror[i])
		cv.DrawLine(xb0, yb0, xb1, yb1, ColorAmber, 3)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "yure  FOLD (Half-Cycle Overlay)  %s mL / %s / axis=%s  %.2f Hz  %.1f m/s²  %s%s\n",
		physics.FormatVolume(res.VolumeML), res.Condition, res.Axis, res.FreqHz, res.AmpMS2,
		evidenceBadge(evOrModel(res.Evidence), useColor),
		interpHeaderNote(res.Interpolated, res.InterpLoML, res.InterpHiML))
	fmt.Fprintf(&sb, "%s upward (+0..180 deg)   %s mirrored downward (-180..360 deg)\n",
		colorWrap(ColorCyan, "━━", useColor), colorWrap(ColorAmber, "━━", useColor))
	sb.WriteString(strings.Repeat("─", cols+11) + "\n")

	zeroRow := min(rows-1, max(0, y0/4))
	lines := cv.RenderLines(useColor)
	for r, line := range lines {
		switch {
		case r == 0:
			fmt.Fprintf(&sb, "%6.1f │ %s\n", maxVal, line)
		case r == rows-1:
			fmt.Fprintf(&sb, "%6.1f │ %s\n", minVal, line)
		case r == zeroRow:
			fmt.Fprintf(&sb, "%6.1f │ %s\n", 0.0, line)
		case zeroRow == rows-1 && r == rows/2:
			val := maxVal - span*float64(r)/float64(rows-1)
			fmt.Fprintf(&sb, "%6.1f │ %s\n", val, line)
		default:
			fmt.Fprintf(&sb, "       │ %s\n", line)
		}
	}
	sb.WriteString("       └" + strings.Repeat("─", cols) + "\n")
	fmt.Fprintf(&sb, "         0 deg%*s90 deg%*s180 deg\n\n", cols/2-10, "", cols/2-11, "")
	sb.WriteString("  Model        Upper [mm]   Lower [mm]   AI = (U-D)/(U+D)   Mean Gap\n")
	fmt.Fprintf(&sb, "  NatuPy       %+8.2f     %+8.2f     %+8.3f           %.2f mm\n",
		res.MaxUpMM, -res.MaxDownMM, res.AI, res.MeanGapMM)
	fmt.Fprintf(&sb, "  Linear Twin  %+8.2f     %+8.2f     %+8.3f\n",
		res.LinearUpMM, -res.LinearDown, res.LinearAI)
	return sb.String()
}

func sweepCellText(norm float64, isRidge, useColor bool) string {
	if isRidge {
		return colorWrap(ColorWhite, "★ ", useColor)
	}
	ch := string(densityChars[quantizeLevel(norm, len(densityChars))])
	pair := ch + ch
	switch {
	case norm > 0.75:
		return colorWrap(ColorRed, pair, useColor)
	case norm > 0.45:
		return colorWrap(ColorAmber, pair, useColor)
	case norm > 0.2:
		return colorWrap(ColorCyan, pair, useColor)
	default:
		return colorWrap(ColorDim, pair, useColor)
	}
}

func closestFreqIdx(freqs []float64, target float64) int {
	if len(freqs) == 0 {
		return -1
	}
	bestIdx := 0
	bestDiff := math.Abs(freqs[0] - target)
	for i := 1; i < len(freqs); i++ {
		if d := math.Abs(freqs[i] - target); d < bestDiff {
			bestDiff = d
			bestIdx = i
		}
	}
	return bestIdx
}

func writeSweepAxis(sb *strings.Builder, freqs []float64, f1Hz float64, hasF1, useColor bool) {
	sb.WriteString("           └" + strings.Repeat("─", len(freqs)*2+1) + "\n")
	sb.WriteString("       Hz    ")
	for fi, f := range freqs {
		if fi%4 == 0 {
			fmt.Fprintf(sb, "%-8s", fmt.Sprintf("%.1fHz", f))
		}
	}
	sb.WriteString("\n      BPM    ")
	for fi, f := range freqs {
		if fi%4 == 0 {
			fmt.Fprintf(sb, "%-8s", fmt.Sprintf("%.0f", physics.HzToBPM(f)))
		}
	}
	sb.WriteString("\n     BAND    ")
	f1Idx := -1
	if hasF1 {
		f1Idx = closestFreqIdx(freqs, f1Hz)
	}
	targetIdx := closestFreqIdx(freqs, runTargetHz)
	for fi, f := range freqs {
		inBand := f >= runBandLowHz-1e-9 && f <= runBandHighHz+1e-9
		isF1 := fi == f1Idx
		isTarget := fi == targetIdx
		switch {
		case isF1 && isTarget:
			sb.WriteString(colorWrap(ColorRed, "▲★", useColor))
		case isF1:
			sb.WriteString(colorWrap(ColorCyan, "▲ ", useColor))
		case isTarget && inBand:
			sb.WriteString(colorWrap(ColorAmber, "★═", useColor))
		case inBand:
			sb.WriteString(colorWrap(ColorGreen, "══", useColor))
		default:
			sb.WriteString("  ")
		}
	}
	sb.WriteString("  (══ RUN 162–180 BPM, ★168, ▲f₁)\n")
}

// Sweep renders the 2D (amplitude x frequency) nonlinear resonance heatmap with Hz/BPM axis,
// RUN 162-180 BPM (★168) band, and rest eigenfrequency f₁ marker.
func Sweep(sm *physics.SweepMap, useColor bool) string {
	maxGain := 0.0
	for _, row := range sm.Grid {
		for _, cell := range row {
			maxGain = max(maxGain, cell.Gain)
		}
	}
	if maxGain < 1e-9 {
		maxGain = 1.0
	}

	natFreqs, nfErr := physics.NaturalFrequencies(sm.VolumeML, sm.Condition)
	hasF1 := nfErr == nil && len(natFreqs) > 0
	f1Hz := 0.0
	if hasF1 {
		f1Hz = natFreqs[0]
	}

	var sb strings.Builder
	interpNote := ""
	if sm.Interpolated {
		interpNote = "  (" + interpRangeTag(true, sm.InterpLoML, sm.InterpHiML) + ")"
	}
	fmt.Fprintf(&sb, "yure  SWEEP (Nonlinear Resonance Map)  %s mL / %s / axis=%s  %s%s\n",
		physics.FormatVolume(sm.VolumeML), sm.Condition, sm.Axis, evidenceBadge(evOrModel(sm.Evidence), useColor), interpNote)
	fmt.Fprintf(&sb, "Color/density = Gain [mm / (m/s²)]   %s = peak frequency ridge per amplitude\n",
		colorWrap(ColorWhite, "★", useColor))
	if hasF1 && len(natFreqs) >= 2 {
		fmt.Fprintf(&sb, "Natural modes (K_rest): f₁ = %.2f Hz (%.0f BPM), f₂ = %.2f Hz (%.0f BPM)  |  RUN 162–180 BPM (★168)\n",
			natFreqs[0], physics.HzToBPM(natFreqs[0]), natFreqs[1], physics.HzToBPM(natFreqs[1]))
	}
	sb.WriteString(strings.Repeat("─", len(sm.Freqs)*2+28) + "\n")

	for ai, amp := range slices.Backward(sm.Amps) {
		ridgeFi := sm.RidgeIdx[ai]
		fmt.Fprintf(&sb, "%5.1f m/s² │ ", amp)
		for fi, cell := range sm.Grid[ai] {
			sb.WriteString(sweepCellText(cell.Gain/maxGain, fi == ridgeFi, useColor))
		}
		peak := sm.Grid[ai][ridgeFi]
		fmt.Fprintf(&sb, " │ peak %4.2fHz  gain %5.1f  AI %+.2f\n", peak.FreqHz, peak.Gain, peak.AI)
	}
	writeSweepAxis(&sb, sm.Freqs, f1Hz, hasF1, useColor)
	return sb.String()
}

func sweepDiffCell(deltaPct float64, useColor bool) string {
	switch {
	case deltaPct <= -50:
		return colorWrap(ColorGreen, "==", useColor)
	case deltaPct <= -25:
		return colorWrap(ColorCyan, "--", useColor)
	case deltaPct <= -5:
		return colorWrap(ColorBlue, "- ", useColor)
	case deltaPct < 5:
		return colorWrap(ColorDim, ". ", useColor)
	case deltaPct < 25:
		return colorWrap(ColorAmber, "+ ", useColor)
	default:
		return colorWrap(ColorRed, "++", useColor)
	}
}

// SweepDiff renders multi-axis garment suppression heatmaps (ΔGain % = compare vs base).
func SweepDiff(sd *physics.SweepDiffMap, useColor bool) string {
	var sb strings.Builder
	interpNote := ""
	if sd.Interpolated {
		interpNote = "  (" + interpRangeTag(true, sd.InterpLoML, sd.InterpHiML) + ")"
	}
	fmt.Fprintf(&sb, "yure  SWEEP DIFF (Garment Axis Suppression)  %s mL  %s vs %s  %s%s\n",
		physics.FormatVolume(sd.VolumeML), sd.CompareCond, sd.BaseCond, evidenceBadge(evOrModel(sd.Evidence), useColor), interpNote)
	sb.WriteString("ΔGain% = (compare - base) / base × 100  |  == ≤-50%  -- ≤-25%  - ≤-5%  . ±5%  + <+25%  ++ ≥+25%\n")

	baseNF, bErr := physics.NaturalFrequencies(sd.VolumeML, sd.BaseCond)
	cmpNF, cErr := physics.NaturalFrequencies(sd.VolumeML, sd.CompareCond)
	if bErr == nil && cErr == nil && len(baseNF) > 0 && len(cmpNF) > 0 {
		fmt.Fprintf(&sb, "Natural f₁ shift: %s %.2f Hz (%.0f BPM) → %s %.2f Hz (%.0f BPM)\n",
			sd.BaseCond, baseNF[0], physics.HzToBPM(baseNF[0]),
			sd.CompareCond, cmpNF[0], physics.HzToBPM(cmpNF[0]))
	}
	sep := strings.Repeat("─", len(sd.Freqs)*2+30)

	for _, ax := range sd.Axes {
		sb.WriteString(sep + "\n")
		fmt.Fprintf(&sb, "AXIS %s  (min %+.1f%%, mean %+.1f%%, max %+.1f%%)\n",
			strings.ToUpper(ax.Axis), ax.MinDeltaPct, ax.MeanDeltaPct, ax.MaxDeltaPct)
		for ai, amp := range slices.Backward(sd.Amps) {
			row := ax.DeltaGainPct[ai]
			rMin := slices.Min(row)
			rMax := slices.Max(row)
			fmt.Fprintf(&sb, "%5.1f m/s² │ ", amp)
			for _, d := range row {
				sb.WriteString(sweepDiffCell(d, useColor))
			}
			fmt.Fprintf(&sb, " │ %+5.0f%%..%+5.0f%%\n", rMin, rMax)
		}
	}
	hasCmpF1 := cErr == nil && len(cmpNF) > 0
	cmpF1 := 0.0
	if hasCmpF1 {
		cmpF1 = cmpNF[0]
	}
	writeSweepAxis(&sb, sd.Freqs, cmpF1, hasCmpF1, useColor)
	return sb.String()
}

// PointMap19 displays the 2-5-5-5-2 surface layout with per-point vertical displacement (mm).
func PointMap19(fr physics.FrameData, useColor bool) string {
	rows := [][]int{
		{0, 1},
		{2, 3, 4, 5, 6},
		{7, 8, 9, 10, 11},
		{12, 13, 14, 15, 16},
		{17, 18},
	}
	var sb strings.Builder
	sb.WriteString("19-POINT SURFACE MAP (2-5-5-5-2, dy [mm])\n")
	for _, r := range rows {
		if len(r) == 2 {
			sb.WriteString("         ")
		}
		for _, idx := range r {
			dy := fr.DispMM[idx][1]
			cell := fmt.Sprintf("%+6.1f", dy)
			col := ColorDim
			switch {
			case dy > 15:
				col = ColorCyan
			case dy < -10:
				col = ColorAmber
			case math.Abs(dy) > 3:
				col = ColorWhite
			}
			sb.WriteString(colorWrap(col, cell, useColor))
		}
		sb.WriteString("\n")
	}
	return sb.String()
}
