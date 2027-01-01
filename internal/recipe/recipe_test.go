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
