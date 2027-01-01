package render

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/physics"
)

const (
	labMetricLabelWidth    = 9
	labStripLabelWidth     = 11
	labStripWideLabelWidth = 14
	labStripRowCount       = 4
)

// LabFigureOptions configures a 2- or 3-column lab figure panel.
type LabFigureOptions struct {
	View          ViewSpec
	Cursor        int
	ColW          int
	ColH          int
	ColGap        int
	UseColor      bool
	PrimaryIndex  int
	RangeRowLabel string
	PtPRowLabel   string
	StatRowLabel  string
	RefTag        string
	FEMRefText    string
	AsymShortTag  string
}

// LabStripLabels configures localized labels for the 4-row lower telemetry strip block.
type LabStripLabels struct {
	TipLabel         string
	StrapFmt         string
	InactiveStrapFmt string
	LabelWidth       int
}

// LabFigureResult returns the individual rows of a lab comparison figure so callers
// can compose them inside fixed-height wide/narrow layouts.
type LabFigureResult struct {
	HeaderRow  string
	CanvasRows []string
	MetricRows []string
	MMPerDot   float64
	PanelWidth int
}

func normalizeLabFigureOptions(cols []TraceColumn, opts LabFigureOptions) LabFigureOptions {
	if opts.ColW <= 0 {
		opts.ColW = 24
	}
	if opts.ColH <= 0 {
		opts.ColH = 12
	}
	if opts.ColGap <= 0 {
		opts.ColGap = 2
	}
	if opts.View.Mode == "" {
		opts.View = DefaultView()
	}
	if opts.View.Mode == ViewOrbit && opts.View.Plane == "" {
		opts.View.Plane = PlaneFront
	}
	if opts.PrimaryIndex < 0 || opts.PrimaryIndex >= len(cols) {
		opts.PrimaryIndex = 0
	}
	if opts.RangeRowLabel == "" {
		opts.RangeRowLabel = "上 / 下"
	}
	if opts.PtPRowLabel == "" {
		opts.PtPRowLabel = "振れ幅"
	}
	if opts.StatRowLabel == "" {
		opts.StatRowLabel = "非対称度"
	}
	if opts.RefTag == "" {
		opts.RefTag = "基準"
	}
	if opts.FEMRefText == "" {
		opts.FEMRefText = "基準データ"
	}
	if opts.AsymShortTag == "" {
		opts.AsymShortTag = "非対称"
	}
	return opts
}

func formatLabRangeCell(col TraceColumn, cellW int) string {
	if col.Trace == nil {
		return labelNA
	}
	var mx, mn float64
	if col.UseFEM {
		fMax, fMin, _, hasFEM := col.Trace.FEMTipRangeMM()
		if !hasFEM {
			return labelNA
		}
		mx, mn = fMax, fMin
	} else {
		mx, mn, _ = col.Trace.TipRangeMM()
	}
	long := fmt.Sprintf("%+.0f / %+.0f mm", mx, mn)
	if lipgloss.Width(long) <= cellW {
		return long
	}
	return fmt.Sprintf("%+.0f/%+.0fmm", mx, mn)
}

func formatLabPtPCell(col TraceColumn, cellW int, refTag string) string {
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
		long := fmt.Sprintf("%.1f mm (%s)", fPtP, refTag)
		if lipgloss.Width(long) <= cellW {
			return long
		}
		return fmt.Sprintf("%.1fmm(%s)", fPtP, refTag)
	}
	_, _, ptp := col.Trace.TipRangeMM()
	_, _, fPtP, hasFEM := col.Trace.FEMTipRangeMM()
	if !hasFEM || fPtP <= 1e-9 {
		return fmt.Sprintf("%.1f mm", ptp)
	}
	delta := (ptp - fPtP) / fPtP * 100.0
	long := fmt.Sprintf("%.1f mm (FEM %+.1f%%)", ptp, delta)
	if lipgloss.Width(long) <= cellW {
		return long
	}
	return fmt.Sprintf("%.1fmm(%+.1f%%)", ptp, delta)
}

func formatLabStatCell(col TraceColumn, cellW int, femRefText, asymShortTag string) string {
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
		return femRefText
	}
	maxY, minY, _ := col.Trace.TipRangeMM()
	asym := physics.AsymmetryIndex(maxY, minY)
	if rmse, hasFEM := col.Trace.RMSE19MM(); hasFEM {
		long := fmt.Sprintf("%.2fmm %s%+.2f", rmse, asymShortTag, asym)
		if lipgloss.Width(long) <= cellW {
			return long
		}
		return fmt.Sprintf("%.2fmm %+.2f", rmse, asym)
	}
	return fmt.Sprintf("%+.3f", asym)
}

func buildLabMetricRow(label string, labelW int, cols []TraceColumn, colW int, gapStr string, fmtCell func(TraceColumn, int) string) string {
	firstW := max(6, colW-labelW)
	parts := make([]string, len(cols))
	for i, col := range cols {
		if i == 0 {
			parts[i] = padMetricCell(label, labelW) + padMetricCell(fmtCell(col, firstW), firstW)
			continue
		}
		parts[i] = padMetricCell(fmtCell(col, colW), colW)
	}
	return strings.Join(parts, gapStr)
}

// LabColumns renders 2 or 3 aligned Braille columns with a shared 1:1 mm/dot scale
// and Japanese display-width-aligned headers and metric rows.
func LabColumns(cols []TraceColumn, opts LabFigureOptions) LabFigureResult {
	if len(cols) == 0 {
		return LabFigureResult{
			CanvasRows: make([]string, max(0, opts.ColH)),
			MetricRows: make([]string, 3),
		}
	}
	opts = normalizeLabFigureOptions(cols, opts)
	primary := cols[opts.PrimaryIndex].Trace

	var cvs []*BrailleCanvas
	var vp Viewport
	switch opts.View.Mode {
	case ViewMesh:
		cvs, vp = meshCanvases(cols, primary, opts.ColW, opts.ColH, opts.Cursor)
	case ViewOrbit:
		cvs, vp = orbitCanvases(cols, primary, opts.View.Plane, opts.ColW, opts.ColH, opts.Cursor)
	case ViewProfile:
		cvs, vp = profileCanvases(cols, primary, opts.ColW, opts.ColH, opts.Cursor)
	default:
		cvs, vp = profileCanvases(cols, primary, opts.ColW, opts.ColH, opts.Cursor)
	}

	gapStr := strings.Repeat(" ", opts.ColGap)
	headers := make([]string, len(cols))
	rendered := make([][]string, len(cols))
	for i, col := range cols {
		headers[i] = padMetricCell(col.Label, opts.ColW)
		rendered[i] = cvs[i].RenderLines(opts.UseColor)
	}

	canvasRows := make([]string, opts.ColH)
	rowParts := make([]string, len(cols))
	for r := range opts.ColH {
		for i := range cols {
			rowParts[i] = rendered[i][r]
		}
		canvasRows[r] = strings.Join(rowParts, gapStr)
	}

	labelW := max(
		labMetricLabelWidth,
		lipgloss.Width(opts.RangeRowLabel)+1,
		lipgloss.Width(opts.PtPRowLabel)+1,
		lipgloss.Width(opts.StatRowLabel)+1,
	)
	metricRows := []string{
		buildLabMetricRow(opts.RangeRowLabel, labelW, cols, opts.ColW, gapStr, formatLabRangeCell),
		buildLabMetricRow(opts.PtPRowLabel, labelW, cols, opts.ColW, gapStr, func(col TraceColumn, cellW int) string {
			return formatLabPtPCell(col, cellW, opts.RefTag)
		}),
		buildLabMetricRow(opts.StatRowLabel, labelW, cols, opts.ColW, gapStr, func(col TraceColumn, cellW int) string {
			return formatLabStatCell(col, cellW, opts.FEMRefText, opts.AsymShortTag)
		}),
	}

	return LabFigureResult{
		HeaderRow:  strings.Join(headers, gapStr),
		CanvasRows: canvasRows,
		MetricRows: metricRows,
		MMPerDot:   vp.MMPerDot,
		PanelWidth: opts.ColW*len(cols) + opts.ColGap*(len(cols)-1),
	}
}

// LabStrips renders the fixed 4-row lower telemetry strip block for yure lab:
// row 0 is the tip vertical sparkline and rows 1..3 are the top 3 active strap tensions.
func LabStrips(active *physics.Trace, totalW, cursor int, useColor bool) []string {
	return LabStripsWithLabels(active, totalW, cursor, useColor, LabStripLabels{
		TipLabel:         "先端の上下",
		StrapFmt:         "張力 S%02d",
		InactiveStrapFmt: "ストラップ: 停止中 (%s)",
		LabelWidth:       labStripLabelWidth,
	})
}

// LabStripsWide renders the fixed 4-row lower telemetry strip block with expanded Japanese labels
// suitable for wide terminal layouts.
func LabStripsWide(active *physics.Trace, totalW, cursor int, useColor bool) []string {
	return LabStripsWithLabels(active, totalW, cursor, useColor, LabStripLabels{
		TipLabel:         "先端N3の上下",
		StrapFmt:         "バネ張力 S%02d",
		InactiveStrapFmt: "ストラップ: 停止中 (%s)",
		LabelWidth:       labStripWideLabelWidth,
	})
}

// LabStripsWithLabels renders the fixed 4-row lower telemetry strip block using caller-supplied labels.
func LabStripsWithLabels(active *physics.Trace, totalW, cursor int, useColor bool, labels LabStripLabels) []string {
	labelW := labels.LabelWidth
	if labelW <= 0 {
		labelW = labStripLabelWidth
	}
	tipLabel := labels.TipLabel
	if tipLabel == "" {
		tipLabel = "先端の上下"
	}
	strapFmt := labels.StrapFmt
	if strapFmt == "" {
		strapFmt = "張力 S%02d"
	}
	inactiveFmt := labels.InactiveStrapFmt
	if inactiveFmt == "" {
		inactiveFmt = "ストラップ: 停止中 (%s)"
	}

	out := make([]string, labStripRowCount)
	if active == nil || len(active.Frames) == 0 {
		out[0] = padMetricCell(tipLabel, labelW)
		return out
	}

	barW := max(8, totalW-labelW)
	yVals := make([]float64, len(active.Frames))
	for i, fr := range active.Frames {
		yVals[i] = fr.DispMM[physics.TipIndex][1]
	}
	out[0] = padMetricCell(tipLabel, labelW) + Sparkline(yVals, barW, cursor, useColor)

	topStraps, peaks := active.TopActiveStraps(3)
	if len(topStraps) == 0 {
		out[1] = fmt.Sprintf(inactiveFmt, active.Parts.Strap.String())
		return out
	}

	globalMax := slices.Max(peaks[:])
	for i := range min(len(topStraps), len(out)-1) {
		sIdx := topStraps[i]
		sVals := make([]float64, len(active.Frames))
		for fi, fr := range active.Frames {
			sVals[fi] = fr.Straps[sIdx]
		}
		label := fmt.Sprintf(strapFmt, sIdx+1)
		out[i+1] = padMetricCell(label, labelW) + TensionStrip(sVals, globalMax, barW, cursor, useColor)
	}
	return out
}
