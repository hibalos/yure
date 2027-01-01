package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRange(t *testing.T) {
	t.Parallel()
	tooMany := strings.TrimSuffix(strings.Repeat("1,", 201), ",")
	tests := []struct {
		name    string
		spec    string
		want    []float64
		wantErr bool
	}{
		{name: "colon_range", spec: "1.0:2.0:0.5", want: []float64{1.0, 1.5, 2.0}},
		{name: "comma_list", spec: "1, 5, 10", want: []float64{1, 5, 10}},
		{name: "invalid_step", spec: "1:2:0", wantErr: true},
		{name: "end_lt_start", spec: "2:1:0.5", wantErr: true},
		{name: "nan_range", spec: "NaN:2:0.5", wantErr: true},
		{name: "inf_range", spec: "1:Inf:0.5", wantErr: true},
		{name: "too_many_colon", spec: "0:1000:1", wantErr: true},
		{name: "too_many_comma", spec: tooMany, wantErr: true},
		{name: "empty", spec: "  ", wantErr: true},
		{name: "invalid_float", spec: "1,abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseRange(tt.spec)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseRange(%q) err = %v, wantErr = %v", tt.spec, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len=%d, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if math.Abs(got[i]-tt.want[i]) > 1e-9 {
					t.Fatalf("got[%d]=%g, want %g", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestRunSubcommands(t *testing.T) {
	t.Parallel()
	csvPath := filepath.Join(t.TempDir(), "drive.csv")
	csvData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.016,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.032,0,-9.81,0,0.1,0,0,0,0,0\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}

	badCSVPath := filepath.Join(t.TempDir(), "bad_drive.csv")
	badCSVData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,0,-9.81,0,0,0,0,0,0\n" +
		"0.016,0,0,-9.81,0,0,0,0,0,0\n"
	if err := os.WriteFile(badCSVPath, []byte(badCSVData), 0o600); err != nil {
		t.Fatal(err)
	}

	const (
		cmdFig     = "fig"
		cmdDoctor  = "doctor"
		flagAdult  = "--adult"
		flagVolume = "--volume"
		flagLens   = "--lens"
		volRef     = "743.54"
	)

	tests := []struct {
		name       string
		args       []string
		wantOut    string
		wantStderr string
		wantErr    bool
	}{
		{name: "help", args: []string{"help"}, wantOut: "--llm-url http://127.0.0.1:8080"},
		{name: "unknown", args: []string{"bogus"}, wantErr: true},
		{name: "fig_missing_adult", args: []string{cmdFig}, wantErr: true},
		{name: "fig_default_profile", args: []string{cmdFig, flagAdult, flagVolume, "400"}, wantOut: "SIDE PROFILE (Z-Y projected, virtual chest wall)"},
		{name: "fig_lens_garment", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "garment"}, wantOut: "GARMENT"},
		{name: "fig_lens_fps", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "fps"}, wantOut: "30 FPS"},
		{name: "fig_lens_physbone", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "physbone"}, wantOut: "PB PHASE"},
		{name: "fig_invalid_lens", args: []string{cmdFig, flagAdult, flagLens, "bogus"}, wantErr: true},
		{name: "sweep_compare_axes", args: []string{"sweep", flagAdult, flagVolume, volRef, "--condition", "none", "--compare", "bra", "--axes", "x,y", "--freqs", "2,3", "--amps", "5"}, wantOut: "SWEEP DIFF"},
		{name: "fig_mesh", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "mesh"}, wantOut: "FRONT MESH (X-Y)"},
		{name: "fig_orbit_front", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "orbit", "--plane", "front"}, wantOut: "ORBIT FRONT (X-Y)"},
		{name: "fig_plane_phase", args: []string{cmdFig, flagAdult, flagVolume, "400", "--plane", "phase"}, wantOut: "PHASE (Y-Vy)"},
		{name: "fig_invalid_view", args: []string{cmdFig, flagAdult, "--view", "bad"}, wantErr: true},
		{name: "lab_invalid_motion", args: []string{"lab", flagAdult, "--motion", "jump"}, wantErr: true},
		{name: "lab_accepts_llm_url", args: []string{"lab", flagAdult, "--llm-url", "http://127.0.0.1:1", "--motion", "jump"}, wantErr: true},
		{name: "fold", args: []string{"fold", flagAdult, flagVolume, "400"}, wantOut: "FOLD (Half-Cycle Overlay)"},
		{name: cmdDoctor, args: []string{cmdDoctor, csvPath}, wantOut: "yure doctor"},
		{name: "doctor_error_exit", args: []string{cmdDoctor, badCSVPath}, wantOut: "[ERROR]", wantErr: true},
		{name: "doctor_help", args: []string{cmdDoctor, "--help"}, wantStderr: "Usage: yure doctor"},
		{name: "ask_flag_after_positional", args: []string{"ask", "400mL ストラップ", flagAdult, "--llm-url", "http://127.0.0.1:1"}, wantOut: "PLAN: FALLBACK"},
		{name: "dataset_missing_adult", args: []string{"dataset"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			err := run(t.Context(), tt.args, &stdout, &stderr, false)
			if (err != nil) != tt.wantErr {
				t.Fatalf("run(%v) err = %v, wantErr = %v (stderr=%s)", tt.args, err, tt.wantErr, stderr.String())
			}
			if tt.wantOut != "" && !strings.Contains(stdout.String(), tt.wantOut) {
				t.Fatalf("run(%v) output missing %q:\n%s", tt.args, tt.wantOut, stdout.String())
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("run(%v) stderr missing %q:\n%s", tt.args, tt.wantStderr, stderr.String())
			}
		})
	}
}

func TestRunDatasetWritesFiles(t *testing.T) {
	t.Parallel()
	outDir := filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"dataset", "--adult", "-o", outDir, "--seed", "42"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("run dataset failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Generated ") {
		t.Fatalf("unexpected dataset stdout: %s", stdout.String())
	}
	for _, name := range []string{"train.jsonl", "eval.jsonl", "blind_test.jsonl", "manifest.json"} {
		info, err := os.Stat(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("missing generated file %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("generated file %s is empty", name)
		}
	}
}
