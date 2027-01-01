package physics

import (
	"math"
	"testing"
)

func TestArmSwing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		left  float64
		right float64
		want  float64
	}{
		{name: "zero", left: 0, right: 0, want: 0},
		{name: "mid", left: 31, right: 0, want: 0.5},
		{name: "clamp_high", left: 90, right: -20, want: 1.0},
		{name: "clamp_low", left: -90, right: 20, want: -1.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ArmSwing(tt.left, tt.right); math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("ArmSwing(%g, %g) = %g, want %g", tt.left, tt.right, got, tt.want)
			}
		})
	}
}

func TestSineDrive(t *testing.T) {
	t.Parallel()
	dX := SineDrive("x", 10, 2, 0.125)
	if math.Abs(dX[0]+10) > 1e-9 || math.Abs(dX[1]+Gravity) > 1e-9 {
		t.Fatalf("unexpected x sine drive: %v", dX)
	}
	dZ := SineDrive("z", 5, 2, 0.125)
	if math.Abs(dZ[2]+5) > 1e-9 {
		t.Fatalf("unexpected z sine drive: %v", dZ)
	}
	dY := SineDrive("y", 8, 2, 0.125)
	if math.Abs(dY[1]+Gravity+8) > 1e-9 {
		t.Fatalf("unexpected y sine drive: %v", dY)
	}
}

func TestDriveFromPoses(t *testing.T) {
	t.Parallel()
	ident := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}

	if _, err := DriveFromPoses([][3]float64{{0, 0, 0}}, [][3][3]float64{ident}, 60, false); err == nil {
		t.Fatal("expected error for fewer than 3 frames")
	}
	if _, err := DriveFromPoses(make([][3]float64, 5), make([][3][3]float64, 5), 0, false); err == nil {
		t.Fatal("expected error for fps <= 0")
	}

	pos := make([][3]float64, 20)
	rots := make([][3][3]float64, 20)
	for i := range rots {
		rots[i] = ident
	}

	for _, loop := range []bool{false, true} {
		drives, err := DriveFromPoses(pos, rots, 60, loop)
		if err != nil {
			t.Fatalf("loop=%v: %v", loop, err)
		}
		if len(drives) != len(pos) {
			t.Fatalf("loop=%v: len=%d, want %d", loop, len(drives), len(pos))
		}
		for i, dr := range drives {
			for k := range 9 {
				if math.Abs(dr[k]-AtRest[k]) > 1e-9 {
					t.Fatalf("loop=%v frame %d[%d] = %g, want %g", loop, i, k, dr[k], AtRest[k])
				}
			}
		}
	}
}
