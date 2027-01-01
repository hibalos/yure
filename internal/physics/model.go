package physics

import (
	"errors"
	"fmt"
	"math"
)

const (
	Gravity     = 9.80665
	MaxVolumeML = 984.55
	dof         = 5
	maxSubstep  = 0.002 // seconds
	referenceML = 743.54
	NumPoints   = 19
	NumStraps   = 12
	TipIndex    = 14 // N3
)

var (
	VolumesML  = []float64{100.0, 200.0, 300.0, 400.0, 534.21, 635.07, 743.54, 859.93, 984.55}
	Conditions = []string{"none", "bra", "sports", "bikini"}
	PointNames = [NumPoints]string{
		"T1", "T2",
		"U1", "U2", "U3", "U4", "U5",
		"M1", "M2", "M3", "M4", "M5",
		"N1", "N2", "N3", "N4", "N5",
		"B2", "B3",
	}
	AtRest = [9]float64{0, -Gravity, 0, 0, 0, 0, 0, 0, 0}

	conditionAliases = map[string]string{
		"なし":   "none",
		"ブラ":   "bra",
		"スポブラ": "sports",
		"ビキニ":  "bikini",
	}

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
	EvidenceFEM      EvidenceLevel = "FEM"
	EvidenceModel    EvidenceLevel = "MODEL"
	EvidenceDoubtful EvidenceLevel = "DOUBTFUL"
)

// Vec3 is a 3D vector in thorax coordinates (x = body's left, y = up, z = forward).
type Vec3 [3]float64

// Displacement holds the 19 surface point displacements (in meters) from standing rest.
type Displacement [NumPoints]Vec3

func (d Displacement) Tip() Vec3 { return d[TipIndex] }

// FlatMM returns all 57 coordinates in millimeters in PointNames order.
func (d Displacement) FlatMM() [NumPoints * 3]float64 {
	var out [NumPoints * 3]float64
	for i := 0; i < NumPoints; i++ {
		out[3*i] = d[i][0] * 1000.0
		out[3*i+1] = d[i][1] * 1000.0
		out[3*i+2] = d[i][2] * 1000.0
	}
	return out
}

func NormalizeCondition(cond string) (string, error) {
	if mapped, ok := conditionAliases[cond]; ok {
		cond = mapped
	}
	for _, c := range Conditions {
		if c == cond {
			return c, nil
		}
	}
	return "", fmt.Errorf("condition must be one of %v: %q", Conditions, cond)
}

func ValidateVolume(v float64) (float64, error) {
	for _, allowed := range VolumesML {
		if math.Abs(v-allowed) < 1e-6 {
			return allowed, nil
		}
	}
	return 0, fmt.Errorf("volume_ml must be one of %v (largest %g mL): %g", VolumesML, MaxVolumeML, v)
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
	for i := 0; i < dof; i++ {
		for j := 0; j < dof; j++ {
			d.stiffness[i][j] = d.c.Stiffness[i][j] / softness
			d.damping[i][j] = d.c.Damping[i][j] * damping
		}
	}
	baseStraps := make([]runtimeStrap, len(d.c.Straps))
	for idx, s := range d.c.Straps {
		var dir [5]float64
		for i := 0; i < dof; i++ {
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
			for i := 0; i < dof; i++ {
				for j := 0; j < dof; j++ {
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

func (d *dynamicsState) step(dt float64, drive0, drive1 [9]float64, arm0, arm1 float64) {
	n := int(math.Ceil(dt/maxSubstep - 1e-9))
	if n < 1 {
		n = 1
	}
	h := dt / float64(n)
	for i := 0; i < n; i++ {
		q := (float64(i) + 0.5) / float64(n)
		var dr [9]float64
		for j := 0; j < 9; j++ {
			dr[j] = drive0[j] + (drive1[j]-drive0[j])*q
		}
		d.substep(h, dr, arm0+(arm1-arm0)*q)
	}
}

func (d *dynamicsState) substep(h float64, drive [9]float64, arm float64) {
	z, v := d.z, d.v
	f := [3]float64{drive[0], drive[1], drive[2]}
	w := [3]float64{drive[3], drive[4], drive[5]}
	a := [3]float64{drive[6], drive[7], drive[8]}

	var r, rv [3]float64
	for i := 0; i < 3; i++ {
		r[i] = d.c.Center[i]
		for k := 0; k < dof; k++ {
			r[i] += d.c.Force[k][i] * z[k]
			rv[i] += d.c.Force[k][i] * v[k]
		}
	}
	euler := cross3(a, r)
	centrifugal := cross3(w, cross3(w, r))
	coriolis := cross3(w, rv)
	u := [3]float64{
		f[0] - euler[0] - centrifugal[0] - 2.0*coriolis[0],
		f[1] - euler[1] - centrifugal[1] - 2.0*coriolis[1] + Gravity,
		f[2] - euler[2] - centrifugal[2] - 2.0*coriolis[2],
	}
	ww := [6]float64{w[0] * w[0], w[1] * w[1], w[2] * w[2], w[0] * w[1], w[1] * w[2], w[0] * w[2]}

	var g [5]float64
	var m [5][5]float64
	for k := 0; k < dof; k++ {
		var spinSq float64
		for j := 0; j < 6; j++ {
			spinSq += d.c.SpinSquared[k][j] * ww[j]
		}
		var fu float64
		for i := 0; i < 3; i++ {
			fu += d.c.Force[k][i]*u[i] + d.c.Spin[k][i]*a[i]
		}
		g[k] = d.c.Arm[k]*arm + spinSq + fu - dot5(d.stiffness[k], z)
		for j := 0; j < dof; j++ {
			if k == j {
				m[k][j] = 1.0 + h*d.damping[k][j]
			} else {
				m[k][j] = h * d.damping[k][j]
			}
		}
	}

	for _, s := range d.straps {
		stretch := dot5(s.dir, z) - s.slack
		tension := hinge(stretch, d.c.Corner) - s.preload
		hd := h * s.damping * hingeSlope(stretch, d.c.Corner)
		for k := 0; k < dof; k++ {
			g[k] -= s.dir[k] * tension
			for j := 0; j < dof; j++ {
				m[k][j] += hd * s.dir[k] * s.dir[j]
			}
		}
	}

	size := math.Sqrt(dot5(z, z))
	if size > d.c.Stop.Radius {
		coeff := d.c.Stop.Stiffness * (size - d.c.Stop.Radius) / size
		for k := 0; k < dof; k++ {
			g[k] -= coeff * z[k]
		}
	}

	var rhs [5]float64
	for k := 0; k < dof; k++ {
		rhs[k] = v[k] + h*g[k]
	}
	d.v = solve5(m, rhs)
	for k := 0; k < dof; k++ {
		d.z[k] = z[k] + h*d.v[k]
	}
}

func (d *dynamicsState) strapTensions() [NumStraps]float64 {
	var out [NumStraps]float64
	for i, s := range d.straps {
		if i >= NumStraps {
			break
		}
		stretch := dot5(s.dir, d.z) - s.slack
		out[i] = hinge(stretch, d.c.Corner) - s.preload
	}
	return out
}

func solve5(m [5][5]float64, y [5]float64) [5]float64 {
	for k := 0; k < dof; k++ {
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
		for i := 0; i < 3; i++ {
			h.single[i] = f
			h.triple[i] = f
		}
		h.initialized = true
	} else {
		for i := 0; i < 3; i++ {
			var next [49]float64
			lagSlice(next[:], h.single[i][:], h.last[:], f[:], dt, historyLags[i])
			h.single[i] = next
		}
		before := h.last
		now := f
		var newTriple [3][49]float64
		for i := 0; i < 3; i++ {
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

func (r *readout400State) step(dt float64, d [9]float64, p float64, z, v [5]float64, xyz [57]float64) [57]float64 {
	x := [7]float64{p, d[0], d[1] + Gravity, d[2], d[6] * 0.1, d[7] * 0.1, d[8] * 0.1}
	energy := x[1]*x[1] + x[2]*x[2] + x[3]*x[3] + x[4]*x[4] + x[5]*x[5] + x[6]*x[6] + r.c.Memory.ArmWeight*p*p
	if !r.initialized {
		r.energy = energy
		for i := 0; i < 3; i++ {
			r.lags[i] = x
		}
		r.initialized = true
	} else {
		r.energy = lagScalar(r.energy, r.lastEnergy, energy, dt, energyLag400)
		for i := 0; i < 3; i++ {
			var next [7]float64
			lagSlice(next[:], r.lags[i][:], r.lastX[:], x[:], dt, r.c.Memory.Tau[i])
			r.lags[i] = next
		}
	}
	r.lastX = x
	r.lastEnergy = energy

	q := r.energy
	a, b, c := r.lags[0], r.lags[1], r.lags[2]

	// 1. Arm swing and slow inputs, faded out for vigorous motion.
	gate := 1.0 / (1.0 + math.Max(0.0, q)/(r.c.Memory.Level*r.c.Memory.Level))
	arm := [4]float64{a[0], b[0], c[0], p - a[0]}
	var f1 [26]float64
	copy(f1[0:4], arm[:])
	for i := 0; i < 3; i++ {
		f1[4+i] = r.lags[i][0] * math.Abs(r.lags[i][0])
		f1[7+i] = r.lags[i][0] * r.lags[i][0]
	}
	for i := 0; i < 4; i++ {
		f1[10+i] = gate * arm[i]
	}
	for i := 0; i < 6; i++ {
		f1[14+i] = gate * a[1+i] * 0.1
		f1[20+i] = gate * b[1+i] * 0.1
	}

	var out [57]float64
	for i := 0; i < 57; i++ {
		out[i] = xyz[i] + 0.001*dotSlice(f1[:], r.c.MemoryWeights[i])
	}

	// 2. For gentle motion the vertical response becomes a scaled copy of the base model.
	vRatio := math.Max(0.0, q) / (r.c.VerticalLevel * r.c.VerticalLevel)
	weight := 1.0 / (1.0 + vRatio*vRatio)
	for i, slope := range r.c.Vertical {
		k := 3*i + 1
		out[k] += weight * ((1.0+slope)*xyz[k] - out[k])
	}

	// 3. State-dependent terms.
	var f2 [28]float64
	for i := 0; i < 5; i++ {
		f2[i] = saturate(z[i] / 0.009)
		f2[5+i] = saturate(v[i] / 0.28)
	}
	f2[10] = p
	f2[11] = a[0]
	f2[12] = b[0]
	f2[13] = c[0]
	f2[14] = math.Abs(p) * p
	f2[15] = p * p
	for i := 0; i < 6; i++ {
		f2[16+i] = 0.1 * a[1+i]
		f2[22+i] = 0.1 * b[1+i]
	}
	for i := 0; i < 57; i++ {
		out[i] += 0.001 * dotSlice(r.c.StateWeights[i], f2[:])
	}
	softRatio := 1.0 - r.c.VerticalSoft/(1.0+(q/16.0)*(q/16.0))
	for i := 0; i < 57; i++ {
		if i%3 == 1 {
			out[i] *= softRatio
		}
	}
	return out
}

// Options configures a SwayModel instance.
type Options struct {
	VolumeML  float64
	Condition string
	Adult     bool
	Side      string // "L" or "R" (default "L")
	Softness  float64
	Damping   float64
	Parts     *PartsConfig
}

// SwayModel is the Pure Go port of NatuPy's 19-point soft-tissue model.
type SwayModel struct {
	VolumeML  float64
	Condition string
	Side      string
	Softness  float64
	Damping   float64
	Parts     PartsConfig
	Rest      [NumPoints]Vec3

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

func NewSwayModel(opts Options) (*SwayModel, error) {
	if !opts.Adult {
		return nil, ErrNotAdult
	}
	cond, err := NormalizeCondition(opts.Condition)
	if err != nil {
		return nil, err
	}
	vol, err := ValidateVolume(opts.VolumeML)
	if err != nil {
		return nil, err
	}
	side := opts.Side
	if side == "" {
		side = "L"
	}
	if side != "L" && side != "R" {
		return nil, fmt.Errorf("side must be 'L' or 'R': %q", side)
	}
	softness := opts.Softness
	if softness == 0 {
		softness = 1.0
	}
	damping := opts.Damping
	if damping == 0 {
		damping = 1.0
	}
	if softness < 1.0 || softness > 2.0 {
		return nil, fmt.Errorf("softness must be within 1 to 2: %g", softness)
	}
	if damping < 0.25 || damping > 1.0 {
		return nil, fmt.Errorf("damping must be within 0.25 to 1: %g", damping)
	}

	c, err := loadCoeff(vol, cond)
	if err != nil {
		return nil, err
	}

	parts := DefaultParts()
	if opts.Parts != nil {
		parts = *opts.Parts
	}

	sign := 1.0
	if side == "R" {
		sign = -1.0
	}

	m := &SwayModel{
		VolumeML:  vol,
		Condition: cond,
		Side:      side,
		Softness:  softness,
		Damping:   damping,
		Parts:     parts,
		c:         c,
		sign:      sign,
	}
	for i, name := range PointNames {
		pt := c.Readout.Points[name]
		m.points[i] = pt
		m.Rest[i] = Vec3{sign * pt.Rest[0], pt.Rest[1], pt.Rest[2]}
	}
	m.Reset()
	return m, nil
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

// Step advances by dt seconds and returns the 19-point displacement in meters.
func (m *SwayModel) Step(dt float64, drive [9]float64, arm float64) (Displacement, error) {
	if !(dt > 0) || math.IsNaN(dt) || math.IsInf(dt, 0) || math.IsNaN(arm) || math.IsInf(arm, 0) {
		return Displacement{}, errors.New("step() needs finite dt > 0 and finite arm")
	}
	for _, x := range drive {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return Displacement{}, errors.New("step() needs finite drive values")
		}
	}
	if math.Abs(arm) > 1.00001 {
		return Displacement{}, fmt.Errorf("arm must be within -1 to 1: %g", arm)
	}

	d := drive
	p := arm
	if m.Side == "R" {
		d = [9]float64{-d[0], d[1], d[2], d[3], -d[4], -d[5], d[6], -d[7], -d[8]}
		p = -p
	}

	if m.hasLast {
		m.dyn.step(dt, m.lastD, d, m.lastArm, p)
		if m.VolumeML != referenceML {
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
		out = m.extra.step(dt, d, p, m.dyn.z, m.dyn.v, out)
	}
	histVec := m.hist.step(dt, d, p)
	if m.Parts.History {
		capMM := m.c.History.CapMM
		for i := 0; i < 57; i++ {
			v := dotSlice(m.c.History.Weights[i], histVec[:])
			if v > capMM {
				v = capMM
			} else if v < -capMM {
				v = -capMM
			}
			out[i] += 0.001 * v
		}
	}

	var disp Displacement
	for i := 0; i < NumPoints; i++ {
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
	for i := 0; i < dof; i++ {
		r := z[i] / limit
		bent[i] = z[i] / math.Sqrt(1.0+r*r)
	}

	var fBuf [31]float64
	copy(fBuf[0:5], z[:])
	fBuf[5] = p
	idx := 6
	for i := 0; i < dof; i++ {
		for j := i; j < dof; j++ {
			if m.Parts.Quad {
				fBuf[idx] = bent[i] * bent[j]
			}
			idx++
		}
	}
	nFeat := 21
	if m.VolumeML != referenceML {
		fBuf[21] = p * math.Abs(p)
		fBuf[22] = p * p
		if m.Parts.Velocity {
			for i := 0; i < dof; i++ {
				r := m.dyn.v[i] / 0.9
				fBuf[23+i] = m.dyn.v[i] / math.Sqrt(1.0+r*r)
			}
		}
		if m.Parts.Force {
			for i := 0; i < 3; i++ {
				r := m.force[i] / 23.0
				fBuf[28+i] = m.force[i] / math.Sqrt(1.0+r*r)
			}
		}
		nFeat = 31
	}
	f := fBuf[:nFeat]

	var out [57]float64
	for i := 0; i < NumPoints; i++ {
		pt := m.points[i]
		var d [3]float64
		for axis := 0; axis < 3; axis++ {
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
