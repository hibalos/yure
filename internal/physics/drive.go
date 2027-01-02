package physics

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ArmSwingDeg is the full-scale left-right arm angle difference (degrees).
const ArmSwingDeg = 62.0

// ArmSwing maps left and right upper-arm angles (degrees, forward = +) to [-1, 1].
func ArmSwing(leftDeg, rightDeg float64) (float64, error) {
	if !isFinite(leftDeg) || !isFinite(rightDeg) {
		return 0, errors.New("both arm angles must be finite")
	}
	return min(max((leftDeg-rightDeg)/ArmSwingDeg, -1.0), 1.0), nil
}

func validateDriveInputs(positions [][3]float64, rotations [][3][3]float64, fps float64) (float64, error) {
	if len(positions) != len(rotations) || len(positions) < 3 {
		return 0, errors.New("need at least 3 frames and as many rotations as positions")
	}
	if !isFinite(fps) || fps <= 0 {
		return 0, errors.New("fps must be finite and positive")
	}
	h := 1.0 / fps
	if !(h*h > 0 && isFinite(h*h)) {
		return 0, errors.New("fps is outside the numeric range for computing acceleration")
	}
	for i, p := range positions {
		if !isFiniteVec3(p) {
			return 0, fmt.Errorf("position at frame %d must contain three finite coordinates", i)
		}
	}
	for i, r := range rotations {
		if !isRotationMatrix(r) {
			return 0, fmt.Errorf("rotation at frame %d must be a finite right-handed orthonormal 3x3 matrix", i)
		}
	}
	return h, nil
}

// DriveFromPoses converts world thorax positions (m, y up) and 3x3 rotation matrices
// (columns = left, up, forward) into per-frame 9-element drive vectors.
func DriveFromPoses(positions [][3]float64, rotations [][3][3]float64, fps float64, loop bool) ([][9]float64, error) {
	h, err := validateDriveInputs(positions, rotations, fps)
	if err != nil {
		return nil, err
	}
	n := len(positions)

	var acc [3][]float64
	for axis := range 3 {
		col := make([]float64, n)
		for i, p := range positions {
			col[i] = p[axis]
		}
		acc[axis] = splineSecondDerivative(col, h, loop)
	}

	omega, alpha, err := angularMotion(rotations, h, loop)
	if err != nil {
		return nil, err
	}

	out := make([][9]float64, n)
	for i, r := range rotations {
		world := [3]float64{-acc[0][i], -acc[1][i] - Gravity, -acc[2][i]}
		var f [3]float64
		for col := range 3 {
			f[col] = r[0][col]*world[0] + r[1][col]*world[1] + r[2][col]*world[2]
		}
		row := [9]float64{
			f[0], f[1], f[2],
			omega[i][0], omega[i][1], omega[i][2],
			alpha[i][0], alpha[i][1], alpha[i][2],
		}
		for _, v := range row {
			if !isFinite(v) {
				return nil, fmt.Errorf("non-finite drive at frame %d: check position units and fps", i)
			}
		}
		out[i] = row
	}
	return out, nil
}

func dot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func isFiniteVec3(v [3]float64) bool {
	return isFinite(v[0]) && isFinite(v[1]) && isFinite(v[2])
}

func isRotationMatrix(r [3][3]float64) bool {
	for i := range 3 {
		if !isFiniteVec3(r[i]) {
			return false
		}
	}
	// Allow component rounding to three decimals, but reject scaling, shear and reflection.
	axes := [3][3]float64{
		{r[0][0], r[1][0], r[2][0]},
		{r[0][1], r[1][1], r[2][1]},
		{r[0][2], r[1][2], r[2][2]},
	}
	for i := range 3 {
		if !(math.Abs(dot3(axes[i], axes[i])-1.0) <= 0.002) {
			return false
		}
		for j := range i {
			if !(math.Abs(dot3(axes[i], axes[j])) <= 0.002) {
				return false
			}
		}
	}
	return dot3(cross3(axes[0], axes[1]), axes[2]) > 0
}

func angularMotion(rotations [][3][3]float64, h float64, loop bool) (omega, alpha [][3]float64, err error) {
	n := len(rotations)
	intervals := n - 1
	if loop {
		intervals = n
	}
	turn := make([][3]float64, intervals)
	for i := range intervals {
		j := (i + 1) % n
		rv, rvErr := rotationVector(relativeRot(rotations[i], rotations[j]), i, j)
		if rvErr != nil {
			return nil, nil, rvErr
		}
		turn[i] = [3]float64{rv[0] / h, rv[1] / h, rv[2] / h}
	}

	omega = make([][3]float64, n)
	alpha = make([][3]float64, n)
	if loop {
		for i := range n {
			prev := turn[(i-1+n)%n]
			curr := turn[i]
			omega[i] = [3]float64{
				0.5 * (prev[0] + curr[0]),
				0.5 * (prev[1] + curr[1]),
				0.5 * (prev[2] + curr[2]),
			}
			alpha[i] = [3]float64{
				(curr[0] - prev[0]) / h,
				(curr[1] - prev[1]) / h,
				(curr[2] - prev[2]) / h,
			}
		}
		return omega, alpha, nil
	}

	omega[0] = turn[0]
	for i := 1; i < n-1; i++ {
		omega[i] = [3]float64{
			0.5 * (turn[i-1][0] + turn[i][0]),
			0.5 * (turn[i-1][1] + turn[i][1]),
			0.5 * (turn[i-1][2] + turn[i][2]),
		}
		alpha[i] = [3]float64{
			(turn[i][0] - turn[i-1][0]) / h,
			(turn[i][1] - turn[i-1][1]) / h,
			(turn[i][2] - turn[i-1][2]) / h,
		}
	}
	omega[n-1] = turn[n-2]
	alpha[0] = alpha[1]
	alpha[n-1] = alpha[n-2]
	return omega, alpha, nil
}

func relativeRot(a, b [3][3]float64) [3][3]float64 {
	var r [3][3]float64
	for i := range 3 {
		for j := range 3 {
			r[i][j] = a[0][i]*b[0][j] + a[1][i]*b[1][j] + a[2][i]*b[2][j]
		}
	}
	return r
}

func rotationVector(r [3][3]float64, i, j int) ([3]float64, error) {
	ax := [3]float64{r[2][1] - r[1][2], r[0][2] - r[2][0], r[1][0] - r[0][1]}
	sine := math.Sqrt(ax[0]*ax[0]+ax[1]*ax[1]+ax[2]*ax[2]) / 2.0
	angle := math.Atan2(sine, (r[0][0]+r[1][1]+r[2][2]-1.0)/2.0)
	// Equivalent half-turns can differ by several ulps after composing rotations.
	if math.Pi-angle <= 1e-12 {
		return [3]float64{}, fmt.Errorf("ambiguous 180-degree rotation between frames %d and %d: add an intermediate pose", i, j)
	}
	k := 0.5
	if angle >= 1e-6 {
		k = angle / (2.0 * sine)
	}
	return [3]float64{k * ax[0], k * ax[1], k * ax[2]}, nil
}

func splineSecondDerivative(y []float64, h float64, loop bool) []float64 {
	const pad = 12
	origN := len(y)
	if loop {
		padded := make([]float64, origN+2*pad)
		for i := -pad; i < origN+pad; i++ {
			idx := ((i % origN) + origN) % origN
			padded[i+pad] = y[idx]
		}
		y = padded
	}
	n := len(y)
	c := make([]float64, n)
	d := make([]float64, n)
	h2 := h * h
	for i := 1; i < n-1; i++ {
		m := 4.0 - c[i-1]
		if !loop {
			// Substitute s[0] = s[1] and s[n-1] = s[n-2] in the tridiagonal system.
			// With three samples both substitutions affect the same equation.
			if i == 1 {
				m += 1.0
			}
			if i == n-2 {
				m += 1.0
			}
		}
		c[i] = 1.0 / m
		d[i] = (6.0*(y[i+1]-2.0*y[i]+y[i-1])/h2 - d[i-1]) / m
	}
	s := make([]float64, n)
	for i := n - 2; i >= 1; i-- {
		s[i] = d[i] - c[i]*s[i+1]
	}
	if loop {
		return s[pad : pad+origN]
	}
	s[0] = s[1]
	s[n-1] = s[n-2]
	return s
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// ValidateAxis normalizes axis to lowercase and ensures it is "x", "y", or "z".
func ValidateAxis(axis string) (string, error) {
	ax := strings.ToLower(strings.TrimSpace(axis))
	switch ax {
	case "x", "y", "z":
		return ax, nil
	default:
		return "", fmt.Errorf("axis must be 'x', 'y', or 'z': %q", axis)
	}
}

// SineDrive creates a 9-element drive vector with sinusoidal thorax acceleration along axis ("x","y","z").
// Recall specific force f = gravity - thorax_acc, so thorax_acc = +A sin(wt) gives f = -A sin(wt).
func SineDrive(axis string, ampMS2, freqHz, t float64) ([9]float64, error) {
	ax, err := ValidateAxis(axis)
	if err != nil {
		return [9]float64{}, err
	}
	if !isFinite(ampMS2) || !isFinite(freqHz) || !isFinite(t) {
		return [9]float64{}, errors.New("sine drive requires finite amplitude, frequency, and time")
	}
	d := AtRest
	a := ampMS2 * math.Sin(2.0*math.Pi*freqHz*t)
	switch ax {
	case "x":
		d[0] -= a
	case "y":
		d[1] -= a
	case "z":
		d[2] -= a
	}
	return d, nil
}
