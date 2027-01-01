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
func ArmSwing(leftDeg, rightDeg float64) float64 {
	return min(max((leftDeg-rightDeg)/ArmSwingDeg, -1.0), 1.0)
}

// DriveFromPoses converts world thorax positions (m, y up) and 3x3 rotation matrices
// (columns = left, up, forward) into per-frame 9-element drive vectors.
func DriveFromPoses(positions [][3]float64, rotations [][3][3]float64, fps float64, loop bool) ([][9]float64, error) {
	n := len(positions)
	if n != len(rotations) || n < 3 || !(fps > 0) {
		return nil, errors.New("need at least 3 frames, matching rotations, and fps > 0")
	}
	if loop {
		pad := 12
		pPad := make([][3]float64, n+2*pad)
		rPad := make([][3][3]float64, n+2*pad)
		for i := -pad; i < n+pad; i++ {
			idx := ((i % n) + n) % n
			pPad[i+pad] = positions[idx]
			rPad[i+pad] = rotations[idx]
		}
		full, err := DriveFromPoses(pPad, rPad, fps, false)
		if err != nil {
			return nil, err
		}
		return full[pad : pad+n], nil
	}

	h := 1.0 / fps
	var acc [3][]float64
	for axis := range 3 {
		col := make([]float64, n)
		for i, p := range positions {
			col[i] = p[axis]
		}
		acc[axis] = splineSecondDerivative(col, h)
	}

	omega, alpha := angularMotion(rotations, h)

	out := make([][9]float64, n)
	for i, r := range rotations {
		world := [3]float64{-acc[0][i], -acc[1][i] - Gravity, -acc[2][i]}
		var f [3]float64
		for col := range 3 {
			f[col] = r[0][col]*world[0] + r[1][col]*world[1] + r[2][col]*world[2]
		}
		out[i] = [9]float64{
			f[0], f[1], f[2],
			omega[i][0], omega[i][1], omega[i][2],
			alpha[i][0], alpha[i][1], alpha[i][2],
		}
	}
	return out, nil
}

func angularMotion(rotations [][3][3]float64, h float64) (omega, alpha [][3]float64) {
	n := len(rotations)
	turn := make([][3]float64, n-1)
	for i := range n - 1 {
		rv := rotationVector(relativeRot(rotations[i], rotations[i+1]))
		turn[i] = [3]float64{rv[0] / h, rv[1] / h, rv[2] / h}
	}

	omega = make([][3]float64, n)
	omega[0] = turn[0]
	for i := 1; i < n-1; i++ {
		omega[i] = [3]float64{
			0.5 * (turn[i-1][0] + turn[i][0]),
			0.5 * (turn[i-1][1] + turn[i][1]),
			0.5 * (turn[i-1][2] + turn[i][2]),
		}
	}
	omega[n-1] = turn[n-2]

	alpha = make([][3]float64, n)
	for i := 1; i < n-1; i++ {
		alpha[i] = [3]float64{
			(turn[i][0] - turn[i-1][0]) / h,
			(turn[i][1] - turn[i-1][1]) / h,
			(turn[i][2] - turn[i-1][2]) / h,
		}
	}
	alpha[0] = alpha[1]
	alpha[n-1] = alpha[n-2]
	return omega, alpha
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

func rotationVector(r [3][3]float64) [3]float64 {
	ax := [3]float64{r[2][1] - r[1][2], r[0][2] - r[2][0], r[1][0] - r[0][1]}
	sine := math.Sqrt(ax[0]*ax[0]+ax[1]*ax[1]+ax[2]*ax[2]) / 2.0
	angle := math.Atan2(sine, (r[0][0]+r[1][1]+r[2][2]-1.0)/2.0)
	k := 0.5
	if angle >= 1e-6 {
		k = angle / (2.0 * sine)
	}
	return [3]float64{k * ax[0], k * ax[1], k * ax[2]}
}

func splineSecondDerivative(y []float64, h float64) []float64 {
	n := len(y)
	c := make([]float64, n)
	d := make([]float64, n)
	h2 := h * h
	for i := 1; i < n-1; i++ {
		m := 4.0 - c[i-1]
		c[i] = 1.0 / m
		d[i] = (6.0*(y[i+1]-2.0*y[i]+y[i-1])/h2 - d[i-1]) / m
	}
	s := make([]float64, n)
	for i := n - 2; i >= 1; i-- {
		s[i] = d[i] - c[i]*s[i+1]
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
