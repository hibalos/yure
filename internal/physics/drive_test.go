package physics

import (
	"math"
	"strings"
	"testing"
)

func TestArmSwing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		left    float64
		right   float64
		want    float64
		wantErr bool
	}{
		{name: "zero", left: 0, right: 0, want: 0},
		{name: "mid", left: 31, right: 0, want: 0.5},
		{name: "clamp_high", left: 90, right: -20, want: 1.0},
		{name: "clamp_low", left: -90, right: 20, want: -1.0},
		{name: "nan_left", left: math.NaN(), right: 0, wantErr: true},
		{name: "nan_right", left: 0, right: math.NaN(), wantErr: true},
		{name: "inf_left", left: math.Inf(1), right: 0, wantErr: true},
		{name: "neg_inf_right", left: 0, right: math.Inf(-1), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ArmSwing(tt.left, tt.right)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ArmSwing(%g, %g) err = %v, wantErr = %v", tt.left, tt.right, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("ArmSwing(%g, %g) = %g, want %g", tt.left, tt.right, got, tt.want)
			}
		})
	}
}

func TestValidateAxis(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "lower_x", in: "x", want: "x"},
		{name: "upper_y", in: "Y", want: "y"},
		{name: "trim_z", in: " Z ", want: "z"},
		{name: "empty", in: "", wantErr: true},
		{name: "invalid", in: "w", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateAxis(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateAxis(%q) err = %v, wantErr = %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ValidateAxis(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSineDrive(t *testing.T) {
	t.Parallel()
	dX, err := SineDrive("x", 10, 2, 0.125)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(dX[0]+10) > 1e-9 || math.Abs(dX[1]+Gravity) > 1e-9 {
		t.Fatalf("unexpected x sine drive: %v", dX)
	}
	dZ, err := SineDrive("Z", 5, 2, 0.125)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(dZ[2]+5) > 1e-9 {
		t.Fatalf("unexpected z sine drive: %v", dZ)
	}
	dY, err := SineDrive("y", 8, 2, 0.125)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(dY[1]+Gravity+8) > 1e-9 {
		t.Fatalf("unexpected y sine drive: %v", dY)
	}
	if _, err := SineDrive("invalid", 8, 2, 0.125); err == nil {
		t.Fatal("expected error for invalid axis")
	}
	if _, err := SineDrive("y", math.NaN(), 2, 0.125); err == nil {
		t.Fatal("expected error for NaN amplitude")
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

func rotY(a float64) [3][3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3][3]float64{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}

func rotX(a float64) [3][3]float64 {
	c, s := math.Cos(a), math.Sin(a)
	return [3][3]float64{{1, 0, 0}, {0, c, -s}, {0, s, c}}
}

func matMul3(a, b [3][3]float64) [3][3]float64 {
	var out [3][3]float64
	for i := range 3 {
		for j := range 3 {
			out[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return out
}

func assertDrivesClose(t *testing.T, got, want [][9]float64, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len(got)=%d, want %d", len(got), len(want))
	}
	for i := range want {
		for k := range 9 {
			if math.Abs(got[i][k]-want[i][k]) > tol {
				t.Fatalf("frame %d[%d] = %.15g, want %.15g (diff=%g > %g)",
					i, k, got[i][k], want[i][k], math.Abs(got[i][k]-want[i][k]), tol)
			}
		}
	}
}

// TestDriveFromPosesV020Parity checks exact agreement against upstream NatuPy v0.2.0 (631e85f) drive.py.
func TestDriveFromPosesV020Parity(t *testing.T) {
	t.Parallel()
	const fps = 60.0
	const h = 1.0 / fps

	t.Run("non_loop_5_frames", func(t *testing.T) {
		t.Parallel()
		pos := make([][3]float64, 5)
		rots := make([][3][3]float64, 5)
		for i := range 5 {
			fi := float64(i)
			pos[i] = [3]float64{
				0.5*2.0*(fi*h)*(fi*h) + 0.01*math.Sin(fi),
				0.5*(-3.0)*(fi*h)*(fi*h) + 0.02*math.Cos(fi),
				0.005 * fi * fi * h * h,
			}
			rots[i] = matMul3(rotY(0.15*fi), rotX(0.08*math.Sin(fi)))
		}
		want := [][9]float64{
			{23.5575330248706, 43.3106318883429, -0.01, 4.03148350379009, 8.99659844030147, -0.302929468649427, -222.391634983097, -1.11886757945982, -19.6099727542006},
			{23.29450170384, 43.448674870369, 0.589185169685259, 2.17821987893095, 8.98727454380597, -0.466345908267766, -222.391634983097, -1.11886757945982, -19.6099727542006},
			{35.6556889198597, -41.8823850889635, 14.1004177365095, -1.67768914786491, 8.9857102579892, -0.503930387382611, -240.317448232406, 0.931153281446839, 15.0998352604193},
			{-3.83058573137733, -78.2655295661739, -0.977983956166483, -3.9911384212752, 8.99633628698016, -0.0782137750621385, -37.2964645768288, 0.343970197469226, 35.9861582180374},
			{-3.50939487782163, -77.9601239711353, -7.14326087542165, -4.30194229274877, 8.99920270529241, 0.22167087675484, -37.2964645768288, 0.343970197469226, 35.9861582180374},
		}
		got, err := DriveFromPoses(pos, rots, fps, false)
		if err != nil {
			t.Fatal(err)
		}
		assertDrivesClose(t, got, want, 1e-10)
	})

	t.Run("loop_6_frames", func(t *testing.T) {
		t.Parallel()
		const n = 6
		pos := make([][3]float64, n)
		rots := make([][3][3]float64, n)
		for i := range n {
			theta := 2.0 * math.Pi * float64(i) / n
			pos[i] = [3]float64{0.03 * math.Sin(theta), 0.02 * math.Cos(theta), 0.01 * math.Sin(2.0*theta)}
			rots[i] = rotY(0.25 * math.Sin(theta))
		}
		want := [][9]float64{
			{-2.12337525340445e-08, 76.5933381738565, -3.53896112414986e-08, 0, 12.9903810567666, 0, 0, 0, 0},
			{69.4322652676639, 33.3933531404939, 206.804933710494, 0, 6.49519052838329, 0, 0, -779.422863405995, 0},
			{149.800934035752, -53.006650735832, -158.583732709376, 0, -6.49519052838329, 0, 0, -779.422863405995, 0},
			{1.10374804762614e-06, -96.2066501971656, 1.83958004384976e-06, 0, -12.9903810567666, 0, 0, 1.06581410364015e-13, 0},
			{-69.4322707165352, -53.0066484755056, 206.804927744244, 0, -6.49519052838329, 0, 0, 779.422863405994, 0},
			{-149.800913700287, 33.3933440991877, -158.583710443025, 0, 6.49519052838329, 0, 0, 779.422863405995, 0},
		}
		got, err := DriveFromPoses(pos, rots, fps, true)
		if err != nil {
			t.Fatal(err)
		}
		assertDrivesClose(t, got, want, 1e-10)
	})

	t.Run("non_loop_3_frames_exact_quadratic", func(t *testing.T) {
		t.Parallel()
		pos := make([][3]float64, 3)
		rots := make([][3][3]float64, 3)
		for i := range 3 {
			fi := float64(i)
			pos[i] = [3]float64{
				0.5 * 4.0 * (fi * h) * (fi * h),
				0.5 * (-6.0) * (fi * h) * (fi * h),
				0.5 * 2.5 * (fi * h) * (fi * h),
			}
			rots[i] = rotY(0)
		}
		want := [][9]float64{
			{-4, -3.80665, -2.5, 0, 0, 0, 0, 0, 0},
			{-4, -3.80665, -2.5, 0, 0, 0, 0, 0, 0},
			{-4, -3.80665, -2.5, 0, 0, 0, 0, 0, 0},
		}
		got, err := DriveFromPoses(pos, rots, fps, false)
		if err != nil {
			t.Fatal(err)
		}
		assertDrivesClose(t, got, want, 1e-10)
	})
}

func TestDriveFromPosesV020Validation(t *testing.T) {
	t.Parallel()
	ident := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	okPos := [][3]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}
	okRots := [][3][3]float64{ident, ident, ident}

	t.Run("fps_range_and_finiteness", func(t *testing.T) {
		t.Parallel()
		for _, badFPS := range []float64{0, -60, math.NaN(), math.Inf(1), 1e200, 1e-200} {
			if _, err := DriveFromPoses(okPos, okRots, badFPS, false); err == nil {
				t.Fatalf("expected error for fps=%g", badFPS)
			}
		}
	})

	t.Run("non_finite_position", func(t *testing.T) {
		t.Parallel()
		badPos := [][3]float64{{0, 0, 0}, {0, math.NaN(), 0}, {0, 0, 0}}
		if _, err := DriveFromPoses(badPos, okRots, 60, false); err == nil || !strings.Contains(err.Error(), "frame 1") {
			t.Fatalf("expected frame 1 position error, got %v", err)
		}
	})

	t.Run("non_finite_output_overflow", func(t *testing.T) {
		t.Parallel()
		hugePos := [][3]float64{{0, 0, 0}, {1e305, 0, 0}, {0, 0, 0}}
		if _, err := DriveFromPoses(hugePos, okRots, 60, false); err == nil || !strings.Contains(err.Error(), "non-finite drive") {
			t.Fatalf("expected non-finite drive error, got %v", err)
		}
	})
}

func TestDriveFromPosesV020RotationsAnd180(t *testing.T) {
	t.Parallel()
	ident := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	okPos := [][3]float64{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}

	t.Run("rotation_matrix_validation", func(t *testing.T) {
		t.Parallel()
		// Scaled (> 0.002)
		scaled := [3][3]float64{{1.01, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		if _, err := DriveFromPoses(okPos, [][3][3]float64{ident, scaled, ident}, 60, false); err == nil {
			t.Fatal("expected error for scaled rotation matrix")
		}
		// Sheared (> 0.002)
		sheared := [3][3]float64{{1, 0.01, 0}, {0, 1, 0}, {0, 0, 1}}
		if _, err := DriveFromPoses(okPos, [][3][3]float64{ident, sheared, ident}, 60, false); err == nil {
			t.Fatal("expected error for sheared rotation matrix")
		}
		// Reflection (det = -1)
		reflected := [3][3]float64{{-1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		if _, err := DriveFromPoses(okPos, [][3][3]float64{ident, reflected, ident}, 60, false); err == nil {
			t.Fatal("expected error for left-handed reflection matrix")
		}
		// Non-finite entry
		nanRot := [3][3]float64{{1, 0, 0}, {0, math.NaN(), 0}, {0, 0, 1}}
		if _, err := DriveFromPoses(okPos, [][3][3]float64{ident, nanRot, ident}, 60, false); err == nil {
			t.Fatal("expected error for non-finite rotation matrix")
		}
		// Slightly rounded orthonormal matrix (within <= 0.002) must succeed.
		rounded := [3][3]float64{{0.9995, 0.0005, 0}, {-0.0005, 0.9995, 0}, {0, 0, 1}}
		if _, err := DriveFromPoses(okPos, [][3][3]float64{ident, rounded, ident}, 60, false); err != nil {
			t.Fatalf("expected rounded orthonormal matrix within 0.002 to pass, got %v", err)
		}
	})

	t.Run("ambiguous_180_deg_including_loop_seam", func(t *testing.T) {
		t.Parallel()
		// Interior 180-deg jump between frames 1 and 2.
		interior := [][3][3]float64{ident, ident, rotY(math.Pi)}
		if _, err := DriveFromPoses(okPos, interior, 60, false); err == nil || !strings.Contains(err.Error(), "frames 1 and 2") {
			t.Fatalf("expected 180-deg error for frames 1 and 2, got %v", err)
		}

		// 0 -> 90 -> 180: valid when loop=false, but seam (2 -> 0) is 180 deg when loop=true.
		seam := [][3][3]float64{rotY(0), rotY(math.Pi / 2), rotY(math.Pi)}
		if _, err := DriveFromPoses(okPos, seam, 60, false); err != nil {
			t.Fatalf("expected 0->90->180 non-loop to pass, got %v", err)
		}
		if _, err := DriveFromPoses(okPos, seam, 60, true); err == nil || !strings.Contains(err.Error(), "frames 2 and 0") {
			t.Fatalf("expected loop seam 180-deg error for frames 2 and 0, got %v", err)
		}
	})
}
