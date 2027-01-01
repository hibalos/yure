package physics

import (
	"bytes"
	"encoding/csv"
	"math"
	"strconv"
	"testing"
)

func TestValidationParityAgainstResultsCSV(t *testing.T) {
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
		vol, err := strconv.ParseFloat(r[0], 64)
		if err != nil {
			t.Fatalf("parse vol %q: %v", r[0], err)
		}
		cond := r[1]
		motionKind := r[2]
		role := r[3]
		wantFEMRange, _ := strconv.ParseFloat(r[4], 64)
		wantModRange, _ := strconv.ParseFloat(r[5], 64)
		wantRMSE, _ := strconv.ParseFloat(r[6], 64)

		var preset MotionPreset
		switch motionKind {
		case "run":
			if role == "fitted" {
				preset = MotionRunFitted
			} else {
				preset = MotionRunUnseen
			}
		case "dance":
			preset = MotionDance
		default:
			t.Fatalf("unknown motion %q", motionKind)
		}

		tr, err := SimulatePreset(Options{
			VolumeML:  vol,
			Condition: cond,
			Adult:     true,
		}, preset)
		if err != nil {
			t.Fatalf("simulate %v %s %s: %v", vol, cond, preset, err)
		}
		_, _, gotModRange := tr.TipRangeMM()
		_, _, gotFEMRange, ok := tr.FEMTipRangeMM()
		if !ok {
			t.Fatalf("missing FEM reference for %v %s %s", vol, cond, preset)
		}
		gotRMSE, ok := tr.RMSE19MM()
		if !ok {
			t.Fatalf("missing RMSE for %v %s %s", vol, cond, preset)
		}

		if math.Abs(gotFEMRange-wantFEMRange) > 0.0011 ||
			math.Abs(gotModRange-wantModRange) > 0.0011 ||
			math.Abs(gotRMSE-wantRMSE) > 0.0011 {
			t.Errorf("%v %s %s (%s): got FEM=%.3f mod=%.3f rmse=%.3f; want FEM=%.3f mod=%.3f rmse=%.3f",
				vol, cond, motionKind, role,
				gotFEMRange, gotModRange, gotRMSE,
				wantFEMRange, wantModRange, wantRMSE)
		}
		checked++
	}
	if checked < 40 {
		t.Fatalf("expected >= 40 validation rows, checked %d", checked)
	}
	t.Logf("verified all %d rows of NatuPy validation/results.csv within 0.0011 mm", checked)
}

func TestAdultFlagRequired(t *testing.T) {
	_, err := NewSwayModel(Options{VolumeML: 400, Condition: "none", Adult: false})
	if err != ErrNotAdult {
		t.Fatalf("expected ErrNotAdult, got %v", err)
	}
}

func TestLinearTwinAblationGap(t *testing.T) {
	fullTr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: "none", Adult: true}, MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	linParts := LinearTwinParts()
	linTr, err := SimulatePreset(Options{VolumeML: 743.54, Condition: "none", Adult: true, Parts: &linParts}, MotionRunFitted)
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
