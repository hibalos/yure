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
		{name: "doubtful_sports_run_linear", vol: 400, cond: CondSports, motion: MotionRunFitted, softness: 1, damping: 1, parts: lin, want: EvidenceDoubtfulModel},
		{name: "doubtful_743_unseen_none", vol: 743.54, cond: CondNone, motion: MotionRunUnseen, softness: 1, damping: 1, parts: def, want: EvidenceDoubtful},
		{name: "model_300_run", vol: 300, cond: CondNone, motion: MotionRunFitted, softness: 1, damping: 1, parts: def, want: EvidenceModel},
		{name: "model_300_sports_run", vol: 300, cond: CondSports, motion: MotionRunFitted, softness: 1, damping: 1, parts: def, want: EvidenceModel},
		{name: "model_linear_parts", vol: 743.54, cond: CondNone, motion: MotionRunFitted, softness: 1, damping: 1, parts: lin, want: EvidenceModel},
		{name: "model_sine", vol: 743.54, cond: CondNone, motion: MotionSineY, softness: 1, damping: 1, parts: def, want: EvidenceModel},
		{name: "fem_dance_400_none", vol: 400, cond: CondNone, motion: MotionDance, softness: 1, damping: 1, parts: def, want: EvidenceFEM},
		{name: "fem_dance_400_sports", vol: 400, cond: CondSports, motion: MotionDance, softness: 1, damping: 1, parts: def, want: EvidenceFEM},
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

func TestValidateMotionPreset(t *testing.T) {
	t.Parallel()
	for _, valid := range []MotionPreset{MotionRunFitted, MotionRunUnseen, MotionDance, MotionSineY} {
		got, err := ValidateMotionPreset(string(valid))
		if err != nil || got != valid {
			t.Fatalf("ValidateMotionPreset(%q) = (%q, %v)", valid, got, err)
		}
	}
	if _, err := ValidateMotionPreset("jump"); err == nil {
		t.Fatal("expected error for invalid motion preset")
	}
}

func TestSimulateSineValidationAndSync(t *testing.T) {
	t.Parallel()
	opts := Options{VolumeML: 400, Condition: CondNone, Adult: true}
	tests := []struct {
		name   string
		axis   string
		amp    float64
		freq   float64
		sample float64
		warmup int
		record int
	}{
		{name: "bad_axis", axis: "w", amp: 10, freq: 2.0, sample: 120, warmup: 1, record: 1},
		{name: "freq_low", axis: "y", amp: 10, freq: 0.1, sample: 120, warmup: 1, record: 1},
		{name: "freq_high", axis: "y", amp: 10, freq: 25.0, sample: 120, warmup: 1, record: 1},
		{name: "freq_nan", axis: "y", amp: 10, freq: math.NaN(), sample: 120, warmup: 1, record: 1},
		{name: "amp_zero", axis: "y", amp: 0, freq: 2.0, sample: 120, warmup: 1, record: 1},
		{name: "amp_high", axis: "y", amp: 150, freq: 2.0, sample: 120, warmup: 1, record: 1},
		{name: "neg_warmup", axis: "y", amp: 10, freq: 2.0, sample: 120, warmup: -1, record: 1},
		{name: "zero_record", axis: "y", amp: 10, freq: 2.0, sample: 120, warmup: 1, record: 0},
		{name: "inf_sample", axis: "y", amp: 10, freq: 2.0, sample: math.Inf(1), warmup: 1, record: 1},
		{name: "exceed_step_cap", axis: "y", amp: 10, freq: 0.2, sample: 1200, warmup: 100, record: 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := SimulateSine(opts, tt.axis, tt.amp, tt.freq, tt.sample, tt.warmup, tt.record); err == nil {
				t.Fatalf("expected error for %s", tt.name)
			}
		})
	}

	tr, err := SimulateSine(opts, "Y", 10.0, 2.7, 180.0, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	stepsPerCycle := len(tr.Frames) / 2
	if stepsPerCycle%2 != 0 || stepsPerCycle < minStepsPerCycle || stepsPerCycle > maxStepsPerCycle {
		t.Fatalf("expected even stepsPerCycle in [%d,%d], got %d", minStepsPerCycle, maxStepsPerCycle, stepsPerCycle)
	}
	wantDT := 1.0 / (2.7 * float64(stepsPerCycle))
	if math.Abs(tr.DT-wantDT) > 1e-12 {
		t.Fatalf("tr.DT = %.15g, want %.15g", tr.DT, wantDT)
	}
}

func TestTraceMetadataAndRightSide(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		opts     Options
		motion   MotionPreset
		wantEv   EvidenceLevel
		wantQual string
		wantRole string
		wantFEM  bool
	}{
		{
			name:     "left_743_run_fitted",
			opts:     Options{VolumeML: 743.54, Condition: CondNone, Adult: true, Side: "L"},
			motion:   MotionRunFitted,
			wantEv:   EvidenceFEM,
			wantQual: femQualityOK,
			wantRole: "fitted",
			wantFEM:  true,
		},
		{
			name:     "right_743_run_fitted_no_fem",
			opts:     Options{VolumeML: 743.54, Condition: CondNone, Adult: true, Side: "R"},
			motion:   MotionRunFitted,
			wantEv:   EvidenceModel,
			wantQual: "",
			wantRole: "",
			wantFEM:  false,
		},
		{
			name:     "sports_400_dance_ok",
			opts:     Options{VolumeML: 400, Condition: CondSports, Adult: true},
			motion:   MotionDance,
			wantEv:   EvidenceFEM,
			wantQual: femQualityOK,
			wantRole: "fitted",
			wantFEM:  true,
		},
		{
			name:     "sports_300_run_model",
			opts:     Options{VolumeML: 300, Condition: CondSports, Adult: true},
			motion:   MotionRunFitted,
			wantEv:   EvidenceModel,
			wantQual: "",
			wantRole: "",
			wantFEM:  false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tr, err := SimulatePreset(tt.opts, tt.motion)
			if err != nil {
				t.Fatal(err)
			}
			hasFEM := len(tr.FEMMM) > 0
			if tr.Evidence != tt.wantEv || tr.FEMQuality != tt.wantQual || tr.ValidationRole != tt.wantRole || hasFEM != tt.wantFEM {
				t.Fatalf("got ev=%q qual=%q role=%q hasFEM=%t; want ev=%q qual=%q role=%q hasFEM=%t",
					tr.Evidence, tr.FEMQuality, tr.ValidationRole, hasFEM,
					tt.wantEv, tt.wantQual, tt.wantRole, tt.wantFEM)
			}
		})
	}
}

func TestInterpolatedDoubtfulPropagation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		vol          float64
		cond         string
		motion       MotionPreset
		wantQual     string
		wantDoubtful bool
	}{
		{name: "500_sports_run_fitted", vol: 500, cond: CondSports, motion: MotionRunFitted, wantQual: femQualityDoubt, wantDoubtful: true},
		{name: "500_sports_run_unseen", vol: 500, cond: CondSports, motion: MotionRunUnseen, wantQual: femQualityDoubt, wantDoubtful: true},
		{name: "500_sports_dance", vol: 500, cond: CondSports, motion: MotionDance, wantQual: "", wantDoubtful: false},
		{name: "500_none_run_fitted", vol: 500, cond: CondNone, motion: MotionRunFitted, wantQual: "", wantDoubtful: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr, err := SimulatePreset(Options{VolumeML: tc.vol, Condition: tc.cond, Adult: true}, tc.motion)
			if err != nil {
				t.Fatal(err)
			}
			if tr.Evidence != EvidenceInterpolated || !tr.Interpolated {
				t.Fatalf("expected INTERPOLATED evidence, got ev=%q interp=%t", tr.Evidence, tr.Interpolated)
			}
			if tr.FEMQuality != tc.wantQual || tr.IsDoubtful() != tc.wantDoubtful {
				t.Fatalf("got qual=%q doubtful=%t, want qual=%q doubtful=%t",
					tr.FEMQuality, tr.IsDoubtful(), tc.wantQual, tc.wantDoubtful)
			}
		})
	}
}
