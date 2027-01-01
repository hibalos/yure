package render

import (
	"fmt"
	"math"
	"strings"

	"github.com/hibalos/yure/internal/physics"
)

// ViewPlane selects which 2D projection is plotted in 3-column comparison views.
type ViewPlane string

const (
	PlaneFront ViewPlane = "front" // X-Y
	PlaneSide  ViewPlane = "side"  // Z-Y
	PlanePhase ViewPlane = "phase" // Y vs Vy
)

func extractSeries(tr *physics.Trace, plane ViewPlane, useFEM bool) [][2]float64 {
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
				prev := i - 1
				if prev < 0 {
					prev = 0
				}
				next := i + 1
				if next >= len(tr.FEMMM) {
					next = len(tr.FEMMM) - 1
				}
				vy := (tr.FEMMM[next][physics.TipIndex][1] - tr.FEMMM[prev][physics.TipIndex][1]) / (float64(next-prev) * tr.DT)
				out[i] = [2]float64{tip[1], vy / 10.0} // scale Vy so aspect fits nicely
			default:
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
		default:
			out[i] = [2]float64{tip[0], tip[1]}
		}
	}
	return out
}

func planeLabel(plane ViewPlane) string {
	switch plane {
	case PlaneSide:
		return "SIDE z-y (anterior-up)"
	case PlanePhase:
		return "PHASE y-vy (mm vs cm/s)"
	default:
		return "FRONT x-y (left-up)"
	}
}

func evidenceBadge(ev physics.EvidenceLevel, useColor bool) string {
	switch ev {
	case physics.EvidenceFEM:
		return colorWrap(ColorGreen, "[FEM]", useColor)
	case physics.EvidenceDoubtful:
		return colorWrap(ColorRed, "[DOUBTFUL]", useColor)
	default:
		return colorWrap(ColorAmber, "[MODEL]", useColor)
	}
}

// RenderFig3Col renders the flagship 3-column comparison: FEM reference | Active Model | Linear Twin
// with fixed mm/dot 1:1 scale, N3 y waveform, and top active strap tension strips.
func RenderFig3Col(active, twin *physics.Trace, plane ViewPlane, cursor int, colW, colH int, useColor bool) string {
	if colW <= 0 {
		colW = 24
	}
	if colH <= 0 {
		colH = 11
	}

	femPts := extractSeries(active, plane, true)
	actPts := extractSeries(active, plane, false)
	twinPts := extractSeries(twin, plane, false)

	vp := FitUniformViewport(colW, colH, femPts, actPts, twinPts)

	cvFEM := NewBrailleCanvas(colW, colH)
	cvAct := NewBrailleCanvas(colW, colH)
	cvTwin := NewBrailleCanvas(colW, colH)
	vp.DrawAxes(cvFEM)
	vp.DrawAxes(cvAct)
	vp.DrawAxes(cvTwin)
	if len(femPts) > 0 {
		vp.DrawTrajectory(cvFEM, femPts, ColorGreen, cursor)
	}
	vp.DrawTrajectory(cvAct, actPts, ColorCyan, cursor)
	vp.DrawTrajectory(cvTwin, twinPts, ColorAmber, cursor)

	lFEM := cvFEM.RenderLines(useColor)
	lAct := cvAct.RenderLines(useColor)
	lTwin := cvTwin.RenderLines(useColor)

	var sb strings.Builder
	sep := strings.Repeat("─", colW*3+6)

	// Header
	tStr := "full-cycle"
	if cursor >= 0 && cursor < len(active.Frames) {
		tStr = fmt.Sprintf("t=%.3fs (%d/%d)", active.Frames[cursor].TimeSec, cursor+1, len(active.Frames))
	}
	fmt.Fprintf(&sb, "yure  LAB  %s mL / %s / %s  %s  %s\n",
		physics.FormatVolume(active.VolumeML), active.Condition, active.Motion,
		evidenceBadge(active.Evidence, useColor), tStr)
	fmt.Fprintf(&sb, "%s  |  scale: %.2f mm/dot (1:1 fixed)\n", planeLabel(plane), vp.MMPerDot)
	sb.WriteString(sep + "\n")

	// Column headers
	h1 := "FEM REFERENCE"
	if len(femPts) == 0 {
		h1 = "FEM (n/a for combo)"
	}
	h2 := "NATUPY (ACTIVE)"
	h3 := "LINEAR TWIN (NO STRAP)"
	fmt.Fprintf(&sb, "%-*s   %-*s   %-*s\n", colW, h1, colW, h2, colW, h3)

	for r := 0; r < colH; r++ {
		fmt.Fprintf(&sb, "%s   %s   %s\n", lFEM[r], lAct[r], lTwin[r])
	}

	// Metrics row
	fMax, fMin, _, hasFEM := active.FEMTipRangeMM()
	aMax, aMin, _ := active.TipRangeMM()
	tMax, tMin, _ := twin.TipRangeMM()
	aRMSE, hasARMSE := active.RMSE19MM()
	tRMSE, hasTRMSE := twin.RMSE19MM()

	m1 := "n/a"
	r1 := "n/a"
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
	fmt.Fprintf(&sb, "N3 y   %-*s   %-*s   %-*s\n", colW-7, m1, colW, m2, colW, m3)
	fmt.Fprintf(&sb, "RMSE   %-*s   %-*s   %-*s\n", colW-7, r1, colW, r2, colW, r3)
	sb.WriteString(sep + "\n")

	// Time-aligned N3.y sparkline and top active straps
	stripW := colW*3 - 2
	yVals := make([]float64, len(active.Frames))
	for i, fr := range active.Frames {
		yVals[i] = fr.DispMM[physics.TipIndex][1]
	}
	fmt.Fprintf(&sb, "N3 y   %s\n", Sparkline(yVals, stripW, cursor, useColor))

	topStraps, peaks := active.TopActiveStraps(4)
	globalMax := 0.0
	for _, p := range peaks {
		if p > globalMax {
			globalMax = p
		}
	}
	if len(topStraps) == 0 {
		sb.WriteString("STRAPS (inactive: strap mode = " + active.Parts.Strap.String() + ")\n")
	} else {
		for _, sIdx := range topStraps {
			sVals := make([]float64, len(active.Frames))
			for i, fr := range active.Frames {
				sVals[i] = fr.Straps[sIdx]
			}
			fmt.Fprintf(&sb, "S%02d    %s\n", sIdx+1, TensionStrip(sVals, globalMax, stripW, cursor, useColor))
		}
	}
	return sb.String()
}

// RenderFold renders the half-cycle overlay (upward vs mirrored downward) to expose asymmetry directly.
func RenderFold(res *physics.FoldResult, cols, rows int, useColor bool) string {
	if cols <= 0 {
		cols = 58
	}
	if rows <= 0 {
		rows = 12
	}
	maxVal := 1.0
	for i := range res.UpMM {
		if math.Abs(res.UpMM[i]) > maxVal {
			maxVal = math.Abs(res.UpMM[i])
		}
		if math.Abs(res.DownMirror[i]) > maxVal {
			maxVal = math.Abs(res.DownMirror[i])
		}
	}
	maxVal *= 1.1

	cv := NewBrailleCanvas(cols, rows)
	wDots := float64(cv.WidthDots() - 2)
	hDots := float64(cv.HeightDots() - 2)
	toXY := func(deg, mm float64) (int, int) {
		x := int(math.Round(1 + (deg/180.0)*wDots))
		y := int(math.Round(1 + (1.0-mm/maxVal)*hDots))
		return x, y
	}
	// Baseline y=0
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
	sb.WriteString(strings.Repeat("─", cols+10) + "\n")

	lines := cv.RenderLines(useColor)
	for r, line := range lines {
		val := maxVal * (1.0 - float64(r)/float64(rows-1))
		if r == 0 || r == rows/2 || r == rows-1 {
			fmt.Fprintf(&sb, "%5.1f │ %s\n", val, line)
		} else {
			fmt.Fprintf(&sb, "      │ %s\n", line)
		}
	}
	sb.WriteString("      └" + strings.Repeat("─", cols) + "\n")
	fmt.Fprintf(&sb, "        0 deg%*s90 deg%*s180 deg\n\n", cols/2-10, "", cols/2-11, "")
	fmt.Fprintf(&sb, "  Model        Upper [mm]   Lower [mm]   AI = (U-D)/(U+D)   Mean Gap\n")
	fmt.Fprintf(&sb, "  NatuPy       %+8.2f     %+8.2f     %+8.3f           %.2f mm\n",
		res.MaxUpMM, -res.MaxDownMM, res.AI, res.MeanGapMM)
	fmt.Fprintf(&sb, "  Linear Twin  %+8.2f     %+8.2f     %+8.3f\n",
		res.LinearUpMM, -res.LinearDown, res.LinearAI)
	return sb.String()
}

// RenderSweep renders the 2D (amplitude x frequency) nonlinear resonance heatmap with peak ridge markers.
func RenderSweep(sm *physics.SweepMap, useColor bool) string {
	maxGain := 0.0
	for _, row := range sm.Grid {
		for _, cell := range row {
			if cell.Gain > maxGain {
				maxGain = cell.Gain
			}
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

	// Render highest amplitude at top
	for ai := len(sm.Amps) - 1; ai >= 0; ai-- {
		amp := sm.Amps[ai]
		ridgeFi := sm.RidgeIdx[ai]
		fmt.Fprintf(&sb, "%5.1f m/s² │ ", amp)
		for fi, cell := range sm.Grid[ai] {
			norm := cell.Gain / maxGain
			level := int(math.Round(norm * float64(len(densityChars)-1)))
			if level < 0 {
				level = 0
			}
			if level >= len(densityChars) {
				level = len(densityChars) - 1
			}
			if fi == ridgeFi {
				sb.WriteString(colorWrap(ColorWhite, "★ ", useColor))
			} else {
				ch := string(densityChars[level]) + string(densityChars[level])
				switch {
				case norm > 0.75:
					sb.WriteString(colorWrap(ColorRed, ch, useColor))
				case norm > 0.45:
					sb.WriteString(colorWrap(ColorAmber, ch, useColor))
				case norm > 0.2:
					sb.WriteString(colorWrap(ColorCyan, ch, useColor))
				default:
					sb.WriteString(colorWrap(ColorDim, ch, useColor))
				}
			}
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

// RenderPointMap19 displays the 2-5-5-5-2 surface layout with per-point vertical displacement (mm).
func RenderPointMap19(fr physics.FrameData, useColor bool) string {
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
			var col ColorCode = ColorDim
			if dy > 15 {
				col = ColorCyan
			} else if dy < -10 {
				col = ColorAmber
			} else if math.Abs(dy) > 3 {
				col = ColorWhite
			}
			sb.WriteString(colorWrap(col, cell, useColor))
		}
		sb.WriteString("\n")
	}
	return sb.String()
}
