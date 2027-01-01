package physics

import (
	"bytes"
	"encoding/csv"
	"errors"
	"math"
	"strconv"
	"testing"
)

type parityRow struct {
	vol          float64
	cond         string
	motionKind   string
	role         string
	preset       MotionPreset
	wantFEMRange float64
	wantModRange float64
	wantRMSE     float64
}

func parseParityRow(t *testing.T, r []string) parityRow {
	t.Helper()
	vol, err := strconv.ParseFloat(r[0], 64)
	if err != nil {
		t.Fatalf("parse vol %q: %v", r[0], err)
	}
	wantFEMRange, err := strconv.ParseFloat(r[4], 64)
	if err != nil {
		t.Fatalf("parse FEM range %q: %v", r[4], err)
	}
	wantModRange, err := strconv.ParseFloat(r[5], 64)
	if err != nil {
		t.Fatalf("parse model range %q: %v", r[5], err)
	}
	wantRMSE, err := strconv.ParseFloat(r[6], 64)
	if err != nil {
		t.Fatalf("parse RMSE %q: %v", r[6], err)
	}

	var preset MotionPreset
	switch r[2] {
	case "run":
		if r[3] == "fitted" {
			preset = MotionRunFitted
		} else {
			preset = MotionRunUnseen
		}
	case "dance":
		preset = MotionDance
	default:
		t.Fatalf("unknown motion %q", r[2])
	}
	return parityRow{
		vol:          vol,
		cond:         r[1],
		motionKind:   r[2],
		role:         r[3],
		preset:       preset,
		wantFEMRange: wantFEMRange,
		wantModRange: wantModRange,
		wantRMSE:     wantRMSE,
	}
}

func TestValidationParityAgainstResultsCSV(t *testing.T) {
	t.Parallel()
	raw, err := readGzipAsset("assets/validation/results.csv.gz")
	if err != nil {
		t.Fatalf("read results.csv.gz: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("parse results.csv: %v", err)
	}
	if len(rows) < 2 {
		t.Fatalf("results.csv has no rows")
	}

	checked := 0
	for _, r := range rows[1:] {
		row := parseParityRow(t, r)
		tr, err := SimulatePreset(Options{
			VolumeML:  row.vol,
			Condition: row.cond,
			Adult:     true,
		}, row.preset)
		if err != nil {
			t.Fatalf("simulate %v %s %s: %v", row.vol, row.cond, row.preset, err)
		}
		_, _, gotModRange := tr.TipRangeMM()
		_, _, gotFEMRange, ok := tr.FEMTipRangeMM()
		if !ok {
			t.Fatalf("missing FEM reference for %v %s %s", row.vol, row.cond, row.preset)
		}
		gotRMSE, ok := tr.RMSE19MM()
		if !ok {
			t.Fatalf("missing RMSE for %v %s %s", row.vol, row.cond, row.preset)
		}

		if !(math.Abs(gotFEMRange-row.wantFEMRange) <= 0.0011) ||
			!(math.Abs(gotModRange-row.wantModRange) <= 0.0011) ||
			!(math.Abs(gotRMSE-row.wantRMSE) <= 0.0011) {
			t.Errorf("%v %s %s (%s): got FEM=%.3f mod=%.3f rmse=%.3f; want FEM=%.3f mod=%.3f rmse=%.3f",
				row.vol, row.cond, row.motionKind, row.role,
				gotFEMRange, gotModRange, gotRMSE,
				row.wantFEMRange, row.wantModRange, row.wantRMSE)
		}
		checked++
	}
	if checked != 52 {
		t.Fatalf("expected exactly 52 validation rows, checked %d", checked)
	}
	t.Logf("verified all %d rows of NatuPy validation/results.csv within 0.0011 mm", checked)
}

func TestAdultFlagRequired(t *testing.T) {
	t.Parallel()
	_, err := NewSwayModel(Options{VolumeML: 400, Condition: CondNone, Adult: false})
	if !errors.Is(err, ErrNotAdult) {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
}

func TestLinearTwinAblationGap(t *testing.T) {
	t.Parallel()
	fullTr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: CondNone, Adult: true}, MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	linTr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: CondNone, Adult: true, Parts: new(LinearTwinParts())}, MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	fullRMSE, _ := fullTr.RMSE19MM()
	linRMSE, _ := linTr.RMSE19MM()
	if fullRMSE > 1.5 {
		t.Fatalf("expected full RMSE < 1.5 mm, got %.3f", fullRMSE)
	}
	if linRMSE < 15.0 {
		t.Fatalf("expected linear twin RMSE > 15 mm, got %.3f", linRMSE)
	}
	t.Logf("743.54 none run_fitted: Full RMSE=%.2f mm vs Linear Twin RMSE=%.2f mm", fullRMSE, linRMSE)
}

func TestNormalizeCondition(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "none", in: "none", want: CondNone},
		{name: "bra", in: "bra", want: CondBra},
		{name: "sports", in: "sports", want: CondSports},
		{name: "bikini", in: "bikini", want: CondBikini},
		{name: "ja_none", in: "なし", want: CondNone},
		{name: "ja_bra", in: "ブラ", want: CondBra},
		{name: "ja_sports", in: "スポブラ", want: CondSports},
		{name: "ja_bikini", in: "ビキニ", want: CondBikini},
		{name: "invalid", in: "corset", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeCondition(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NormalizeCondition(%q) err = %v, wantErr = %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("NormalizeCondition(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestValidateVolume(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      float64
		want    float64
		wantErr bool
	}{
		{name: "exact_100", in: 100.0, want: 100.0},
		{name: "exact_743", in: 743.54, want: 743.54},
		{name: "exact_984", in: 984.55, want: 984.55},
		{name: "within_tol", in: 400.0 + 1e-7, want: 400.0},
		{name: "within_tol_min", in: 100.0 - 1e-7, want: 100.0},
		{name: "within_tol_max", in: 984.55 + 1e-7, want: 984.55},
		{name: "valid_mid", in: 450.0, want: 450.0},
		{name: "valid_500", in: 500.0, want: 500.0},
		{name: "invalid_under", in: 99.9, wantErr: true},
		{name: "invalid_over", in: 985.0, wantErr: true},
		{name: "invalid_nan", in: math.NaN(), wantErr: true},
		{name: "invalid_pos_inf", in: math.Inf(1), wantErr: true},
		{name: "invalid_neg_inf", in: math.Inf(-1), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateVolume(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateVolume(%g) err = %v, wantErr = %v", tt.in, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ValidateVolume(%g) = %g, want %g", tt.in, got, tt.want)
			}
		})
	}
}

func TestIsAndValidateDiscreteVolume(t *testing.T) {
	t.Parallel()
	if got, ok := IsDiscreteVolume(743.54 + 1e-7); !ok || got != 743.54 {
		t.Fatalf("IsDiscreteVolume(743.54+1e-7) = (%g, %t), want (743.54, true)", got, ok)
	}
	if _, ok := IsDiscreteVolume(500.0); ok {
		t.Fatal("expected IsDiscreteVolume(500.0) == false")
	}
	if _, ok := IsDiscreteVolume(math.NaN()); ok {
		t.Fatal("expected IsDiscreteVolume(NaN) == false")
	}
	if got, err := ValidateDiscreteVolume(400.0); err != nil || got != 400.0 {
		t.Fatalf("ValidateDiscreteVolume(400.0) = (%g, %v)", got, err)
	}
	if _, err := ValidateDiscreteVolume(450.0); err == nil {
		t.Fatal("expected error from ValidateDiscreteVolume(450.0)")
	}
}

func TestStrapModeString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		mode StrapMode
		want string
	}{
		{name: "full", mode: StrapFull, want: "ON"},
		{name: "linear", mode: StrapLinear, want: "LINEAR"},
		{name: "off", mode: StrapOff, want: "OFF"},
		{name: "unknown", mode: StrapMode(99), want: "UNKNOWN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.mode.String(); got != tt.want {
				t.Fatalf("StrapMode(%d).String() = %q, want %q", tt.mode, got, tt.want)
			}
		})
	}
}

func TestSideMirroring(t *testing.T) {
	t.Parallel()
	left, err := NewSwayModel(Options{VolumeML: 400, Condition: CondNone, Adult: true, Side: "L"})
	if err != nil {
		t.Fatal(err)
	}
	right, err := NewSwayModel(Options{VolumeML: 400, Condition: CondNone, Adult: true, Side: "R"})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(left.Rest[TipIndex][0]+right.Rest[TipIndex][0]) > 1e-12 {
		t.Fatalf("expected mirrored rest X, got L=%g R=%g", left.Rest[TipIndex][0], right.Rest[TipIndex][0])
	}
	dr, err := SineDrive("x", 10.0, 2.5, 0.1)
	if err != nil {
		t.Fatal(err)
	}
	drMirrored := [9]float64{-dr[0], dr[1], dr[2], dr[3], -dr[4], -dr[5], dr[6], -dr[7], -dr[8]}
	dL, err := left.Step(0.01, dr, 0.3)
	if err != nil {
		t.Fatal(err)
	}
	dR, err := right.Step(0.01, drMirrored, -0.3)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(dL[TipIndex][0]+dR[TipIndex][0]) > 1e-12 ||
		math.Abs(dL[TipIndex][1]-dR[TipIndex][1]) > 1e-12 ||
		math.Abs(dL[TipIndex][2]-dR[TipIndex][2]) > 1e-12 {
		t.Fatalf("expected mirrored displacement, got L=%v R=%v", dL[TipIndex], dR[TipIndex])
	}
}

func TestStepRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	m, err := NewSwayModel(Options{VolumeML: 400, Condition: CondNone, Adult: true})
	if err != nil {
		t.Fatal(err)
	}
	badDrive := AtRest
	badDrive[1] = math.NaN()

	tests := []struct {
		name  string
		dt    float64
		drive [9]float64
		arm   float64
	}{
		{name: "zero_dt", dt: 0, drive: AtRest, arm: 0},
		{name: "nan_dt", dt: math.NaN(), drive: AtRest, arm: 0},
		{name: "inf_arm", dt: 0.01, drive: AtRest, arm: math.Inf(1)},
		{name: "arm_out_of_range", dt: 0.01, drive: AtRest, arm: 1.5},
		{name: "nan_drive", dt: 0.01, drive: badDrive, arm: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := m.Step(tt.dt, tt.drive, tt.arm); err == nil {
				t.Fatalf("expected error for %s, got nil", tt.name)
			}
		})
	}
}
