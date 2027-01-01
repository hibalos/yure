package physics

import (
	"fmt"
	"math"
)

// FPSComparisonResult holds native vs 60 fps vs 30 fps traces driven by the same motion.
type FPSComparisonResult struct {
	VolumeML    float64
	Condition   string
	Motion      MotionPreset
	NativeFPS   float64
	Native      *Trace
	FPS60       *Trace
	FPS30       *Trace
	NativePtPMM float64
	FPS60PtPMM  float64
	FPS30PtPMM  float64
	Delta60Pct  float64
	Delta30Pct  float64
}

// PhysBoneComparisonResult compares one-sided NatuPy against two-way linear spring models
// tuned for amplitude matching (exposes bottom-out & phase lag) vs timing matching (exposes hardening).
type PhysBoneComparisonResult struct {
	VolumeML      float64
	Condition     string
	Motion        MotionPreset
	NatuPy        *Trace
	AmpMatched    *Trace
	PhaseMatched  *Trace
	AmpKScale     float64
	PhaseKScale   float64
	AmpLagMS      float64
	PhaseLagMS    float64
	AmpPtPRatio   float64
	PhasePtPRatio float64
}

// GarmentComparisonResult holds NONE, BRA, and SPORTS traces for the same volume and motion.
type GarmentComparisonResult struct {
	VolumeML       float64
	Motion         MotionPreset
	None           *Trace
	Bra            *Trace
	Sports         *Trace
	NonePtPMM      float64
	BraPtPMM       float64
	SportsPtPMM    float64
	BraDeltaPct    float64
	SportsDeltaPct float64
}

func newDynamicsLinearScaled(c *dynamicsCoeff, softness, damping, kScale float64) *dynamicsState {
	d := newDynamics(c, softness, damping, StrapLinear)
	dScale := math.Sqrt(kScale)
	for i := range dof {
		for j := range dof {
			d.stiffness[i][j] *= kScale
			d.damping[i][j] *= dScale
		}
	}
	return d
}

func modelEvidence(m *SwayModel) EvidenceLevel {
	if m.Interpolated {
		return EvidenceInterpolated
	}
	return EvidenceModel
}

func pctDelta(val, base float64) float64 {
	if math.Abs(base) < 1e-9 {
		return 0.0
	}
	return (val - base) / base * 100.0
}

func resampleWindowAvg(rows [][]float64, steps int, cyclic bool) (drives [][9]float64, arms []float64) {
	n := len(rows)
	drives = make([][9]float64, steps)
	arms = make([]float64, steps)
	for i := range steps {
		s0 := int(math.Round(float64(i) * float64(n) / float64(steps)))
		s1 := int(math.Round(float64(i+1) * float64(n) / float64(steps)))
		if !cyclic {
			s0 = min(max(s0, 0), n-1)
			s1 = min(max(s1, s0+1), n)
		} else if s1 <= s0 {
			s1 = s0 + 1
		}
		var dr [9]float64
		var arm float64
		for j := s0; j < s1; j++ {
			idx := j
			if cyclic {
				idx = ((j % n) + n) % n
			}
			for k := range 9 {
				dr[k] += rows[idx][1+k]
			}
			arm += rows[idx][10]
		}
		inv := 1.0 / float64(s1-s0)
		for k := range 9 {
			dr[k] *= inv
		}
		drives[i] = dr
		arms[i] = arm * inv
	}
	return drives, arms
}

func simulateRunResampled(m *SwayModel, motion MotionPreset, targetFPS float64) (*Trace, error) {
	rows, err := readCSVFloats("assets/validation/" + string(motion) + ".csv.gz")
	if err != nil {
		return nil, err
	}
	period := RunPeriods[motion]
	steps := max(4, int(math.Round(period*targetFPS)))
	dt := period / float64(steps)
	drives, arms := resampleWindowAvg(rows, steps, true)

	all := make([]FrameData, 0, runLaps*steps)
	for i := range runLaps * steps {
		u := min(1.0, 2.0*float64(i)/float64(steps))
		u = u * u * (3.0 - 2.0*u)
		rawDr := drives[i%steps]
		var dr [9]float64
		for k := range 9 {
			dr[k] = AtRest[k] + (rawDr[k]-AtRest[k])*u
		}
		arm := arms[i%steps] * u
		disp, err := m.Step(dt, dr, arm)
		if err != nil {
			return nil, err
		}
		all = append(all, FrameData{
			TimeSec: float64(i%steps) * dt,
			Drive:   dr,
			Arm:     arm,
			DispMM:  dispToMM(disp),
			StateZ:  m.StateZ(),
			StateV:  m.StateV(),
			Straps:  m.StrapTensions(),
		})
	}
	last := all[len(all)-steps:]
	fillTipVelocity(last, dt)
	return &Trace{
		VolumeML:     m.VolumeML,
		Condition:    m.Condition,
		Motion:       motion,
		Side:         m.Side,
		Parts:        m.Parts,
		Evidence:     modelEvidence(m),
		Interpolated: m.Interpolated,
		InterpLoML:   m.InterpLoML,
		InterpHiML:   m.InterpHiML,
		DT:           dt,
		RestMM:       restMillimeters(m),
		Frames:       last,
	}, nil
}

func simulateDanceResampled(m *SwayModel, targetFPS float64) (*Trace, error) {
	rows, err := readCSVFloats("assets/validation/dance.csv.gz")
	if err != nil {
		return nil, err
	}
	nativeDT := 0.74 / 123.0
	duration := float64(len(rows)) * nativeDT
	steps := max(4, int(math.Round(duration*targetFPS)))
	dt := duration / float64(steps)
	drives, arms := resampleWindowAvg(rows, steps, false)

	var scored []FrameData
	for i := range steps {
		t := float64(i) * dt
		disp, err := m.Step(dt, drives[i], arms[i])
		if err != nil {
			return nil, err
		}
		if t >= 0.12 {
			scored = append(scored, FrameData{
				TimeSec: t,
				Drive:   drives[i],
				Arm:     arms[i],
				DispMM:  dispToMM(disp),
				StateZ:  m.StateZ(),
				StateV:  m.StateV(),
				Straps:  m.StrapTensions(),
			})
		}
	}
	fillTipVelocity(scored, dt)
	return &Trace{
		VolumeML:     m.VolumeML,
		Condition:    m.Condition,
		Motion:       MotionDance,
		Side:         m.Side,
		Parts:        m.Parts,
		Evidence:     modelEvidence(m),
		Interpolated: m.Interpolated,
		InterpLoML:   m.InterpLoML,
		InterpHiML:   m.InterpHiML,
		DT:           dt,
		RestMM:       restMillimeters(m),
		Frames:       scored,
	}, nil
}

func simulateSineWithModel(m *SwayModel, axis string, ampMS2, freqHz, sampleHz float64, warmupCycles, recordCycles int) (*Trace, error) {
	ax, stepsPerCycle, err := validateSineParams(axis, ampMS2, freqHz, sampleHz, warmupCycles, recordCycles)
	if err != nil {
		return nil, err
	}
	dt := 1.0 / (freqHz * float64(stepsPerCycle))
	totalSteps := (warmupCycles + recordCycles) * stepsPerCycle
	recordStart := warmupCycles * stepsPerCycle

	frames := make([]FrameData, 0, recordCycles*stepsPerCycle)
	for i := range totalSteps {
		t := float64(i) * dt
		ramp := min(1.0, float64(i)/float64(stepsPerCycle))
		ramp = ramp * ramp * (3.0 - 2.0*ramp)
		dr, err := SineDrive(ax, ampMS2*ramp, freqHz, t)
		if err != nil {
			return nil, err
		}
		disp, err := m.Step(dt, dr, 0.0)
		if err != nil {
			return nil, err
		}
		if i >= recordStart {
			frames = append(frames, FrameData{
				TimeSec: float64(i-recordStart) * dt,
				Drive:   dr,
				DispMM:  dispToMM(disp),
				StateZ:  m.StateZ(),
				StateV:  m.StateV(),
				Straps:  m.StrapTensions(),
			})
		}
	}
	fillTipVelocity(frames, dt)
	return &Trace{
		VolumeML:     m.VolumeML,
		Condition:    m.Condition,
		Motion:       MotionSineY,
		Side:         m.Side,
		Parts:        m.Parts,
		Evidence:     modelEvidence(m),
		Interpolated: m.Interpolated,
		InterpLoML:   m.InterpLoML,
		InterpHiML:   m.InterpHiML,
		DT:           dt,
		RestMM:       restMillimeters(m),
		Frames:       frames,
	}, nil
}

func simulateResampled(opts Options, motion MotionPreset, targetFPS float64) (*Trace, error) {
	m, err := NewSwayModel(opts)
	if err != nil {
		return nil, err
	}
	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		return simulateRunResampled(m, motion, targetFPS)
	case MotionDance:
		return simulateDanceResampled(m, targetFPS)
	case MotionSineY:
		return simulateSineWithModel(m, "y", 20.0, 2.7, targetFPS, 4, 2)
	default:
		return nil, fmt.Errorf("unknown motion preset: %q", motion)
	}
}

// SimulateFPSComparison drives the same motion at native rate (~166 Hz), 60 fps, and 30 fps
// using frame-window averaged input resampling to quantify range shrinkage.
func SimulateFPSComparison(volumeML float64, cond string, motion MotionPreset, adult bool) (*FPSComparisonResult, error) {
	validMotion, err := ValidateMotionPreset(string(motion))
	if err != nil {
		return nil, err
	}
	opts := Options{VolumeML: volumeML, Condition: cond, Adult: adult}
	native, err := SimulatePreset(opts, validMotion)
	if err != nil {
		return nil, err
	}
	t60, err := simulateResampled(opts, validMotion, 60.0)
	if err != nil {
		return nil, err
	}
	t30, err := simulateResampled(opts, validMotion, 30.0)
	if err != nil {
		return nil, err
	}

	_, _, ptpNative := native.TipRangeMM()
	_, _, ptp60 := t60.TipRangeMM()
	_, _, ptp30 := t30.TipRangeMM()
	nativeFPS := 0.0
	if native.DT > 0 {
		nativeFPS = 1.0 / native.DT
	}
	return &FPSComparisonResult{
		VolumeML:    native.VolumeML,
		Condition:   native.Condition,
		Motion:      validMotion,
		NativeFPS:   nativeFPS,
		Native:      native,
		FPS60:       t60,
		FPS30:       t30,
		NativePtPMM: ptpNative,
		FPS60PtPMM:  ptp60,
		FPS30PtPMM:  ptp30,
		Delta60Pct:  pctDelta(ptp60, ptpNative),
		Delta30Pct:  pctDelta(ptp30, ptpNative),
	}, nil
}

func simulateLinearScaled(opts Options, motion MotionPreset, kScale float64) (*Trace, error) {
	linOpts := opts
	linOpts.Parts = new(LinearTwinParts())
	m, err := NewSwayModel(linOpts)
	if err != nil {
		return nil, err
	}
	m.dyn = newDynamicsLinearScaled(&m.c.Dynamics, m.Softness, m.Damping, kScale)
	ev := modelEvidence(m)
	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		return simulateRun(m, motion, ev, ValidationMeta{})
	case MotionDance:
		return simulateDance(m, ev, ValidationMeta{})
	case MotionSineY:
		return simulateSineWithModel(m, "y", 20.0, 2.7, 120.0, 4, 2)
	default:
		return nil, fmt.Errorf("unknown motion preset: %q", motion)
	}
}

func bdcLagMS(ref, tr *Trace) float64 {
	_, refMinIdx, ok := ref.TipExtremes()
	n := len(tr.Frames)
	if !ok || n == 0 || len(ref.Frames) != n {
		return 0.0
	}
	win := max(1, n/5)
	cyclic := ref.Motion != MotionDance
	bestOffset := 0
	bestY := math.Inf(1)
	for off := -win; off <= win; off++ {
		idx := refMinIdx + off
		if cyclic {
			idx = ((idx % n) + n) % n
		} else if idx < 0 || idx >= n {
			continue
		}
		if y := tr.Frames[idx].DispMM[TipIndex][1]; y < bestY {
			bestY = y
			bestOffset = off
		}
	}
	return float64(bestOffset) * ref.DT * 1000.0
}

type pbCandidate struct {
	kScale float64
	trace  *Trace
	maxY   float64
	minY   float64
	ptp    float64
	lagMS  float64
}

func selectPhysBonePair(candidates []pbCandidate, refMax, refMin float64) (ampPick, phasePick pbCandidate) {
	bestAmpScore := math.Inf(1)
	ampIdx := 0
	for i, c := range candidates {
		if c.kScale > 1.8 {
			continue
		}
		if diff := math.Abs(c.maxY - refMax); diff < bestAmpScore {
			bestAmpScore = diff
			ampIdx = i
		}
	}
	ampPick = candidates[ampIdx]

	minPhaseK := max(ampPick.kScale+0.6, 2.0)
	bestPhaseScore := math.Inf(1)
	phaseIdx := len(candidates) - 1
	for i, c := range candidates {
		if c.kScale < minPhaseK {
			continue
		}
		score := math.Abs(c.lagMS) + 2.5*math.Abs(c.minY-refMin)
		if score < bestPhaseScore {
			bestPhaseScore = score
			phaseIdx = i
		}
	}
	return ampPick, candidates[phaseIdx]
}

// SimulatePhysBoneComparison compares one-sided NatuPy against two-way linear spring models
// matched on upward amplitude vs bottom-dead-center timing & depth.
func SimulatePhysBoneComparison(volumeML float64, cond string, motion MotionPreset, adult bool) (*PhysBoneComparisonResult, error) {
	validMotion, err := ValidateMotionPreset(string(motion))
	if err != nil {
		return nil, err
	}
	opts := Options{VolumeML: volumeML, Condition: cond, Adult: adult}
	ref, err := SimulatePreset(opts, validMotion)
	if err != nil {
		return nil, err
	}
	refMax, refMin, refPtP := ref.TipRangeMM()

	kGrid := []float64{1.0, 1.1, 1.2, 1.4, 1.6, 1.8, 2.0, 2.2, 2.5, 2.8, 3.0, 3.5, 4.0}
	candidates := make([]pbCandidate, 0, len(kGrid))
	for _, ks := range kGrid {
		tr, err := simulateLinearScaled(opts, validMotion, ks)
		if err != nil {
			return nil, err
		}
		mx, mn, ptp := tr.TipRangeMM()
		candidates = append(candidates, pbCandidate{
			kScale: ks,
			trace:  tr,
			maxY:   mx,
			minY:   mn,
			ptp:    ptp,
			lagMS:  bdcLagMS(ref, tr),
		})
	}

	ampPick, phasePick := selectPhysBonePair(candidates, refMax, refMin)
	ampRatio, phaseRatio := 0.0, 0.0
	if refPtP > 1e-9 {
		ampRatio = ampPick.ptp / refPtP
		phaseRatio = phasePick.ptp / refPtP
	}
	return &PhysBoneComparisonResult{
		VolumeML:      ref.VolumeML,
		Condition:     ref.Condition,
		Motion:        validMotion,
		NatuPy:        ref,
		AmpMatched:    ampPick.trace,
		PhaseMatched:  phasePick.trace,
		AmpKScale:     ampPick.kScale,
		PhaseKScale:   phasePick.kScale,
		AmpLagMS:      ampPick.lagMS,
		PhaseLagMS:    phasePick.lagMS,
		AmpPtPRatio:   ampRatio,
		PhasePtPRatio: phaseRatio,
	}, nil
}

// SimulateGarmentComparison runs NONE, BRA, and SPORTS side by side for the same volume and motion.
func SimulateGarmentComparison(volumeML float64, motion MotionPreset, adult bool) (*GarmentComparisonResult, error) {
	validMotion, err := ValidateMotionPreset(string(motion))
	if err != nil {
		return nil, err
	}
	noneTr, err := SimulatePreset(Options{VolumeML: volumeML, Condition: CondNone, Adult: adult}, validMotion)
	if err != nil {
		return nil, err
	}
	braTr, err := SimulatePreset(Options{VolumeML: volumeML, Condition: CondBra, Adult: adult}, validMotion)
	if err != nil {
		return nil, err
	}
	sportsTr, err := SimulatePreset(Options{VolumeML: volumeML, Condition: CondSports, Adult: adult}, validMotion)
	if err != nil {
		return nil, err
	}

	_, _, nonePtP := noneTr.TipRangeMM()
	_, _, braPtP := braTr.TipRangeMM()
	_, _, sportsPtP := sportsTr.TipRangeMM()
	return &GarmentComparisonResult{
		VolumeML:       noneTr.VolumeML,
		Motion:         validMotion,
		None:           noneTr,
		Bra:            braTr,
		Sports:         sportsTr,
		NonePtPMM:      nonePtP,
		BraPtPMM:       braPtP,
		SportsPtPMM:    sportsPtP,
		BraDeltaPct:    pctDelta(braPtP, nonePtP),
		SportsDeltaPct: pctDelta(sportsPtP, nonePtP),
	}, nil
}
