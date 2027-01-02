// Package doctor diagnoses common input mistakes in motion drive CSV files.
package doctor

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hibalos/yure/internal/physics"
)

const (
	// SeverityOK indicates a passed diagnostic check.
	SeverityOK = "OK"
	// SeverityWarn indicates a potential issue that degrades accuracy.
	SeverityWarn = "WARN"
	// SeverityError indicates a broken or incompatible CSV format/convention.
	SeverityError = "ERROR"

	maxIntervalWarnSec = 2.0
)

var requiredColumns = [10]string{"t", "fx", "fy", "fz", "wx", "wy", "wz", "ax", "ay", "az"}

// Finding describes one diagnostic check result on a motion CSV.
type Finding struct {
	Severity string
	Check    string
	Detail   string
}

// Report summarizes all checks performed on a motion CSV.
type Report struct {
	Path     string
	Rows     int
	Cols     int
	EstFPS   float64
	MaxDt    float64
	MeanAcc  [3]float64
	GravityG float64
	Findings []Finding
}

type columnMap struct {
	required [10]int
	arm      int // -1 when absent
}

type csvStats struct {
	times           []float64
	sumF            [3]float64
	validForceRows  int
	maxW            float64
	validArmRows    int
	armOutOfRange   int
	maxAbsArm       float64
	prevTime        float64
	hasPrevTime     bool
	prevRowValid    bool
	maxDt           float64
	firstLargeDtRow int
	nonMonotonic    int
	nonFinite       int
}

func stripUTF8BOM(r io.Reader) io.Reader {
	br := bufio.NewReader(r)
	if bom, err := br.Peek(3); err == nil && bom[0] == 0xef && bom[1] == 0xbb && bom[2] == 0xbf {
		_, _ = br.Discard(3)
	}
	return br
}

func isHeaderlessNumericRow(row []string) bool {
	if len(row) == 0 {
		return false
	}
	for _, s := range row {
		if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err != nil {
			return false
		}
	}
	return true
}

func resolveArmColumn(positions map[string][]int) (int, []string) {
	pIdxs := positions["p"]
	armIdxs := positions["arm"]
	var duplicates []string
	if len(pIdxs) > 1 {
		duplicates = append(duplicates, "p")
	}
	if len(armIdxs) > 1 {
		duplicates = append(duplicates, "arm")
	}
	switch {
	case len(pIdxs) >= 1 && len(armIdxs) >= 1:
		duplicates = append(duplicates, "p/arm")
		return -1, duplicates
	case len(pIdxs) == 1:
		return pIdxs[0], duplicates
	case len(armIdxs) == 1:
		return armIdxs[0], duplicates
	default:
		return -1, duplicates
	}
}

func resolveColumns(header []string) (columnMap, *Finding) {
	if isHeaderlessNumericRow(header) {
		return columnMap{}, &Finding{
			Severity: SeverityError,
			Check:    "header",
			Detail:   "missing header row: first row looks like numeric data (expected t, fx..fz, wx..wz, ax..az [, p|arm])",
		}
	}

	positions := make(map[string][]int, len(header))
	for i, raw := range header {
		name := strings.TrimSpace(raw)
		positions[name] = append(positions[name], i)
	}

	cm := columnMap{arm: -1}
	var missing, duplicates []string
	for i, name := range requiredColumns {
		idxs := positions[name]
		switch len(idxs) {
		case 0:
			missing = append(missing, name)
		case 1:
			cm.required[i] = idxs[0]
		default:
			duplicates = append(duplicates, name)
		}
	}

	armIdx, armDups := resolveArmColumn(positions)
	cm.arm = armIdx
	duplicates = append(duplicates, armDups...)

	if len(missing) > 0 || len(duplicates) > 0 {
		var parts []string
		if len(missing) > 0 {
			parts = append(parts, "missing required columns: "+strings.Join(missing, ", "))
		}
		if len(duplicates) > 0 {
			parts = append(parts, "duplicate columns: "+strings.Join(duplicates, ", "))
		}
		return columnMap{}, &Finding{
			Severity: SeverityError,
			Check:    "header",
			Detail:   strings.Join(parts, "; "),
		}
	}
	return cm, nil
}

// InspectCSV reads a drive CSV file from path and diagnoses common errors.
func InspectCSV(path string) (*Report, error) {
	clean := filepath.Clean(path)
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return InspectReader(path, f)
}

type csvRecord struct {
	line   int
	fields []string
}

func readCSVRecords(r io.Reader) ([]csvRecord, error) {
	cr := csv.NewReader(stripUTF8BOM(r))
	var records []csvRecord
	for {
		fields, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, err
		}
		line, _ := cr.FieldPos(0)
		records = append(records, csvRecord{line: line, fields: fields})
	}
}

// InspectReader parses and validates a drive CSV stream (t, fx..fz, wx..wz, ax..az [, p|arm]).
func InspectReader(name string, r io.Reader) (*Report, error) {
	records, err := readCSVRecords(r)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("csv needs a header and at least 2 data rows (got 0)")
	}
	if len(records[0].fields) >= 10 && isHeaderlessNumericRow(records[0].fields) {
		return &Report{
			Path: name,
			Rows: len(records),
			Cols: len(records[0].fields),
			Findings: []Finding{{
				Severity: SeverityError,
				Check:    "header",
				Detail:   "missing header row: first row looks like numeric data (expected t, fx..fz, wx..wz, ax..az [, p|arm])",
			}},
		}, nil
	}
	if len(records) < 3 {
		return nil, fmt.Errorf("csv needs a header and at least 2 data rows (got %d)", len(records))
	}

	rep := &Report{
		Path: name,
		Rows: len(records) - 1,
		Cols: len(records[0].fields),
	}
	if rep.Cols < 10 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "columns",
			Detail:   fmt.Sprintf("expected >=10 columns (t, fx..fz, wx..wz, ax..az), got %d", rep.Cols),
		})
		return rep, nil
	}

	cols, headerFinding := resolveColumns(records[0].fields)
	if headerFinding != nil {
		rep.Findings = append(rep.Findings, *headerFinding)
		return rep, nil
	}

	st := scanRows(records[1:], cols)
	checkValues(rep, st)
	checkTiming(rep, st)
	checkGravity(rep, st)
	checkAngularVelocity(rep, st)
	checkArm(rep, st, cols.arm >= 0)
	return rep, nil
}

func parseFiniteCell(row []string, idx int) (float64, bool) {
	if idx < 0 || idx >= len(row) {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(row[idx]), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseRowCells(row []string, cols columnMap) (vals [11]float64, valid [11]bool, nonFinite int) {
	for canonIdx, srcIdx := range cols.required {
		v, ok := parseFiniteCell(row, srcIdx)
		if !ok {
			nonFinite++
			continue
		}
		vals[canonIdx] = v
		valid[canonIdx] = true
	}
	if cols.arm >= 0 {
		v, ok := parseFiniteCell(row, cols.arm)
		if !ok {
			nonFinite++
			return vals, valid, nonFinite
		}
		vals[10] = v
		valid[10] = true
	}
	return vals, valid, nonFinite
}

func (st *csvStats) recordTime(csvRow int, t float64, valid bool) {
	if !valid {
		st.prevRowValid = false
		return
	}
	if st.hasPrevTime && t <= st.prevTime {
		st.nonMonotonic++
	}
	if st.prevRowValid {
		dt := t - st.prevTime
		if dt > st.maxDt {
			st.maxDt = dt
		}
		if dt > maxIntervalWarnSec && st.firstLargeDtRow == 0 {
			st.firstLargeDtRow = csvRow
		}
	}
	st.prevTime = t
	st.hasPrevTime = true
	st.prevRowValid = true
	st.times = append(st.times, t)
}

func (st *csvStats) recordTimeAndForce(csvRow int, vals [11]float64, valid [11]bool) {
	st.recordTime(csvRow, vals[0], valid[0])
	if valid[1] && valid[2] && valid[3] {
		st.sumF[0] += vals[1]
		st.sumF[1] += vals[2]
		st.sumF[2] += vals[3]
		st.validForceRows++
	}
}

func (st *csvStats) recordRow(csvRow int, vals [11]float64, valid [11]bool, hasArm bool) {
	st.recordTimeAndForce(csvRow, vals, valid)
	for k := 4; k <= 6; k++ {
		if valid[k] {
			st.maxW = max(st.maxW, math.Abs(vals[k]))
		}
	}
	if hasArm && valid[10] {
		st.validArmRows++
		st.maxAbsArm = max(st.maxAbsArm, math.Abs(vals[10]))
		if vals[10] < -1.0 || vals[10] > 1.0 {
			st.armOutOfRange++
		}
	}
}

func scanRows(dataRows []csvRecord, cols columnMap) csvStats {
	var st csvStats
	st.times = make([]float64, 0, len(dataRows))
	hasArm := cols.arm >= 0
	for _, r := range dataRows {
		vals, valid, nf := parseRowCells(r.fields, cols)
		st.nonFinite += nf
		st.recordRow(r.line, vals, valid, hasArm)
	}
	return st
}

func checkValues(rep *Report, st csvStats) {
	if st.nonFinite > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "finite",
			Detail:   fmt.Sprintf("found %d non-finite or unparseable numeric cells", st.nonFinite),
		})
		return
	}
	rep.Findings = append(rep.Findings, Finding{
		Severity: SeverityOK,
		Check:    "finite",
		Detail:   "all values finite",
	})
}

func checkTiming(rep *Report, st csvStats) {
	if st.nonMonotonic > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "time_monotonic",
			Detail:   fmt.Sprintf("%d non-increasing timestamp transitions", st.nonMonotonic),
		})
	}
	if len(st.times) >= 2 {
		totalT := st.times[len(st.times)-1] - st.times[0]
		if totalT > 0 {
			rep.EstFPS = float64(len(st.times)-1) / totalT
		}
	}
	rep.MaxDt = st.maxDt
	if rep.EstFPS < 55.0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityWarn,
			Check:    "fps",
			Detail:   fmt.Sprintf("estimated %.1f fps (< 60 fps; 30 fps shrinks run range by 4–12%% — keep the original input rate when possible)", rep.EstFPS),
		})
	} else {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityOK,
			Check:    "fps",
			Detail:   fmt.Sprintf("estimated %.1f fps", rep.EstFPS),
		})
	}
	if st.maxDt > maxIntervalWarnSec {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityWarn,
			Check:    "max_dt",
			Detail:   fmt.Sprintf("max dt = %.3fs (> %.1fs / NatuPy max_substeps=%d limit; first exceeded at row %d — check seconds unit or reset at cuts)", st.maxDt, maxIntervalWarnSec, physics.DefaultMaxSubsteps, st.firstLargeDtRow),
		})
	}
}

func checkGravity(rep *Report, st csvStats) {
	if st.validForceRows == 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "gravity",
			Detail:   "no valid specific force rows",
		})
		return
	}
	n := float64(st.validForceRows)
	rep.MeanAcc = [3]float64{st.sumF[0] / n, st.sumF[1] / n, st.sumF[2] / n}
	mag := math.Sqrt(rep.MeanAcc[0]*rep.MeanAcc[0] + rep.MeanAcc[1]*rep.MeanAcc[1] + rep.MeanAcc[2]*rep.MeanAcc[2])
	rep.GravityG = mag / physics.Gravity

	switch {
	case mag < 1.5:
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "gravity",
			Detail:   fmt.Sprintf("mean specific force magnitude is %.2f m/s² — gravity (-9.80665 on Y) appears missing", mag),
		})
	case mag > 400:
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "units",
			Detail:   fmt.Sprintf("mean specific force is %.1f — looks like cm/s² instead of m/s² (100x too large)", mag),
		})
	case rep.MeanAcc[1] > 5.0:
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "axis_sign",
			Detail:   fmt.Sprintf("mean fy is %+.2f m/s² (positive); NatuPy expects y-up so standing gravity is -9.81 m/s²", rep.MeanAcc[1]),
		})
	case math.Abs(rep.MeanAcc[0]) > math.Abs(rep.MeanAcc[1]):
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "axis_up",
			Detail:   fmt.Sprintf("gravity is concentrated on X (mean fx=%+.2f, fy=%+.2f); convert X-up to NatuPy Y-up", rep.MeanAcc[0], rep.MeanAcc[1]),
		})
	case math.Abs(rep.MeanAcc[2]) > math.Abs(rep.MeanAcc[1]):
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "axis_up",
			Detail:   fmt.Sprintf("gravity is concentrated on Z (mean fz=%+.2f, fy=%+.2f); convert Z-up to NatuPy Y-up", rep.MeanAcc[2], rep.MeanAcc[1]),
		})
	default:
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityOK,
			Check:    "gravity_axis",
			Detail:   fmt.Sprintf("mean specific force = (%+.2f, %+.2f, %+.2f) m/s² (%.2f g, Y-up consistent)", rep.MeanAcc[0], rep.MeanAcc[1], rep.MeanAcc[2], rep.GravityG),
		})
	}
}

func checkAngularVelocity(rep *Report, st csvStats) {
	if st.maxW < 1e-6 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityWarn,
			Check:    "zero_rotation",
			Detail:   "胸郭の角速度が全フレーム 0 です。映像の襟元追跡など並進のみの入力では遠心力・コリオリ力・オイラー力が欠落します",
		})
		return
	}
	if st.maxW > 40.0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityWarn,
			Check:    "angular_units",
			Detail:   fmt.Sprintf("max |omega| = %.1f — looks like deg/s instead of rad/s", st.maxW),
		})
		return
	}
	rep.Findings = append(rep.Findings, Finding{
		Severity: SeverityOK,
		Check:    "angular_units",
		Detail:   fmt.Sprintf("max |omega| = %.2f rad/s", st.maxW),
	})
}

func checkArm(rep *Report, st csvStats, hasArm bool) {
	if !hasArm {
		return
	}
	if st.armOutOfRange > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "arm_range",
			Detail:   fmt.Sprintf("found %d arm values outside [-1, 1] (max |arm|=%.2f)", st.armOutOfRange, st.maxAbsArm),
		})
		return
	}
	if st.validArmRows > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityOK,
			Check:    "arm_range",
			Detail:   fmt.Sprintf("arm swing within [-1, 1] (max |arm|=%.2f)", st.maxAbsArm),
		})
	}
}

// HasErrors reports whether any diagnostic finding has ERROR severity.
func (r *Report) HasErrors() bool {
	for _, f := range r.Findings {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Format renders the report as a concise multi-line diagnostic summary.
func (r *Report) Format() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "yure doctor — %s (%d rows, %d cols, ~%.1f fps)\n", r.Path, r.Rows, r.Cols, r.EstFPS)
	sb.WriteString(strings.Repeat("─", 68) + "\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "  [%-5s] %-15s %s\n", f.Severity, f.Check, f.Detail)
	}
	return sb.String()
}
