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
	VolumeML  float64
	Condition string
	Motion    MotionPreset
	Parts     PartsConfig
	Evidence  EvidenceLevel
	DT        float64
	RestMM    [NumPoints]Vec3
	Frames    []FrameData
	FEMMM     [][NumPoints]Vec3 // nil if no FEM reference is available for this combo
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

// ClassifyEvidence determines whether the combo has verified FEM data, doubtful FEM, or model-only prediction.
func ClassifyEvidence(vol float64, cond string, motion MotionPreset, softness, damping float64, parts PartsConfig) EvidenceLevel {
	if softness != 1.0 || damping != 1.0 || parts != DefaultParts() {
		return EvidenceModel
	}
	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		if cond == CondSports {
			return EvidenceDoubtful
		}
		if vol == 743.54 && motion == MotionRunUnseen && (cond == CondNone || cond == CondBikini) {
			return EvidenceDoubtful
		}
		if vol == 400.0 || vol == 743.54 {
			return EvidenceFEM
		}
		return EvidenceModel
	case MotionDance:
		if _, err := LoadFEMDance(vol, cond); err == nil {
			return EvidenceFEM
		}
		return EvidenceModel
	case MotionSineY:
		return EvidenceModel
	default:
		return EvidenceModel
	}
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

// SimulatePreset runs a complete simulation for one of the embedded motions.
func SimulatePreset(opts Options, motion MotionPreset) (*Trace, error) {
	m, err := NewSwayModel(opts)
	if err != nil {
		return nil, err
	}
	ev := ClassifyEvidence(m.VolumeML, m.Condition, motion, m.Softness, m.Damping, m.Parts)

	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		return simulateRun(m, motion, ev)
	case MotionDance:
		return simulateDance(m, ev)
	case MotionSineY:
		return SimulateSine(opts, "y", 20.0, 2.7, 120.0, 4, 2)
	default:
		return nil, fmt.Errorf("unknown motion preset: %q", motion)
	}
}

func simulateRun(m *SwayModel, motion MotionPreset, ev EvidenceLevel) (*Trace, error) {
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
	fem, _ := LoadFEMRun(m.VolumeML, m.Condition, motion)
	return &Trace{
		VolumeML:  m.VolumeML,
		Condition: m.Condition,
		Motion:    motion,
		Parts:     m.Parts,
		Evidence:  ev,
		DT:        dt,
		RestMM:    restMillimeters(m),
		Frames:    last,
		FEMMM:     fem,
	}, nil
}

func simulateDance(m *SwayModel, ev EvidenceLevel) (*Trace, error) {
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
	fem, _ := LoadFEMDance(m.VolumeML, m.Condition)
	return &Trace{
		VolumeML:  m.VolumeML,
		Condition: m.Condition,
		Motion:    MotionDance,
		Parts:     m.Parts,
		Evidence:  ev,
		DT:        dt,
		RestMM:    restMillimeters(m),
		Frames:    scored,
		FEMMM:     fem,
	}, nil
}

// SimulateSine runs a steady-state sinusoidal excitation experiment at high internal physics rate (e.g. 120Hz).
func SimulateSine(opts Options, axis string, ampMS2, freqHz, sampleHz float64, warmupCycles, recordCycles int) (*Trace, error) {
	m, err := NewSwayModel(opts)
	if err != nil {
		return nil, err
	}
	if sampleHz <= 0 {
		sampleHz = 120.0
	}
	dt := 1.0 / sampleHz
	period := 1.0 / freqHz
	stepsPerCycle := max(8, int(math.Round(period*sampleHz)))
	totalSteps := (warmupCycles + recordCycles) * stepsPerCycle
	recordStart := warmupCycles * stepsPerCycle

	frames := make([]FrameData, 0, recordCycles*stepsPerCycle)
	for i := range totalSteps {
		t := float64(i) * dt
		ramp := min(1.0, float64(i)/float64(stepsPerCycle))
		ramp = ramp * ramp * (3.0 - 2.0*ramp)
		dr := SineDrive(axis, ampMS2*ramp, freqHz, t)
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
		VolumeML:  m.VolumeML,
		Condition: m.Condition,
		Motion:    MotionSineY,
		Parts:     m.Parts,
		Evidence:  EvidenceModel,
		DT:        dt,
		RestMM:    restMillimeters(m),
		Frames:    frames,
	}, nil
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
