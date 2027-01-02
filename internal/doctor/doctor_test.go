package doctor

import (
	"fmt"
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

func TestInspectReaderBOMAndReordered(t *testing.T) {
	t.Parallel()

	t.Run("utf8_bom_unquoted_and_quoted", func(t *testing.T) {
		t.Parallel()
		for _, header := range []string{
			"\xef\xbb\xbft,fx,fy,fz,wx,wy,wz,ax,ay,az,p\n",
			"\xef\xbb\xbf\"t\",\"fx\",fy,fz,wx,wy,wz,ax,ay,az,p\n",
		} {
			csv := header +
				"0.000,0,-9.81,0,0.4,0.1,0.1,0,0,0,0.2\n" +
				"0.016,0,-9.80,0,0.5,0.1,0.1,0,0,0,0.3\n" +
				"0.032,0,-9.82,0,0.4,0.1,0.1,0,0,0,0.1\n"
			rep, err := InspectReader("bom.csv", strings.NewReader(csv))
			if err != nil {
				t.Fatalf("InspectReader(%q) err = %v", header, err)
			}
			if rep.HasErrors() {
				t.Fatalf("unexpected errors for BOM CSV: %+v", rep.Findings)
			}
			if !hasFinding(rep, "arm_range", SeverityOK) {
				t.Fatalf("expected arm_range OK for p column, got %+v", rep.Findings)
			}
		}
	})

	t.Run("reordered_columns_with_non_numeric_metadata", func(t *testing.T) {
		t.Parallel()
		csv := "tag,az,ay,ax,wz,wy,wx,fz,fy,fx,t,p\n" +
			"walk,0,0,0,0.1,0.2,0.5,0,-9.81,0,0.000,-0.4\n" +
			"turn_A,0,0,0,0.1,0.2,0.6,0,-9.80,0,0.016,0.4\n" +
			"sprint,0,0,0,0.1,0.2,0.4,0,-9.82,0,0.032,0.1\n"
		rep, err := InspectReader("reordered.csv", strings.NewReader(csv))
		if err != nil {
			t.Fatal(err)
		}
		if rep.HasErrors() {
			t.Fatalf("unexpected errors for reordered CSV with metadata: %+v", rep.Findings)
		}
		if !hasFinding(rep, "finite", SeverityOK) || !hasFinding(rep, "gravity_axis", SeverityOK) || !hasFinding(rep, "arm_range", SeverityOK) {
			t.Fatalf("unexpected findings: %+v", rep.Findings)
		}
	})
}

func TestInspectReaderMetadataAndAlpha(t *testing.T) {
	t.Parallel()

	t.Run("metadata_without_arm_skips_arm_check_and_checks_alpha_finiteness", func(t *testing.T) {
		t.Parallel()
		csvOK := "t,fx,fy,fz,wx,wy,wz,ax,ay,az,tag\n" +
			"0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0,clip_a\n" +
			"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0,clip_b\n"
		rep, err := InspectReader("meta.csv", strings.NewReader(csvOK))
		if err != nil {
			t.Fatal(err)
		}
		if rep.HasErrors() {
			t.Fatalf("unexpected errors: %+v", rep.Findings)
		}
		if hasFinding(rep, "arm_range", SeverityOK) || hasFinding(rep, "arm_range", SeverityError) {
			t.Fatalf("did not expect arm_range finding when only tag column is present: %+v", rep.Findings)
		}

		csvBadAlpha := "t,fx,fy,fz,wx,wy,wz,ax,ay,az,tag\n" +
			"0.000,0,-9.81,0,0.5,0.2,0.1,0,NaN,0,clip_a\n" +
			"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0,clip_b\n"
		repBad, err := InspectReader("bad_alpha.csv", strings.NewReader(csvBadAlpha))
		if err != nil {
			t.Fatal(err)
		}
		if !hasFinding(repBad, "finite", SeverityError) {
			t.Fatalf("expected finite ERROR for NaN ay, got %+v", repBad.Findings)
		}
	})
}

func TestInspectReaderHeaderErrors(t *testing.T) {
	t.Parallel()

	t.Run("header_errors", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name    string
			csv     string
			wantSub string
		}{
			{
				name: "headerless_numeric_2_rows",
				csv: "0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0\n" +
					"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0\n",
				wantSub: "missing header",
			},
			{
				name: "headerless_numeric",
				csv: "0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0\n" +
					"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0\n" +
					"0.032,0,-9.81,0,0.5,0.2,0.1,0,0,0\n",
				wantSub: "missing header",
			},
			{
				name: "missing_required_col",
				csv: "t,fx,fy,fz,wx,wy,wz,ax,ay,tag\n" +
					"0.000,0,-9.81,0,0.5,0.2,0.1,0,0,ok\n" +
					"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,ok\n",
				wantSub: "az",
			},
			{
				name: "duplicate_required_col",
				csv: "t,fx,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
					"0.000,0,0,-9.81,0,0.5,0.2,0.1,0,0,0\n" +
					"0.016,0,0,-9.81,0,0.5,0.2,0.1,0,0,0\n",
				wantSub: "duplicate",
			},
			{
				name: "both_p_and_arm",
				csv: "t,fx,fy,fz,wx,wy,wz,ax,ay,az,p,arm\n" +
					"0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0,0,0\n" +
					"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0,0,0\n",
				wantSub: "p/arm",
			},
			{
				name: "duplicate_p",
				csv: "t,fx,fy,fz,wx,wy,wz,ax,ay,az,p,p\n" +
					"0.000,0,-9.81,0,0.5,0.2,0.1,0,0,0,0,0\n" +
					"0.016,0,-9.81,0,0.5,0.2,0.1,0,0,0,0,0\n",
				wantSub: "duplicate",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				rep, err := InspectReader(tc.name+".csv", strings.NewReader(tc.csv))
				if err != nil {
					t.Fatal(err)
				}
				if !hasFinding(rep, "header", SeverityError) {
					t.Fatalf("expected header ERROR, got %+v", rep.Findings)
				}
				found := false
				for _, f := range rep.Findings {
					if f.Check == "header" && strings.Contains(f.Detail, tc.wantSub) {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected header detail containing %q, got %+v", tc.wantSub, rep.Findings)
				}
			})
		}
	})

	t.Run("columns_detail_uses_ax_az", func(t *testing.T) {
		t.Parallel()
		rep, err := InspectReader("short.csv", strings.NewReader("t,fx,fy\n0,0,-9.81\n0.016,0,-9.81\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Findings) == 0 || !strings.Contains(rep.Findings[0].Detail, "ax..az") || strings.Contains(rep.Findings[0].Detail, "alphax") {
			t.Fatalf("unexpected columns detail: %+v", rep.Findings)
		}
	})
}

func findFindingDetail(rep *Report, check, severity string) (string, bool) {
	for _, f := range rep.Findings {
		if f.Check == check && f.Severity == severity {
			return f.Detail, true
		}
	}
	return "", false
}

func TestInspectReaderMaxDtAndFPS(t *testing.T) {
	t.Parallel()

	t.Run("low_fps_and_large_dt_both_warn", func(t *testing.T) {
		t.Parallel()
		csvLowAndJump := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
			"0.000,0,-9.81,0,0.5,0.1,0.1,0,0,0\n" +
			"0.033,0,-9.81,0,0.5,0.1,0.1,0,0,0\n" +
			"2.533,0,-9.81,0,0.5,0.1,0.1,0,0,0\n" +
			"2.566,0,-9.81,0,0.5,0.1,0.1,0,0,0\n"
		rep, err := InspectReader("jump.csv", strings.NewReader(csvLowAndJump))
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(rep.MaxDt-2.5) > 1e-9 {
			t.Fatalf("MaxDt = %g, want 2.5", rep.MaxDt)
		}
		fpsDetail, ok := findFindingDetail(rep, "fps", SeverityWarn)
		if !ok || !strings.Contains(fpsDetail, "keep the original input rate") {
			t.Fatalf("expected fps WARN advising original input rate, got %+v", rep.Findings)
		}
		dtDetail, ok := findFindingDetail(rep, "max_dt", SeverityWarn)
		if !ok || !strings.Contains(dtDetail, "row 4") {
			t.Fatalf("expected max_dt WARN naming row 4, got %+v", rep.Findings)
		}
	})
}

func TestInspectReaderMaxDtHighFPSCutAndBoundary(t *testing.T) {
	t.Parallel()

	t.Run("high_avg_fps_with_cut_jump_still_warns", func(t *testing.T) {
		t.Parallel()
		var sb strings.Builder
		sb.WriteString("t,fx,fy,fz,wx,wy,wz,ax,ay,az\n")
		curT := 0.0
		for i := range 300 {
			if i == 10 {
				curT += 2.5
			} else if i > 0 {
				curT += 1.0 / 120.0
			}
			fmt.Fprintf(&sb, "%.6f,0,-9.81,0,0.5,0.1,0.1,0,0,0\n", curT)
		}
		repCut, err := InspectReader("cut_high_fps.csv", strings.NewReader(sb.String()))
		if err != nil {
			t.Fatal(err)
		}
		if !hasFinding(repCut, "fps", SeverityOK) {
			t.Fatalf("expected fps OK for high avg fps stream, got %+v", repCut.Findings)
		}
		dtDetail, ok := findFindingDetail(repCut, "max_dt", SeverityWarn)
		if !ok || !strings.Contains(dtDetail, "row 12") {
			t.Fatalf("expected max_dt WARN naming row 12, got %+v", repCut.Findings)
		}
	})

	t.Run("exact_2s_boundary_no_warn", func(t *testing.T) {
		t.Parallel()
		csvBoundary := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
			"0.0,0,-9.81,0,0.5,0.1,0.1,0,0,0\n" +
			"2.0,0,-9.81,0,0.5,0.1,0.1,0,0,0\n"
		repB, err := InspectReader("boundary.csv", strings.NewReader(csvBoundary))
		if err != nil {
			t.Fatal(err)
		}
		if hasFinding(repB, "max_dt", SeverityWarn) {
			t.Fatalf("did not expect max_dt WARN at exact 2.0s boundary: %+v", repB.Findings)
		}
	})

	t.Run("multiline_metadata_and_blank_line_use_physical_line", func(t *testing.T) {
		t.Parallel()
		csv := "t,fx,fy,fz,wx,wy,wz,ax,ay,az,tag\n" + // line 1
			"0.000,0,-9.81,0,0.5,0.1,0.1,0,0,0,\"line2\nline3\"\n" + // lines 2-3
			"\n" + // line 4 (blank)
			"2.500,0,-9.81,0,0.5,0.1,0.1,0,0,0,after_blank\n" // line 5
		rep, err := InspectReader("multiline.csv", strings.NewReader(csv))
		if err != nil {
			t.Fatal(err)
		}
		dtDetail, ok := findFindingDetail(rep, "max_dt", SeverityWarn)
		if !ok || !strings.Contains(dtDetail, "row 5") {
			t.Fatalf("expected max_dt WARN naming physical line row 5, got %+v", rep.Findings)
		}
	})
}
