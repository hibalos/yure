// Package physics implements the Pure Go port of NatuPy's 19-point soft-tissue model.
package physics

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

const (
	// Gravity is standard gravitational acceleration (m/s^2).
	Gravity = 9.80665
	// MinVolumeML is the smallest supported single-side adult volume (mL).
	MinVolumeML = 100.0
	// MaxVolumeML is the largest supported single-side adult volume (mL).
	MaxVolumeML = 984.55
	dof         = 5
	maxSubstep  = 0.002 // seconds
	// DefaultMaxSubsteps is the default substep budget per Step call (1000 * 0.002s = 2.0s).
	DefaultMaxSubsteps = 1000
	referenceML        = 743.54
	// ReferenceVolumeML is the reference volume whose readout omits velocity and force terms.
	ReferenceVolumeML = referenceML
	// NumPoints is the number of tracked surface landmarks per side.
	NumPoints = 19
	// NumStraps is the number of internal one-sided straps.
	NumStraps = 12
	// TipIndex is the index of landmark N3 (nipple tip).
	TipIndex = 14 // N3

	// CondNone represents no support garment.
	CondNone = "none"
	// CondBra represents a regular bra.
	CondBra = "bra"
	// CondSports represents a sports bra (unverified in NatuPy v0.1.0).
	CondSports = "sports"
	// CondBikini represents a bikini top.
	CondBikini = "bikini"
)

var (
	// VolumesML lists the 9 discrete supported adult volumes (mL, one side).
	VolumesML = []float64{100.0, 200.0, 300.0, 400.0, 534.21, 635.07, 743.54, 859.93, 984.55}
	// Conditions lists the supported garment conditions.
	Conditions = []string{CondNone, CondBra, CondSports, CondBikini}
	// PointNames lists the 19 surface landmark names in canonical index order.
	PointNames = [NumPoints]string{
		"T1", "T2",
		"U1", "U2", "U3", "U4", "U5",
		"M1", "M2", "M3", "M4", "M5",
		"N1", "N2", "N3", "N4", "N5",
		"B2", "B3",
	}
	// AtRest is the standing-still 9-element thorax drive vector.
	AtRest = [9]float64{0, -Gravity, 0, 0, 0, 0, 0, 0, 0}

	conditionAliases = map[string]string{
		"なし":   CondNone,
		"ブラ":   CondBra,
		"スポブラ": CondSports,
		"ビキニ":  CondBikini,
	}

	// ErrNotAdult is returned when the caller has not confirmed adult-body scope.
	ErrNotAdult = errors.New("this model is for adult bodies only: pass --adult to confirm")
)

// StrapMode controls how the 12 internal one-sided straps behave for ablation studies.
type StrapMode int

const (
	// StrapFull uses the original one-sided smooth-hinge straps.
	StrapFull StrapMode = iota
	// StrapLinear replaces each strap with a two-way linear spring/damper matching its tangent slope at rest.
	StrapLinear
	// StrapOff removes all 12 straps completely.
	StrapOff
)

func (s StrapMode) String() string {
	switch s {
	case StrapFull:
		return "ON"
	case StrapLinear:
		return "LINEAR"
	case StrapOff:
		return "OFF"
	default:
		return "UNKNOWN"
	}
}

// PartsConfig toggles individual physical/readout sub-components for ablation experiments.
type PartsConfig struct {
	Strap      StrapMode `json:"strap"`
	Quad       bool      `json:"quad"`
	Velocity   bool      `json:"velocity"`
	Force      bool      `json:"force"`
	History    bool      `json:"history"`
	Readout400 bool      `json:"readout400"`
}

// DefaultParts returns the full, unmodified NatuPy v0.1.0 configuration.
func DefaultParts() PartsConfig {
	return PartsConfig{
		Strap:      StrapFull,
		Quad:       true,
		Velocity:   true,
		Force:      true,
		History:    true,
		Readout400: true,
	}
}

// LinearTwinParts returns the ablation preset that replaces one-sided straps with two-way linear springs.
func LinearTwinParts() PartsConfig {
	p := DefaultParts()
	p.Strap = StrapLinear
	return p
}

// EvidenceLevel indicates how strongly a given configuration is backed by FEM reference data.
type EvidenceLevel string

const (
	// EvidenceFEM indicates a configuration directly backed by bundled FEM data.
	EvidenceFEM EvidenceLevel = "FEM"
	// EvidenceModel indicates a model-only prediction outside bundled FEM pairs.
	EvidenceModel EvidenceLevel = "MODEL"
	// EvidenceDoubtful indicates a case flagged as doubtful in NatuPy validation.
	EvidenceDoubtful EvidenceLevel = "DOUBTFUL"
	// EvidenceDoubtfulModel indicates a modified/ablated run compared against doubtful FEM data.
	EvidenceDoubtfulModel EvidenceLevel = "DOUBTFUL FEM + MODEL"
	// EvidenceInterpolated indicates coefficients linearly interpolated between two adjacent discrete volumes.
	EvidenceInterpolated EvidenceLevel = "INTERPOLATED"
)

// Vec3 is a 3D vector in thorax coordinates (x = body's left, y = up, z = forward).
type Vec3 [3]float64

// Displacement holds the 19 surface point displacements (in meters) from standing rest.
type Displacement [NumPoints]Vec3

// Tip returns the displacement vector of landmark N3.
func (d Displacement) Tip() Vec3 { return d[TipIndex] }

// FlatMM returns all 57 coordinates in millimeters in PointNames order.
func (d Displacement) FlatMM() [NumPoints * 3]float64 {
	var out [NumPoints * 3]float64
	for i := range NumPoints {
		out[3*i] = d[i][0] * 1000.0
		out[3*i+1] = d[i][1] * 1000.0
		out[3*i+2] = d[i][2] * 1000.0
	}
	return out
}

// NormalizeCondition maps Japanese aliases to canonical condition names and validates membership.
func NormalizeCondition(cond string) (string, error) {
	if mapped, ok := conditionAliases[cond]; ok {
		cond = mapped
	}
	if slices.Contains(Conditions, cond) {
		return cond, nil
	}
	return "", fmt.Errorf("condition must be one of %v: %q", Conditions, cond)
}

// IsDiscreteVolume reports whether v matches one of the 9 discrete supported volumes within 1e-6 mL.
func IsDiscreteVolume(v float64) (canonical float64, ok bool) {
	if !isFinite(v) {
		return 0, false
	}
	for _, allowed := range VolumesML {
		if math.Abs(v-allowed) < 1e-6 {
			return allowed, true
		}
	}
	return 0, false
}

// ValidateDiscreteVolume snaps v within tolerance to one of the 9 discrete supported volumes.
func ValidateDiscreteVolume(v float64) (float64, error) {
	if canonical, ok := IsDiscreteVolume(v); ok {
		return canonical, nil
	}
	return 0, fmt.Errorf("volume_ml must be one of %v (largest %g mL): %g", VolumesML, MaxVolumeML, v)
}

// ValidateVolume accepts any finite volume in [MinVolumeML, MaxVolumeML], snapping discrete matches.
func ValidateVolume(v float64) (float64, error) {
	if canonical, ok := IsDiscreteVolume(v); ok {
		return canonical, nil
	}
	if !isFinite(v) || v < MinVolumeML || v > MaxVolumeML {
		return 0, fmt.Errorf("volume_ml must be finite and within [%.1f, %g] mL: %g", MinVolumeML, MaxVolumeML, v)
	}
	return v, nil
}

// InterpolationBounds returns the adjacent discrete volume pair bracketing v when v is an interpolated volume.
func InterpolationBounds(v float64) (lo, hi float64, interpolated bool) {
	if !isFinite(v) || v < MinVolumeML || v > MaxVolumeML {
		return 0, 0, false
	}
	if _, ok := IsDiscreteVolume(v); ok {
		return 0, 0, false
	}
	for i := range len(VolumesML) - 1 {
		if v > VolumesML[i] && v < VolumesML[i+1] {
			return VolumesML[i], VolumesML[i+1], true
		}
	}
	return 0, 0, false
}

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func dot5(a, b [5]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] + a[3]*b[3] + a[4]*b[4]
}

func dotSlice(a, b []float64) float64 {
	var s float64
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func saturate(x float64) float64 {
	return x / math.Sqrt(1.0+x*x)
}

func hinge(x, w float64) float64 {
	return 0.5 * (x + math.Sqrt(x*x+w*w))
}

func hingeSlope(x, w float64) float64 {
	return 0.5 * (1.0 + x/math.Sqrt(x*x+w*w))
}

func lagSlice(dst, y, u0, u1 []float64, dt, tau float64) {
	q := dt / tau
	e := math.Exp(-q)
	m := -math.Expm1(-q) / q
	me := m - e
	om := 1.0 - m
	for i := range y {
		dst[i] = e*y[i] + me*u0[i] + om*u1[i]
	}
}

func lagScalar(y, u0, u1, dt, tau float64) float64 {
	q := dt / tau
	e := math.Exp(-q)
	m := -math.Expm1(-q) / q
	return e*y + (m-e)*u0 + (1.0-m)*u1
}

type runtimeStrap struct {
	dir     [5]float64
	slack   float64
	damping float64
	preload float64
}

type dynamicsState struct {
	c         *dynamicsCoeff
	stiffness [5][5]float64
	damping   [5][5]float64
	straps    []runtimeStrap
	z         [5]float64
	v         [5]float64
	strapMode StrapMode
}

func newDynamics(c *dynamicsCoeff, softness, damping float64, mode StrapMode) *dynamicsState {
	d := &dynamicsState{c: c, strapMode: mode}
	d.tune(softness, damping)
	return d
}

func (d *dynamicsState) tune(softness, damping float64) {
	k := 1.0 / math.Sqrt(softness)
	for i := range dof {
		for j := range dof {
			d.stiffness[i][j] = d.c.Stiffness[i][j] / softness
			d.damping[i][j] = d.c.Damping[i][j] * damping
		}
	}
	baseStraps := make([]runtimeStrap, len(d.c.Straps))
	for idx, s := range d.c.Straps {
		var dir [5]float64
		for i := range dof {
			dir[i] = s.Direction[i] * k
		}
		baseStraps[idx] = runtimeStrap{
			dir:     dir,
			slack:   s.Slack,
			damping: s.Damping * damping,
			preload: hinge(-s.Slack, d.c.Corner),
		}
	}
	switch d.strapMode {
	case StrapFull:
		d.straps = baseStraps
	case StrapLinear:
		for _, s := range baseStraps {
			h := hingeSlope(-s.slack, d.c.Corner)
			for i := range dof {
				for j := range dof {
					d.stiffness[i][j] += h * s.dir[i] * s.dir[j]
					d.damping[i][j] += h * s.damping * s.dir[i] * s.dir[j]
				}
			}
		}
		d.straps = nil
	case StrapOff:
		d.straps = nil
	}
}

func (d *dynamicsState) step(dt float64, n int, drive0, drive1 [9]float64, arm0, arm1 float64) {
	if n < 1 {
		n = 1
	}
	h := dt / float64(n)
	for i := range n {
		q := (float64(i) + 0.5) / float64(n)
		var dr [9]float64
		for j := range 9 {
			dr[j] = drive0[j] + (drive1[j]-drive0[j])*q
		}
		d.substep(h, dr, arm0+(arm1-arm0)*q)
	}
}

func (d *dynamicsState) specificForce(drive [9]float64, z, v [5]float64) [3]float64 {
	f := [3]float64{drive[0], drive[1], drive[2]}
	w := [3]float64{drive[3], drive[4], drive[5]}
	a := [3]float64{drive[6], drive[7], drive[8]}

	var r, rv [3]float64
	for i := range 3 {
		r[i] = d.c.Center[i]
		for k := range dof {
			r[i] += d.c.Force[k][i] * z[k]
			rv[i] += d.c.Force[k][i] * v[k]
		}
	}
	euler := cross3(a, r)
	centrifugal := cross3(w, cross3(w, r))
	coriolis := cross3(w, rv)
	return [3]float64{
		f[0] - euler[0] - centrifugal[0] - 2.0*coriolis[0],
		f[1] - euler[1] - centrifugal[1] - 2.0*coriolis[1] + Gravity,
		f[2] - euler[2] - centrifugal[2] - 2.0*coriolis[2],
	}
}

func (d *dynamicsState) substep(h float64, drive [9]float64, arm float64) {
	z, v := d.z, d.v
	w := [3]float64{drive[3], drive[4], drive[5]}
	a := [3]float64{drive[6], drive[7], drive[8]}
	u := d.specificForce(drive, z, v)
	ww := [6]float64{w[0] * w[0], w[1] * w[1], w[2] * w[2], w[0] * w[1], w[1] * w[2], w[0] * w[2]}

	var g [5]float64
	var m [5][5]float64
	for k := range dof {
		var spinSq float64
		for j := range 6 {
			spinSq += d.c.SpinSquared[k][j] * ww[j]
		}
		var fu float64
		for i := range 3 {
			fu += d.c.Force[k][i]*u[i] + d.c.Spin[k][i]*a[i]
		}
		g[k] = d.c.Arm[k]*arm + spinSq + fu - dot5(d.stiffness[k], z)
		for j := range dof {
			m[k][j] = h * d.damping[k][j]
		}
		m[k][k] += 1.0
	}

	d.applyStraps(h, z, &g, &m)

	size := math.Sqrt(dot5(z, z))
	if size > d.c.Stop.Radius {
		coeff := d.c.Stop.Stiffness * (size - d.c.Stop.Radius) / size
		for k := range dof {
			g[k] -= coeff * z[k]
		}
	}

	var rhs [5]float64
	for k := range dof {
		rhs[k] = v[k] + h*g[k]
	}
	d.v = solve5(m, rhs)
	for k := range dof {
		d.z[k] = z[k] + h*d.v[k]
	}
}

func (d *dynamicsState) applyStraps(h float64, z [5]float64, g *[5]float64, m *[5][5]float64) {
	for _, s := range d.straps {
		stretch := dot5(s.dir, z) - s.slack
		tension := hinge(stretch, d.c.Corner) - s.preload
		hd := h * s.damping * hingeSlope(stretch, d.c.Corner)
		for k := range dof {
			g[k] -= s.dir[k] * tension
			for j := range dof {
				m[k][j] += hd * s.dir[k] * s.dir[j]
			}
		}
	}
}

func (d *dynamicsState) strapTensions() [NumStraps]float64 {
	var out [NumStraps]float64
	limit := min(len(d.straps), NumStraps)
	for i := range limit {
		s := d.straps[i]
		stretch := dot5(s.dir, d.z) - s.slack
		out[i] = hinge(stretch, d.c.Corner) - s.preload
	}
	return out
}

func solve5(m [5][5]float64, y [5]float64) [5]float64 {
	for k := range dof {
		piv := m[k][k]
		for j := k + 1; j < dof; j++ {
			q := m[j][k] / piv
			for i := k; i < dof; i++ {
				m[j][i] -= q * m[k][i]
			}
			y[j] -= q * y[k]
		}
	}
	var x [5]float64
	for k := dof - 1; k >= 0; k-- {
		s := y[k]
		for j := k + 1; j < dof; j++ {
			s -= m[k][j] * x[j]
		}
		x[k] = s / m[k][k]
	}
	return x
}

var historyLags = [3]float64{0.018, 0.075, 0.24}

const historyCascade = 0.030

type historyState struct {
	initialized bool
	last        [49]float64
	single      [3][49]float64
	triple      [3][49]float64
}

func historyFeatures(d [9]float64, p float64) [49]float64 {
	a, b, c := saturate(d[0]/5.0), saturate((d[1]+Gravity)/5.0), saturate(d[2]/5.0)
	u, v, w := saturate(d[3]/2.5), saturate(d[4]/2.5), saturate(d[5]/2.5)
	x, y, z := saturate(d[6]/25.0), saturate(d[7]/25.0), saturate(d[8]/25.0)
	return [49]float64{
		a, b, c, p, p * math.Abs(p), p * p, b * math.Abs(b), a * a, c * c, b * p, u, v, w, x, y, z,
		v * v, v * w, u * v, u * u, w * w, y * y, y * v, v * p, y * p, u * p, w * p,
		v * a, v * b, v * c, y * a, y * b, y * c, math.Abs(v) * v, math.Abs(y) * y, y * z, v * z, y * w, x * v,
		v * v * v, v * v * y, y * y * v, b * b, b * c, a * c, a * b, p * a, p * c, p * y * y,
	}
}

func (h *historyState) step(dt float64, d [9]float64, p float64) [196]float64 {
	f := historyFeatures(d, p)
	if !h.initialized {
		for i := range 3 {
			h.single[i] = f
			h.triple[i] = f
		}
		h.initialized = true
	} else {
		for i := range 3 {
			var next [49]float64
			lagSlice(next[:], h.single[i][:], h.last[:], f[:], dt, historyLags[i])
			h.single[i] = next
		}
		before := h.last
		now := f
		var newTriple [3][49]float64
		for i := range 3 {
			stage := h.triple[i]
			var next [49]float64
			lagSlice(next[:], stage[:], before[:], now[:], dt, historyCascade)
			before = stage
			now = next
			newTriple[i] = next
		}
		h.triple = newTriple
	}
	h.last = f

	var out [196]float64
	copy(out[0:49], h.single[0][:])
	copy(out[49:98], h.single[1][:])
	copy(out[98:147], h.single[2][:])
	copy(out[147:196], h.triple[2][:])
	return out
}

const energyLag400 = 0.13

type readout400State struct {
	c           *readout400Coeff
	initialized bool
	lastX       [7]float64
	lastEnergy  float64
	energy      float64
	lags        [3][7]float64
}

func newReadout400(c *readout400Coeff) *readout400State {
	if c == nil {
		return nil
	}
	return &readout400State{c: c}
}

func (r *readout400State) updateMemory(dt float64, d [9]float64, p float64) {
	x := [7]float64{p, d[0], d[1] + Gravity, d[2], d[6] * 0.1, d[7] * 0.1, d[8] * 0.1}
	energy := x[1]*x[1] + x[2]*x[2] + x[3]*x[3] + x[4]*x[4] + x[5]*x[5] + x[6]*x[6] + r.c.Memory.ArmWeight*p*p
	if !r.initialized {
		r.energy = energy
		for i := range 3 {
			r.lags[i] = x
		}
		r.initialized = true
	} else {
		r.energy = lagScalar(r.energy, r.lastEnergy, energy, dt, energyLag400)
		for i := range 3 {
			var next [7]float64
			lagSlice(next[:], r.lags[i][:], r.lastX[:], x[:], dt, r.c.Memory.Tau[i])
			r.lags[i] = next
		}
	}
	r.lastX = x
	r.lastEnergy = energy
}

func (r *readout400State) step(dt float64, d [9]float64, p float64, z, v [5]float64, xyz [57]float64) [57]float64 {
	r.updateMemory(dt, d, p)

	q := r.energy
	a, b, c := r.lags[0], r.lags[1], r.lags[2]

	// 1. Arm swing and slow inputs, faded out for vigorous motion.
	gate := 1.0 / (1.0 + max(0.0, q)/(r.c.Memory.Level*r.c.Memory.Level))
	arm := [4]float64{a[0], b[0], c[0], p - a[0]}
	var f1 [26]float64
	copy(f1[0:4], arm[:])
	for i := range 3 {
		f1[4+i] = r.lags[i][0] * math.Abs(r.lags[i][0])
		f1[7+i] = r.lags[i][0] * r.lags[i][0]
	}
	for i := range 4 {
		f1[10+i] = gate * arm[i]
	}
	for i := range 6 {
		f1[14+i] = gate * a[1+i] * 0.1
		f1[20+i] = gate * b[1+i] * 0.1
	}

	var out [57]float64
	for i := range 57 {
		out[i] = xyz[i] + 0.001*dotSlice(f1[:], r.c.MemoryWeights[i])
	}

	// 2. For gentle motion the vertical response becomes a scaled copy of the base model.
	vRatio := max(0.0, q) / (r.c.VerticalLevel * r.c.VerticalLevel)
	weight := 1.0 / (1.0 + vRatio*vRatio)
	for i, slope := range r.c.Vertical {
		k := 3*i + 1
		out[k] += weight * ((1.0+slope)*xyz[k] - out[k])
	}

	// 3. State-dependent terms.
	var f2 [28]float64
	for i := range 5 {
		f2[i] = saturate(z[i] / 0.009)
		f2[5+i] = saturate(v[i] / 0.28)
	}
	f2[10] = p
	f2[11] = a[0]
	f2[12] = b[0]
	f2[13] = c[0]
	f2[14] = math.Abs(p) * p
	f2[15] = p * p
	for i := range 6 {
		f2[16+i] = 0.1 * a[1+i]
		f2[22+i] = 0.1 * b[1+i]
	}
	for i := range 57 {
		out[i] += 0.001 * dotSlice(r.c.StateWeights[i], f2[:])
	}
	softRatio := 1.0 - r.c.VerticalSoft/(1.0+(q/16.0)*(q/16.0))
	for i := range 57 {
		if i%3 == 1 {
			out[i] *= softRatio
		}
	}
	return out
}

// Options configures a SwayModel instance.
type Options struct {
	VolumeML    float64
	Condition   string
	Adult       bool
	Side        string // "L" or "R" (default "L")
	Softness    float64
	Damping     float64
	MaxSubsteps int // 0 uses DefaultMaxSubsteps (1000, i.e. 2.0s)
	Parts       *PartsConfig
}

// SwayModel is the Pure Go port of NatuPy's 19-point soft-tissue model.
type SwayModel struct {
	VolumeML     float64
	Condition    string
	Side         string
	Softness     float64
	Damping      float64
	MaxSubsteps  int
	Parts        PartsConfig
	Rest         [NumPoints]Vec3
	Interpolated bool
	InterpLoML   float64
	InterpHiML   float64

	c       *modelCoeff
	points  [NumPoints]pointCoeff
	sign    float64
	dyn     *dynamicsState
	hist    historyState
	extra   *readout400State
	force   [3]float64
	hasLast bool
	lastD   [9]float64
	lastArm float64
}

type validatedModelOptions struct {
	vol         float64
	cond        string
	side        string
	softness    float64
	damping     float64
	maxSubsteps int
}

func validateTuningAndBudget(opts Options) (softness, damping float64, maxSubsteps int, err error) {
	softness = opts.Softness
	if softness == 0 {
		softness = 1.0
	}
	damping = opts.Damping
	if damping == 0 {
		damping = 1.0
	}
	if !(softness >= 1.0 && softness <= 2.0) {
		return 0, 0, 0, fmt.Errorf("softness must be within 1 to 2: %g", softness)
	}
	if !(damping >= 0.25 && damping <= 1.0) {
		return 0, 0, 0, fmt.Errorf("damping must be within 0.25 to 1: %g", damping)
	}
	maxSubsteps = opts.MaxSubsteps
	if maxSubsteps == 0 {
		maxSubsteps = DefaultMaxSubsteps
	}
	if maxSubsteps < 1 || maxSubsteps > math.MaxInt32 {
		return 0, 0, 0, fmt.Errorf("max_substeps must be within 1 to %d: %d", math.MaxInt32, opts.MaxSubsteps)
	}
	return softness, damping, maxSubsteps, nil
}

func validateModelOptions(opts Options) (validatedModelOptions, error) {
	if !opts.Adult {
		return validatedModelOptions{}, ErrNotAdult
	}
	cond, err := NormalizeCondition(opts.Condition)
	if err != nil {
		return validatedModelOptions{}, err
	}
	vol, err := ValidateVolume(opts.VolumeML)
	if err != nil {
		return validatedModelOptions{}, err
	}
	side := opts.Side
	if side == "" {
		side = "L"
	}
	if side != "L" && side != "R" {
		return validatedModelOptions{}, fmt.Errorf("side must be 'L' or 'R': %q", side)
	}
	softness, damping, maxSubsteps, err := validateTuningAndBudget(opts)
	if err != nil {
		return validatedModelOptions{}, err
	}
	return validatedModelOptions{
		vol:         vol,
		cond:        cond,
		side:        side,
		softness:    softness,
		damping:     damping,
		maxSubsteps: maxSubsteps,
	}, nil
}

func buildSwayModel(c *modelCoeff, v validatedModelOptions, parts PartsConfig) *SwayModel {
	sign := 1.0
	if v.side == "R" {
		sign = -1.0
	}

	m := &SwayModel{
		VolumeML:     v.vol,
		Condition:    v.cond,
		Side:         v.side,
		Softness:     v.softness,
		Damping:      v.damping,
		MaxSubsteps:  v.maxSubsteps,
		Parts:        parts,
		Interpolated: c.Interpolated,
		InterpLoML:   c.InterpLoML,
		InterpHiML:   c.InterpHiML,
		c:            c,
		sign:         sign,
	}
	for i, name := range PointNames {
		pt := c.Readout.Points[name]
		m.points[i] = pt
		m.Rest[i] = Vec3{sign * pt.Rest[0], pt.Rest[1], pt.Rest[2]}
	}
	m.Reset()
	return m
}

// NewSwayModel constructs a validated SwayModel initialized at standing rest.
func NewSwayModel(opts Options) (*SwayModel, error) {
	v, err := validateModelOptions(opts)
	if err != nil {
		return nil, err
	}

	c, err := loadCoeff(v.vol, v.cond)
	if err != nil {
		return nil, err
	}

	parts := DefaultParts()
	if opts.Parts != nil {
		parts = *opts.Parts
	}

	return buildSwayModel(c, v, parts), nil
}

// Reset restores standing rest state using the current Softness, Damping, and Parts.
func (m *SwayModel) Reset() {
	m.dyn = newDynamics(&m.c.Dynamics, m.Softness, m.Damping, m.Parts.Strap)
	m.hist = historyState{}
	m.extra = newReadout400(m.c.Readout400)
	m.force = [3]float64{}
	m.hasLast = false
}

// HasVelForceTerms reports whether this volume includes velocity and force terms in its readout.
func (m *SwayModel) HasVelForceTerms() bool {
	return m.VolumeML != referenceML
}

// StateZ returns the current 5-DOF generalized displacements.
func (m *SwayModel) StateZ() [5]float64 { return m.dyn.z }

// StateV returns the current 5-DOF generalized velocities.
func (m *SwayModel) StateV() [5]float64 { return m.dyn.v }

// StrapTensions returns the current tension of all 12 one-sided straps (0 when linear/off).
func (m *SwayModel) StrapTensions() [NumStraps]float64 { return m.dyn.strapTensions() }

func validateStepInput(dt float64, drive [9]float64, arm float64, maxSubsteps int) (int, error) {
	if !(dt > 0) || !isFinite(dt) || !isFinite(arm) {
		return 0, errors.New("step() needs finite dt > 0 and finite arm")
	}
	if maxSubsteps == 0 {
		maxSubsteps = DefaultMaxSubsteps
	}
	if maxSubsteps < 1 || maxSubsteps > math.MaxInt32 {
		return 0, fmt.Errorf("max_substeps must be within 1 to %d: %d", math.MaxInt32, maxSubsteps)
	}
	substeps := dt/maxSubstep - 1e-9
	if !isFinite(substeps) || substeps > float64(maxSubsteps) {
		return 0, fmt.Errorf("dt exceeds max_substeps=%d (dt=%g s): check seconds, reset at a cut, or increase MaxSubsteps", maxSubsteps, dt)
	}
	for _, x := range drive {
		if !isFinite(x) {
			return 0, errors.New("step() needs finite drive values")
		}
	}
	if math.Abs(arm) > 1.00001 {
		return 0, fmt.Errorf("arm must be within -1 to 1: %g", arm)
	}
	return max(1, int(math.Ceil(substeps))), nil
}

// Step advances by dt seconds and returns the 19-point displacement in meters.
func (m *SwayModel) Step(dt float64, drive [9]float64, arm float64) (Displacement, error) {
	nSubsteps, err := validateStepInput(dt, drive, arm, m.MaxSubsteps)
	if err != nil {
		return Displacement{}, err
	}

	d := drive
	p := arm
	if m.Side == "R" {
		d = [9]float64{-d[0], d[1], d[2], d[3], -d[4], -d[5], d[6], -d[7], -d[8]}
		p = -p
	}

	if m.hasLast {
		m.dyn.step(dt, nSubsteps, m.lastD, d, m.lastArm, p)
		if m.HasVelForceTerms() {
			f0 := m.forceAtRest(m.lastD)
			f1 := m.forceAtRest(d)
			var next [3]float64
			lagSlice(next[:], m.force[:], f0[:], f1[:], dt, 0.015)
			m.force = next
		}
	}
	m.lastD = d
	m.lastArm = p
	m.hasLast = true

	out := m.read(p)
	if m.extra != nil && m.Parts.Readout400 {
		extraOut := m.extra.step(dt, d, p, m.dyn.z, m.dyn.v, out)
		if w := m.c.Readout400Weight; w >= 1.0 {
			out = extraOut
		} else if w > 0 {
			for i := range 57 {
				out[i] += w * (extraOut[i] - out[i])
			}
		}
	}
	histVec := m.hist.step(dt, d, p)
	if m.Parts.History {
		capMM := m.c.History.CapMM
		for i := range 57 {
			v := min(max(dotSlice(m.c.History.Weights[i], histVec[:]), -capMM), capMM)
			out[i] += 0.001 * v
		}
	}

	var disp Displacement
	for i := range NumPoints {
		disp[i] = Vec3{m.sign * out[3*i], out[3*i+1], out[3*i+2]}
	}
	return disp, nil
}

func (m *SwayModel) forceAtRest(d [9]float64) [3]float64 {
	r := m.c.Dynamics.Center
	w := [3]float64{d[3], d[4], d[5]}
	a := [3]float64{d[6], d[7], d[8]}
	euler := cross3(a, r)
	centrifugal := cross3(w, cross3(w, r))
	return [3]float64{
		d[0] - euler[0] - centrifugal[0],
		d[1] - euler[1] - centrifugal[1] + Gravity,
		d[2] - euler[2] - centrifugal[2],
	}
}

func (m *SwayModel) read(p float64) [57]float64 {
	z := m.dyn.z
	limit := m.c.Readout.BendLimit
	var bent [5]float64
	for i := range dof {
		r := z[i] / limit
		bent[i] = z[i] / math.Sqrt(1.0+r*r)
	}

	var fBuf [31]float64
	copy(fBuf[0:5], z[:])
	fBuf[5] = p
	idx := 6
	for i := range dof {
		for j := i; j < dof; j++ {
			if m.Parts.Quad {
				fBuf[idx] = bent[i] * bent[j]
			}
			idx++
		}
	}
	nFeat := 21
	if m.HasVelForceTerms() {
		fBuf[21] = p * math.Abs(p)
		fBuf[22] = p * p
		if m.Parts.Velocity {
			for i := range dof {
				r := m.dyn.v[i] / 0.9
				fBuf[23+i] = m.dyn.v[i] / math.Sqrt(1.0+r*r)
			}
		}
		if m.Parts.Force {
			for i := range 3 {
				r := m.force[i] / 23.0
				fBuf[28+i] = m.force[i] / math.Sqrt(1.0+r*r)
			}
		}
		nFeat = 31
	}
	f := fBuf[:nFeat]

	var out [57]float64
	for i := range NumPoints {
		pt := m.points[i]
		var d [3]float64
		for axis := range 3 {
			d[axis] = dotSlice(f, pt.Weights[axis])
		}
		size := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
		if size > pt.Limit {
			scale := (pt.Limit + 0.5*pt.Limit*(1.0-math.Exp(-(size-pt.Limit)/(0.5*pt.Limit)))) / size
			d[0] *= scale
			d[1] *= scale
			d[2] *= scale
		}
		out[3*i] = d[0]
		out[3*i+1] = d[1]
		out[3*i+2] = d[2]
	}
	return out
}
