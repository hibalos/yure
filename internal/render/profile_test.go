package render

import (
	"math"
	"testing"

	"github.com/hibalos/yure/internal/physics"
)

func TestCatmullRom(t *testing.T) {
	t.Parallel()
	if got := CatmullRom(nil, 6); got != nil {
		t.Fatalf("expected nil for empty input, got %v", got)
	}
	single := [][2]float64{{3, 4}}
	if got := CatmullRom(single, 6); len(got) != 1 || got[0] != single[0] {
		t.Fatalf("unexpected single-point spline: %v", got)
	}

	ctrl := [][2]float64{{0, 0}, {10, 20}, {10, 20}, {30, 5}, {40, -10}}
	samples := 8
	curve := CatmullRom(ctrl, samples)
	wantLen := (len(ctrl)-1)*samples + 1
	if len(curve) != wantLen {
		t.Fatalf("len(curve) = %d, want %d", len(curve), wantLen)
	}
	for i, p := range curve {
		if math.IsNaN(p[0]) || math.IsInf(p[0], 0) || math.IsNaN(p[1]) || math.IsInf(p[1], 0) {
			t.Fatalf("curve[%d] not finite: %v", i, p)
		}
	}
	for ci, want := range ctrl {
		got := curve[ci*samples]
		if math.Abs(got[0]-want[0]) > 1e-6 || math.Abs(got[1]-want[1]) > 1e-6 {
			t.Fatalf("control point %d mismatch: got %v, want %v", ci, got, want)
		}
	}
}

func TestChestWallZAcrossVolumes(t *testing.T) {
	t.Parallel()
	for _, vol := range []float64{100, 400, 743.54, 984.55} {
		m, err := physics.NewSwayModel(physics.Options{VolumeML: vol, Condition: physics.CondNone, Adult: true})
		if err != nil {
			t.Fatal(err)
		}
		var restMM [physics.NumPoints]physics.Vec3
		for p := range physics.NumPoints {
			restMM[p] = physics.Vec3{m.Rest[p][0] * 1000, m.Rest[p][1] * 1000, m.Rest[p][2] * 1000}
		}
		wallZ := ChestWallZ(restMM)
		if wallZ >= restMM[idxT2][2] || wallZ >= restMM[idxU3][2] {
			t.Fatalf("vol %g: wallZ=%.2f not behind T2=%.2f / U3=%.2f", vol, wallZ, restMM[idxT2][2], restMM[idxU3][2])
		}
		pts := SideProfileControlPoints(restMM, restMM)
		if len(pts) != 7 || pts[0][0] != wallZ || pts[6][0] != wallZ {
			t.Fatalf("vol %g: unexpected side profile endpoints: %v", vol, pts)
		}
		if pts[0][1] <= pts[1][1] || pts[6][1] >= pts[5][1] {
			t.Fatalf("vol %g: expected wall anchors outside T2/B3 Y range: %v", vol, pts)
		}
		moved := restMM
		moved[idxB3][1] += 25.0
		movedPts := SideProfileControlPoints(restMM, moved)
		if movedPts[6][1] != restMM[idxB3][1]-10.0 {
			t.Fatalf("vol %g: expected fixed imfY=%g, got %g", vol, restMM[idxB3][1]-10.0, movedPts[6][1])
		}
	}
}

func TestDrawProfileLiveExcludesLateralPoints(t *testing.T) {
	t.Parallel()
	tr, err := physics.SimulatePreset(physics.Options{VolumeML: 743.54, Condition: physics.CondNone, Adult: true}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	// Place lateral landmark U5 (index 6) far behind chest wall so any plotted dot is unmistakable.
	farZ := ChestWallZ(tr.RestMM) - 60.0
	tr.RestMM[6][2] = farZ
	tr.Frames[0].DispMM[6] = physics.Vec3{0, 0, 0}

	vp := FitBoundsViewport(24, 12, false, [][2]float64{{farZ - 10, tr.RestMM[6][1] - 20}, {tr.RestMM[idxN3][2] + 40, tr.RestMM[idxT2][1] + 20}})
	cv := NewBrailleCanvas(24, 12)
	drawProfileLive(cv, vp, tr, false, ColorCyan, 0)

	lx, ly := vp.ToDot(farZ, tr.RestMM[6][1])
	cellIdx := (ly/4)*cv.Cols + (lx / 2)
	if cv.bits[cellIdx]&brailleBit[ly%4][lx%2] != 0 {
		t.Fatalf("expected lateral landmark U5 dot to be excluded from live side profile")
	}
}
