package render

import (
	"math"
	"strings"
	"testing"
)

func TestBrailleCanvasDotsAndPriority(t *testing.T) {
	t.Parallel()
	cv := NewBrailleCanvas(4, 2)
	if cv.WidthDots() != 8 || cv.HeightDots() != 8 {
		t.Fatalf("unexpected dot dimensions: %dx%d", cv.WidthDots(), cv.HeightDots())
	}
	cv.SetDot(-1, 0, ColorRed, 10)
	cv.SetDot(100, 100, ColorRed, 10)
	cv.SetDot(0, 0, ColorDim, 2)
	cv.SetDot(1, 3, ColorCyan, 5)

	lines := cv.RenderLines(true)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if !strings.Contains(lines[0], "\x1b[38;5;51m") {
		t.Fatalf("expected higher-priority cyan ANSI code, got %q", lines[0])
	}
	plain := cv.RenderLines(false)
	if strings.Contains(plain[0], "\x1b[") {
		t.Fatalf("expected no ANSI codes in plain mode, got %q", plain[0])
	}
}

func TestDrawLineAndDashedPolyline(t *testing.T) {
	t.Parallel()
	solid := NewBrailleCanvas(10, 4)
	solid.DrawPolyline([][2]int{{0, 0}, {19, 15}}, ColorCyan, 3)

	dashed := NewBrailleCanvas(10, 4)
	dashed.DrawDashedPolyline([][2]int{{0, 0}, {19, 15}}, 3, ColorDim, 2)

	countBits := func(cv *BrailleCanvas) int {
		total := 0
		for _, b := range cv.bits {
			for bit := range 8 {
				if (b>>bit)&1 == 1 {
					total++
				}
			}
		}
		return total
	}
	sCount := countBits(solid)
	dCount := countBits(dashed)
	if dCount == 0 || dCount >= sCount {
		t.Fatalf("expected 0 < dashed (%d) < solid (%d)", dCount, sCount)
	}
}

func TestFitBoundsAndUniformViewport(t *testing.T) {
	t.Parallel()
	pts := [][2]float64{{50, 20}, {130, 80}}
	bounds := FitBoundsViewport(24, 12, false, pts)
	if bounds.CenterX < 50 || bounds.CenterX > 130 {
		t.Fatalf("expected CenterX inside [50,130], got %.2f", bounds.CenterX)
	}

	uniform := FitUniformViewport(24, 12, pts)
	if uniform.MMPerDot <= bounds.MMPerDot {
		t.Fatalf("expected uniform viewport including origin (%.2f) to be wider than bounds (%.2f)", uniform.MMPerDot, bounds.MMPerDot)
	}
	if math.IsNaN(bounds.MMPerDot) || bounds.MMPerDot <= 0 {
		t.Fatalf("invalid MMPerDot: %g", bounds.MMPerDot)
	}
}

func TestSparklineAndTensionStrip(t *testing.T) {
	t.Parallel()
	if got := Sparkline(nil, 10, 0, false); got != "" {
		t.Fatalf("expected empty sparkline, got %q", got)
	}
	sp := Sparkline([]float64{-10, 0, 10, 20}, 8, 2, false)
	if !strings.Contains(sp, "┃") {
		t.Fatalf("expected cursor marker in sparkline, got %q", sp)
	}

	ts := TensionStrip([]float64{0, 0.3, 0.8, 1.0}, 1.0, 8, 1, false)
	if !strings.Contains(ts, "│") {
		t.Fatalf("expected cursor marker in tension strip, got %q", ts)
	}

	// Single peak inside a wide bin must still render at peak density ('@').
	vals := make([]float64, 40)
	vals[15] = 1.0
	binMax := TensionStrip(vals, 1.0, 4, -1, false)
	if !strings.Contains(binMax, "@") {
		t.Fatalf("expected bin-max peak '@' in tension strip, got %q", binMax)
	}
}

func TestDrawTrajectoryCycleNonCyclic(t *testing.T) {
	t.Parallel()
	pts := [][2]float64{{0, 0}, {10, 0}, {20, 0}, {30, 0}, {40, 0}}
	vp := FitUniformViewport(12, 4, pts)

	cv := NewBrailleCanvas(12, 4)
	vp.DrawTrajectoryCycle(cv, pts, ColorCyan, 1, false)
	// Tail segment (30,0)->(40,0) is after cursor=1, so non-cyclic mode must dim it, not wrap-highlight it.
	tx, ty := vp.ToDot(35, 0)
	cellIdx := (ty/4)*cv.Cols + (tx / 2)
	if cv.colors[cellIdx] != ColorDim {
		t.Fatalf("expected tail cell color ColorDim (%d), got %d", ColorDim, cv.colors[cellIdx])
	}
}

func TestNoColorEnv(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if NoColor() {
		t.Fatal("expected NoColor() == false when NO_COLOR is empty")
	}
	t.Setenv("NO_COLOR", "1")
	if !NoColor() {
		t.Fatal("expected NoColor() == true when NO_COLOR is set")
	}
}
