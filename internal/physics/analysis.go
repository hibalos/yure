package physics

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
)

const maxSweepCells = 2000

// AsymmetryIndex computes AI = (U - D) / (U + D), where U = max(0, maxY), D = max(0, -minY).
func AsymmetryIndex(maxY, minY float64) float64 {
	u := max(0.0, maxY)
	d := max(0.0, -minY)
	if u+d < 1e-9 {
		return 0.0
	}
	return (u - d) / (u + d)
}

func axisIndex(axis string) int {
	switch axis {
	case "x":
		return 0
	case "z":
		return 2
	default:
		return 1
	}
}

// FoldResult holds the half-cycle overlay (upward response vs mirrored downward response).
type FoldResult struct {
	VolumeML     float64
	Condition    string
	Axis         string
	FreqHz       float64
	AmpMS2       float64
	Evidence     EvidenceLevel
	Interpolated bool
	InterpLoML   float64
	InterpHiML   float64
	PhaseDeg     []float64 // 0..180
	UpMM         []float64 // upward half-cycle response
	DownMirror   []float64 // -1 * downward half-cycle response shifted by 180 deg
	MaxUpMM      float64
	MaxDownMM    float64
	AI           float64
	LinearAI     float64
	LinearUpMM   float64
	LinearDown   float64
	MeanGapMM    float64
}

func fundamentalUpwardStart(vals []float64, nCycle int) int {
	var a1, b1 float64
	for k := range nCycle {
		theta := 2.0 * math.Pi * float64(k) / float64(nCycle)
		a1 += vals[k] * math.Cos(theta)
		b1 += vals[k] * math.Sin(theta)
	}
	if math.Hypot(a1, b1) < 1e-12 {
		return 0
	}
	// Fundamental component is a1*cos(theta) + b1*sin(theta) = R*sin(theta - theta0).
	// Upward zero-crossing of the fundamental occurs at theta = theta0 = atan2(-a1, b1).
	theta0 := math.Atan2(-a1, b1)
	if theta0 < 0 {
		theta0 += 2.0 * math.Pi
	}
	start := int(math.Round(theta0 / (2.0 * math.Pi) * float64(nCycle)))
	return ((start % nCycle) + nCycle) % nCycle
}

type cycleFoldStats struct {
	phase   []float64
	up      []float64
	downM   []float64
	maxUp   float64
	maxDown float64
	ai      float64
	meanGap float64
}

func foldSingleCycle(vals []float64, nCycle int) cycleFoldStats {
	start := fundamentalUpwardStart(vals, nCycle)
	cycle := vals[start : start+nCycle]
	half := nCycle / 2
	phase := make([]float64, half)
	up := make([]float64, half)
	downM := make([]float64, half)
	var gapSum float64
	for i := range half {
		phase[i] = 180.0 * float64(i) / float64(half-1)
		u := cycle[i]
		d := -cycle[half+i]
		up[i] = u
		downM[i] = d
		gapSum += math.Abs(u - d)
	}
	maxV := slices.Max(cycle)
	minV := slices.Min(cycle)
	return cycleFoldStats{
		phase:   phase,
		up:      up,
		downM:   downM,
		maxUp:   max(0.0, maxV),
		maxDown: max(0.0, -minV),
		ai:      AsymmetryIndex(maxV, minV),
		meanGap: gapSum / float64(half),
	}
}

func tipAxisSeries(tr *Trace, idx int) []float64 {
	out := make([]float64, len(tr.Frames))
	for i, fr := range tr.Frames {
		out[i] = fr.DispMM[TipIndex][idx]
	}
	return out
}

func interpMeta(vol float64) (ev EvidenceLevel, interpolated bool, lo, hi float64) {
	lo, hi, interpolated = InterpolationBounds(vol)
	if interpolated {
		return EvidenceInterpolated, true, lo, hi
	}
	return EvidenceModel, false, 0, 0
}

// RunFoldExperiment runs a sinusoidal steady-state experiment and folds the positive & negative half-cycles.
func RunFoldExperiment(vol float64, cond string, adult bool, axis string, ampMS2, freqHz float64) (*FoldResult, error) {
	ax, err := ValidateAxis(axis)
	if err != nil {
		return nil, err
	}
	baseOpts := Options{VolumeML: vol, Condition: cond, Adult: adult}
	tr, err := SimulateSine(baseOpts, ax, ampMS2, freqHz, 180.0, 6, 2)
	if err != nil {
		return nil, err
	}
	linOpts := baseOpts
	linOpts.Parts = new(LinearTwinParts())
	linTr, err := SimulateSine(linOpts, ax, ampMS2, freqHz, 180.0, 6, 2)
	if err != nil {
		return nil, err
	}

	idx := axisIndex(ax)
	nCycle := len(tr.Frames) / 2
	actFold := foldSingleCycle(tipAxisSeries(tr, idx), nCycle)
	linFold := foldSingleCycle(tipAxisSeries(linTr, idx), nCycle)

	ev, interpolated, lo, hi := interpMeta(tr.VolumeML)
	return &FoldResult{
		VolumeML:     tr.VolumeML,
		Condition:    tr.Condition,
		Axis:         ax,
		FreqHz:       freqHz,
		AmpMS2:       ampMS2,
		Evidence:     ev,
		Interpolated: interpolated,
		InterpLoML:   lo,
		InterpHiML:   hi,
		PhaseDeg:     actFold.phase,
		UpMM:         actFold.up,
		DownMirror:   actFold.downM,
		MaxUpMM:      actFold.maxUp,
		MaxDownMM:    actFold.maxDown,
		AI:           actFold.ai,
		LinearAI:     linFold.ai,
		LinearUpMM:   linFold.maxUp,
		LinearDown:   linFold.maxDown,
		MeanGapMM:    actFold.meanGap,
	}, nil
}

func axisRange(tr *Trace, idx int) (maxV, minV float64) {
	maxV = tr.Frames[0].DispMM[TipIndex][idx]
	minV = maxV
	for _, fr := range tr.Frames[1:] {
		v := fr.DispMM[TipIndex][idx]
		maxV = max(maxV, v)
		minV = min(minV, v)
	}
	return maxV, minV
}

// SweepCell holds one (frequency, amplitude) measurement point in a 2D nonlinear response map.
type SweepCell struct {
	FreqHz   float64 `json:"freq_hz"`
	AmpMS2   float64 `json:"amp_ms2"`
	PeakToPt float64 `json:"ptp_mm"`
	Gain     float64 `json:"gain_mm_per_ms2"`
	AI       float64 `json:"asymmetry_index"`
}

// SweepMap holds a 2D grid of frequency x excitation amplitude response.
type SweepMap struct {
	VolumeML     float64       `json:"volume_ml"`
	Condition    string        `json:"condition"`
	Axis         string        `json:"axis"`
	Evidence     EvidenceLevel `json:"evidence"`
	Interpolated bool          `json:"interpolated,omitempty"`
	InterpLoML   float64       `json:"interp_lo_ml,omitempty"`
	InterpHiML   float64       `json:"interp_hi_ml,omitempty"`
	Freqs        []float64     `json:"freqs_hz"`
	Amps         []float64     `json:"amps_ms2"`
	Grid         [][]SweepCell `json:"grid"`           // [ampIdx][freqIdx]
	RidgeIdx     []int         `json:"ridge_freq_idx"` // peak gain frequency index per amp
}

func validateSweepInputs(freqs, amps []float64) error {
	if len(freqs) == 0 || len(amps) == 0 {
		return errors.New("sweep requires non-empty freqs and amps")
	}
	if len(freqs) > maxSweepCells || len(amps) > maxSweepCells || len(freqs) > maxSweepCells/len(amps) {
		return fmt.Errorf("sweep grid exceeds maximum %d cells", maxSweepCells)
	}
	for _, f := range freqs {
		if !isFinite(f) || f < minSineFreqHz || f > maxSineFreqHz {
			return fmt.Errorf("sweep frequency must be finite and in [%.1f, %.1f]: %g", minSineFreqHz, maxSineFreqHz, f)
		}
	}
	for _, a := range amps {
		if !isFinite(a) || a <= 0 || a > maxSineAmpMS2 {
			return fmt.Errorf("sweep amplitude must be finite and in (0, %.1f]: %g", maxSineAmpMS2, a)
		}
	}
	return nil
}

// RunSweepMap computes a 2D (amplitude x frequency) nonlinear resonance map.
func RunSweepMap(vol float64, cond string, adult bool, axis string, freqs, amps []float64) (*SweepMap, error) {
	if !adult {
		return nil, ErrNotAdult
	}
	ax, err := ValidateAxis(axis)
	if err != nil {
		return nil, err
	}
	normCond, err := NormalizeCondition(cond)
	if err != nil {
		return nil, err
	}
	normVol, err := ValidateVolume(vol)
	if err != nil {
		return nil, err
	}
	if err := validateSweepInputs(freqs, amps); err != nil {
		return nil, err
	}

	idx := axisIndex(ax)
	grid := make([][]SweepCell, len(amps))
	ridge := make([]int, len(amps))
	for ai, amp := range amps {
		row := make([]SweepCell, len(freqs))
		bestIdx := 0
		bestGain := -1.0
		for fi, freq := range freqs {
			warmup := max(5, int(math.Ceil(1.5*freq)))
			tr, err := SimulateSine(Options{
				VolumeML:  normVol,
				Condition: normCond,
				Adult:     adult,
			}, ax, amp, freq, 120.0, warmup, 2)
			if err != nil {
				return nil, err
			}
			maxV, minV := axisRange(tr, idx)
			ptp := maxV - minV
			gain := ptp / (2.0 * amp)
			if gain > bestGain {
				bestGain = gain
				bestIdx = fi
			}
			row[fi] = SweepCell{
				FreqHz:   freq,
				AmpMS2:   amp,
				PeakToPt: ptp,
				Gain:     gain,
				AI:       AsymmetryIndex(maxV, minV),
			}
		}
		grid[ai] = row
		ridge[ai] = bestIdx
	}

	ev, interpolated, lo, hi := interpMeta(normVol)
	return &SweepMap{
		VolumeML:     normVol,
		Condition:    normCond,
		Axis:         ax,
		Evidence:     ev,
		Interpolated: interpolated,
		InterpLoML:   lo,
		InterpHiML:   hi,
		Freqs:        slices.Clone(freqs),
		Amps:         slices.Clone(amps),
		Grid:         grid,
		RidgeIdx:     ridge,
	}, nil
}

// HzToBPM converts frequency in Hz to beats/steps per minute.
func HzToBPM(hz float64) float64 {
	return hz * 60.0
}

func maxOffDiag5(a [5][5]float64) (p, q int, maxVal float64) {
	for i := range dof {
		for j := i + 1; j < dof; j++ {
			if av := math.Abs(a[i][j]); av > maxVal {
				maxVal = av
				p, q = i, j
			}
		}
	}
	return p, q, maxVal
}

func jacobiEigenvalues5(a [5][5]float64) [5]float64 {
	for range 100 {
		p, q, maxVal := maxOffDiag5(a)
		if maxVal < 1e-12 {
			break
		}
		tau := (a[q][q] - a[p][p]) / (2.0 * a[p][q])
		t := 1.0 / (math.Abs(tau) + math.Sqrt(1.0+tau*tau))
		if tau < 0 {
			t = -t
		}
		co := 1.0 / math.Sqrt(1.0+t*t)
		si := t * co
		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		a[p][p] = app - t*apq
		a[q][q] = aqq + t*apq
		a[p][q] = 0.0
		a[q][p] = 0.0
		for k := range dof {
			if k == p || k == q {
				continue
			}
			akp, akq := a[k][p], a[k][q]
			a[k][p] = co*akp - si*akq
			a[p][k] = a[k][p]
			a[k][q] = si*akp + co*akq
			a[q][k] = a[k][q]
		}
	}
	var eigs [5]float64
	for i := range dof {
		eigs[i] = a[i][i]
	}
	sort.Float64s(eigs[:])
	return eigs
}

func naturalFrequenciesFromCoeff(c *modelCoeff) []float64 {
	return naturalFrequenciesFromCoeffWithParts(c, DefaultParts(), 1.0)
}

func naturalFrequenciesFromCoeffWithParts(c *modelCoeff, parts PartsConfig, softness float64) []float64 {
	scale := 1.0
	if softness > 0 && softness != 1.0 {
		scale = 1.0 / softness
	}
	var kMat [5][5]float64
	for i := range dof {
		for j := range dof {
			kMat[i][j] = c.Dynamics.Stiffness[i][j] * scale
		}
	}
	if parts.Strap != StrapOff {
		for _, s := range c.Dynamics.Straps {
			h := hingeSlope(-s.Slack, c.Dynamics.Corner) * scale
			for i := range dof {
				for j := range dof {
					kMat[i][j] += h * s.Direction[i] * s.Direction[j]
				}
			}
		}
	}
	for i := range dof {
		for j := i + 1; j < dof; j++ {
			avg := 0.5 * (kMat[i][j] + kMat[j][i])
			kMat[i][j] = avg
			kMat[j][i] = avg
		}
	}
	eigs := jacobiEigenvalues5(kMat)
	freqs := make([]float64, dof)
	for i, eig := range eigs {
		freqs[i] = math.Sqrt(max(0.0, eig)) / (2.0 * math.Pi)
	}
	return freqs
}

// NaturalFrequenciesWithParts returns the 5 ascending rest eigenfrequencies (Hz) derived from
// the symmetric 5x5 rest tangent stiffness matrix adjusted for parts.Strap and softness scaling.
func NaturalFrequenciesWithParts(volumeML float64, cond string, parts PartsConfig, softness float64) ([]float64, error) {
	if !isFinite(softness) || softness < 0 {
		return nil, fmt.Errorf("softness must be finite and >= 0: %g", softness)
	}
	normCond, err := NormalizeCondition(cond)
	if err != nil {
		return nil, err
	}
	normVol, err := ValidateVolume(volumeML)
	if err != nil {
		return nil, err
	}
	c, err := loadCoeff(normVol, normCond)
	if err != nil {
		return nil, err
	}
	return naturalFrequenciesFromCoeffWithParts(c, parts, softness), nil
}

// NaturalFrequencies returns the 5 ascending rest eigenfrequencies (Hz) derived from the
// symmetric 5x5 rest tangent stiffness matrix K_rest = K_0 + sum(h_s * d_s * d_s^T).
func NaturalFrequencies(volumeML float64, cond string) ([]float64, error) {
	return NaturalFrequenciesWithParts(volumeML, cond, DefaultParts(), 1.0)
}

// SweepDiffAxis holds signed Gain delta percentages ((compare - base) / base * 100) for one axis.
type SweepDiffAxis struct {
	Axis         string      `json:"axis"`
	DeltaGainPct [][]float64 `json:"delta_gain_pct"` // [ampIdx][freqIdx]
	MinDeltaPct  float64     `json:"min_delta_pct"`
	MaxDeltaPct  float64     `json:"max_delta_pct"`
	MeanDeltaPct float64     `json:"mean_delta_pct"`
}

// SweepDiffMap holds multi-axis garment suppression sweep differences.
type SweepDiffMap struct {
	VolumeML     float64         `json:"volume_ml"`
	BaseCond     string          `json:"base_condition"`
	CompareCond  string          `json:"compare_condition"`
	Evidence     EvidenceLevel   `json:"evidence"`
	Interpolated bool            `json:"interpolated,omitempty"`
	InterpLoML   float64         `json:"interp_lo_ml,omitempty"`
	InterpHiML   float64         `json:"interp_hi_ml,omitempty"`
	Freqs        []float64       `json:"freqs_hz"`
	Amps         []float64       `json:"amps_ms2"`
	Axes         []SweepDiffAxis `json:"axes"`
}

func validateSweepAxes(axes []string) ([]string, error) {
	if len(axes) == 0 {
		return []string{"x", "y", "z"}, nil
	}
	out := make([]string, 0, len(axes))
	for _, raw := range axes {
		ax, err := ValidateAxis(raw)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, ax) {
			out = append(out, ax)
		}
	}
	return out, nil
}

func diffSweepMaps(axis string, baseMap, cmpMap *SweepMap) SweepDiffAxis {
	rows := make([][]float64, len(baseMap.Amps))
	minVal := math.Inf(1)
	maxVal := math.Inf(-1)
	sum := 0.0
	count := 0
	for ai := range baseMap.Amps {
		row := make([]float64, len(baseMap.Freqs))
		for fi := range baseMap.Freqs {
			b := baseMap.Grid[ai][fi].Gain
			c := cmpMap.Grid[ai][fi].Gain
			delta := 0.0
			if b > 1e-9 {
				delta = (c - b) / b * 100.0
			}
			row[fi] = delta
			minVal = min(minVal, delta)
			maxVal = max(maxVal, delta)
			sum += delta
			count++
		}
		rows[ai] = row
	}
	meanVal := 0.0
	if count > 0 {
		meanVal = sum / float64(count)
	}
	if math.IsInf(minVal, 1) {
		minVal, maxVal = 0, 0
	}
	return SweepDiffAxis{
		Axis:         axis,
		DeltaGainPct: rows,
		MinDeltaPct:  minVal,
		MaxDeltaPct:  maxVal,
		MeanDeltaPct: meanVal,
	}
}

// RunSweepDiff computes per-axis Gain suppression percentage maps comparing compareCond against baseCond.
func RunSweepDiff(volumeML float64, baseCond, compareCond string, adult bool, axes []string, freqs, amps []float64) (*SweepDiffMap, error) {
	if !adult {
		return nil, ErrNotAdult
	}
	normBase, err := NormalizeCondition(baseCond)
	if err != nil {
		return nil, err
	}
	normCmp, err := NormalizeCondition(compareCond)
	if err != nil {
		return nil, err
	}
	normVol, err := ValidateVolume(volumeML)
	if err != nil {
		return nil, err
	}
	normAxes, err := validateSweepAxes(axes)
	if err != nil {
		return nil, err
	}
	if err := validateSweepInputs(freqs, amps); err != nil {
		return nil, err
	}

	diffAxes := make([]SweepDiffAxis, len(normAxes))
	for i, ax := range normAxes {
		baseMap, err := RunSweepMap(normVol, normBase, adult, ax, freqs, amps)
		if err != nil {
			return nil, err
		}
		cmpMap, err := RunSweepMap(normVol, normCmp, adult, ax, freqs, amps)
		if err != nil {
			return nil, err
		}
		diffAxes[i] = diffSweepMaps(ax, baseMap, cmpMap)
	}

	ev, interpolated, lo, hi := interpMeta(normVol)
	return &SweepDiffMap{
		VolumeML:     normVol,
		BaseCond:     normBase,
		CompareCond:  normCmp,
		Evidence:     ev,
		Interpolated: interpolated,
		InterpLoML:   lo,
		InterpHiML:   hi,
		Freqs:        slices.Clone(freqs),
		Amps:         slices.Clone(amps),
		Axes:         diffAxes,
	}, nil
}
