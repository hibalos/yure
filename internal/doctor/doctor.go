// Package doctor diagnoses common input mistakes in motion drive CSV files.
package doctor

import (
	"encoding/csv"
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
)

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
	MeanAcc  [3]float64
	GravityG float64
	Findings []Finding
}

type csvStats struct {
	times          []float64
	sumF           [3]float64
	validForceRows int
	maxW           float64
	validArmRows   int
	armOutOfRange  int
	maxAbsArm      float64
	prevTime       float64
	hasPrevTime    bool
	nonMonotonic   int
	nonFinite      int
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

// InspectReader parses and validates a drive CSV stream (t, fx..fz, wx..wz, ax..az [, arm]).
func InspectReader(name string, r io.Reader) (*Report, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 3 {
		return nil, fmt.Errorf("csv needs a header and at least 2 data rows (got %d)", len(rows))
	}

	rep := &Report{
		Path: name,
		Rows: len(rows) - 1,
		Cols: len(rows[0]),
	}
	if rep.Cols < 10 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityError,
			Check:    "columns",
			Detail:   fmt.Sprintf("expected >=10 columns (t, fx..fz, wx..wz, alphax..alphaz), got %d", rep.Cols),
		})
		return rep, nil
	}

	st := scanRows(rows[1:])
	checkValues(rep, st)
	checkTiming(rep, st)
	checkGravity(rep, st)
	checkAngularVelocity(rep, st)
	checkArm(rep, st)
	return rep, nil
}

func parseRowCells(row []string) (vals []float64, valid []bool, nonFinite int) {
	vals = make([]float64, len(row))
	valid = make([]bool, len(row))
	for j, s := range row {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			nonFinite++
			continue
		}
		vals[j] = v
		valid[j] = true
	}
	return vals, valid, nonFinite
}

func (st *csvStats) recordTimeAndForce(vals []float64, valid []bool) {
	if len(vals) >= 1 && valid[0] {
		if st.hasPrevTime && vals[0] <= st.prevTime {
			st.nonMonotonic++
		}
		st.prevTime = vals[0]
		st.hasPrevTime = true
		st.times = append(st.times, vals[0])
	}
	if len(vals) >= 4 && valid[1] && valid[2] && valid[3] {
		st.sumF[0] += vals[1]
		st.sumF[1] += vals[2]
		st.sumF[2] += vals[3]
		st.validForceRows++
	}
}

func (st *csvStats) recordRow(vals []float64, valid []bool) {
	st.recordTimeAndForce(vals, valid)
	for k := 4; k <= 6 && k < len(vals); k++ {
		if valid[k] {
			st.maxW = max(st.maxW, math.Abs(vals[k]))
		}
	}
	if len(vals) >= 11 && valid[10] {
		st.validArmRows++
		st.maxAbsArm = max(st.maxAbsArm, math.Abs(vals[10]))
		if vals[10] < -1.0 || vals[10] > 1.0 {
			st.armOutOfRange++
		}
	}
}

func scanRows(dataRows [][]string) csvStats {
	var st csvStats
	st.times = make([]float64, 0, len(dataRows))
	for _, r := range dataRows {
		vals, valid, nf := parseRowCells(r)
		st.nonFinite += nf
		st.recordRow(vals, valid)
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
	if rep.EstFPS < 55.0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: SeverityWarn,
			Check:    "fps",
			Detail:   fmt.Sprintf("estimated %.1f fps (< 60 fps recommended; 30 fps shrinks run range by 4–12%%)", rep.EstFPS),
		})
		return
	}
	rep.Findings = append(rep.Findings, Finding{
		Severity: SeverityOK,
		Check:    "fps",
		Detail:   fmt.Sprintf("estimated %.1f fps", rep.EstFPS),
	})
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

func checkArm(rep *Report, st csvStats) {
	if rep.Cols < 11 {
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
