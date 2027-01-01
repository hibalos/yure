package physics

import (
	"math"
)

// AsymmetryIndex computes AI = (U - D) / (U + D), where U = max(0, maxY), D = max(0, -minY).
func AsymmetryIndex(maxY, minY float64) float64 {
	u := math.Max(0.0, maxY)
	d := math.Max(0.0, -minY)
	if u+d < 1e-9 {
		return 0.0
	}
	return (u - d) / (u + d)
}

// FoldResult holds the half-cycle overlay (upward response vs mirrored downward response).
type FoldResult struct {
	VolumeML    float64
	Condition   string
	Axis        string
	FreqHz      float64
	AmpMS2      float64
	PhaseDeg    []float64 // 0..180
	UpMM        []float64 // upward half-cycle response
	DownMirror  []float64 // -1 * downward half-cycle response shifted by 180 deg
	MaxUpMM     float64
	MaxDownMM   float64
	AI          float64
	LinearAI    float64
	LinearUpMM  float64
	LinearDown  float64
	MeanGapMM   float64
}

// RunFoldExperiment runs a sinusoidal steady-state experiment and folds the positive & negative half-cycles.
func RunFoldExperiment(vol float64, cond string, adult bool, axis string, ampMS2, freqHz float64) (*FoldResult, error) {
	baseOpts := Options{VolumeML: vol, Condition: cond, Adult: adult}
	tr, err := SimulateSine(baseOpts, axis, ampMS2, freqHz, 180.0, 6, 2)
	if err != nil {
		return nil, err
	}
	linParts := LinearTwinParts()
	linOpts := baseOpts
	linOpts.Parts = &linParts
	linTr, err := SimulateSine(linOpts, axis, ampMS2, freqHz, 180.0, 6, 2)
	if err != nil {
		return nil, err
	}

	axisIdx := 1
	if axis == "x" {
		axisIdx = 0
	} else if axis == "z" {
		axisIdx = 2
	}

	// Extract one full cycle starting at the upward zero-crossing of N3.
	nCycle := len(tr.Frames) / 2
	start := 0
	for i := 0; i < nCycle; i++ {
		if tr.Frames[i].DispMM[TipIndex][axisIdx] <= 0 && tr.Frames[i+1].DispMM[TipIndex][axisIdx] > 0 {
			start = i
			break
		}
	}
	half := nCycle / 2
	phase := make([]float64, half)
	up := make([]float64, half)
	downM := make([]float64, half)
	var gapSum float64
	for i := 0; i < half; i++ {
		phase[i] = 180.0 * float64(i) / float64(half-1)
		u := tr.Frames[start+i].DispMM[TipIndex][axisIdx]
		d := -tr.Frames[start+half+i].DispMM[TipIndex][axisIdx]
		up[i] = u
		downM[i] = d
		gapSum += math.Abs(u - d)
	}

	maxY, minY, _ := tr.TipRangeMM()
	lMaxY, lMinY, _ := linTr.TipRangeMM()
	if axisIdx != 1 {
		maxY, minY = axisRange(tr, axisIdx)
		lMaxY, lMinY = axisRange(linTr, axisIdx)
	}

	return &FoldResult{
		VolumeML:   tr.VolumeML,
		Condition:  tr.Condition,
		Axis:       axis,
		FreqHz:     freqHz,
		AmpMS2:     ampMS2,
		PhaseDeg:   phase,
		UpMM:       up,
		DownMirror: downM,
		MaxUpMM:    math.Max(0, maxY),
		MaxDownMM:  math.Max(0, -minY),
		AI:         AsymmetryIndex(maxY, minY),
		LinearAI:   AsymmetryIndex(lMaxY, lMinY),
		LinearUpMM: math.Max(0, lMaxY),
		LinearDown: math.Max(0, -lMinY),
		MeanGapMM:  gapSum / float64(half),
	}, nil
}

func axisRange(tr *Trace, axisIdx int) (maxV, minV float64) {
	maxV = tr.Frames[0].DispMM[TipIndex][axisIdx]
	minV = maxV
	for _, fr := range tr.Frames[1:] {
		v := fr.DispMM[TipIndex][axisIdx]
		if v > maxV {
			maxV = v
		}
		if v < minV {
			minV = v
		}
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
	Grid      [][]SweepCell `json:"grid"` // [ampIdx][freqIdx]
	RidgeIdx  []int         `json:"ridge_freq_idx"` // peak gain frequency index per amp
}

// RunSweepMap computes a 2D (amplitude x frequency) nonlinear resonance map.
func RunSweepMap(vol float64, cond string, adult bool, axis string, freqs, amps []float64) (*SweepMap, error) {
	axisIdx := 1
	if axis == "x" {
		axisIdx = 0
	} else if axis == "z" {
		axisIdx = 2
	}

	grid := make([][]SweepCell, len(amps))
	ridge := make([]int, len(amps))
	for ai, amp := range amps {
		row := make([]SweepCell, len(freqs))
		bestIdx := 0
		bestGain := -1.0
		for fi, freq := range freqs {
			tr, err := SimulateSine(Options{
				VolumeML:  vol,
				Condition: cond,
				Adult:     adult,
			}, axis, amp, freq, 120.0, 5, 2)
			if err != nil {
				return nil, err
			}
			maxV, minV := axisRange(tr, axisIdx)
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
		VolumeML:  vol,
		Condition: cond,
		Axis:      axis,
		Freqs:     freqs,
		Amps:      amps,
		Grid:      grid,
		RidgeIdx:  ridge,
	}, nil
}
