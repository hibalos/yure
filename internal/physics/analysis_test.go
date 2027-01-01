package physics

import (
	"math"
	"testing"
)

func TestAsymmetryIndex(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		maxY float64
		minY float64
		want float64
	}{
		{name: "zero", maxY: 0, minY: 0, want: 0},
		{name: "symmetric", maxY: 50, minY: -50, want: 0},
		{name: "upward_dominant", maxY: 75, minY: -25, want: 0.5},
		{name: "downward_dominant", maxY: 10, minY: -30, want: -0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := AsymmetryIndex(tt.maxY, tt.minY); math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("AsymmetryIndex(%g, %g) = %g, want %g", tt.maxY, tt.minY, got, tt.want)
			}
		})
	}
}

func TestRunFoldExperiment(t *testing.T) {
	t.Parallel()
	res, err := RunFoldExperiment(400, CondNone, true, "y", 20.0, 2.7)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.PhaseDeg) == 0 || len(res.UpMM) != len(res.PhaseDeg) || len(res.DownMirror) != len(res.PhaseDeg) {
		t.Fatalf("unexpected fold lengths: phase=%d up=%d down=%d", len(res.PhaseDeg), len(res.UpMM), len(res.DownMirror))
	}
	if res.AI <= res.LinearAI {
		t.Fatalf("expected nonlinear AI (%+.3f) > linear AI (%+.3f)", res.AI, res.LinearAI)
	}
}

func TestRunSweepMap(t *testing.T) {
	t.Parallel()
	freqs := []float64{2.0, 3.5, 5.0}
	amps := []float64{1.0, 10.0}
	sm, err := RunSweepMap(400, CondNone, true, "y", freqs, amps)
	if err != nil {
		t.Fatal(err)
	}
	if len(sm.Grid) != len(amps) || len(sm.RidgeIdx) != len(amps) {
		t.Fatalf("unexpected grid dims: %d x %d", len(sm.Grid), len(sm.RidgeIdx))
	}
	for ai, row := range sm.Grid {
		if len(row) != len(freqs) {
			t.Fatalf("row %d len = %d, want %d", ai, len(row), len(freqs))
		}
		ri := sm.RidgeIdx[ai]
		if ri < 0 || ri >= len(freqs) {
			t.Fatalf("ridge index %d out of range", ri)
		}
	}
}
