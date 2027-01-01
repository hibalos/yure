package render

import (
	"fmt"
	"math"
	"os"
	"strings"
)

// Braille bit masks for a 2x4 dot cell:
// (0,0)=0x01 (1,0)=0x08
// (0,1)=0x02 (1,1)=0x10
// (0,2)=0x04 (1,2)=0x20
// (0,3)=0x40 (1,3)=0x80
var brailleBit = [4][2]uint8{
	{0x01, 0x08},
	{0x02, 0x10},
	{0x04, 0x20},
	{0x40, 0x80},
}

// ColorCode represents an ANSI 256-color role for scientific instrumentation.
type ColorCode int

const (
	ColorNone  ColorCode = 0
	ColorGrid  ColorCode = 240 // subtle gray axes
	ColorDim   ColorCode = 244 // older trail / reference
	ColorCyan  ColorCode = 51  // NatuPy primary
	ColorAmber ColorCode = 214 // comparison / linear twin
	ColorWhite ColorCode = 255 // FEM reference / active cursor
	ColorGreen ColorCode = 48  // FEM / ok badge
	ColorRed   ColorCode = 196 // warning / doubtful / peak tension
	ColorBlue  ColorCode = 39  // secondary trace
)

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

func (c *BrailleCanvas) WidthDots() int  { return c.Cols * 2 }
func (c *BrailleCanvas) HeightDots() int { return c.Rows * 4 }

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

func (c *BrailleCanvas) DrawLine(x0, y0, x1, y1 int, col ColorCode, prio uint8) {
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
		c.SetDot(x0, y0, col, prio)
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
	for r := 0; r < c.Rows; r++ {
		var sb strings.Builder
		var curColor ColorCode
		for col := 0; col < c.Cols; col++ {
			idx := r*c.Cols + col
			ch := rune(0x2800 + int(c.bits[idx]))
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

// FitUniformViewport computes a shared fixed-scale 1:1 viewport covering all provided (x, y) series.
func FitUniformViewport(cols, rows int, series ...[][2]float64) Viewport {
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, pts := range series {
		for _, p := range pts {
			if p[0] < minX {
				minX = p[0]
			}
			if p[0] > maxX {
				maxX = p[0]
			}
			if p[1] < minY {
				minY = p[1]
			}
			if p[1] > maxY {
				maxY = p[1]
			}
		}
	}
	if math.IsInf(minX, 1) {
		minX, maxX, minY, maxY = -50, 50, -50, 50
	}
	// Include origin (0,0) so standing rest is always visible.
	if minX > 0 {
		minX = 0
	}
	if maxX < 0 {
		maxX = 0
	}
	if minY > 0 {
		minY = 0
	}
	if maxY < 0 {
		maxY = 0
	}
	spanX := math.Max(10.0, (maxX-minX)*1.15)
	spanY := math.Max(10.0, (maxY-minY)*1.15)

	wDots := float64(cols*2 - 2)
	hDots := float64(rows*4 - 2)
	mmPerDotX := spanX / wDots
	mmPerDotY := spanY / hDots
	mmPerDot := math.Max(mmPerDotX, mmPerDotY)

	return Viewport{
		CenterX:  0.5 * (minX + maxX),
		CenterY:  0.5 * (minY + maxY),
		MMPerDot: mmPerDot,
		Cols:     cols,
		Rows:     rows,
	}
}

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

// DrawTrajectory draws a 2D curve on the canvas, highlighting the cursor index if >= 0.
func (vp Viewport) DrawTrajectory(cv *BrailleCanvas, pts [][2]float64, col ColorCode, cursor int) {
	if len(pts) == 0 {
		return
	}
	for i := 1; i < len(pts); i++ {
		x0, y0 := vp.ToDot(pts[i-1][0], pts[i-1][1])
		x1, y1 := vp.ToDot(pts[i][0], pts[i][1])
		c := col
		prio := uint8(3)
		if cursor >= 0 {
			age := (cursor - i + len(pts)) % len(pts)
			if age > len(pts)/2 {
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

// Sparkline renders a 1-row Unicode bar sparkline with optional cursor marker.
var sparkChars = []rune("▁▂▃▄▅▆▇█")

func Sparkline(vals []float64, width int, cursor int, useColor bool) string {
	if len(vals) == 0 || width <= 0 {
		return ""
	}
	minV, maxV := vals[0], vals[0]
	for _, v := range vals[1:] {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	span := maxV - minV
	if span < 1e-9 {
		span = 1.0
	}

	var sb strings.Builder
	curBin := -1
	if cursor >= 0 && len(vals) > 0 {
		curBin = cursor * width / len(vals)
		if curBin >= width {
			curBin = width - 1
		}
	}
	for i := 0; i < width; i++ {
		idx := i * len(vals) / width
		norm := (vals[idx] - minV) / span
		level := int(math.Round(norm * float64(len(sparkChars)-1)))
		if level < 0 {
			level = 0
		}
		if level >= len(sparkChars) {
			level = len(sparkChars) - 1
		}
		ch := string(sparkChars[level])
		if i == curBin {
			sb.WriteString(colorWrap(ColorWhite, "┃", useColor))
		} else {
			sb.WriteString(colorWrap(ColorCyan, ch, useColor))
		}
	}
	return sb.String()
}

var densityChars = []rune(" .:-=+*#%@")

// TensionStrip renders a single strap tension timeline into width characters.
func TensionStrip(vals []float64, globalMax float64, width int, cursor int, useColor bool) string {
	if len(vals) == 0 || width <= 0 {
		return ""
	}
	if globalMax < 1e-9 {
		globalMax = 1.0
	}
	curBin := -1
	if cursor >= 0 {
		curBin = cursor * width / len(vals)
		if curBin >= width {
			curBin = width - 1
		}
	}
	var sb strings.Builder
	for i := 0; i < width; i++ {
		idx := i * len(vals) / width
		norm := vals[idx] / globalMax
		if norm < 0 {
			norm = 0
		}
		if norm > 1 {
			norm = 1
		}
		level := int(math.Round(norm * float64(len(densityChars)-1)))
		ch := string(densityChars[level])
		if i == curBin {
			sb.WriteString(colorWrap(ColorWhite, "│", useColor))
		} else if norm > 0.7 {
			sb.WriteString(colorWrap(ColorRed, ch, useColor))
		} else if norm > 0.25 {
			sb.WriteString(colorWrap(ColorAmber, ch, useColor))
		} else {
			sb.WriteString(colorWrap(ColorDim, ch, useColor))
		}
	}
	return sb.String()
}
