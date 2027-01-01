package physics

import (
	"errors"
	"fmt"
	"math"
	"slices"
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
	VolumeML   float64
	Condition  string
	Axis       string
	FreqHz     float64
	AmpMS2     float64
	PhaseDeg   []float64 // 0..180
	UpMM       []float64 // upward half-cycle response
	DownMirror []float64 // -1 * downward half-cycle response shifted by 180 deg
	MaxUpMM    float64
	MaxDownMM  float64
	AI         float64
	LinearAI   float64
	LinearUpMM float64
	LinearDown float64
	MeanGapMM  float64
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

	return &FoldResult{
		VolumeML:   tr.VolumeML,
		Condition:  tr.Condition,
		Axis:       ax,
		FreqHz:     freqHz,
		AmpMS2:     ampMS2,
		PhaseDeg:   actFold.phase,
		UpMM:       actFold.up,
		DownMirror: actFold.downM,
		MaxUpMM:    actFold.maxUp,
		MaxDownMM:  actFold.maxDown,
		AI:         actFold.ai,
		LinearAI:   linFold.ai,
		LinearUpMM: linFold.maxUp,
		LinearDown: linFold.maxDown,
		MeanGapMM:  actFold.meanGap,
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
	VolumeML  float64       `json:"volume_ml"`
	Condition string        `json:"condition"`
	Axis      string        `json:"axis"`
	Freqs     []float64     `json:"freqs_hz"`
	Amps      []float64     `json:"amps_ms2"`
	Grid      [][]SweepCell `json:"grid"`           // [ampIdx][freqIdx]
	RidgeIdx  []int         `json:"ridge_freq_idx"` // peak gain frequency index per amp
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

	return &SweepMap{
		VolumeML:  normVol,
		Condition: normCond,
		Axis:      ax,
		Freqs:     slices.Clone(freqs),
		Amps:      slices.Clone(amps),
		Grid:      grid,
		RidgeIdx:  ridge,
	}, nil
}
