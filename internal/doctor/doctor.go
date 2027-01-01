package doctor

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/hibalos/yure/internal/physics"
)

// Finding describes one diagnostic check result on a motion CSV.
type Finding struct {
	Severity string // OK, WARN, ERROR
	Check    string
	Detail   string
}

// Report summarizes all checks performed on a motion CSV.
type Report struct {
	Path      string
	Rows      int
	Cols      int
	EstFPS    float64
	MeanAcc   [3]float64
	GravityG  float64
	Findings  []Finding
}

// InspectCSV reads a drive CSV (t, fx, fy, fz, wx, wy, wz, ax, ay, az [, arm]) and diagnoses common errors.
func InspectCSV(path string) (*Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 3 {
		return nil, fmt.Errorf("csv needs a header and at least 2 data rows (got %d)", len(rows))
	}

	rep := &Report{
		Path: path,
		Rows: len(rows) - 1,
		Cols: len(rows[0]),
	}
	if rep.Cols < 10 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "columns",
			Detail:   fmt.Sprintf("expected >=10 columns (t, fx..fz, wx..wz, alphax..alphaz), got %d", rep.Cols),
		})
		return rep, nil
	}

	var times []float64
	var sumF [3]float64
	var maxW float64
	nonMonotonic := 0
	nonFinite := 0

	for i, r := range rows[1:] {
		vals := make([]float64, len(r))
		for j, s := range r {
			v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				nonFinite++
				continue
			}
			vals[j] = v
		}
		times = append(times, vals[0])
		if i > 0 && vals[0] <= times[i-1] {
			nonMonotonic++
		}
		sumF[0] += vals[1]
		sumF[1] += vals[2]
		sumF[2] += vals[3]
		for k := 4; k <= 6; k++ {
			if math.Abs(vals[k]) > maxW {
				maxW = math.Abs(vals[k])
			}
		}
	}

	if nonFinite > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "finite",
			Detail:   fmt.Sprintf("found %d non-finite or unparseable numeric cells", nonFinite),
		})
	} else {
		rep.Findings = append(rep.Findings, Finding{Severity: "OK", Check: "finite", Detail: "all values finite"})
	}

	if nonMonotonic > 0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "time_monotonic",
			Detail:   fmt.Sprintf("%d non-increasing timestamp transitions", nonMonotonic),
		})
	}

	totalT := times[len(times)-1] - times[0]
	if totalT > 0 {
		rep.EstFPS = float64(len(times)-1) / totalT
	}
	if rep.EstFPS < 55.0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "WARN",
			Check:    "fps",
			Detail:   fmt.Sprintf("estimated %.1f fps (< 60 fps recommended; 30 fps shrinks run range by 4–12%%)", rep.EstFPS),
		})
	} else {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "OK",
			Check:    "fps",
			Detail:   fmt.Sprintf("estimated %.1f fps", rep.EstFPS),
		})
	}

	n := float64(rep.Rows)
	rep.MeanAcc = [3]float64{sumF[0] / n, sumF[1] / n, sumF[2] / n}
	mag := math.Sqrt(rep.MeanAcc[0]*rep.MeanAcc[0] + rep.MeanAcc[1]*rep.MeanAcc[1] + rep.MeanAcc[2]*rep.MeanAcc[2])
	rep.GravityG = mag / physics.Gravity

	switch {
	case mag < 1.5:
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "gravity",
			Detail:   fmt.Sprintf("mean specific force magnitude is %.2f m/s² — gravity (-9.80665 on Y) appears missing", mag),
		})
	case mag > 400:
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "units",
			Detail:   fmt.Sprintf("mean specific force is %.1f — looks like cm/s² instead of m/s² (100x too large)", mag),
		})
	case rep.MeanAcc[1] > 5.0:
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "axis_sign",
			Detail:   fmt.Sprintf("mean fy is %+.2f m/s² (positive); NatuPy expects y-up so standing gravity is -9.81 m/s²", rep.MeanAcc[1]),
		})
	case math.Abs(rep.MeanAcc[2]) > math.Abs(rep.MeanAcc[1]):
		rep.Findings = append(rep.Findings, Finding{
			Severity: "ERROR",
			Check:    "axis_up",
			Detail:   fmt.Sprintf("gravity is concentrated on Z (mean fz=%+.2f, fy=%+.2f); convert Z-up to NatuPy Y-up", rep.MeanAcc[2], rep.MeanAcc[1]),
		})
	default:
		rep.Findings = append(rep.Findings, Finding{
			Severity: "OK",
			Check:    "gravity_axis",
			Detail:   fmt.Sprintf("mean specific force = (%+.2f, %+.2f, %+.2f) m/s² (%.2f g, Y-up consistent)", rep.MeanAcc[0], rep.MeanAcc[1], rep.MeanAcc[2], rep.GravityG),
		})
	}

	if maxW > 40.0 {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "WARN",
			Check:    "angular_units",
			Detail:   fmt.Sprintf("max |omega| = %.1f — looks like deg/s instead of rad/s", maxW),
		})
	} else {
		rep.Findings = append(rep.Findings, Finding{
			Severity: "OK",
			Check:    "angular_units",
			Detail:   fmt.Sprintf("max |omega| = %.2f rad/s", maxW),
		})
	}

	return rep, nil
}

func (r *Report) Format() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "yure doctor — %s (%d rows, %d cols, ~%.1f fps)\n", r.Path, r.Rows, r.Cols, r.EstFPS)
	sb.WriteString(strings.Repeat("─", 68) + "\n")
	for _, f := range r.Findings {
		fmt.Fprintf(&sb, "  [%-5s] %-15s %s\n", f.Severity, f.Check, f.Detail)
	}
	return sb.String()
}
