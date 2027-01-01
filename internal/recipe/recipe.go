// Package recipe exports reproducible experiment TOML configs and Markdown reports.
package recipe

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

// Experiment captures a reproducible yure lab configuration.
type Experiment struct {
	Name      string
	VolumeML  float64
	Condition string
	Motion    physics.MotionPreset
	Softness  float64
	Damping   float64
	Parts     physics.PartsConfig
	View      render.ViewMode
	Plane     render.ViewPlane
}

func (e Experiment) viewSpec() render.ViewSpec {
	def := render.DefaultView()
	return render.ViewSpec{
		Mode:  cmp.Or(e.View, def.Mode),
		Plane: cmp.Or(e.Plane, def.Plane),
	}
}

// WriteTOML saves a human-readable, reproducible experiment.toml file.
func (e Experiment) WriteTOML(path string) error {
	spec := e.viewSpec()
	content := fmt.Sprintf(`[experiment]
name = %q
created_at = %q
natupy_commit = "1a670c3"

[model]
adult = true
volume_ml = %s
condition = %q
softness = %.3f
damping = %.3f

[motion]
preset = %q
view = %q
plane = %q

[parts]
strap = %q
quad = %t
velocity = %t
force = %t
history = %t
readout400 = %t
`,
		e.Name,
		time.Now().Format(time.RFC3339),
		physics.FormatVolume(e.VolumeML),
		e.Condition,
		e.Softness,
		e.Damping,
		string(e.Motion),
		string(spec.Mode),
		string(spec.Plane),
		e.Parts.Strap.String(),
		e.Parts.Quad,
		e.Parts.Velocity,
		e.Parts.Force,
		e.Parts.History,
		e.Parts.Readout400,
	)
	return os.WriteFile(path, []byte(content), 0o600)
}

// ExportBundle writes both experiment.toml and a Markdown report with the monochrome ASCII figure.
func ExportBundle(dir string, exp Experiment, active, twin *physics.Trace, cursor int) (tomlPath, mdPath string, err error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", err
	}
	stamp := time.Now().Format("20060102-150405")
	base := fmt.Sprintf("%s_%s_%s_%s", stamp, physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion)
	tomlPath = filepath.Join(dir, base+".toml")
	mdPath = filepath.Join(dir, base+".md")

	if err := exp.WriteTOML(tomlPath); err != nil {
		return "", "", err
	}

	spec := exp.viewSpec()
	fig := render.Figure(active, twin, render.FigureOptions{
		View:     spec,
		Cursor:   cursor,
		ColW:     24,
		ColH:     12,
		UseColor: false,
	})
	aMax, aMin, aPtP := active.TipRangeMM()
	tMax, tMin, tPtP := twin.TipRangeMM()
	aRMSE, hasARMSE := active.RMSE19MM()
	tRMSE, hasTRMSE := twin.RMSE19MM()

	rmseActiveStr := "n/a"
	rmseTwinStr := "n/a"
	if hasARMSE {
		rmseActiveStr = fmt.Sprintf("%.3f mm", aRMSE)
	}
	if hasTRMSE {
		rmseTwinStr = fmt.Sprintf("%.3f mm", tRMSE)
	}

	md := fmt.Sprintf(`# yure Experiment Report — %s

- **Evidence Level:** `+"`%s`"+` (Note: NatuPy is calibrated against FEM simulations, not direct human measurements.)
- **Model:** %s mL / %s / motion=%s / softness=%.2f / damping=%.2f
- **Parts:** strap=%s, quad=%t, velocity=%t, force=%t, history=%t
- **Reproduce:** `+"`yure fig --adult --volume %s --condition %s --motion %s --view %s --plane %s`"+`

## Metrics (Tip N3 vertical y & 19-point RMSE)

| Model | Upper [mm] | Lower [mm] | Peak-to-Peak [mm] | Asymmetry AI | 19-pt RMSE vs FEM |
|---|---:|---:|---:|---:|---:|
| Active (`+"`strap=%s`"+`) | %+.2f | %+.2f | %.2f | %+.3f | %s |
| Linear Twin (no 1-way straps) | %+.2f | %+.2f | %.2f | %+.3f | %s |

## 2D Figure Snapshot

`+"```text\n%s```\n",
		exp.Name,
		active.Evidence,
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, exp.Softness, exp.Damping,
		exp.Parts.Strap.String(), exp.Parts.Quad, exp.Parts.Velocity, exp.Parts.Force, exp.Parts.History,
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, spec.Mode, spec.Plane,
		exp.Parts.Strap.String(), aMax, aMin, aPtP, physics.AsymmetryIndex(aMax, aMin), rmseActiveStr,
		tMax, tMin, tPtP, physics.AsymmetryIndex(tMax, tMin), rmseTwinStr,
		fig,
	)

	if err := os.WriteFile(mdPath, []byte(md), 0o600); err != nil {
		return "", "", err
	}
	return tomlPath, mdPath, nil
}
