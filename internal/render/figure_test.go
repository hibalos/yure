package render

import (
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/physics"
)

func loadTestPair(t *testing.T, vol float64) (active, twin *physics.Trace) {
	t.Helper()
	var err error
	active, err = physics.SimulatePreset(physics.Options{VolumeML: vol, Condition: physics.CondNone, Adult: true}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	twin, err = physics.SimulatePreset(physics.Options{VolumeML: vol, Condition: physics.CondNone, Adult: true, Parts: new(physics.LinearTwinParts())}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	return active, twin
}

func TestFigureViews(t *testing.T) {
	t.Parallel()
	active, twin := loadTestPair(t, 743.54)

	const fixedScaleLabel = "mm/dot (1:1 fixed)"
	tests := []struct {
		name      string
		opts      FigureOptions
		expect    string
		wantScale string
	}{
		{name: "profile_strobe", opts: FigureOptions{View: DefaultView(), Cursor: -1, ColW: 24, ColH: 12}, expect: "SIDE PROFILE (Z-Y projected, virtual chest wall)", wantScale: fixedScaleLabel},
		{name: "profile_live", opts: FigureOptions{View: DefaultView(), Cursor: 10, ColW: 24, ColH: 12}, expect: "trail=N3", wantScale: fixedScaleLabel},
		{name: "mesh_strobe", opts: FigureOptions{View: ViewSpec{Mode: ViewMesh, Plane: PlaneFront}, Cursor: -1, ColW: 24, ColH: 12}, expect: "FRONT MESH (X-Y)", wantScale: fixedScaleLabel},
		{name: "mesh_live", opts: FigureOptions{View: ViewSpec{Mode: ViewMesh, Plane: PlaneFront}, Cursor: 10, ColW: 24, ColH: 12}, expect: "t=", wantScale: fixedScaleLabel},
		{name: "orbit_front", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlaneFront}, Cursor: -1, ColW: 24, ColH: 11}, expect: "ORBIT FRONT (X-Y)", wantScale: fixedScaleLabel},
		{name: "orbit_side", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlaneSide}, Cursor: -1, ColW: 24, ColH: 11}, expect: "ORBIT SIDE (Z-Y)", wantScale: fixedScaleLabel},
		{name: "orbit_phase", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlanePhase}, Cursor: -1, ColW: 24, ColH: 11}, expect: "PHASE (Y-Vy)", wantScale: "cm/s/dot"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out := Figure(active, twin, tt.opts)
			if !strings.Contains(out, tt.expect) {
				t.Fatalf("expected %q in figure output:\n%s", tt.expect, out)
			}
			if !strings.Contains(out, tt.wantScale) {
				t.Fatalf("expected scale %q in output:\n%s", tt.wantScale, out)
			}
			if !strings.Contains(out, "STRAP LINEARIZED") || strings.Contains(out, "LINEAR TWIN (NO STRAP)") {
				t.Fatalf("expected column label STRAP LINEARIZED in output:\n%s", out)
			}
		})
	}
}

func TestFigureDoubtfulModelBadge(t *testing.T) {
	t.Parallel()
	active, err := physics.SimulatePreset(physics.Options{
		VolumeML:  400,
		Condition: physics.CondSports,
		Adult:     true,
		Parts:     new(physics.LinearTwinParts()),
	}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	twin := active
	out := Figure(active, twin, FigureOptions{View: DefaultView(), Cursor: -1})
	if !strings.Contains(out, "[DOUBTFUL FEM + MODEL]") {
		t.Fatalf("expected [DOUBTFUL FEM + MODEL] badge in output:\n%s", out)
	}
}

func TestFigureWithoutFEM(t *testing.T) {
	t.Parallel()
	active, twin := loadTestPair(t, 300)
	out := Figure(active, twin, FigureOptions{View: DefaultView(), Cursor: -1})
	if !strings.Contains(out, "FEM (n/a for combo)") {
		t.Fatalf("expected missing FEM header, got:\n%s", out)
	}
}

func TestFoldSweepPointMap(t *testing.T) {
	t.Parallel()
	res, err := physics.RunFoldExperiment(400, physics.CondNone, true, "y", 20.0, 2.7)
	if err != nil {
		t.Fatal(err)
	}
	foldOut := Fold(res, 40, 8, false)
	if !strings.Contains(foldOut, "FOLD (Half-Cycle Overlay)") {
		t.Fatalf("unexpected fold output:\n%s", foldOut)
	}

	negRes := &physics.FoldResult{
		VolumeML:   400,
		Condition:  physics.CondNone,
		Axis:       "y",
		FreqHz:     2.7,
		AmpMS2:     20,
		PhaseDeg:   []float64{0, 90, 180},
		UpMM:       []float64{0, 20, -5},
		DownMirror: []float64{0, -15, 0},
		MaxUpMM:    20,
		MaxDownMM:  15,
	}
	negOut := Fold(negRes, 40, 8, false)
	if !strings.Contains(negOut, "0.0 │") || !strings.Contains(negOut, "-18.5 │") {
		t.Fatalf("expected 0.0 baseline and negative axis tick in Fold output:\n%s", negOut)
	}

	sm, err := physics.RunSweepMap(400, physics.CondNone, true, "y", []float64{2.0, 3.5}, []float64{1.0, 10.0})
	if err != nil {
		t.Fatal(err)
	}
	sweepOut := Sweep(sm, false)
	if !strings.Contains(sweepOut, "SWEEP (Nonlinear Resonance Map)") {
		t.Fatalf("unexpected sweep output:\n%s", sweepOut)
	}

	var fr physics.FrameData
	fr.DispMM[physics.TipIndex][1] = 25.0
	pmOut := PointMap19(fr, false)
	if !strings.Contains(pmOut, "+25.0") {
		t.Fatalf("unexpected point map output:\n%s", pmOut)
	}
}
