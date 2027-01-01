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
	VolumeML   float64          `json:"volume_ml"`
	Condition  string           `json:"condition"`
	Dynamics   dynamicsCoeff    `json:"dynamics"`
	Readout    readoutCoeff     `json:"readout"`
	Readout400 *readout400Coeff `json:"readout400,omitempty"`
	History    historyCoeff     `json:"history"`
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

func loadCoeff(volumeML float64, condition string) (*modelCoeff, error) {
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

	coeffCacheMu.Lock()
	coeffCache[key] = &c
	coeffCacheMu.Unlock()
	return &c, nil
}
