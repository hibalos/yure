package physics

import (
	"errors"
	"math"
	"testing"
)

func TestNaturalFrequencies(t *testing.T) {
	t.Parallel()
	noneFreqs, err := NaturalFrequencies(743.54, CondNone)
	if err != nil {
		t.Fatal(err)
	}
	if len(noneFreqs) != dof {
		t.Fatalf("expected %d modes, got %d", dof, len(noneFreqs))
	}
	for i := 1; i < len(noneFreqs); i++ {
		if noneFreqs[i] < noneFreqs[i-1] {
			t.Fatalf("frequencies not ascending: %v", noneFreqs)
		}
	}
	if math.Abs(noneFreqs[0]-2.744) > 0.02 {
		t.Fatalf("743.54/none f1 = %.3f Hz (%.1f BPM), want ~2.744 Hz (~164.6 BPM)", noneFreqs[0], HzToBPM(noneFreqs[0]))
	}

	braFreqs, err := NaturalFrequencies(743.54, CondBra)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(braFreqs[0]-3.258) > 0.02 {
		t.Fatalf("743.54/bra f1 = %.3f Hz (%.1f BPM), want ~3.258 Hz (~195.5 BPM)", braFreqs[0], HzToBPM(braFreqs[0]))
	}
}

func TestSimulateFPSComparison(t *testing.T) {
	t.Parallel()
	if _, err := SimulateFPSComparison(743.54, CondNone, MotionRunFitted, false); !errors.Is(err, ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
	res, err := SimulateFPSComparison(743.54, CondNone, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.NativePtPMM <= 0 || res.FPS60PtPMM <= 0 || res.FPS30PtPMM <= 0 {
		t.Fatalf("expected positive PtP values: %+v", res)
	}
	if res.Delta30Pct >= 0 || res.Delta30Pct >= res.Delta60Pct {
		t.Fatalf("expected 30fps shrinkage < 60fps and < 0%%, got d60=%+.2f%% d30=%+.2f%%", res.Delta60Pct, res.Delta30Pct)
	}
}

func TestSimulatePhysBoneComparison(t *testing.T) {
	t.Parallel()
	if _, err := SimulatePhysBoneComparison(743.54, CondNone, MotionRunFitted, false); !errors.Is(err, ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
	res, err := SimulatePhysBoneComparison(743.54, CondNone, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.PhaseKScale <= res.AmpKScale {
		t.Fatalf("expected PhaseKScale (%.2f) > AmpKScale (%.2f)", res.PhaseKScale, res.AmpKScale)
	}
	if res.PhasePtPRatio >= res.AmpPtPRatio {
		t.Fatalf("expected harder phase-matched spring to shrink PtP ratio (phase=%.3f >= amp=%.3f)", res.PhasePtPRatio, res.AmpPtPRatio)
	}
}

func TestSimulateGarmentComparison(t *testing.T) {
	t.Parallel()
	if _, err := SimulateGarmentComparison(743.54, MotionRunFitted, false); !errors.Is(err, ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
	res, err := SimulateGarmentComparison(743.54, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.BraPtPMM >= res.NonePtPMM || res.SportsPtPMM >= res.NonePtPMM {
		t.Fatalf("expected bra/sports PtP < none PtP: none=%.1f bra=%.1f sports=%.1f", res.NonePtPMM, res.BraPtPMM, res.SportsPtPMM)
	}
}

func TestRunSweepDiff(t *testing.T) {
	t.Parallel()
	if _, err := RunSweepDiff(743.54, CondNone, CondBra, false, []string{"x", "y"}, []float64{2.5}, []float64{10}); !errors.Is(err, ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
	sd, err := RunSweepDiff(743.54, CondNone, CondBra, true, []string{"x", "y", "z"}, []float64{2.0, 3.0}, []float64{1, 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(sd.Axes) != 3 {
		t.Fatalf("expected 3 axes, got %d", len(sd.Axes))
	}
	for _, ax := range sd.Axes {
		if len(ax.DeltaGainPct) != 2 || len(ax.DeltaGainPct[0]) != 2 {
			t.Fatalf("unexpected delta grid dims for axis %s", ax.Axis)
		}
	}
}
