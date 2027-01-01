package recipe

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func TestExportBundle(t *testing.T) {
	t.Parallel()
	active, err := physics.SimulatePreset(physics.Options{VolumeML: 400, Condition: physics.CondNone, Adult: true}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	twin, err := physics.SimulatePreset(physics.Options{VolumeML: 400, Condition: physics.CondNone, Adult: true, Parts: new(physics.LinearTwinParts())}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	exp := Experiment{
		Name:      "side-profile-check",
		VolumeML:  400,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		Softness:  1.0,
		Damping:   1.0,
		Parts:     physics.DefaultParts(),
		View:      render.ViewProfile,
		Plane:     render.PlaneSide,
	}
	tomlPath, mdPath, err := ExportBundle(dir, exp, active, twin, -1)
	if err != nil {
		t.Fatal(err)
	}

	tomlBytes, err := os.ReadFile(filepath.Clean(tomlPath))
	if err != nil {
		t.Fatal(err)
	}
	tomlStr := string(tomlBytes)
	for _, want := range []string{`name = "side-profile-check"`, `view = "profile"`, `plane = "side"`, `strap = "ON"`} {
		if !strings.Contains(tomlStr, want) {
			t.Fatalf("missing %q in TOML:\n%s", want, tomlStr)
		}
	}

	mdBytes, err := os.ReadFile(filepath.Clean(mdPath))
	if err != nil {
		t.Fatal(err)
	}
	mdStr := string(mdBytes)
	for _, want := range []string{"# yure Experiment Report — side-profile-check", "--view profile --plane side", "SIDE PROFILE (Z-Y projected, virtual chest wall)", "Linear Twin (strap linearized)"} {
		if !strings.Contains(mdStr, want) {
			t.Fatalf("missing %q in Markdown:\n%s", want, mdStr)
		}
	}

	tomlPath2, mdPath2, err := ExportBundle(dir, exp, active, twin, -1)
	if err != nil {
		t.Fatal(err)
	}
	if tomlPath2 == tomlPath || mdPath2 == mdPath {
		t.Fatalf("expected unique paths on rapid consecutive export, got %q / %q", tomlPath2, mdPath2)
	}
	for _, p := range []string{tomlPath2, mdPath2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected exported file %q to exist: %v", p, err)
		}
	}
}

func TestExportBundleInterpolated(t *testing.T) {
	t.Parallel()
	active, err := physics.SimulatePreset(physics.Options{VolumeML: 500, Condition: physics.CondNone, Adult: true}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	twin, err := physics.SimulatePreset(physics.Options{VolumeML: 500, Condition: physics.CondNone, Adult: true, Parts: new(physics.LinearTwinParts())}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	exp := Experiment{
		Name:      "interp-500-check",
		VolumeML:  500,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		Softness:  1.0,
		Damping:   1.0,
		Parts:     physics.DefaultParts(),
		View:      render.ViewProfile,
		Plane:     render.PlaneSide,
	}
	tomlPath, mdPath, err := ExportBundle(t.TempDir(), exp, active, twin, -1)
	if err != nil {
		t.Fatal(err)
	}
	want := "INTERPOLATED (linearly interpolated from 400–534.21 mL; not directly FEM-verified)"
	tomlBytes, err := os.ReadFile(filepath.Clean(tomlPath))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tomlBytes), want) || !strings.Contains(string(tomlBytes), "interpolated = true") {
		t.Fatalf("expected interpolation note in TOML:\n%s", string(tomlBytes))
	}
	mdBytes, err := os.ReadFile(filepath.Clean(mdPath))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mdBytes), want) {
		t.Fatalf("expected interpolation note in Markdown:\n%s", string(mdBytes))
	}
}

func TestExportBundleAllLensesAndNonStandardNote(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	act, err := physics.SimulatePreset(physics.Options{VolumeML: 500, Condition: physics.CondSports, Adult: true, Softness: 1.2, Parts: new(physics.LinearTwinParts())}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	tw, err := physics.SimulatePreset(physics.Options{VolumeML: 500, Condition: physics.CondSports, Adult: true, Softness: 1.2, Parts: new(physics.LinearTwinParts())}, physics.MotionRunFitted)
	if err != nil {
		t.Fatal(err)
	}
	garment, err := physics.SimulateGarmentComparison(500, physics.MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	fps, err := physics.SimulateFPSComparison(500, physics.CondSports, physics.MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}
	pb, err := physics.SimulatePhysBoneComparison(500, physics.CondSports, physics.MotionRunFitted, true)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		exp      Experiment
		wantTOML []string
		wantMD   []string
	}{
		{
			name: "garment_interp_doubt_nonstd",
			exp: Experiment{
				Name: "garment-test", VolumeML: 500, Condition: physics.CondSports, Motion: physics.MotionRunFitted,
				Softness: 1.2, Damping: 1.0, Parts: physics.LinearTwinParts(), View: render.ViewProfile, Plane: render.PlaneSide,
				Lens: render.LensGarment, Evidence: act.Evidence, Doubtful: act.IsDoubtful(), Interpolated: true,
				InterpLoML: 400, InterpHiML: 534.21, Garment: garment,
			},
			wantTOML: []string{`lens = "garment"`, `condition = "sports"`, `strap = "LINEAR"`, `doubtful = true`, `[lens.garment]`},
			wantMD:   []string{"--lens garment", "INTERP/DOUBT", "Garment Comparison", "GARMENT", "experiment.toml"},
		},
		{
			name: "fps_lens",
			exp: Experiment{
				Name: "fps-test", VolumeML: 500, Condition: physics.CondSports, Motion: physics.MotionRunFitted,
				Softness: 1.0, Damping: 1.0, Parts: physics.DefaultParts(), View: render.ViewProfile, Plane: render.PlaneSide,
				Lens: render.LensFPS, FPS: fps,
			},
			wantTOML: []string{`lens = "fps"`, `[lens.fps]`},
			wantMD:   []string{"--lens fps", "FPS Comparison", "30 FPS"},
		},
		{
			name: "physbone_lens",
			exp: Experiment{
				Name: "pb-test", VolumeML: 500, Condition: physics.CondSports, Motion: physics.MotionRunFitted,
				Softness: 1.0, Damping: 1.0, Parts: physics.DefaultParts(), View: render.ViewProfile, Plane: render.PlaneSide,
				Lens: render.LensPhysBone, PhysBone: pb,
			},
			wantTOML: []string{`lens = "physbone"`, `[lens.physbone]`},
			wantMD:   []string{"--lens physbone", "PhysBone Comparison", "PB PHASE"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tp, mp, err := ExportBundle(dir, tc.exp, act, tw, -1)
			if err != nil {
				t.Fatal(err)
			}
			tb, err := os.ReadFile(filepath.Clean(tp))
			if err != nil {
				t.Fatal(err)
			}
			mb, err := os.ReadFile(filepath.Clean(mp))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.wantTOML {
				if !strings.Contains(string(tb), w) {
					t.Fatalf("TOML missing %q:\n%s", w, string(tb))
				}
			}
			for _, w := range tc.wantMD {
				if !strings.Contains(string(mb), w) {
					t.Fatalf("MD missing %q:\n%s", w, string(mb))
				}
			}
		})
	}
}
