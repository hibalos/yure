package physics

import (
	"math"
	"testing"
)

func assertTraceFiniteAndBounded(t *testing.T, tr *Trace, maxBoundMM float64) {
	t.Helper()
	if len(tr.Frames) == 0 {
		t.Fatal("trace has no frames")
	}
	for fi, fr := range tr.Frames {
		for p := range NumPoints {
			for a := range 3 {
				v := fr.DispMM[p][a]
				if !isFinite(v) {
					t.Fatalf("non-finite displacement at frame=%d pt=%d axis=%d: %g", fi, p, a, v)
				}
				if math.Abs(v) > maxBoundMM {
					t.Fatalf("divergent displacement at frame=%d pt=%d axis=%d: %.2f mm", fi, p, a, v)
				}
			}
		}
		for s := range NumStraps {
			if !isFinite(fr.Straps[s]) {
				t.Fatalf("non-finite strap tension at frame=%d strap=%d: %g", fi, s, fr.Straps[s])
			}
		}
	}
}

func maxTraceDiffMM(t *testing.T, a, b *Trace) float64 {
	t.Helper()
	if len(a.Frames) != len(b.Frames) {
		t.Fatalf("frame count mismatch: %d vs %d", len(a.Frames), len(b.Frames))
	}
	maxDiff := 0.0
	for fi := range a.Frames {
		for p := range NumPoints {
			for ax := range 3 {
				d := math.Abs(a.Frames[fi].DispMM[p][ax] - b.Frames[fi].DispMM[p][ax])
				maxDiff = max(maxDiff, d)
			}
		}
	}
	return maxDiff
}

type midVolCase struct {
	vol float64
	lo  float64
	hi  float64
}

func verifyInterpolatedCase(t *testing.T, cond string, mid midVolCase, freqs, amps []float64) {
	t.Helper()
	m, err := NewSwayModel(Options{VolumeML: mid.vol, Condition: cond, Adult: true})
	if err != nil {
		t.Fatalf("NewSwayModel(%g, %s): %v", mid.vol, cond, err)
	}
	if !m.Interpolated || m.InterpLoML != mid.lo || m.InterpHiML != mid.hi {
		t.Fatalf("unexpected interp meta for (%g, %s): interp=%t lo=%g hi=%g",
			mid.vol, cond, m.Interpolated, m.InterpLoML, m.InterpHiML)
	}
	verifyInterpolatedMotions(t, cond, mid)
	verifyInterpolatedFreqs(t, cond, mid.vol)
	verifyInterpolatedAnalysis(t, cond, mid.vol, freqs, amps)
}

func verifyInterpolatedMotions(t *testing.T, cond string, mid midVolCase) {
	t.Helper()
	for _, motion := range []MotionPreset{MotionRunFitted, MotionDance} {
		tr, err := SimulatePreset(Options{VolumeML: mid.vol, Condition: cond, Adult: true}, motion)
		if err != nil {
			t.Fatalf("SimulatePreset(%g, %s, %s): %v", mid.vol, cond, motion, err)
		}
		if tr.Evidence != EvidenceInterpolated || !tr.Interpolated || tr.InterpLoML != mid.lo || tr.InterpHiML != mid.hi {
			t.Fatalf("unexpected trace evidence for (%g, %s, %s): ev=%q interp=%t lo=%g hi=%g",
				mid.vol, cond, motion, tr.Evidence, tr.Interpolated, tr.InterpLoML, tr.InterpHiML)
		}
		if len(tr.FEMMM) != 0 {
			t.Fatalf("interpolated trace (%g, %s, %s) unexpectedly attached FEM frames", mid.vol, cond, motion)
		}
		assertTraceFiniteAndBounded(t, tr, 500.0)
	}
}

func verifyInterpolatedFreqs(t *testing.T, cond string, vol float64) {
	t.Helper()
	nf, err := NaturalFrequencies(vol, cond)
	if err != nil {
		t.Fatalf("NaturalFrequencies(%g, %s): %v", vol, cond, err)
	}
	if len(nf) != dof || !isFinite(nf[0]) || nf[0] <= 0 {
		t.Fatalf("invalid natural frequencies for (%g, %s): %v", vol, cond, nf)
	}
	for i := 1; i < len(nf); i++ {
		if !isFinite(nf[i]) || nf[i] < nf[i-1] {
			t.Fatalf("non-ascending/non-finite natural frequencies for (%g, %s): %v", vol, cond, nf)
		}
	}
}

func verifyInterpolatedAnalysis(t *testing.T, cond string, vol float64, freqs, amps []float64) {
	t.Helper()
	foldRes, err := RunFoldExperiment(vol, cond, true, "y", 10.0, 2.7)
	if err != nil {
		t.Fatalf("RunFoldExperiment(%g, %s): %v", vol, cond, err)
	}
	if foldRes.Evidence != EvidenceInterpolated || !isFinite(foldRes.AI) || !isFinite(foldRes.MeanGapMM) {
		t.Fatalf("invalid fold result for (%g, %s): %+v", vol, cond, foldRes)
	}
	sm, err := RunSweepMap(vol, cond, true, "y", freqs, amps)
	if err != nil {
		t.Fatalf("RunSweepMap(%g, %s): %v", vol, cond, err)
	}
	if sm.Evidence != EvidenceInterpolated || !sm.Interpolated {
		t.Fatalf("expected INTERPOLATED sweep for (%g, %s), got ev=%q", vol, cond, sm.Evidence)
	}
	for _, row := range sm.Grid {
		for _, cell := range row {
			if !isFinite(cell.Gain) || !isFinite(cell.AI) {
				t.Fatalf("non-finite sweep cell for (%g, %s): %+v", vol, cond, cell)
			}
		}
	}
}

func TestInterpolatedVolumesMatrix(t *testing.T) {
	t.Parallel()
	mids := []midVolCase{
		{vol: 150, lo: 100.0, hi: 200.0},
		{vol: 250, lo: 200.0, hi: 300.0},
		{vol: 350, lo: 300.0, hi: 400.0},
		{vol: 467, lo: 400.0, hi: 534.21},
		{vol: 500, lo: 400.0, hi: 534.21},
		{vol: 580, lo: 534.21, hi: 635.07},
		{vol: 680, lo: 635.07, hi: 743.54},
		{vol: 800, lo: 743.54, hi: 859.93},
		{vol: 920, lo: 859.93, hi: 984.55},
	}
	freqs := []float64{2.0, 3.0, 4.0}
	amps := []float64{5.0, 15.0}
	for _, cond := range Conditions {
		for _, mid := range mids {
			verifyInterpolatedCase(t, cond, mid, freqs, amps)
		}
	}
}

func assertAllInterpolated(t *testing.T, label string, traces ...*Trace) {
	t.Helper()
	for _, tr := range traces {
		if tr.Evidence != EvidenceInterpolated {
			t.Fatalf("expected INTERPOLATED %s trace, got %q", label, tr.Evidence)
		}
	}
}

func TestInterpolatedComparisonsAt500mL(t *testing.T) {
	t.Parallel()
	const vol = 500.0
	gRes, err := SimulateGarmentComparison(vol, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	assertAllInterpolated(t, "garment", gRes.None, gRes.Bra, gRes.Sports)

	fRes, err := SimulateFPSComparison(vol, CondNone, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	assertAllInterpolated(t, "fps", fRes.Native, fRes.FPS60, fRes.FPS30)

	pRes, err := SimulatePhysBoneComparison(vol, CondNone, MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	assertAllInterpolated(t, "physbone", pRes.NatuPy, pRes.AmpMatched, pRes.PhaseMatched)

	sd, err := RunSweepDiff(vol, CondNone, CondBra, true, []string{"y"}, []float64{2.0, 3.0}, []float64{5.0})
	if err != nil {
		t.Fatal(err)
	}
	if sd.Evidence != EvidenceInterpolated || !sd.Interpolated || sd.InterpLoML != 400.0 || sd.InterpHiML != 534.21 {
		t.Fatalf("unexpected sweep diff interp metadata: %+v", sd)
	}
}

func TestInterpolationEndpointContinuity(t *testing.T) {
	t.Parallel()
	pairs := []struct {
		name     string
		nearVol  float64
		exactVol float64
	}{
		{name: "399_9999_to_400", nearVol: 399.9999, exactVol: 400.0},
		{name: "400_0001_to_400", nearVol: 400.0001, exactVol: 400.0},
		{name: "534_2099_to_534_21", nearVol: 534.2099, exactVol: 534.21},
		{name: "743_5399_to_743_54_col_boundary", nearVol: 743.5399, exactVol: 743.54},
		{name: "743_5401_to_743_54_col_boundary", nearVol: 743.5401, exactVol: 743.54},
	}

	for _, pair := range pairs {
		for _, cond := range Conditions {
			for _, motion := range []MotionPreset{MotionRunFitted, MotionDance} {
				exactTr, err := SimulatePreset(Options{VolumeML: pair.exactVol, Condition: cond, Adult: true}, motion)
				if err != nil {
					t.Fatalf("%s/%s/%s exact: %v", pair.name, cond, motion, err)
				}
				nearTr, err := SimulatePreset(Options{VolumeML: pair.nearVol, Condition: cond, Adult: true}, motion)
				if err != nil {
					t.Fatalf("%s/%s/%s near: %v", pair.name, cond, motion, err)
				}
				if nearTr.Evidence != EvidenceInterpolated {
					t.Fatalf("%s/%s/%s expected EvidenceInterpolated, got %q", pair.name, cond, motion, nearTr.Evidence)
				}
				diff := maxTraceDiffMM(t, exactTr, nearTr)
				if diff > 1e-3 {
					t.Errorf("%s/%s/%s max diff = %.6f mm (> 1e-3 mm)", pair.name, cond, motion, diff)
				}
			}
		}
	}
}

func TestInterpolatedOutOfRangeRejected(t *testing.T) {
	t.Parallel()
	for _, bad := range []float64{99.9, 985.0, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := NewSwayModel(Options{VolumeML: bad, Condition: CondNone, Adult: true}); err == nil {
			t.Fatalf("expected error for volume %g", bad)
		}
		if _, err := NaturalFrequencies(bad, CondNone); err == nil {
			t.Fatalf("expected error from NaturalFrequencies(%g)", bad)
		}
	}
}

func assertReadout400Blend(t *testing.T, rLo, rHi *readout400Coeff) {
	t.Helper()
	blended, w := interpolateReadout400(rLo, rHi, 0.5)
	if blended == nil || w != 1.0 || blended.Memory.Level != 4 {
		t.Fatalf("unexpected blended readout400 header: %+v w=%g", blended, w)
	}
	if len(blended.Vertical) != 2 || math.Abs(blended.Vertical[1]-0.6) > 1e-12 {
		t.Fatalf("unexpected blended Vertical: %+v", blended.Vertical)
	}
	if len(blended.MemoryWeights) != 1 || len(blended.MemoryWeights[0]) != 2 || len(blended.StateWeights) != 1 || len(blended.StateWeights[0]) != 2 {
		t.Fatalf("unexpected blended matrix shapes: mem=%+v state=%+v", blended.MemoryWeights, blended.StateWeights)
	}
}

func TestInterpolateSliceLengthGuards(t *testing.T) {
	t.Parallel()
	dLo := dynamicsCoeff{Straps: []strapCoeff{{Slack: 1}, {Slack: 2}, {Slack: 3}}}
	dHi := dynamicsCoeff{Straps: []strapCoeff{{Slack: 5}, {Slack: 6}}}
	dOut := interpolateDynamics(dLo, dHi, 0.5)
	if len(dOut.Straps) != 2 || dOut.Straps[0].Slack != 3 || dOut.Straps[1].Slack != 4 {
		t.Fatalf("unexpected guarded straps: %+v", dOut.Straps)
	}

	hLo := historyCoeff{CapMM: 10, Weights: [][]float64{{1, 2, 3}, {4, 5}}}
	hHi := historyCoeff{CapMM: 20, Weights: [][]float64{{3, 4}}}
	hOut := interpolateHistory(hLo, hHi, 0.5)
	if len(hOut.Weights) != 1 || len(hOut.Weights[0]) != 2 || hOut.Weights[0][0] != 2 || hOut.Weights[0][1] != 3 {
		t.Fatalf("unexpected guarded history weights: %+v", hOut.Weights)
	}

	rLo := &readout400Coeff{
		Memory:        readout400Memory{Tau: [3]float64{1, 2, 3}, Level: 2, ArmWeight: 4},
		Kind:          1,
		MemoryWeights: [][]float64{{1, 2, 3}, {9, 9}},
		Vertical:      []float64{0.2, 0.4, 0.6},
		VerticalLevel: 10,
		StateWeights:  [][]float64{{2, 4}},
		VerticalSoft:  0.1,
	}
	rHi := &readout400Coeff{
		Memory:        readout400Memory{Tau: [3]float64{3, 4, 5}, Level: 6, ArmWeight: 8},
		Kind:          1,
		MemoryWeights: [][]float64{{5, 6}},
		Vertical:      []float64{0.6, 0.8},
		VerticalLevel: 20,
		StateWeights:  [][]float64{{6, 8, 10}, {1, 2}},
		VerticalSoft:  0.5,
	}
	assertReadout400Blend(t, rLo, rHi)

	rDiff := *rHi
	rDiff.Kind = 2
	pickedLo, wLo := interpolateReadout400(rLo, &rDiff, 0.25)
	if pickedLo != rLo || math.Abs(wLo-0.75) > 1e-12 {
		t.Fatalf("expected lo for alpha=0.25 with mismatched kind, got w=%g", wLo)
	}
	pickedHi, wHi := interpolateReadout400(rLo, &rDiff, 0.75)
	if pickedHi != &rDiff || math.Abs(wHi-0.75) > 1e-12 {
		t.Fatalf("expected hi for alpha=0.75 with mismatched kind, got w=%g", wHi)
	}
}

func traceRMSE19MM(t *testing.T, a, b *Trace) float64 {
	t.Helper()
	if len(a.Frames) != len(b.Frames) {
		t.Fatalf("frame count mismatch: %d vs %d", len(a.Frames), len(b.Frames))
	}
	var sumSq float64
	count := 0
	for i := range a.Frames {
		for p := range NumPoints {
			for ax := range 3 {
				d := b.Frames[i].DispMM[p][ax] - a.Frames[i].DispMM[p][ax]
				sumSq += d * d
				count++
			}
		}
	}
	return math.Sqrt(sumSq / float64(count))
}

func TestLeaveOneOutInterpolation635mL(t *testing.T) {
	t.Parallel()
	const (
		loVol  = 534.21
		midVol = 635.07
		hiVol  = 743.54
	)
	cLo, err := loadDiscreteCoeff(loVol, CondNone)
	if err != nil {
		t.Fatal(err)
	}
	cHi, err := loadDiscreteCoeff(hiVol, CondNone)
	if err != nil {
		t.Fatal(err)
	}
	cReal, err := loadDiscreteCoeff(midVol, CondNone)
	if err != nil {
		t.Fatal(err)
	}
	alpha := (midVol - loVol) / (hiVol - loVol)
	cInterp := interpolateCoeff(cLo, cHi, midVol, alpha)

	nfReal := naturalFrequenciesFromCoeff(cReal)
	nfInterp := naturalFrequenciesFromCoeff(cInterp)
	f1DiffHz := nfInterp[0] - nfReal[0]
	if !isFinite(f1DiffHz) || math.Abs(f1DiffHz) > 0.25 {
		t.Fatalf("LOO 635.07mL f1 diff out of bound: real=%.4f Hz interp=%.4f Hz diff=%+.4f Hz", nfReal[0], nfInterp[0], f1DiffHz)
	}

	baseOpts := validatedModelOptions{
		vol:         midVol,
		cond:        CondNone,
		side:        "L",
		softness:    1.0,
		damping:     1.0,
		maxSubsteps: DefaultMaxSubsteps,
	}
	mReal := buildSwayModel(cReal, baseOpts, DefaultParts())
	mInterp := buildSwayModel(cInterp, baseOpts, DefaultParts())
	trReal, err := simulateRun(mReal, MotionRunFitted, EvidenceModel, ValidationMeta{})
	if err != nil {
		t.Fatal(err)
	}
	trInterp, err := simulateRun(mInterp, MotionRunFitted, EvidenceInterpolated, ValidationMeta{})
	if err != nil {
		t.Fatal(err)
	}
	assertTraceFiniteAndBounded(t, trInterp, 500.0)

	_, _, ptpReal := trReal.TipRangeMM()
	_, _, ptpInterp := trInterp.TipRangeMM()
	ptpDiffMM := ptpInterp - ptpReal
	rmse19MM := traceRMSE19MM(t, trReal, trInterp)
	t.Logf("LOO 635.07 mL / none / run_fitted (from 534.21 & 743.54, alpha=%.4f): f1 real=%.4f Hz interp=%.4f Hz (diff=%+.4f Hz), PtP real=%.2f mm interp=%.2f mm (diff=%+.2f mm), 19-pt RMSE=%.3f mm",
		alpha, nfReal[0], nfInterp[0], f1DiffHz, ptpReal, ptpInterp, ptpDiffMM, rmse19MM)
	if !isFinite(ptpDiffMM) || !isFinite(rmse19MM) || math.Abs(ptpDiffMM) > 5.0 || rmse19MM > 5.0 {
		t.Fatalf("LOO 635.07mL accuracy out of bound: ptpDiff=%+.2f mm rmse19=%.3f mm", ptpDiffMM, rmse19MM)
	}
}
