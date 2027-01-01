package physics

import (
	"math"
	"testing"
)

func assertPointsClose(t *testing.T, label string, got, rest, disp [NumPoints]Vec3) {
	t.Helper()
	for p := range NumPoints {
		for a := range 3 {
			want := rest[p][a] + disp[p][a]
			if math.Abs(got[p][a]-want) > 1e-9 {
				t.Fatalf("%s[%d][%d] = %g, want %g", label, p, a, got[p][a], want)
			}
		}
	}
}

func TestTraceSurfaceCoordinatesAndExtremes(t *testing.T) {
	t.Parallel()
	m, err := NewSwayModel(Options{VolumeML: 743.54, Condition: CondNone, Adult: true})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: CondNone, Adult: true}, MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}

	var restScaled [NumPoints]Vec3
	for p := range NumPoints {
		restScaled[p] = Vec3{m.Rest[p][0] * 1000.0, m.Rest[p][1] * 1000.0, m.Rest[p][2] * 1000.0}
	}
	assertPointsClose(t, "RestMM", tr.RestMM, restScaled, [NumPoints]Vec3{})

	maxIdx, minIdx, ok := tr.TipExtremes()
	if !ok {
		t.Fatal("expected valid TipExtremes")
	}
	maxY, minY, _ := tr.TipRangeMM()
	if tr.Frames[maxIdx].DispMM[TipIndex][1] != maxY || tr.Frames[minIdx].DispMM[TipIndex][1] != minY {
		t.Fatal("TipExtremes mismatch with TipRangeMM")
	}
	surf, ok := tr.SurfaceMM(maxIdx)
	if !ok {
		t.Fatal("expected valid SurfaceMM")
	}
	assertPointsClose(t, "SurfaceMM", surf, tr.RestMM, tr.Frames[maxIdx].DispMM)

	fMaxIdx, fMinIdx, ok := tr.FEMTipExtremes()
	if !ok {
		t.Fatal("expected valid FEMTipExtremes")
	}
	fMaxY, fMinY, _, _ := tr.FEMTipRangeMM()
	if tr.FEMMM[fMaxIdx][TipIndex][1] != fMaxY || tr.FEMMM[fMinIdx][TipIndex][1] != fMinY {
		t.Fatal("FEMTipExtremes mismatch with FEMTipRangeMM")
	}
	femSurf, ok := tr.FEMSurfaceMM(fMaxIdx)
	if !ok {
		t.Fatal("expected valid FEMSurfaceMM")
	}
	assertPointsClose(t, "FEMSurfaceMM", femSurf, tr.RestMM, tr.FEMMM[fMaxIdx])

	if _, ok := tr.SurfaceMM(-1); ok {
		t.Fatal("expected false for negative index")
	}
	if _, ok := tr.SurfaceMM(len(tr.Frames)); ok {
		t.Fatal("expected false for out-of-range index")
	}
	if _, ok := tr.FEMSurfaceMM(len(tr.FEMMM)); ok {
		t.Fatal("expected false for out-of-range FEM index")
	}
}

func TestTopActiveStraps(t *testing.T) {
	t.Parallel()
	tr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: CondNone, Adult: true}, MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	idxs, peaks := tr.TopActiveStraps(4)
	if len(idxs) == 0 || len(idxs) > 4 {
		t.Fatalf("expected 1..4 active straps, got %d", len(idxs))
	}
	for i := 1; i < len(idxs); i++ {
		if peaks[idxs[i]] > peaks[idxs[i-1]] {
			t.Fatalf("straps not sorted descending: %v", idxs)
		}
	}
}

func TestClassifyEvidence(t *testing.T) {
	t.Parallel()
	def := DefaultParts()
	lin := LinearTwinParts()

	tests := []struct {
		name     string
		vol      float64
		cond     string
		motion   MotionPreset
		softness float64
		damping  float64
		parts    PartsConfig
		want     EvidenceLevel
	}{
		{name: "fem_743_run_fitted", vol: 743.54, cond: CondNone, motion: MotionRunFitted, softness: 1, damping: 1, parts: def, want: EvidenceFEM},
		{name: "doubtful_sports_run", vol: 400, cond: CondSports, motion: MotionRunFitted, softness: 1, damping: 1, parts: def, want: EvidenceDoubtful},
		{name: "doubtful_743_unseen_none", vol: 743.54, cond: CondNone, motion: MotionRunUnseen, softness: 1, damping: 1, parts: def, want: EvidenceDoubtful},
		{name: "model_300_run", vol: 300, cond: CondNone, motion: MotionRunFitted, softness: 1, damping: 1, parts: def, want: EvidenceModel},
		{name: "model_linear_parts", vol: 743.54, cond: CondNone, motion: MotionRunFitted, softness: 1, damping: 1, parts: lin, want: EvidenceModel},
		{name: "model_sine", vol: 743.54, cond: CondNone, motion: MotionSineY, softness: 1, damping: 1, parts: def, want: EvidenceModel},
		{name: "fem_dance_400_none", vol: 400, cond: CondNone, motion: MotionDance, softness: 1, damping: 1, parts: def, want: EvidenceFEM},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := ClassifyEvidence(tt.vol, tt.cond, tt.motion, tt.softness, tt.damping, tt.parts)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
