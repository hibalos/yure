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
	Name         string
	VolumeML     float64
	Condition    string
	Motion       physics.MotionPreset
	Softness     float64
	Damping      float64
	Parts        physics.PartsConfig
	View         render.ViewMode
	Plane        render.ViewPlane
	Lens         render.LensMode
	Evidence     physics.EvidenceLevel
	Doubtful     bool
	Interpolated bool
	InterpLoML   float64
	InterpHiML   float64
	Garment      *physics.GarmentComparisonResult
	FPS          *physics.FPSComparisonResult
	PhysBone     *physics.PhysBoneComparisonResult
}

func (e Experiment) lensMode() render.LensMode {
	if e.Lens == "" {
		return render.LensAblation
	}
	return e.Lens
}

func (e Experiment) isNonStandard() bool {
	return e.Parts != physics.DefaultParts() || e.Softness != 1.0 || e.Damping != 1.0
}

func applyTraceMeta(exp *Experiment, active *physics.Trace) {
	if active == nil {
		return
	}
	if exp.Evidence == "" {
		exp.Evidence = active.Evidence
	}
	if active.IsDoubtful() {
		exp.Doubtful = true
	}
	if !active.Interpolated {
		return
	}
	exp.Interpolated = true
	if exp.InterpLoML == 0 && exp.InterpHiML == 0 {
		exp.InterpLoML, exp.InterpHiML = active.InterpLoML, active.InterpHiML
	}
}

func populateMeta(exp Experiment, active *physics.Trace) Experiment {
	if exp.Lens == "" {
		exp.Lens = render.LensAblation
	}
	applyTraceMeta(&exp, active)
	if lo, hi, interp := physics.InterpolationBounds(exp.VolumeML); interp {
		exp.Interpolated = true
		if exp.InterpLoML == 0 && exp.InterpHiML == 0 {
			exp.InterpLoML, exp.InterpHiML = lo, hi
		}
		if exp.Evidence == "" {
			exp.Evidence = physics.EvidenceInterpolated
		}
	}
	if exp.Evidence == "" {
		exp.Evidence = physics.ClassifyEvidence(exp.VolumeML, exp.Condition, exp.Motion, exp.Softness, exp.Damping, exp.Parts)
	}
	if exp.Evidence == physics.EvidenceDoubtful || exp.Evidence == physics.EvidenceDoubtfulModel {
		exp.Doubtful = true
	}
	return exp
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

func (e Experiment) formatLensTOML() string {
	switch e.lensMode() {
	case render.LensGarment:
		if e.Garment == nil {
			return ""
		}
		g := e.Garment
		return fmt.Sprintf(`
[lens.garment]
none_ptp_mm = %.3f
bra_ptp_mm = %.3f
sports_ptp_mm = %.3f
bra_delta_pct = %.2f
sports_delta_pct = %.2f
`, g.NonePtPMM, g.BraPtPMM, g.SportsPtPMM, g.BraDeltaPct, g.SportsDeltaPct)
	case render.LensFPS:
		if e.FPS == nil {
			return ""
		}
		f := e.FPS
		return fmt.Sprintf(`
[lens.fps]
native_fps = %.2f
native_ptp_mm = %.3f
fps60_ptp_mm = %.3f
fps30_ptp_mm = %.3f
delta60_pct = %.2f
delta30_pct = %.2f
`, f.NativeFPS, f.NativePtPMM, f.FPS60PtPMM, f.FPS30PtPMM, f.Delta60Pct, f.Delta30Pct)
	case render.LensPhysBone:
		if e.PhysBone == nil {
			return ""
		}
		p := e.PhysBone
		return fmt.Sprintf(`
[lens.physbone]
amp_k_scale = %.2f
amp_lag_ms = %.2f
amp_ptp_ratio = %.4f
phase_k_scale = %.2f
phase_lag_ms = %.2f
phase_ptp_ratio = %.4f
`, p.AmpKScale, p.AmpLagMS, p.AmpPtPRatio, p.PhaseKScale, p.PhaseLagMS, p.PhasePtPRatio)
	case render.LensAblation:
		return ""
	default:
		return ""
	}
}

func (e Experiment) formatTOML() string {
	exp := populateMeta(e, nil)
	spec := exp.viewSpec()
	evText := string(exp.Evidence)
	interpFields := fmt.Sprintf("\nevidence = %q\ndoubtful = %t", evText, exp.Doubtful)
	if exp.Interpolated {
		evDetail := interpEvidenceText(exp.InterpLoML, exp.InterpHiML, exp.Doubtful)
		interpFields = fmt.Sprintf("\ninterpolated = true\ninterp_lo_ml = %s\ninterp_hi_ml = %s\nevidence = %q\ndoubtful = %t",
			physics.FormatVolume(exp.InterpLoML), physics.FormatVolume(exp.InterpHiML), evDetail, exp.Doubtful)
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
lens = %q
view = %q
plane = %q

[parts]
strap = %q
quad = %t
velocity = %t
force = %t
history = %t
readout400 = %t
%s`,
		exp.Name,
		time.Now().Format(time.RFC3339),
		physics.FormatVolume(exp.VolumeML),
		exp.Condition,
		exp.Softness,
		exp.Damping,
		interpFields,
		string(exp.Motion),
		string(exp.lensMode()),
		string(spec.Mode),
		string(spec.Plane),
		exp.Parts.Strap.String(),
		exp.Parts.Quad,
		exp.Parts.Velocity,
		exp.Parts.Force,
		exp.Parts.History,
		exp.Parts.Readout400,
		exp.formatLensTOML(),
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

func renderBundleFigure(exp Experiment, active, twin *physics.Trace, opts render.FigureOptions) (fig, table string) {
	switch exp.lensMode() {
	case render.LensGarment:
		if exp.Garment != nil {
			g := exp.Garment
			nMax, nMin, _ := g.None.TipRangeMM()
			bMax, bMin, _ := g.Bra.TipRangeMM()
			sMax, sMin, _ := g.Sports.TipRangeMM()
			table = fmt.Sprintf(`## Metrics (Garment Comparison — Tip N3 y)

| Condition | Upper [mm] | Lower [mm] | Peak-to-Peak [mm] | Δ vs NONE | Asymmetry AI |
|---|---:|---:|---:|---:|---:|
| NONE | %+.2f | %+.2f | %.2f | ref | %+.3f |
| BRA | %+.2f | %+.2f | %.2f | %+.1f%% | %+.3f |
| SPORTS | %+.2f | %+.2f | %.2f | %+.1f%% | %+.3f |`,
				nMax, nMin, g.NonePtPMM, physics.AsymmetryIndex(nMax, nMin),
				bMax, bMin, g.BraPtPMM, g.BraDeltaPct, physics.AsymmetryIndex(bMax, bMin),
				sMax, sMin, g.SportsPtPMM, g.SportsDeltaPct, physics.AsymmetryIndex(sMax, sMin),
			)
			return render.FigureGarment(g, opts), table
		}
	case render.LensFPS:
		if exp.FPS != nil {
			f := exp.FPS
			nMax, nMin, _ := f.Native.TipRangeMM()
			f60Max, f60Min, _ := f.FPS60.TipRangeMM()
			f30Max, f30Min, _ := f.FPS30.TipRangeMM()
			table = fmt.Sprintf(`## Metrics (FPS Comparison — Tip N3 y)

| Sample Rate | Upper [mm] | Lower [mm] | Peak-to-Peak [mm] | Δ vs Native | Asymmetry AI |
|---|---:|---:|---:|---:|---:|
| Native (%.0f fps) | %+.2f | %+.2f | %.2f | ref | %+.3f |
| 60 fps | %+.2f | %+.2f | %.2f | %+.1f%% | %+.3f |
| 30 fps | %+.2f | %+.2f | %.2f | %+.1f%% | %+.3f |`,
				f.NativeFPS, nMax, nMin, f.NativePtPMM, physics.AsymmetryIndex(nMax, nMin),
				f60Max, f60Min, f.FPS60PtPMM, f.Delta60Pct, physics.AsymmetryIndex(f60Max, f60Min),
				f30Max, f30Min, f.FPS30PtPMM, f.Delta30Pct, physics.AsymmetryIndex(f30Max, f30Min),
			)
			return render.FigureFPS(f, opts), table
		}
	case render.LensPhysBone:
		if exp.PhysBone != nil {
			p := exp.PhysBone
			_, _, nPtP := p.NatuPy.TipRangeMM()
			_, _, aPtP := p.AmpMatched.TipRangeMM()
			_, _, phPtP := p.PhaseMatched.TipRangeMM()
			table = fmt.Sprintf(`## Metrics (PhysBone Comparison — Tip N3 y)

| Model | k Scale | Peak-to-Peak [mm] | PtP Ratio | Lag [ms] |
|---|---:|---:|---:|---:|
| NatuPy (one-sided) | 1.0x | %.2f | ref | 0.0 |
| PB AMP | %.1fx | %.2f | %.0f%% | %+.1f |
| PB PHASE | %.1fx | %.2f | %.0f%% | %+.1f |`,
				nPtP,
				p.AmpKScale, aPtP, p.AmpPtPRatio*100.0, p.AmpLagMS,
				p.PhaseKScale, phPtP, p.PhasePtPRatio*100.0, p.PhaseLagMS,
			)
			return render.FigurePhysBone(p, opts), table
		}
	case render.LensAblation:
	}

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
	table = fmt.Sprintf(`## Metrics (Tip N3 vertical y & 19-point RMSE)

| Model | Upper [mm] | Lower [mm] | Peak-to-Peak [mm] | Asymmetry AI | 19-pt RMSE vs FEM |
|---|---:|---:|---:|---:|---:|
| Active (`+"`strap=%s`"+`) | %+.2f | %+.2f | %.2f | %+.3f | %s |
| Linear Twin (strap linearized) | %+.2f | %+.2f | %.2f | %+.3f | %s |`,
		exp.Parts.Strap.String(), aMax, aMin, aPtP, physics.AsymmetryIndex(aMax, aMin), rmseActiveStr,
		tMax, tMin, tPtP, physics.AsymmetryIndex(tMax, tMin), rmseTwinStr,
	)
	return render.Figure(active, twin, opts), table
}

// ExportBundle writes both experiment.toml and a Markdown report with the monochrome ASCII figure.
func ExportBundle(dir string, exp Experiment, active, twin *physics.Trace, cursor int) (tomlPath, mdPath string, err error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", "", err
	}
	exp = populateMeta(exp, active)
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
	figOpts := render.FigureOptions{
		View:     spec,
		Cursor:   cursor,
		ColW:     24,
		ColH:     12,
		UseColor: false,
	}
	fig, metricsTable := renderBundleFigure(exp, active, twin, figOpts)

	evidenceDesc := fmt.Sprintf("`%s`", exp.Evidence)
	if exp.Interpolated {
		if exp.Doubtful {
			evidenceDesc = "`INTERP/DOUBT` — " + interpEvidenceText(exp.InterpLoML, exp.InterpHiML, true)
		} else {
			evidenceDesc = interpEvidenceText(exp.InterpLoML, exp.InterpHiML, false)
		}
	}

	reproNote := ""
	if exp.isNonStandard() {
		reproNote = "\n  （※非標準の部品/軟度/減衰設定を含むため、CLI フラグ単独では完全再現できません。`experiment.toml` を参照してください。）"
	}

	md := fmt.Sprintf(`# yure Experiment Report — %s

- **Evidence Level:** %s (Note: NatuPy is calibrated against FEM simulations, not direct human measurements.)
- **Lens:** `+"`%s`"+`
- **Model:** %s mL / %s / motion=%s / softness=%.2f / damping=%.2f
- **Parts:** strap=%s, quad=%t, velocity=%t, force=%t, history=%t
- **Reproduce:** `+"`yure fig --adult --volume %s --condition %s --motion %s --view %s --plane %s --lens %s`"+`%s

%s

## 2D Figure Snapshot

`+"```text\n%s```\n",
		exp.Name,
		evidenceDesc,
		exp.lensMode(),
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, exp.Softness, exp.Damping,
		exp.Parts.Strap.String(), exp.Parts.Quad, exp.Parts.Velocity, exp.Parts.Force, exp.Parts.History,
		physics.FormatVolume(exp.VolumeML), exp.Condition, exp.Motion, spec.Mode, spec.Plane, exp.lensMode(), reproNote,
		metricsTable,
		fig,
	)

	if err := writeAndClose(mdFile, md); err != nil {
		return "", "", err
	}
	return tomlPath, mdPath, nil
}
