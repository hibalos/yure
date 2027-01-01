package physics

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// MotionPreset identifies one of the embedded validation or experiment motions.
type MotionPreset string

const (
	// MotionRunFitted is the fitted running cycle (0.74 s period).
	MotionRunFitted MotionPreset = "run_fitted"
	// MotionRunUnseen is the unseen running validation cycle (2/3 s period).
	MotionRunUnseen MotionPreset = "run_unseen"
	// MotionDance is the dance validation trajectory.
	MotionDance MotionPreset = "dance"
	// MotionSineY is a steady-state vertical sinusoidal excitation experiment.
	MotionSineY MotionPreset = "sine_y"
)

const (
	minSineFreqHz    = 0.2
	maxSineFreqHz    = 20.0
	maxSineAmpMS2    = 100.0
	minStepsPerCycle = 16
	maxStepsPerCycle = 4096
	maxSineSteps     = 200_000
	femQualityOK     = "ok"
	femQualityDoubt  = "doubtful"
)

// ValidateMotionPreset validates that s is one of the supported motion presets.
func ValidateMotionPreset(s string) (MotionPreset, error) {
	switch MotionPreset(s) {
	case MotionRunFitted, MotionRunUnseen, MotionDance, MotionSineY:
		return MotionPreset(s), nil
	default:
		return "", fmt.Errorf("motion preset must be one of [run_fitted run_unseen dance sine_y]: %q", s)
	}
}

type validationKey struct {
	vol    string
	cond   string
	motion MotionPreset
}

// ValidationMeta describes the bundled NatuPy FEM validation metadata for a case.
type ValidationMeta struct {
	FEMQuality string // "", "ok", "doubtful"
	Role       string // "", "fitted", "unseen", "development"
}

var loadValidationTable = sync.OnceValue(buildValidationTable)

func buildValidationTable() map[validationKey]ValidationMeta {
	raw, err := readGzipAsset("assets/validation/results.csv.gz")
	if err != nil {
		return map[validationKey]ValidationMeta{}
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(rows) < 2 {
		return map[validationKey]ValidationMeta{}
	}
	table := make(map[validationKey]ValidationMeta, len(rows)-1)
	for _, row := range rows[1:] {
		if len(row) < 8 {
			continue
		}
		volStr := strings.TrimSpace(row[0])
		cond := strings.TrimSpace(row[1])
		kind := strings.TrimSpace(row[2])
		role := strings.TrimSpace(row[3])
		qual := strings.TrimSpace(row[7])
		var preset MotionPreset
		switch {
		case kind == "run" && role == "fitted":
			preset = MotionRunFitted
		case kind == "run" && role == "unseen":
			preset = MotionRunUnseen
		case kind == "dance":
			preset = MotionDance
		default:
			continue
		}
		table[validationKey{vol: volStr, cond: cond, motion: preset}] = ValidationMeta{
			FEMQuality: qual,
			Role:       role,
		}
	}
	return table
}

// LookupValidationMeta returns the bundled results.csv metadata for a left-side validation case.
func LookupValidationMeta(vol float64, cond string, motion MotionPreset) (ValidationMeta, bool) {
	meta, ok := loadValidationTable()[validationKey{
		vol:    FormatVolume(vol),
		cond:   cond,
		motion: motion,
	}]
	return meta, ok
}

// RunPeriods maps cyclic running presets to their cycle durations (seconds).
var RunPeriods = map[MotionPreset]float64{
	MotionRunFitted: 0.74,
	MotionRunUnseen: 2.0 / 3.0,
}

const runLaps = 4

// FrameData stores one frame of simulation results along with internal strap tensions.
type FrameData struct {
	TimeSec float64
	Drive   [9]float64
	Arm     float64
	DispMM  [NumPoints]Vec3
	VelYMM  float64
	StateZ  [5]float64
	StateV  [5]float64
	Straps  [NumStraps]float64
}

// Trace holds a complete simulated trajectory, rest geometry, and optional FEM reference.
type Trace struct {
	VolumeML       float64
	Condition      string
	Motion         MotionPreset
	Side           string
	Parts          PartsConfig
	Evidence       EvidenceLevel
	Interpolated   bool
	InterpLoML     float64
	InterpHiML     float64
	FEMQuality     string
	ValidationRole string
	DT             float64
	RestMM         [NumPoints]Vec3
	Frames         []FrameData
	FEMMM          [][NumPoints]Vec3 // nil if no FEM reference is available for this combo
}

// SurfaceMM returns the absolute 19-point coordinates (mm) for the simulated frame at frameIdx.
func (tr *Trace) SurfaceMM(frameIdx int) ([NumPoints]Vec3, bool) {
	if frameIdx < 0 || frameIdx >= len(tr.Frames) {
		return [NumPoints]Vec3{}, false
	}
	return addSurfaceMM(tr.RestMM, tr.Frames[frameIdx].DispMM), true
}

// FEMSurfaceMM returns the absolute 19-point coordinates (mm) for the FEM frame at frameIdx.
func (tr *Trace) FEMSurfaceMM(frameIdx int) ([NumPoints]Vec3, bool) {
	if frameIdx < 0 || frameIdx >= len(tr.FEMMM) {
		return [NumPoints]Vec3{}, false
	}
	return addSurfaceMM(tr.RestMM, tr.FEMMM[frameIdx]), true
}

func addSurfaceMM(rest, disp [NumPoints]Vec3) [NumPoints]Vec3 {
	var out [NumPoints]Vec3
	for p := range NumPoints {
		out[p] = Vec3{
			rest[p][0] + disp[p][0],
			rest[p][1] + disp[p][1],
			rest[p][2] + disp[p][2],
		}
	}
	return out
}

// TipExtremes returns the frame indices of max and min N3.y for the simulated trace.
func (tr *Trace) TipExtremes() (maxIdx, minIdx int, ok bool) {
	if len(tr.Frames) == 0 {
		return 0, 0, false
	}
	maxY, minY := tr.Frames[0].DispMM[TipIndex][1], tr.Frames[0].DispMM[TipIndex][1]
	for i := 1; i < len(tr.Frames); i++ {
		y := tr.Frames[i].DispMM[TipIndex][1]
		if y > maxY {
			maxY = y
			maxIdx = i
		}
		if y < minY {
			minY = y
			minIdx = i
		}
	}
	return maxIdx, minIdx, true
}

// FEMTipExtremes returns the frame indices of max and min N3.y for the FEM reference.
func (tr *Trace) FEMTipExtremes() (maxIdx, minIdx int, ok bool) {
	if len(tr.FEMMM) == 0 {
		return 0, 0, false
	}
	maxY, minY := tr.FEMMM[0][TipIndex][1], tr.FEMMM[0][TipIndex][1]
	for i := 1; i < len(tr.FEMMM); i++ {
		y := tr.FEMMM[i][TipIndex][1]
		if y > maxY {
			maxY = y
			maxIdx = i
		}
		if y < minY {
			minY = y
			minIdx = i
		}
	}
	return maxIdx, minIdx, true
}

// TipRangeMM returns max(N3.y), min(N3.y), and peak-to-peak for the simulated trace.
func (tr *Trace) TipRangeMM() (maxY, minY, ptp float64) {
	maxIdx, minIdx, ok := tr.TipExtremes()
	if !ok {
		return 0, 0, 0
	}
	maxY = tr.Frames[maxIdx].DispMM[TipIndex][1]
	minY = tr.Frames[minIdx].DispMM[TipIndex][1]
	return maxY, minY, maxY - minY
}

// FEMTipRangeMM returns max(N3.y), min(N3.y), and peak-to-peak for the FEM reference.
func (tr *Trace) FEMTipRangeMM() (maxY, minY, ptp float64, ok bool) {
	maxIdx, minIdx, ok := tr.FEMTipExtremes()
	if !ok {
		return 0, 0, 0, false
	}
	maxY = tr.FEMMM[maxIdx][TipIndex][1]
	minY = tr.FEMMM[minIdx][TipIndex][1]
	return maxY, minY, maxY - minY, true
}

// RMSE19MM computes the 19-point x 3-axis RMSE (mm) against the FEM reference.
func (tr *Trace) RMSE19MM() (float64, bool) {
	if len(tr.FEMMM) == 0 || len(tr.FEMMM) != len(tr.Frames) {
		return 0, false
	}
	var sumSq float64
	count := 0
	for i, fr := range tr.Frames {
		fem := tr.FEMMM[i]
		for p := range NumPoints {
			for a := range 3 {
				diff := fr.DispMM[p][a] - fem[p][a]
				sumSq += diff * diff
				count++
			}
		}
	}
	return math.Sqrt(sumSq / float64(count)), true
}

// TopActiveStraps returns strap indices (0..11) sorted by peak tension descending, keeping those > threshold.
func (tr *Trace) TopActiveStraps(limit int) ([]int, [NumStraps]float64) {
	var peaks [NumStraps]float64
	for _, fr := range tr.Frames {
		for s := range NumStraps {
			peaks[s] = max(peaks[s], fr.Straps[s])
		}
	}
	type pair struct {
		idx int
		val float64
	}
	var items []pair
	for s := range NumStraps {
		if peaks[s] > 1e-6 {
			items = append(items, pair{idx: s, val: peaks[s]})
		}
	}
	slices.SortFunc(items, func(a, b pair) int {
		if c := cmp.Compare(b.val, a.val); c != 0 {
			return c
		}
		return cmp.Compare(a.idx, b.idx)
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	out := make([]int, len(items))
	for i, it := range items {
		out[i] = it.idx
	}
	return out, peaks
}

// ClassifyEvidence determines whether the combo has verified FEM data, doubtful FEM, interpolated coefficients, or model-only prediction.
func ClassifyEvidence(vol float64, cond string, motion MotionPreset, softness, damping float64, parts PartsConfig) EvidenceLevel {
	if _, ok := IsDiscreteVolume(vol); !ok {
		return EvidenceInterpolated
	}
	meta, ok := LookupValidationMeta(vol, cond, motion)
	if !ok {
		return EvidenceModel
	}
	modified := softness != 1.0 || damping != 1.0 || parts != DefaultParts()
	if meta.FEMQuality == femQualityDoubt {
		if modified {
			return EvidenceDoubtfulModel
		}
		return EvidenceDoubtful
	}
	if modified {
		return EvidenceModel
	}
	return EvidenceFEM
}

func readCSVFloats(assetPath string) ([][]float64, error) {
	raw, err := readGzipAsset(assetPath)
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("csv %s has no data rows", assetPath)
	}
	out := make([][]float64, len(rows)-1)
	for i, row := range rows[1:] {
		vals := make([]float64, len(row))
		for j, s := range row {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("%s row %d col %d: %w", assetPath, i+2, j+1, err)
			}
			vals[j] = v
		}
		out[i] = vals
	}
	return out, nil
}

// LoadFEMRun loads bundled FEM displacement frames (mm) for a running validation preset.
func LoadFEMRun(vol float64, cond string, motion MotionPreset) ([][NumPoints]Vec3, error) {
	path := fmt.Sprintf("assets/validation/fem/%s_%s_%s.csv.gz", FormatVolume(vol), cond, string(motion))
	rows, err := readCSVFloats(path)
	if err != nil {
		return nil, err
	}
	out := make([][NumPoints]Vec3, len(rows))
	for i, row := range rows {
		if len(row) < NumPoints*3 {
			return nil, fmt.Errorf("fem row %d too short: %d", i, len(row))
		}
		for p := range NumPoints {
			out[i][p] = Vec3{row[3*p], row[3*p+1], row[3*p+2]}
		}
	}
	return out, nil
}

// LoadFEMDance loads bundled FEM displacement frames (mm) for the dance validation motion.
func LoadFEMDance(vol float64, cond string) ([][NumPoints]Vec3, error) {
	zipBytes, err := embeddedAssets.ReadFile("assets/validation/fem/dance.zip")
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, err
	}
	target := fmt.Sprintf("%s_%s.f32", FormatVolume(vol), cond)
	for _, f := range zr.File {
		if f.Name != target {
			continue
		}
		return readDanceZipEntry(f, target)
	}
	return nil, fmt.Errorf("no FEM dance data for %s", target)
}

func readDanceZipEntry(f *zip.File, target string) ([][NumPoints]Vec3, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	stride := NumPoints * 3 * 4
	if len(raw)%stride != 0 {
		return nil, fmt.Errorf("unexpected f32 size %d for %s", len(raw), target)
	}
	n := len(raw) / stride
	out := make([][NumPoints]Vec3, n)
	for i := range n {
		off := i * stride
		for p := range NumPoints {
			for a := range 3 {
				bits := binary.LittleEndian.Uint32(raw[off : off+4])
				out[i][p][a] = float64(math.Float32frombits(bits))
				off += 4
			}
		}
	}
	return out, nil
}

func restMillimeters(m *SwayModel) [NumPoints]Vec3 {
	var out [NumPoints]Vec3
	for p := range NumPoints {
		out[p] = Vec3{m.Rest[p][0] * 1000.0, m.Rest[p][1] * 1000.0, m.Rest[p][2] * 1000.0}
	}
	return out
}

func dispToMM(disp Displacement) [NumPoints]Vec3 {
	var mm [NumPoints]Vec3
	for p := range NumPoints {
		mm[p] = Vec3{disp[p][0] * 1000.0, disp[p][1] * 1000.0, disp[p][2] * 1000.0}
	}
	return mm
}

// IsDoubtful reports whether this trace carries a doubtful FEM quality flag or evidence level.
func (tr *Trace) IsDoubtful() bool {
	return tr != nil && (tr.Evidence == EvidenceDoubtful || tr.Evidence == EvidenceDoubtfulModel || tr.FEMQuality == femQualityDoubt)
}

func interpolatedValidationMeta(vol float64, cond string, motion MotionPreset) ValidationMeta {
	lo, hi, ok := InterpolationBounds(vol)
	if !ok {
		return ValidationMeta{}
	}
	for _, endVol := range []float64{lo, hi} {
		if meta, found := LookupValidationMeta(endVol, cond, motion); found && meta.FEMQuality == femQualityDoubt {
			return ValidationMeta{FEMQuality: femQualityDoubt}
		}
	}
	return ValidationMeta{}
}

// SimulatePreset runs a complete simulation for one of the embedded motions.
func SimulatePreset(opts Options, motion MotionPreset) (*Trace, error) {
	m, err := NewSwayModel(opts)
	if err != nil {
		return nil, err
	}
	motion, err = ValidateMotionPreset(string(motion))
	if err != nil {
		return nil, err
	}
	ev := EvidenceModel
	var meta ValidationMeta
	if m.Interpolated {
		ev = EvidenceInterpolated
		if m.Side != "R" {
			meta = interpolatedValidationMeta(m.VolumeML, m.Condition, motion)
		}
	} else if m.Side != "R" {
		meta, _ = LookupValidationMeta(m.VolumeML, m.Condition, motion)
		ev = ClassifyEvidence(m.VolumeML, m.Condition, motion, m.Softness, m.Damping, m.Parts)
	}

	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		return simulateRun(m, motion, ev, meta)
	case MotionDance:
		return simulateDance(m, ev, meta)
	case MotionSineY:
		return SimulateSine(opts, "y", 20.0, 2.7, 120.0, 4, 2)
	default:
		return nil, fmt.Errorf("unknown motion preset: %q", motion)
	}
}

func simulateRun(m *SwayModel, motion MotionPreset, ev EvidenceLevel, meta ValidationMeta) (*Trace, error) {
	rows, err := readCSVFloats("assets/validation/" + string(motion) + ".csv.gz")
	if err != nil {
		return nil, err
	}
	n := len(rows)
	dt := RunPeriods[motion] / float64(n)
	all := make([]FrameData, 0, runLaps*n)
	for i := range runLaps * n {
		u := min(1.0, 2.0*float64(i)/float64(n))
		u = u * u * (3.0 - 2.0*u)
		row := rows[i%n]
		var dr [9]float64
		for k := range 9 {
			dr[k] = AtRest[k] + (row[1+k]-AtRest[k])*u
		}
		arm := row[10] * u
		disp, err := m.Step(dt, dr, arm)
		if err != nil {
			return nil, err
		}
		all = append(all, FrameData{
			TimeSec: float64(i%n) * dt,
			Drive:   dr,
			Arm:     arm,
			DispMM:  dispToMM(disp),
			StateZ:  m.StateZ(),
			StateV:  m.StateV(),
			Straps:  m.StrapTensions(),
		})
	}
	last := all[len(all)-n:]
	fillTipVelocity(last, dt)
	var fem [][NumPoints]Vec3
	if m.Side != "R" && !m.Interpolated {
		fem, _ = LoadFEMRun(m.VolumeML, m.Condition, motion)
	}
	return &Trace{
		VolumeML:       m.VolumeML,
		Condition:      m.Condition,
		Motion:         motion,
		Side:           m.Side,
		Parts:          m.Parts,
		Evidence:       ev,
		Interpolated:   m.Interpolated,
		InterpLoML:     m.InterpLoML,
		InterpHiML:     m.InterpHiML,
		FEMQuality:     meta.FEMQuality,
		ValidationRole: meta.Role,
		DT:             dt,
		RestMM:         restMillimeters(m),
		Frames:         last,
		FEMMM:          fem,
	}, nil
}

func simulateDance(m *SwayModel, ev EvidenceLevel, meta ValidationMeta) (*Trace, error) {
	rows, err := readCSVFloats("assets/validation/dance.csv.gz")
	if err != nil {
		return nil, err
	}
	dt := 0.74 / 123.0
	var scored []FrameData
	for _, row := range rows {
		t := row[0]
		var dr [9]float64
		copy(dr[:], row[1:10])
		arm := row[10]
		disp, err := m.Step(dt, dr, arm)
		if err != nil {
			return nil, err
		}
		if t >= 0.12 {
			scored = append(scored, FrameData{
				TimeSec: t,
				Drive:   dr,
				Arm:     arm,
				DispMM:  dispToMM(disp),
				StateZ:  m.StateZ(),
				StateV:  m.StateV(),
				Straps:  m.StrapTensions(),
			})
		}
	}
	fillTipVelocity(scored, dt)
	var fem [][NumPoints]Vec3
	if m.Side != "R" && !m.Interpolated {
		fem, _ = LoadFEMDance(m.VolumeML, m.Condition)
	}
	return &Trace{
		VolumeML:       m.VolumeML,
		Condition:      m.Condition,
		Motion:         MotionDance,
		Side:           m.Side,
		Parts:          m.Parts,
		Evidence:       ev,
		Interpolated:   m.Interpolated,
		InterpLoML:     m.InterpLoML,
		InterpHiML:     m.InterpHiML,
		FEMQuality:     meta.FEMQuality,
		ValidationRole: meta.Role,
		DT:             dt,
		RestMM:         restMillimeters(m),
		Frames:         scored,
		FEMMM:          fem,
	}, nil
}

func computeStepsPerCycle(sampleHz, freqHz float64) (int, error) {
	if !isFinite(sampleHz) {
		return 0, fmt.Errorf("sampleHz must be finite: %g", sampleHz)
	}
	rate := sampleHz
	if rate <= 0 {
		rate = 120.0
	}
	rawSteps := rate / freqHz
	switch {
	case rawSteps >= maxStepsPerCycle:
		return maxStepsPerCycle, nil
	case rawSteps <= minStepsPerCycle:
		return minStepsPerCycle, nil
	default:
		steps := 2 * int(math.Round(rawSteps/2.0))
		return min(maxStepsPerCycle, max(minStepsPerCycle, steps)), nil
	}
}

func validateSineParams(axis string, ampMS2, freqHz, sampleHz float64, warmupCycles, recordCycles int) (ax string, stepsPerCycle int, err error) {
	ax, err = ValidateAxis(axis)
	if err != nil {
		return "", 0, err
	}
	if !isFinite(freqHz) || freqHz < minSineFreqHz || freqHz > maxSineFreqHz {
		return "", 0, fmt.Errorf("freqHz must be finite and in [%.1f, %.1f]: %g", minSineFreqHz, maxSineFreqHz, freqHz)
	}
	if !isFinite(ampMS2) || ampMS2 <= 0 || ampMS2 > maxSineAmpMS2 {
		return "", 0, fmt.Errorf("ampMS2 must be finite and in (0, %.1f]: %g", maxSineAmpMS2, ampMS2)
	}
	if warmupCycles < 0 || recordCycles < 1 {
		return "", 0, fmt.Errorf("invalid cycle counts: warmup=%d record=%d", warmupCycles, recordCycles)
	}
	stepsPerCycle, err = computeStepsPerCycle(sampleHz, freqHz)
	if err != nil {
		return "", 0, err
	}
	if warmupCycles > maxSineSteps || recordCycles > maxSineSteps || warmupCycles+recordCycles > maxSineSteps/stepsPerCycle {
		return "", 0, fmt.Errorf("simulation exceeds maximum %d steps", maxSineSteps)
	}
	return ax, stepsPerCycle, nil
}

// SimulateSine runs a steady-state sinusoidal excitation experiment with cycle-synchronized even sampling.
func SimulateSine(opts Options, axis string, ampMS2, freqHz, sampleHz float64, warmupCycles, recordCycles int) (*Trace, error) {
	m, err := NewSwayModel(opts)
	if err != nil {
		return nil, err
	}
	return simulateSineWithModel(m, axis, ampMS2, freqHz, sampleHz, warmupCycles, recordCycles)
}

func fillTipVelocity(frames []FrameData, dt float64) {
	n := len(frames)
	if n < 2 || dt <= 0 {
		return
	}
	for i := range n {
		prev := max(0, i-1)
		next := min(n-1, i+1)
		denom := float64(next-prev) * dt
		frames[i].VelYMM = (frames[next].DispMM[TipIndex][1] - frames[prev].DispMM[TipIndex][1]) / denom
	}
}
