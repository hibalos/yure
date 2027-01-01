// Package render draws 2D Braille scientific visualizations for yure.
package render

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

// Braille bit masks for a 2x4 dot cell:
// (0,0)=0x01 (1,0)=0x08
// (0,1)=0x02 (1,1)=0x10
// (0,2)=0x04 (1,2)=0x20
// (0,3)=0x40 (1,3)=0x80.
var brailleBit = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

// ColorCode represents an ANSI 256-color role for scientific instrumentation.
type ColorCode int

const (
	// ColorNone leaves terminal foreground uncolored.
	ColorNone ColorCode = 0
	// ColorGrid renders subtle gray axes and reference lines.
	ColorGrid ColorCode = 240
	// ColorDim renders older trails and resting ghost geometry.
	ColorDim ColorCode = 244
	// ColorCyan renders NatuPy primary traces and MAX strobe silhouettes.
	ColorCyan ColorCode = 51
	// ColorAmber renders linear twin traces and MIN strobe silhouettes.
	ColorAmber ColorCode = 214
	// ColorWhite renders active cursors and peak markers.
	ColorWhite ColorCode = 255
	// ColorGreen renders FEM reference traces and OK badges.
	ColorGreen ColorCode = 48
	// ColorRed renders warnings, doubtful badges, and peak tension.
	ColorRed ColorCode = 196
	// ColorBlue renders subtle secondary ribs and accents.
	ColorBlue ColorCode = 39
	// ColorMagenta renders interpolated-volume evidence badges.
	ColorMagenta ColorCode = 177
)

// NoColor reports whether ANSI color output is disabled via NO_COLOR.
func NoColor() bool {
	return os.Getenv("NO_COLOR") != ""
}

func colorWrap(c ColorCode, s string, useColor bool) string {
	if !useColor || c == ColorNone {
		return s
	}
	return fmt.Sprintf("\x1b[38;5;%dm%s\x1b[0m", int(c), s)
}

// BrailleCanvas is a 2x4 subpixel canvas using Unicode Braille characters.
type BrailleCanvas struct {
	Cols   int
	Rows   int
	bits   []uint8
	colors []ColorCode
	prio   []uint8
}

// NewBrailleCanvas creates an empty canvas of cols x rows terminal cells.
func NewBrailleCanvas(cols, rows int) *BrailleCanvas {
	n := cols * rows
	return &BrailleCanvas{
		Cols:   cols,
		Rows:   rows,
		bits:   make([]uint8, n),
		colors: make([]ColorCode, n),
		prio:   make([]uint8, n),
	}
}

// WidthDots returns the horizontal subpixel resolution.
func (c *BrailleCanvas) WidthDots() int { return c.Cols * 2 }

// HeightDots returns the vertical subpixel resolution.
func (c *BrailleCanvas) HeightDots() int { return c.Rows * 4 }

// SetDot turns on subpixel (x, y) and updates the cell color when prio >= current priority.
func (c *BrailleCanvas) SetDot(x, y int, col ColorCode, prio uint8) {
	if x < 0 || x >= c.Cols*2 || y < 0 || y >= c.Rows*4 {
		return
	}
	cx := x / 2
	cy := y / 4
	idx := cy*c.Cols + cx
	c.bits[idx] |= brailleBit[y%4][x%2]
	if prio >= c.prio[idx] {
		c.prio[idx] = prio
		c.colors[idx] = col
	}
}

func walkLine(x0, y0, x1, y1 int, visit func(x, y int)) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		visit(x0, y0)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// DrawLine draws a Bresenham line between dot coordinates (x0, y0) and (x1, y1).
func (c *BrailleCanvas) DrawLine(x0, y0, x1, y1 int, col ColorCode, prio uint8) {
	walkLine(x0, y0, x1, y1, func(x, y int) {
		c.SetDot(x, y, col, prio)
	})
}

// DrawPolyline connects consecutive dot coordinates with solid line segments.
func (c *BrailleCanvas) DrawPolyline(pts [][2]int, col ColorCode, prio uint8) {
	for i := 1; i < len(pts); i++ {
		c.DrawLine(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], col, prio)
	}
}

// DrawDashedPolyline walks Bresenham dots sequentially across segments, setting one dot every stride steps.
func (c *BrailleCanvas) DrawDashedPolyline(pts [][2]int, stride int, col ColorCode, prio uint8) {
	if stride <= 1 {
		c.DrawPolyline(pts, col, prio)
		return
	}
	dotStep := 0
	hasPrev := false
	var prevX, prevY int
	for i := 1; i < len(pts); i++ {
		walkLine(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], func(x, y int) {
			if hasPrev && x == prevX && y == prevY {
				return
			}
			hasPrev = true
			prevX, prevY = x, y
			if dotStep%stride == 0 {
				c.SetDot(x, y, col, prio)
			}
			dotStep++
		})
	}
}

// DrawMarker marks a compact 3x3 cross at (x, y) in dot coordinates.
func (c *BrailleCanvas) DrawMarker(x, y int, col ColorCode, prio uint8) {
	for d := -1; d <= 1; d++ {
		c.SetDot(x+d, y, col, prio)
		c.SetDot(x, y+d, col, prio)
	}
}

// DrawCross marks an active cursor position in dot coordinates.
func (c *BrailleCanvas) DrawCross(x, y int, col ColorCode, prio uint8) {
	for d := -2; d <= 2; d++ {
		c.SetDot(x+d, y, col, prio)
		c.SetDot(x, y+d, col, prio)
	}
}

// RenderLines returns the canvas rows as strings (with optional ANSI 256 colors).
func (c *BrailleCanvas) RenderLines(useColor bool) []string {
	lines := make([]string, c.Rows)
	for r := range c.Rows {
		var sb strings.Builder
		var curColor ColorCode
		for col := range c.Cols {
			idx := r*c.Cols + col
			ch := rune(0x2800) + rune(c.bits[idx])
			cellColor := c.colors[idx]
			if c.bits[idx] == 0 {
				cellColor = ColorNone
			}
			if useColor && cellColor != curColor {
				if curColor != ColorNone {
					sb.WriteString("\x1b[0m")
				}
				if cellColor != ColorNone {
					fmt.Fprintf(&sb, "\x1b[38;5;%dm", int(cellColor))
				}
				curColor = cellColor
			}
			sb.WriteRune(ch)
		}
		if useColor && curColor != ColorNone {
			sb.WriteString("\x1b[0m")
		}
		lines[r] = sb.String()
	}
	return lines
}

// Viewport maps physical coordinates (mm) to Braille dots with fixed mm/dot and 1:1 aspect ratio.
type Viewport struct {
	CenterX  float64
	CenterY  float64
	MMPerDot float64
	Cols     int
	Rows     int
}

// FitBoundsViewport computes a shared fixed-scale 1:1 viewport covering all provided (x, y) series.
// When includeOrigin is true, (0, 0) is guaranteed to lie within the fitted bounds.
func FitBoundsViewport(cols, rows int, includeOrigin bool, series ...[][2]float64) Viewport {
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, pts := range series {
		for _, p := range pts {
			minX = min(minX, p[0])
			maxX = max(maxX, p[0])
			minY = min(minY, p[1])
			maxY = max(maxY, p[1])
		}
	}
	if math.IsInf(minX, 1) {
		minX, maxX, minY, maxY = -50, 50, -50, 50
	}
	if includeOrigin {
		minX = min(minX, 0)
		maxX = max(maxX, 0)
		minY = min(minY, 0)
		maxY = max(maxY, 0)
	}
	spanX := max(10.0, (maxX-minX)*1.15)
	spanY := max(10.0, (maxY-minY)*1.15)

	wDots := float64(max(1, cols*2-2))
	hDots := float64(max(1, rows*4-2))
	mmPerDot := max(spanX/wDots, spanY/hDots)

	return Viewport{
		CenterX:  0.5 * (minX + maxX),
		CenterY:  0.5 * (minY + maxY),
		MMPerDot: mmPerDot,
		Cols:     cols,
		Rows:     rows,
	}
}

// FitUniformViewport computes a shared fixed-scale 1:1 viewport including the origin (0, 0).
func FitUniformViewport(cols, rows int, series ...[][2]float64) Viewport {
	return FitBoundsViewport(cols, rows, true, series...)
}

// ToDot projects physical coordinates (mm) into subpixel dot coordinates.
func (vp Viewport) ToDot(xMM, yMM float64) (int, int) {
	cx := float64(vp.Cols*2-1) / 2.0
	cy := float64(vp.Rows*4-1) / 2.0
	dx := int(math.Round(cx + (xMM-vp.CenterX)/vp.MMPerDot))
	dy := int(math.Round(cy - (yMM-vp.CenterY)/vp.MMPerDot))
	return dx, dy
}

// DrawAxes draws subtle dotted crosshair lines at x=0 and y=0.
func (vp Viewport) DrawAxes(cv *BrailleCanvas) {
	ox, oy := vp.ToDot(0, 0)
	for x := 0; x < cv.WidthDots(); x += 3 {
		cv.SetDot(x, oy, ColorGrid, 1)
	}
	for y := 0; y < cv.HeightDots(); y += 3 {
		cv.SetDot(ox, y, ColorGrid, 1)
	}
}

// DrawTrajectory draws a 2D cyclic curve on the canvas, highlighting the cursor index if >= 0.
func (vp Viewport) DrawTrajectory(cv *BrailleCanvas, pts [][2]float64, col ColorCode, cursor int) {
	vp.DrawTrajectoryCycle(cv, pts, col, cursor, true)
}

// DrawTrajectoryCycle draws a 2D curve on the canvas, disabling wrap-around dimming when isCyclic is false.
func (vp Viewport) DrawTrajectoryCycle(cv *BrailleCanvas, pts [][2]float64, col ColorCode, cursor int, isCyclic bool) {
	if len(pts) == 0 {
		return
	}
	for i := 1; i < len(pts); i++ {
		x0, y0 := vp.ToDot(pts[i-1][0], pts[i-1][1])
		x1, y1 := vp.ToDot(pts[i][0], pts[i][1])
		c := col
		prio := uint8(3)
		if cursor >= 0 {
			dim := false
			if isCyclic {
				age := (cursor - i + len(pts)) % len(pts)
				dim = age > len(pts)/2
			} else {
				dim = i > cursor || cursor-i > len(pts)/2
			}
			if dim {
				c = ColorDim
				prio = 2
			}
		}
		cv.DrawLine(x0, y0, x1, y1, c, prio)
	}
	if cursor >= 0 && cursor < len(pts) {
		cx, cy := vp.ToDot(pts[cursor][0], pts[cursor][1])
		cv.DrawCross(cx, cy, ColorWhite, 10)
	}
}

var sparkChars = []rune("▁▂▃▄▅▆▇█")

func cursorBin(cursor, total, width int) int {
	if cursor < 0 || total <= 0 {
		return -1
	}
	return min(width-1, cursor*width/total)
}

func quantizeLevel(norm float64, numLevels int) int {
	clamped := min(max(norm, 0.0), 1.0)
	return min(numLevels-1, max(0, int(math.Round(clamped*float64(numLevels-1)))))
}

// Sparkline renders a 1-row Unicode bar sparkline with an optional cursor marker.
func Sparkline(vals []float64, width int, cursor int, useColor bool) string {
	if len(vals) == 0 || width <= 0 {
		return ""
	}
	minV := slices.Min(vals)
	maxV := slices.Max(vals)
	span := maxV - minV
	if span < 1e-9 {
		span = 1.0
	}

	var sb strings.Builder
	curBin := cursorBin(cursor, len(vals), width)
	for i := range width {
		idx := i * len(vals) / width
		level := quantizeLevel((vals[idx]-minV)/span, len(sparkChars))
		if i == curBin {
			sb.WriteString(colorWrap(ColorWhite, "┃", useColor))
			continue
		}
		sb.WriteString(colorWrap(ColorCyan, string(sparkChars[level]), useColor))
	}
	return sb.String()
}

var densityChars = []rune(" .:-=+*#%@")

// TensionStrip renders a single strap tension timeline into width characters using per-bin peak values.
func TensionStrip(vals []float64, globalMax float64, width int, cursor int, useColor bool) string {
	if len(vals) == 0 || width <= 0 {
		return ""
	}
	if globalMax < 1e-9 {
		globalMax = 1.0
	}
	curBin := cursorBin(cursor, len(vals), width)
	var sb strings.Builder
	for i := range width {
		start := i * len(vals) / width
		end := min(len(vals), max(start+1, (i+1)*len(vals)/width))
		binMax := vals[start]
		for _, v := range vals[start+1 : end] {
			binMax = max(binMax, v)
		}
		norm := min(max(binMax/globalMax, 0.0), 1.0)
		ch := string(densityChars[quantizeLevel(norm, len(densityChars))])
		switch {
		case i == curBin:
			sb.WriteString(colorWrap(ColorWhite, "│", useColor))
		case norm > 0.7:
			sb.WriteString(colorWrap(ColorRed, ch, useColor))
		case norm > 0.25:
			sb.WriteString(colorWrap(ColorAmber, ch, useColor))
		default:
			sb.WriteString(colorWrap(ColorDim, ch, useColor))
		}
	}
	return sb.String()
}
