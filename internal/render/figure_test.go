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

	tests := []struct {
		name   string
		opts   FigureOptions
		expect string
	}{
		{name: "profile_strobe", opts: FigureOptions{View: DefaultView(), Cursor: -1, ColW: 24, ColH: 12}, expect: "SIDE PROFILE (Z-Y)"},
		{name: "profile_live", opts: FigureOptions{View: DefaultView(), Cursor: 10, ColW: 24, ColH: 12}, expect: "trail=N3"},
		{name: "mesh_strobe", opts: FigureOptions{View: ViewSpec{Mode: ViewMesh, Plane: PlaneFront}, Cursor: -1, ColW: 24, ColH: 12}, expect: "FRONT MESH (X-Y)"},
		{name: "mesh_live", opts: FigureOptions{View: ViewSpec{Mode: ViewMesh, Plane: PlaneFront}, Cursor: 10, ColW: 24, ColH: 12}, expect: "t="},
		{name: "orbit_front", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlaneFront}, Cursor: -1, ColW: 24, ColH: 11}, expect: "ORBIT FRONT (X-Y)"},
		{name: "orbit_side", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlaneSide}, Cursor: -1, ColW: 24, ColH: 11}, expect: "ORBIT SIDE (Z-Y)"},
		{name: "orbit_phase", opts: FigureOptions{View: ViewSpec{Mode: ViewOrbit, Plane: PlanePhase}, Cursor: -1, ColW: 24, ColH: 11}, expect: "PHASE (Y-Vy)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out := Figure(active, twin, tt.opts)
			if !strings.Contains(out, tt.expect) {
				t.Fatalf("expected %q in figure output:\n%s", tt.expect, out)
			}
			if !strings.Contains(out, "mm/dot (1:1 fixed)") {
				t.Fatalf("expected fixed scale header in output:\n%s", out)
			}
		})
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
