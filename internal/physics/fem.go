package physics

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
)

// MotionPreset identifies one of the embedded validation / experiment motions.
type MotionPreset string

const (
	MotionRunFitted MotionPreset = "run_fitted"
	MotionRunUnseen MotionPreset = "run_unseen"
	MotionDance     MotionPreset = "dance"
	MotionSineY     MotionPreset = "sine_y"
)

var RunPeriods = map[MotionPreset]float64{
	MotionRunFitted: 0.74,
	MotionRunUnseen: 2.0 / 3.0,
}

const runLaps = 4

// FrameData stores one frame of simulation results along with internal strap tensions.
type FrameData struct {
	TimeSec  float64
	Drive    [9]float64
	Arm      float64
	DispMM   [NumPoints]Vec3
	VelYMM   float64
	StateZ   [5]float64
	StateV   [5]float64
	Straps   [NumStraps]float64
}

// Trace holds a complete simulated trajectory plus optional FEM reference.
type Trace struct {
	VolumeML  float64
	Condition string
	Motion    MotionPreset
	Parts     PartsConfig
	Evidence  EvidenceLevel
	DT        float64
	Frames    []FrameData
	FEMMM     [][NumPoints]Vec3 // nil if no FEM reference is available for this combo
}

// TipRangeMM returns max(N3.y), min(N3.y), and peak-to-peak for the simulated trace.
func (tr *Trace) TipRangeMM() (maxY, minY, ptp float64) {
	if len(tr.Frames) == 0 {
		return 0, 0, 0
	}
	maxY, minY = tr.Frames[0].DispMM[TipIndex][1], tr.Frames[0].DispMM[TipIndex][1]
	for _, fr := range tr.Frames[1:] {
		y := fr.DispMM[TipIndex][1]
		if y > maxY {
			maxY = y
		}
		if y < minY {
			minY = y
		}
	}
	return maxY, minY, maxY - minY
}

// FEMTipRangeMM returns max(N3.y), min(N3.y), and peak-to-peak for the FEM reference.
func (tr *Trace) FEMTipRangeMM() (maxY, minY, ptp float64, ok bool) {
	if len(tr.FEMMM) == 0 {
		return 0, 0, 0, false
	}
	maxY, minY = tr.FEMMM[0][TipIndex][1], tr.FEMMM[0][TipIndex][1]
	for _, pt := range tr.FEMMM[1:] {
		y := pt[TipIndex][1]
		if y > maxY {
			maxY = y
		}
		if y < minY {
			minY = y
		}
	}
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
		for p := 0; p < NumPoints; p++ {
			for a := 0; a < 3; a++ {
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
		for s := 0; s < NumStraps; s++ {
			if fr.Straps[s] > peaks[s] {
				peaks[s] = fr.Straps[s]
			}
		}
	}
	type pair struct {
		idx int
		val float64
	}
	var items []pair
	for s := 0; s < NumStraps; s++ {
		if peaks[s] > 1e-6 {
			items = append(items, pair{idx: s, val: peaks[s]})
		}
	}
	// simple insertion sort (n <= 12)
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].val > items[j-1].val; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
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
	if cond == "sports" && (motion == MotionRunFitted || motion == MotionRunUnseen) {
		return EvidenceDoubtful
	}
	if vol == 743.54 && motion == MotionRunUnseen && (cond == "none" || cond == "bikini" || cond == "sports") {
		return EvidenceDoubtful
	}
	switch motion {
	case MotionRunFitted, MotionRunUnseen:
		if vol == 400.0 || vol == 743.54 {
			return EvidenceFEM
		}
		return EvidenceModel
	case MotionDance:
		if _, err := LoadFEMDance(vol, cond); err == nil {
			return EvidenceFEM
		}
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
	r := csv.NewReader(bytes.NewReader(raw))
	rows, err := r.ReadAll()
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
		for p := 0; p < NumPoints; p++ {
			out[i][p] = Vec3{row[3*p], row[3*p+1], row[3*p+2]}
		}
	}
	return out, nil
}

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
		if f.Name == target {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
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
			for i := 0; i < n; i++ {
				off := i * stride
				for p := 0; p < NumPoints; p++ {
					for a := 0; a < 3; a++ {
						bits := binary.LittleEndian.Uint32(raw[off : off+4])
						out[i][p][a] = float64(math.Float32frombits(bits))
						off += 4
					}
				}
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("no FEM dance data for %s", target)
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
		rows, err := readCSVFloats("assets/validation/" + string(motion) + ".csv.gz")
		if err != nil {
			return nil, err
		}
		n := len(rows)
		dt := RunPeriods[motion] / float64(n)
		all := make([]FrameData, 0, runLaps*n)
		for i := 0; i < runLaps*n; i++ {
			u := math.Min(1.0, 2.0*float64(i)/float64(n))
			u = u * u * (3.0 - 2.0*u)
			row := rows[i%n]
			var dr [9]float64
			for k := 0; k < 9; k++ {
				dr[k] = AtRest[k] + (row[1+k]-AtRest[k])*u
			}
			arm := row[10] * u
			disp, err := m.Step(dt, dr, arm)
			if err != nil {
				return nil, err
			}
			var mm [NumPoints]Vec3
			for p := 0; p < NumPoints; p++ {
				mm[p] = Vec3{disp[p][0] * 1000, disp[p][1] * 1000, disp[p][2] * 1000}
			}
			all = append(all, FrameData{
				TimeSec: float64(i%n) * dt,
				Drive:   dr,
				Arm:     arm,
				DispMM:  mm,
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
			Frames:    last,
			FEMMM:     fem,
		}, nil

	case MotionDance:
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
				var mm [NumPoints]Vec3
				for p := 0; p < NumPoints; p++ {
					mm[p] = Vec3{disp[p][0] * 1000, disp[p][1] * 1000, disp[p][2] * 1000}
				}
				scored = append(scored, FrameData{
					TimeSec: t,
					Drive:   dr,
					Arm:     arm,
					DispMM:  mm,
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
			Motion:    motion,
			Parts:     m.Parts,
			Evidence:  ev,
			DT:        dt,
			Frames:    scored,
			FEMMM:     fem,
		}, nil

	case MotionSineY:
		return SimulateSine(opts, "y", 20.0, 2.7, 120.0, 4, 2)

	default:
		return nil, fmt.Errorf("unknown motion preset: %q", motion)
	}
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
	stepsPerCycle := int(math.Round(period * sampleHz))
	if stepsPerCycle < 8 {
		stepsPerCycle = 8
	}
	totalSteps := (warmupCycles + recordCycles) * stepsPerCycle
	recordStart := warmupCycles * stepsPerCycle

	frames := make([]FrameData, 0, recordCycles*stepsPerCycle)
	for i := 0; i < totalSteps; i++ {
		t := float64(i) * dt
		ramp := math.Min(1.0, float64(i)/float64(stepsPerCycle))
		ramp = ramp * ramp * (3.0 - 2.0*ramp)
		dr := SineDrive(axis, ampMS2*ramp, freqHz, t)
		disp, err := m.Step(dt, dr, 0.0)
		if err != nil {
			return nil, err
		}
		if i >= recordStart {
			var mm [NumPoints]Vec3
			for p := 0; p < NumPoints; p++ {
				mm[p] = Vec3{disp[p][0] * 1000, disp[p][1] * 1000, disp[p][2] * 1000}
			}
			frames = append(frames, FrameData{
				TimeSec: float64(i-recordStart) * dt,
				Drive:   dr,
				DispMM:  mm,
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
		Frames:    frames,
	}, nil
}

func fillTipVelocity(frames []FrameData, dt float64) {
	n := len(frames)
	if n < 2 || dt <= 0 {
		return
	}
	for i := 0; i < n; i++ {
		prev := i - 1
		if prev < 0 {
			prev = 0
		}
		next := i + 1
		if next >= n {
			next = n - 1
		}
		denom := float64(next-prev) * dt
		frames[i].VelYMM = (frames[next].DispMM[TipIndex][1] - frames[prev].DispMM[TipIndex][1]) / denom
	}
}
