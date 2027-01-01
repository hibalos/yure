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
	for _, want := range []string{"# yure Experiment Report — side-profile-check", "--view profile --plane side", "SIDE PROFILE (Z-Y)", "Linear Twin"} {
		if !strings.Contains(mdStr, want) {
			t.Fatalf("missing %q in Markdown:\n%s", want, mdStr)
		}
	}
}
