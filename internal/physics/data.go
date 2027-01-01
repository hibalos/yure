package physics

import (
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"sync"
)

//go:embed assets/coeffs/*.json.gz assets/validation/*.csv.gz assets/validation/fem/*.csv.gz assets/validation/fem/dance.zip
var embeddedAssets embed.FS

type strapCoeff struct {
	Direction [5]float64 `json:"direction"`
	Slack     float64    `json:"slack"`
	Damping   float64    `json:"damping"`
}

type stopCoeff struct {
	Radius    float64 `json:"radius"`
	Stiffness float64 `json:"stiffness"`
}

type dynamicsCoeff struct {
	Center      [3]float64    `json:"center"`
	Force       [5][3]float64 `json:"force"`
	Spin        [5][3]float64 `json:"spin"`
	SpinSquared [5][6]float64 `json:"spin_squared"`
	Arm         [5]float64    `json:"arm"`
	Stiffness   [5][5]float64 `json:"stiffness"`
	Damping     [5][5]float64 `json:"damping"`
	Straps      []strapCoeff  `json:"straps"`
	Corner      float64       `json:"corner"`
	Stop        stopCoeff     `json:"stop"`
}

type pointCoeff struct {
	Rest    [3]float64  `json:"rest"`
	Weights [][]float64 `json:"weights"`
	Limit   float64     `json:"limit"`
}

type readoutCoeff struct {
	BendLimit float64               `json:"bend_limit"`
	Points    map[string]pointCoeff `json:"points"`
}

type readout400Memory struct {
	Tau       [3]float64 `json:"tau"`
	Level     float64    `json:"level"`
	ArmWeight float64    `json:"arm_weight"`
}

type readout400Coeff struct {
	Memory        readout400Memory `json:"memory"`
	Kind          int              `json:"kind"`
	MemoryWeights [][]float64      `json:"memory_weights"`
	Vertical      []float64        `json:"vertical"`
	VerticalLevel float64          `json:"vertical_level"`
	StateWeights  [][]float64      `json:"state_weights"`
	VerticalSoft  float64          `json:"vertical_soften"`
}

type historyCoeff struct {
	CapMM   float64     `json:"cap_mm"`
	Weights [][]float64 `json:"weights"`
}

type modelCoeff struct {
	VolumeML         float64          `json:"volume_ml"`
	Condition        string           `json:"condition"`
	Dynamics         dynamicsCoeff    `json:"dynamics"`
	Readout          readoutCoeff     `json:"readout"`
	Readout400       *readout400Coeff `json:"readout400,omitempty"`
	History          historyCoeff     `json:"history"`
	Readout400Weight float64          `json:"-"`
	Interpolated     bool             `json:"-"`
	InterpLoML       float64          `json:"-"`
	InterpHiML       float64          `json:"-"`
}

var (
	coeffCacheMu sync.RWMutex
	coeffCache   = map[string]*modelCoeff{}
)

// FormatVolume matches Python's "{volume_ml:g}" formatting for the 9 discrete volumes.
func FormatVolume(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func readGzipAsset(path string) ([]byte, error) {
	f, err := embeddedAssets.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer func() { _ = gz.Close() }()
	return io.ReadAll(gz)
}

const maxReadoutCols = 31

func loadDiscreteCoeff(volumeML float64, condition string) (*modelCoeff, error) {
	key := fmt.Sprintf("%s_%s", FormatVolume(volumeML), condition)
	coeffCacheMu.RLock()
	if c, ok := coeffCache[key]; ok {
		coeffCacheMu.RUnlock()
		return c, nil
	}
	coeffCacheMu.RUnlock()

	raw, err := readGzipAsset("assets/coeffs/" + key + ".json.gz")
	if err != nil {
		return nil, fmt.Errorf("load coefficients %s: %w", key, err)
	}
	var c modelCoeff
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("decode coefficients %s: %w", key, err)
	}
	if c.Readout400 != nil {
		c.Readout400Weight = 1.0
	}

	coeffCacheMu.Lock()
	coeffCache[key] = &c
	coeffCacheMu.Unlock()
	return &c, nil
}

func lerp(a, b, alpha float64) float64 {
	return (1.0-alpha)*a + alpha*b
}

func lerpSlice(a, b []float64, alpha float64) []float64 {
	n := min(len(a), len(b))
	out := make([]float64, n)
	for i := range n {
		out[i] = lerp(a[i], b[i], alpha)
	}
	return out
}

func lerpMatrix(a, b [][]float64, alpha float64) [][]float64 {
	rows := min(len(a), len(b))
	out := make([][]float64, rows)
	for r := range rows {
		out[r] = lerpSlice(a[r], b[r], alpha)
	}
	return out
}

func safeWeightRow(w [][]float64, axis int) []float64 {
	if axis < 0 || axis >= len(w) {
		return nil
	}
	return w[axis]
}

func interpolateDynamics(lo, hi dynamicsCoeff, alpha float64) dynamicsCoeff {
	numStraps := min(len(lo.Straps), len(hi.Straps))
	out := dynamicsCoeff{
		Corner: lerp(lo.Corner, hi.Corner, alpha),
		Stop: stopCoeff{
			Radius:    lerp(lo.Stop.Radius, hi.Stop.Radius, alpha),
			Stiffness: lerp(lo.Stop.Stiffness, hi.Stop.Stiffness, alpha),
		},
		Straps: make([]strapCoeff, numStraps),
	}
	for i := range 3 {
		out.Center[i] = lerp(lo.Center[i], hi.Center[i], alpha)
	}
	for k := range dof {
		out.Arm[k] = lerp(lo.Arm[k], hi.Arm[k], alpha)
		for i := range 3 {
			out.Force[k][i] = lerp(lo.Force[k][i], hi.Force[k][i], alpha)
			out.Spin[k][i] = lerp(lo.Spin[k][i], hi.Spin[k][i], alpha)
		}
		for j := range 6 {
			out.SpinSquared[k][j] = lerp(lo.SpinSquared[k][j], hi.SpinSquared[k][j], alpha)
		}
		for j := range dof {
			out.Stiffness[k][j] = lerp(lo.Stiffness[k][j], hi.Stiffness[k][j], alpha)
			out.Damping[k][j] = lerp(lo.Damping[k][j], hi.Damping[k][j], alpha)
		}
	}
	for s := range numStraps {
		var dir [5]float64
		for k := range dof {
			dir[k] = lerp(lo.Straps[s].Direction[k], hi.Straps[s].Direction[k], alpha)
		}
		out.Straps[s] = strapCoeff{
			Direction: dir,
			Slack:     lerp(lo.Straps[s].Slack, hi.Straps[s].Slack, alpha),
			Damping:   lerp(lo.Straps[s].Damping, hi.Straps[s].Damping, alpha),
		}
	}
	return out
}

func padWeightVal(row []float64, col int) float64 {
	if col < len(row) {
		return row[col]
	}
	return 0.0
}

func interpolateReadout(lo, hi readoutCoeff, alpha float64) readoutCoeff {
	out := readoutCoeff{
		BendLimit: lerp(lo.BendLimit, hi.BendLimit, alpha),
		Points:    make(map[string]pointCoeff, NumPoints),
	}
	for _, name := range PointNames {
		pLo := lo.Points[name]
		pHi := hi.Points[name]
		weights := make([][]float64, 3)
		for axis := range 3 {
			loRow := safeWeightRow(pLo.Weights, axis)
			hiRow := safeWeightRow(pHi.Weights, axis)
			row := make([]float64, maxReadoutCols)
			for col := range maxReadoutCols {
				row[col] = lerp(padWeightVal(loRow, col), padWeightVal(hiRow, col), alpha)
			}
			weights[axis] = row
		}
		out.Points[name] = pointCoeff{
			Rest: [3]float64{
				lerp(pLo.Rest[0], pHi.Rest[0], alpha),
				lerp(pLo.Rest[1], pHi.Rest[1], alpha),
				lerp(pLo.Rest[2], pHi.Rest[2], alpha),
			},
			Weights: weights,
			Limit:   lerp(pLo.Limit, pHi.Limit, alpha),
		}
	}
	return out
}

func interpolateReadout400(lo, hi *readout400Coeff, alpha float64) (*readout400Coeff, float64) {
	switch {
	case lo != nil && hi == nil:
		return lo, 1.0 - alpha
	case lo == nil && hi != nil:
		return hi, alpha
	case lo != nil && hi != nil:
		if lo.Kind != hi.Kind {
			if alpha < 0.5 {
				return lo, 1.0 - alpha
			}
			return hi, alpha
		}
		var tau [3]float64
		for i := range 3 {
			tau[i] = lerp(lo.Memory.Tau[i], hi.Memory.Tau[i], alpha)
		}
		blended := readout400Coeff{
			Memory: readout400Memory{
				Tau:       tau,
				Level:     lerp(lo.Memory.Level, hi.Memory.Level, alpha),
				ArmWeight: lerp(lo.Memory.ArmWeight, hi.Memory.ArmWeight, alpha),
			},
			Kind:          lo.Kind,
			MemoryWeights: lerpMatrix(lo.MemoryWeights, hi.MemoryWeights, alpha),
			Vertical:      lerpSlice(lo.Vertical, hi.Vertical, alpha),
			VerticalLevel: lerp(lo.VerticalLevel, hi.VerticalLevel, alpha),
			StateWeights:  lerpMatrix(lo.StateWeights, hi.StateWeights, alpha),
			VerticalSoft:  lerp(lo.VerticalSoft, hi.VerticalSoft, alpha),
		}
		return &blended, 1.0
	default:
		return nil, 0.0
	}
}

func interpolateHistory(lo, hi historyCoeff, alpha float64) historyCoeff {
	return historyCoeff{
		CapMM:   lerp(lo.CapMM, hi.CapMM, alpha),
		Weights: lerpMatrix(lo.Weights, hi.Weights, alpha),
	}
}

func interpolateCoeff(lo, hi *modelCoeff, volumeML, alpha float64) *modelCoeff {
	r400, r400Weight := interpolateReadout400(lo.Readout400, hi.Readout400, alpha)
	return &modelCoeff{
		VolumeML:         volumeML,
		Condition:        lo.Condition,
		Dynamics:         interpolateDynamics(lo.Dynamics, hi.Dynamics, alpha),
		Readout:          interpolateReadout(lo.Readout, hi.Readout, alpha),
		Readout400:       r400,
		Readout400Weight: r400Weight,
		History:          interpolateHistory(lo.History, hi.History, alpha),
		Interpolated:     true,
		InterpLoML:       lo.VolumeML,
		InterpHiML:       hi.VolumeML,
	}
}

func loadCoeff(volumeML float64, condition string) (*modelCoeff, error) {
	if canonical, ok := IsDiscreteVolume(volumeML); ok {
		return loadDiscreteCoeff(canonical, condition)
	}
	lo, hi, ok := InterpolationBounds(volumeML)
	if !ok {
		return nil, fmt.Errorf("volume_ml must be finite and within [%.1f, %g] mL: %g", MinVolumeML, MaxVolumeML, volumeML)
	}
	cLo, err := loadDiscreteCoeff(lo, condition)
	if err != nil {
		return nil, err
	}
	cHi, err := loadDiscreteCoeff(hi, condition)
	if err != nil {
		return nil, err
	}
	alpha := (volumeML - lo) / (hi - lo)
	return interpolateCoeff(cLo, cHi, volumeML, alpha), nil
}
