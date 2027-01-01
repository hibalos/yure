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

func TestFoldSingleCycleSymmetricSine(t *testing.T) {
	t.Parallel()
	const nCycle = 64
	vals := make([]float64, 2*nCycle)
	for i := range vals {
		vals[i] = 10.0 * math.Sin(2.0*math.Pi*float64(i)/float64(nCycle)+0.7)
	}
	st := foldSingleCycle(vals, nCycle)
	if st.meanGap > 1e-12 {
		t.Fatalf("expected symmetric sine MeanGapMM ~= 0, got %g", st.meanGap)
	}
	if math.Abs(st.ai) > 1e-12 {
		t.Fatalf("expected symmetric sine AI ~= 0, got %g", st.ai)
	}

	dcShifted := make([]float64, 2*nCycle)
	for i := range dcShifted {
		dcShifted[i] = 30.0 + 10.0*math.Sin(2.0*math.Pi*float64(i)/float64(nCycle)+1.2)
	}
	stDC := foldSingleCycle(dcShifted, nCycle)
	if stDC.up[0] <= 29.0 || stDC.up[0] >= 31.0 {
		t.Fatalf("expected DC-shifted upward fundamental crossing near 30, got %g", stDC.up[0])
	}
}

func TestRunFoldAndSweepRejectInvalidInputs(t *testing.T) {
	t.Parallel()
	if _, err := RunFoldExperiment(400, CondNone, true, "bad", 20.0, 2.7); err == nil {
		t.Fatal("expected error for invalid fold axis")
	}

	tooManyFreqs := make([]float64, 2001)
	for i := range tooManyFreqs {
		tooManyFreqs[i] = 2.0
	}
	tests := []struct {
		name  string
		axis  string
		freqs []float64
		amps  []float64
	}{
		{name: "bad_axis", axis: "w", freqs: []float64{2}, amps: []float64{5}},
		{name: "empty_freqs", axis: "y", freqs: nil, amps: []float64{5}},
		{name: "empty_amps", axis: "y", freqs: []float64{2}, amps: nil},
		{name: "grid_too_large", axis: "y", freqs: tooManyFreqs, amps: []float64{1}},
		{name: "freq_nan", axis: "y", freqs: []float64{math.NaN()}, amps: []float64{5}},
		{name: "freq_low", axis: "y", freqs: []float64{0.1}, amps: []float64{5}},
		{name: "amp_zero", axis: "y", freqs: []float64{2}, amps: []float64{0}},
		{name: "amp_high", axis: "y", freqs: []float64{2}, amps: []float64{120}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := RunSweepMap(400, CondNone, true, tt.axis, tt.freqs, tt.amps); err == nil {
				t.Fatalf("expected error for %s", tt.name)
			}
		})
	}
}

func TestNaturalFrequenciesWithParts(t *testing.T) {
	t.Parallel()
	base, err := NaturalFrequencies(ReferenceVolumeML, CondNone)
	if err != nil {
		t.Fatal(err)
	}
	withDef, err := NaturalFrequenciesWithParts(ReferenceVolumeML, CondNone, DefaultParts(), 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(base[0]-withDef[0]) > 1e-12 {
		t.Fatalf("NaturalFrequencies f1=%g != NaturalFrequenciesWithParts default f1=%g", base[0], withDef[0])
	}
	if math.Abs(base[0]-2.74) >= 0.05 {
		t.Fatalf("expected 743.54/none default f1 ~= 2.74 Hz, got %.4f Hz", base[0])
	}

	linParts := LinearTwinParts()
	lin, err := NaturalFrequenciesWithParts(ReferenceVolumeML, CondNone, linParts, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(lin[0]-base[0]) > 1e-12 {
		t.Fatalf("expected StrapLinear f1=%g to match StrapFull f1=%g", lin[0], base[0])
	}

	offParts := DefaultParts()
	offParts.Strap = StrapOff
	off, err := NaturalFrequenciesWithParts(ReferenceVolumeML, CondNone, offParts, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if off[0] >= base[0] || math.Abs(off[0]-2.03) >= 0.05 {
		t.Fatalf("expected 743.54/none strap=OFF f1 ~= 2.03 Hz (< %.4f), got %.4f Hz", base[0], off[0])
	}

	soft, err := NaturalFrequenciesWithParts(ReferenceVolumeML, CondNone, DefaultParts(), 2.0)
	if err != nil {
		t.Fatal(err)
	}
	wantSoft := base[0] / math.Sqrt(2.0)
	if math.Abs(soft[0]-wantSoft) > 1e-9 {
		t.Fatalf("expected softness=2.0 f1=%.9f, got %.9f", wantSoft, soft[0])
	}

	for _, badSoft := range []float64{-0.5, math.NaN(), math.Inf(1)} {
		if _, err := NaturalFrequenciesWithParts(ReferenceVolumeML, CondNone, DefaultParts(), badSoft); err == nil {
			t.Fatalf("expected error for invalid softness=%g", badSoft)
		}
	}
}
