// Package recipe exports reproducible experiment TOML configs and Markdown reports.
package recipe

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func interpEvidenceText(lo, hi float64, doubtful bool) string {
	base := fmt.Sprintf("INTERPOLATED (linearly interpolated from %s–%s mL; not directly FEM-verified)",
		physics.FormatVolume(lo), physics.FormatVolume(hi))
	if doubtful {
		return base[:len(base)-1] + "; adjacent FEM endpoint is DOUBTFUL)"
	}
	return base
}

func (e Experiment) formatTOML() string {
	spec := e.viewSpec()
	interpFields := ""
	if lo, hi, interp := physics.InterpolationBounds(e.VolumeML); interp {
		interpFields = fmt.Sprintf("\ninterpolated = true\ninterp_lo_ml = %s\ninterp_hi_ml = %s\nevidence = %q",
			physics.FormatVolume(lo), physics.FormatVolume(hi), interpEvidenceText(lo, hi, false))
	}
	return fmt.Sprintf(`[experiment]
name = %q
created_at = %q
natupy_commit = "1a670c3"

[model]
adult = true
volume_ml = %s
condition = %q
softness = %.3f
damping = %.3f%s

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
		interpFields,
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
}

// WriteTOML saves a human-readable, reproducible experiment.toml file.
func (e Experiment) WriteTOML(path string) error {
	return os.WriteFile(path, []byte(e.formatTOML()), 0o600)
}

func openUniquePair(dir, base string) (tomlPath, mdPath string, tomlFile, mdFile *os.File, err error) {
	for idx := range 1000 {
		candidate := base
		if idx > 0 {
			candidate = fmt.Sprintf("%s_%d", base, idx)
		}
		tp := filepath.Clean(filepath.Join(dir, candidate+".toml"))
		mp := filepath.Clean(filepath.Join(dir, candidate+".md"))
		tf, err := os.OpenFile(tp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", "", nil, nil, err
		}
		mf, err := os.OpenFile(mp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			_ = tf.Close()
			_ = os.Remove(tp)
			continue
		}
		if err != nil {
			_ = tf.Close()
			_ = os.Remove(tp)
			return "", "", nil, nil, err
		}
		return tp, mp, tf, mf, nil
	}
	return "", "", nil, nil, fmt.Errorf("could not allocate unique export filename for %q", base)
}

func writeAndClose(f *os.File, content string) error {
	_, writeErr := f.WriteString(content)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// ExportBundle writes both experiment.toml and a Markdown report with the monochrome ASCII figure.
func ExportBundle(dir string, exp Experiment, active, twin *physics.Trace, cursor int) (tomlPath, mdPath string, err error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", err
	}
	stamp := strings.ReplaceAll(time.Now().Format("20060102-150405.000"), ".", "-")
	base := fmt.Sprintf("%s_%s_%s_%s", stamp, physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion)
	tomlPath, mdPath, tomlFile, mdFile, err := openUniquePair(dir, base)
	if err != nil {
		return "", "", err
	}

	if err := writeAndClose(tomlFile, exp.formatTOML()); err != nil {
		_ = mdFile.Close()
		_ = os.Remove(tomlPath)
		_ = os.Remove(mdPath)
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

	evidenceDesc := fmt.Sprintf("`%s`", active.Evidence)
	if active.Interpolated {
		lo, hi := active.InterpLoML, active.InterpHiML
		if lo == 0 && hi == 0 {
			lo, hi, _ = physics.InterpolationBounds(active.VolumeML)
		}
		if active.IsDoubtful() {
			evidenceDesc = "`INTERP/DOUBT` — " + interpEvidenceText(lo, hi, true)
		} else {
			evidenceDesc = interpEvidenceText(lo, hi, false)
		}
	}

	md := fmt.Sprintf(`# yure Experiment Report — %s

- **Evidence Level:** %s (Note: NatuPy is calibrated against FEM simulations, not direct human measurements.)
- **Model:** %s mL / %s / motion=%s / softness=%.2f / damping=%.2f
- **Parts:** strap=%s, quad=%t, velocity=%t, force=%t, history=%t
- **Reproduce:** `+"`yure fig --adult --volume %s --condition %s --motion %s --view %s --plane %s`"+`

## Metrics (Tip N3 vertical y & 19-point RMSE)

| Model | Upper [mm] | Lower [mm] | Peak-to-Peak [mm] | Asymmetry AI | 19-pt RMSE vs FEM |
|---|---:|---:|---:|---:|---:|
| Active (`+"`strap=%s`"+`) | %+.2f | %+.2f | %.2f | %+.3f | %s |
| Linear Twin (strap linearized) | %+.2f | %+.2f | %.2f | %+.3f | %s |

## 2D Figure Snapshot

`+"```text\n%s```\n",
		exp.Name,
		evidenceDesc,
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, exp.Softness, exp.Damping,
		exp.Parts.Strap.String(), exp.Parts.Quad, exp.Parts.Velocity, exp.Parts.Force, exp.Parts.History,
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, spec.Mode, spec.Plane,
		exp.Parts.Strap.String(), aMax, aMin, aPtP, physics.AsymmetryIndex(aMax, aMin), rmseActiveStr,
		tMax, tMin, tPtP, physics.AsymmetryIndex(tMax, tMin), rmseTwinStr,
		fig,
	)

	if err := writeAndClose(mdFile, md); err != nil {
		return "", "", err
	}
	return tomlPath, mdPath, nil
}
