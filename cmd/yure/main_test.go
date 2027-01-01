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
	tests := []struct {
		name    string
		spec    string
		want    []float64
		wantErr bool
	}{
		{name: "colon_range", spec: "1.0:2.0:0.5", want: []float64{1.0, 1.5, 2.0}},
		{name: "comma_list", spec: "1, 5, 10", want: []float64{1, 5, 10}},
		{name: "invalid_step", spec: "1:2:0", wantErr: true},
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

	const (
		cmdFig     = "fig"
		flagAdult  = "--adult"
		flagVolume = "--volume"
	)

	tests := []struct {
		name    string
		args    []string
		wantOut string
		wantErr bool
	}{
		{name: "help", args: []string{"help"}, wantOut: "--view profile|mesh|orbit"},
		{name: "unknown", args: []string{"bogus"}, wantErr: true},
		{name: "fig_missing_adult", args: []string{cmdFig}, wantErr: true},
		{name: "fig_default_profile", args: []string{cmdFig, flagAdult, flagVolume, "400"}, wantOut: "SIDE PROFILE (Z-Y)"},
		{name: "fig_mesh", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "mesh"}, wantOut: "FRONT MESH (X-Y)"},
		{name: "fig_orbit_front", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "orbit", "--plane", "front"}, wantOut: "ORBIT FRONT (X-Y)"},
		{name: "fig_plane_phase", args: []string{cmdFig, flagAdult, flagVolume, "400", "--plane", "phase"}, wantOut: "PHASE (Y-Vy)"},
		{name: "fig_invalid_view", args: []string{cmdFig, flagAdult, "--view", "bad"}, wantErr: true},
		{name: "fold", args: []string{"fold", flagAdult, flagVolume, "400"}, wantOut: "FOLD (Half-Cycle Overlay)"},
		{name: "doctor", args: []string{"doctor", csvPath}, wantOut: "yure doctor"},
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
		})
	}
}
