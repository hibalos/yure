package doctor

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hasFinding(rep *Report, check, severity string) bool {
	for _, f := range rep.Findings {
		if f.Check == check && f.Severity == severity {
			return true
		}
	}
	return false
}

func TestInspectReader(t *testing.T) {
	t.Parallel()
	const header = "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n"

	tests := []struct {
		name         string
		csv          string
		wantCheck    string
		wantSeverity string
		wantErr      bool
	}{
		{
			name: "healthy_60fps",
			csv: header +
				"0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0\n" +
				"0.016,0,-9.80,0,0.6,0.2,0.1,0,0,0\n" +
				"0.032,0,-9.82,0,0.4,0.2,0.1,0,0,0\n",
			wantCheck:    "gravity_axis",
			wantSeverity: SeverityOK,
		},
		{
			name: "low_fps_warn",
			csv: header +
				"0.000,0,-9.81,0,0,0,0,0,0,0\n" +
				"0.033,0,-9.81,0,0,0,0,0,0,0\n" +
				"0.066,0,-9.81,0,0,0,0,0,0,0\n",
			wantCheck:    "fps",
			wantSeverity: SeverityWarn,
		},
		{
			name: "missing_gravity",
			csv: header +
				"0.000,0,0.1,0,0,0,0,0,0,0\n" +
				"0.016,0,-0.1,0,0,0,0,0,0,0\n",
			wantCheck:    "gravity",
			wantSeverity: SeverityError,
		},
		{
			name: "cm_per_s2_units",
			csv: header +
				"0.000,0,-981,0,0,0,0,0,0,0\n" +
				"0.016,0,-980,0,0,0,0,0,0,0\n",
			wantCheck:    "units",
			wantSeverity: SeverityError,
		},
		{
			name: "positive_y_sign",
			csv: header +
				"0.000,0,9.81,0,0,0,0,0,0,0\n" +
				"0.016,0,9.81,0,0,0,0,0,0,0\n",
			wantCheck:    "axis_sign",
			wantSeverity: SeverityError,
		},
		{
			name: "arm_valid",
			csv: "t,fx,fy,fz,wx,wy,wz,ax,ay,az,arm\n" +
				"0.000,0,-9.81,0,0,0,0,0,0,0,-1.0\n" +
				"0.016,0,-9.81,0,0,0,0,0,0,0,0.5\n",
			wantCheck:    "arm_range",
			wantSeverity: SeverityOK,
		},
		{
			name: "too_few_columns",
			csv: "t,fx,fy\n" +
				"0.000,0,-9.81\n" +
				"0.016,0,-9.81\n",
			wantCheck:    "columns",
			wantSeverity: SeverityError,
		},
		{
			name:    "too_few_rows",
			csv:     header + "0.000,0,-9.81,0,0,0,0,0,0,0\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rep, err := InspectReader("test.csv", strings.NewReader(tt.csv))
			if (err != nil) != tt.wantErr {
				t.Fatalf("InspectReader err = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if !hasFinding(rep, tt.wantCheck, tt.wantSeverity) {
				t.Fatalf("expected finding [%s] %s in %+v", tt.wantSeverity, tt.wantCheck, rep.Findings)
			}
		})
	}
}

func TestInspectCSVAndFormat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.csv")
	data := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,-9.81,0,0.2,0.1,0.1,0,0,0\n" +
		"0.016,0,-9.81,0,0.2,0.1,0.1,0,0,0\n" +
		"0.032,0,-9.81,0,0.2,0.1,0.1,0,0,0\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := InspectCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	formatted := rep.Format()
	if !strings.Contains(formatted, "yure doctor") || !strings.Contains(formatted, "[OK   ]") {
		t.Fatalf("unexpected formatted report:\n%s", formatted)
	}
	if rep.HasErrors() {
		t.Fatalf("expected healthy report to have no errors")
	}
}

func TestNaNDoesNotPolluteMean(t *testing.T) {
	t.Parallel()
	data := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,NaN,0,0,0,0,0,0,0\n" +
		"0.016,0,-9.81,0,0,0,0,0,0,0\n" +
		"0.032,0,-9.81,0,0,0,0,0,0,0\n"
	rep, err := InspectReader("nan.csv", strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.HasErrors() {
		t.Fatal("expected HasErrors() == true for NaN CSV")
	}
	if math.Abs(rep.MeanAcc[1]-(-9.81)) > 1e-9 {
		t.Fatalf("MeanAcc[1] = %g, want -9.81 (NaN must not inject 0)", rep.MeanAcc[1])
	}
}

func TestInspectReaderAxesAndArm(t *testing.T) {
	t.Parallel()
	const header = "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n"
	tests := []struct {
		name         string
		csv          string
		wantCheck    string
		wantSeverity string
	}{
		{
			name: "z_up_axis",
			csv: header +
				"0.000,0,0,-9.81,0,0,0,0,0,0\n" +
				"0.016,0,0,-9.81,0,0,0,0,0,0\n",
			wantCheck:    "axis_up",
			wantSeverity: SeverityError,
		},
		{
			name: "x_up_axis",
			csv: header +
				"0.000,-9.81,0,0,0,0,0,0,0,0\n" +
				"0.016,-9.81,0,0,0,0,0,0,0,0\n",
			wantCheck:    "axis_up",
			wantSeverity: SeverityError,
		},
		{
			name: "arm_out_of_range",
			csv: "t,fx,fy,fz,wx,wy,wz,ax,ay,az,arm\n" +
				"0.000,0,-9.81,0,0,0,0,0,0,0,1.5\n" +
				"0.016,0,-9.81,0,0,0,0,0,0,0,0.0\n",
			wantCheck:    "arm_range",
			wantSeverity: SeverityError,
		},
		{
			name: "zero_rotation_warn",
			csv: header +
				"0.000,0,-9.81,0,0,0,0,0,0,0\n" +
				"0.016,0,-9.81,0,0,0,0,0,0,0\n",
			wantCheck:    "zero_rotation",
			wantSeverity: SeverityWarn,
		},
		{
			name: "omega_deg_per_s",
			csv: header +
				"0.000,0,-9.81,0,90,0,0,0,0,0\n" +
				"0.016,0,-9.81,0,10,0,0,0,0,0\n",
			wantCheck:    "angular_units",
			wantSeverity: SeverityWarn,
		},
		{
			name: "non_monotonic_time",
			csv: header +
				"0.016,0,-9.81,0,0,0,0,0,0,0\n" +
				"0.016,0,-9.81,0,0,0,0,0,0,0\n",
			wantCheck:    "time_monotonic",
			wantSeverity: SeverityError,
		},
		{
			name: "non_finite_value",
			csv: header +
				"0.000,0,NaN,0,0,0,0,0,0,0\n" +
				"0.016,0,-9.81,0,0,0,0,0,0,0\n",
			wantCheck:    "finite",
			wantSeverity: SeverityError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rep, err := InspectReader("test.csv", strings.NewReader(tt.csv))
			if err != nil {
				t.Fatal(err)
			}
			if !hasFinding(rep, tt.wantCheck, tt.wantSeverity) {
				t.Fatalf("expected finding [%s] %s in %+v", tt.wantSeverity, tt.wantCheck, rep.Findings)
			}
		})
	}
}
