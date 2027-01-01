package render

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/physics"
)

func TestDisplayWidthHelpersJapanese(t *testing.T) {
	t.Parallel()
	if got := visibleLen("\x1b[38;5;51m非対称度\x1b[0m"); got != 8 {
		t.Fatalf("visibleLen(ANSI Japanese) = %d, want 8", got)
	}
	if got := visibleLen("…→×"); got != 3 {
		t.Fatalf("visibleLen(ambiguous symbols with EastAsianWidth=false) = %d, want 3", got)
	}
	padded := padMetricCell("振れ幅", 9)
	if got := lipgloss.Width(padded); got != 9 {
		t.Fatalf("padMetricCell width = %d, want 9 (%q)", got, padded)
	}
	clipped := truncatePlain("標準モデル比較", 7)
	if got := lipgloss.Width(clipped); got > 7 {
		t.Fatalf("truncatePlain width = %d > 7 (%q)", got, clipped)
	}
	if clipped != "標準モ" {
		t.Fatalf("truncatePlain = %q, want %q", clipped, "標準モ")
	}
}

func TestRenderLabColumnsTwoAndThree(t *testing.T) {
	t.Parallel()
	act, twin := loadTestPair(t, 300)
	two := LabColumns([]TraceColumn{
		{Label: "標準モデル", Trace: act, Color: ColorCyan},
		{Label: "直線ばね版", Trace: twin, Color: ColorAmber},
	}, LabFigureOptions{
		View:         DefaultView(),
		Cursor:       0,
		ColW:         26,
		ColH:         10,
		ColGap:       2,
		PrimaryIndex: 0,
	})
	if len(two.CanvasRows) != 10 {
		t.Fatalf("len(two.CanvasRows) = %d, want 10", len(two.CanvasRows))
	}
	if len(two.MetricRows) != 3 {
		t.Fatalf("len(two.MetricRows) = %d, want 3", len(two.MetricRows))
	}
	if two.PanelWidth != 54 {
		t.Fatalf("two.PanelWidth = %d, want 54", two.PanelWidth)
	}
	if strings.Contains(two.HeaderRow, "FEM") {
		t.Fatalf("2-col lab header should not contain FEM: %q", two.HeaderRow)
	}
	for _, r := range two.MetricRows {
		if strings.Contains(r, "AI +") || strings.Contains(r, "AI -") {
			t.Fatalf("lab metric row should not contain confusing AI sign: %q", r)
		}
		if got := lipgloss.Width(r); got != two.PanelWidth {
			t.Fatalf("metric row width = %d, want %d (%q)", got, two.PanelWidth, r)
		}
	}

	actRef, twinRef := loadTestPair(t, 743.54)
	three := LabColumns([]TraceColumn{
		{Label: "FEM 参照", Trace: actRef, UseFEM: true, Color: ColorGreen},
		{Label: "標準モデル", Trace: actRef, Color: ColorCyan},
		{Label: "直線ばね版", Trace: twinRef, Color: ColorAmber},
	}, LabFigureOptions{
		View:         DefaultView(),
		Cursor:       0,
		ColW:         24,
		ColH:         8,
		ColGap:       2,
		PrimaryIndex: 1,
		StatRowLabel: "誤差",
	})
	if got := lipgloss.Width(three.HeaderRow); got != three.PanelWidth {
		t.Fatalf("3-col header width = %d, want %d", got, three.PanelWidth)
	}
	if !strings.Contains(three.MetricRows[2], "基準データ") {
		t.Fatalf("expected 基準データ in FEM stat row, got %q", three.MetricRows[2])
	}
}

func TestRenderLabStripsAlwaysFourLines(t *testing.T) {
	t.Parallel()
	act, err := physics.SimulatePreset(physics.Options{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Adult:     true,
	}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	on := LabStrips(act, 60, 0, false)
	if len(on) != 4 {
		t.Fatalf("len(on) = %d, want 4", len(on))
	}
	if !strings.Contains(on[0], "先端の上下") {
		t.Fatalf("expected 先端の上下 in strip row 0, got %q", on[0])
	}
	if !strings.Contains(on[1], "張力 S") {
		t.Fatalf("expected 張力 S in strip row 1, got %q", on[1])
	}

	parts := physics.DefaultParts()
	parts.Strap = physics.StrapOff
	offTrace, err := physics.SimulatePreset(physics.Options{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Adult:     true,
		Parts:     new(parts),
	}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	off := LabStrips(offTrace, 60, 0, false)
	if len(off) != 4 {
		t.Fatalf("len(off) = %d, want 4", len(off))
	}
	if !strings.Contains(off[1], "ストラップ: 停止中") {
		t.Fatalf("expected inactive strap note in row 1, got %q", off[1])
	}
}

func TestRenderLabStripsWide(t *testing.T) {
	t.Parallel()
	act, err := physics.SimulatePreset(physics.Options{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Adult:     true,
	}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	on := LabStripsWide(act, 72, 0, false)
	if len(on) != 4 {
		t.Fatalf("len(on) = %d, want 4", len(on))
	}
	if !strings.Contains(on[0], "先端N3の上下") {
		t.Fatalf("expected 先端N3の上下 in wide strip row 0, got %q", on[0])
	}
	if !strings.Contains(on[1], "バネ張力 S") {
		t.Fatalf("expected バネ張力 S in wide strip row 1, got %q", on[1])
	}

	parts := physics.DefaultParts()
	parts.Strap = physics.StrapOff
	offTrace, err := physics.SimulatePreset(physics.Options{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Adult:     true,
		Parts:     new(parts),
	}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	off := LabStripsWide(offTrace, 72, 0, false)
	if len(off) != 4 {
		t.Fatalf("len(off) = %d, want 4", len(off))
	}
	if !strings.Contains(off[0], "先端N3の上下") {
		t.Fatalf("expected 先端N3の上下 in wide inactive strip row 0, got %q", off[0])
	}
	if !strings.Contains(off[1], "ストラップ: 停止中") {
		t.Fatalf("expected inactive strap note in wide row 1, got %q", off[1])
	}
}
