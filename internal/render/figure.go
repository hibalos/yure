package render

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hibalos/yure/internal/physics"
)

// FigureOptions configures a 3-column scientific comparison figure.
type FigureOptions struct {
	View     ViewSpec
	Cursor   int  // < 0 for static strobe/full-cycle; >= 0 for live frame
	ColW     int  // character columns per panel (defaults to 24)
	ColH     int  // character rows per panel (defaults to 12)
	MaxWidth int  // optional max display width for header/subtitle lines (0 = unlimited)
	UseColor bool // emit ANSI 256-color escapes
}

func extractOrbitSeries(tr *physics.Trace, plane ViewPlane, useFEM bool) [][2]float64 {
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

func orbitCanvases(active, twin *physics.Trace, opts FigureOptions) (cvFEM, cvAct, cvTwin *BrailleCanvas, vp Viewport) {
	femPts := extractOrbitSeries(active, opts.View.Plane, true)
	actPts := extractOrbitSeries(active, opts.View.Plane, false)
	twinPts := extractOrbitSeries(twin, opts.View.Plane, false)

	vp = FitUniformViewport(opts.ColW, opts.ColH, femPts, actPts, twinPts)
	cvFEM = NewBrailleCanvas(opts.ColW, opts.ColH)
	cvAct = NewBrailleCanvas(opts.ColW, opts.ColH)
	cvTwin = NewBrailleCanvas(opts.ColW, opts.ColH)
	vp.DrawAxes(cvFEM)
	vp.DrawAxes(cvAct)
	vp.DrawAxes(cvTwin)
	cyclic := isCyclicMotion(active.Motion)
	if len(femPts) > 0 {
		vp.DrawTrajectoryCycle(cvFEM, femPts, ColorGreen, opts.Cursor, cyclic)
	}
	vp.DrawTrajectoryCycle(cvAct, actPts, ColorCyan, opts.Cursor, cyclic)
	vp.DrawTrajectoryCycle(cvTwin, twinPts, ColorAmber, opts.Cursor, cyclic)
	return cvFEM, cvAct, cvTwin, vp
}

func evidenceBadge(ev physics.EvidenceLevel, useColor bool) string {
	switch ev {
	case physics.EvidenceFEM:
		return colorWrap(ColorGreen, "[FEM]", useColor)
	case physics.EvidenceDoubtful:
		return colorWrap(ColorRed, "[DOUBTFUL]", useColor)
	case physics.EvidenceDoubtfulModel:
		return colorWrap(ColorRed, "[DOUBTFUL FEM + MODEL]", useColor)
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
	return opts
}

// Figure renders the 3-column comparison: FEM reference | Active Model | Linear Twin
// with fixed mm/dot 1:1 scale, N3 y waveform, and top active strap tension strips.
func Figure(active, twin *physics.Trace, opts FigureOptions) string {
	opts = normalizeFigureOptions(opts)

	var cvFEM, cvAct, cvTwin *BrailleCanvas
	var vp Viewport
	switch opts.View.Mode {
	case ViewMesh:
		cvFEM, cvAct, cvTwin, vp = meshCanvases(active, twin, opts)
	case ViewOrbit:
		cvFEM, cvAct, cvTwin, vp = orbitCanvases(active, twin, opts)
	case ViewProfile:
		cvFEM, cvAct, cvTwin, vp = profileCanvases(active, twin, opts)
	default:
		cvFEM, cvAct, cvTwin, vp = profileCanvases(active, twin, opts)
	}

	lFEM := cvFEM.RenderLines(opts.UseColor)
	lAct := cvAct.RenderLines(opts.UseColor)
	lTwin := cvTwin.RenderLines(opts.UseColor)

	var sb strings.Builder
	sep := strings.Repeat("─", opts.ColW*3+6)
	writeFigureHeader(&sb, active, opts, vp.MMPerDot, sep)

	h1 := "FEM REFERENCE"
	if len(active.FEMMM) == 0 {
		h1 = "FEM (n/a for combo)"
	}
	fmt.Fprintf(&sb, "%-*s   %-*s   %-*s\n", opts.ColW, h1, opts.ColW, "NATUPY (ACTIVE)", opts.ColW, "STRAP LINEARIZED")

	for r := range opts.ColH {
		fmt.Fprintf(&sb, "%s   %s   %s\n", lFEM[r], lAct[r], lTwin[r])
	}

	writeFigureMetrics(&sb, active, twin, opts.ColW, sep)
	writeStrapStrips(&sb, active, opts.ColW*3-2, opts.Cursor, opts.UseColor)
	return sb.String()
}

func visibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		if r == '\x1b' {
			inEsc = true
			continue
		}
		n++
	}
	return n
}

func truncatePlain(s string, maxW int) string {
	if maxW <= 0 || len([]rune(s)) <= maxW {
		return s
	}
	return string([]rune(s)[:maxW])
}

func writeFigureHeader(sb *strings.Builder, active *physics.Trace, opts FigureOptions, mmPerDot float64, sep string) {
	tStr := "full-cycle"
	shortTStr := "cycle"
	if opts.Cursor < 0 && (opts.View.Mode == ViewProfile || opts.View.Mode == ViewMesh) {
		tStr = "strobe MAX/MIN"
		shortTStr = "strobe"
	} else if opts.Cursor >= 0 && opts.Cursor < len(active.Frames) {
		tStr = fmt.Sprintf("t=%.3fs (%d/%d)", active.Frames[opts.Cursor].TimeSec, opts.Cursor+1, len(active.Frames))
		shortTStr = fmt.Sprintf("%d/%d", opts.Cursor+1, len(active.Frames))
	}
	badge := evidenceBadge(active.Evidence, opts.UseColor)
	title := fmt.Sprintf("yure  LAB  %s mL / %s / %s  %s  %s",
		physics.FormatVolume(active.VolumeML), active.Condition, active.Motion, badge, tStr)
	if opts.MaxWidth > 0 && visibleLen(title) > opts.MaxWidth {
		title = fmt.Sprintf("yure LAB %smL/%s/%s %s %s",
			physics.FormatVolume(active.VolumeML), active.Condition, active.Motion, badge, shortTStr)
	}
	scaleStr := fmt.Sprintf("scale: %.2f mm/dot (1:1 fixed)", mmPerDot)
	if opts.View.Mode == ViewOrbit && opts.View.Plane == PlanePhase {
		scaleStr = fmt.Sprintf("scale: y=%.2f mm/dot, vy=%.1f cm/s/dot", mmPerDot, mmPerDot)
	}
	sub := fmt.Sprintf("%s  |  %s", opts.View.Subtitle(opts.Cursor < 0), scaleStr)
	if opts.MaxWidth > 0 && visibleLen(sub) > opts.MaxWidth {
		sub = truncatePlain(fmt.Sprintf("%s | %s", opts.View.ShortLabel(), scaleStr), opts.MaxWidth)
	}
	sb.WriteString(title + "\n")
	sb.WriteString(sub + "\n")
	sb.WriteString(sep + "\n")
}

func writeFigureMetrics(sb *strings.Builder, active, twin *physics.Trace, colW int, sep string) {
	fMax, fMin, _, hasFEM := active.FEMTipRangeMM()
	aMax, aMin, _ := active.TipRangeMM()
	tMax, tMin, _ := twin.TipRangeMM()
	aRMSE, hasARMSE := active.RMSE19MM()
	tRMSE, hasTRMSE := twin.RMSE19MM()

	m1, r1 := "n/a", "n/a"
	if hasFEM {
		m1 = fmt.Sprintf("%+.0f / %+.0f mm", fMax, fMin)
		r1 = "reference"
	}
	m2 := fmt.Sprintf("%+.0f / %+.0f mm", aMax, aMin)
	r2 := fmt.Sprintf("AI %+.3f", physics.AsymmetryIndex(aMax, aMin))
	if hasARMSE {
		r2 = fmt.Sprintf("%.2f mm (AI %+.2f)", aRMSE, physics.AsymmetryIndex(aMax, aMin))
	}
	m3 := fmt.Sprintf("%+.0f / %+.0f mm", tMax, tMin)
	r3 := fmt.Sprintf("AI %+.3f", physics.AsymmetryIndex(tMax, tMin))
	if hasTRMSE {
		r3 = fmt.Sprintf("%.2f mm (AI %+.2f)", tRMSE, physics.AsymmetryIndex(tMax, tMin))
	}
	fmt.Fprintf(sb, "N3 y   %-*s   %-*s   %-*s\n", colW-7, m1, colW, m2, colW, m3)
	fmt.Fprintf(sb, "RMSE   %-*s   %-*s   %-*s\n", colW-7, r1, colW, r2, colW, r3)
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
	fmt.Fprintf(&sb, "yure  FOLD (Half-Cycle Overlay)  %s mL / %s / axis=%s  %.2f Hz  %.1f m/s²  %s\n",
		physics.FormatVolume(res.VolumeML), res.Condition, res.Axis, res.FreqHz, res.AmpMS2,
		evidenceBadge(physics.EvidenceModel, useColor))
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

// Sweep renders the 2D (amplitude x frequency) nonlinear resonance heatmap with peak ridge markers.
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

	var sb strings.Builder
	fmt.Fprintf(&sb, "yure  SWEEP (Nonlinear Resonance Map)  %s mL / %s / axis=%s  %s\n",
		physics.FormatVolume(sm.VolumeML), sm.Condition, sm.Axis, evidenceBadge(physics.EvidenceModel, useColor))
	fmt.Fprintf(&sb, "Color/density = Gain [mm / (m/s²)]   %s = peak frequency ridge per amplitude\n",
		colorWrap(ColorWhite, "★", useColor))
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
	sb.WriteString("           └" + strings.Repeat("─", len(sm.Freqs)*2+1) + "\n")
	sb.WriteString("             ")
	for fi, f := range sm.Freqs {
		if fi%4 == 0 {
			fmt.Fprintf(&sb, "%-8s", fmt.Sprintf("%.1fHz", f))
		}
	}
	sb.WriteString("\n")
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
