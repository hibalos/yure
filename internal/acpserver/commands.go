package acpserver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/doctor"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

const (
	cmdAsk      = "ask"
	cmdFig      = "fig"
	cmdFPS      = "fps"
	cmdPhysBone = "physbone"
	cmdGarment  = "garment"
	cmdFold     = "fold"
	cmdSweep    = "sweep"
	cmdDoctor   = "doctor"
	cmdModel    = "model"

	keyVolumeML  = "volume_ml"
	keyCondition = "condition"
	keyMotion    = "motion"
	keyLens      = "lens"
	keyAxis      = "axis"

	defaultColW    = 24
	defaultColH    = 12
	defaultFoldW   = 58
	defaultFoldH   = 11
	maxSweepPoints = 200
)

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiEscapeRe.ReplaceAllString(s, "")
}

func cmdInputHint(hint string) *acp.AvailableCommandInput {
	return &acp.AvailableCommandInput{
		Unstructured: &acp.UnstructuredCommandInput{Hint: hint},
	}
}

type cmdDesc struct {
	name   string
	descJA string
	descEN string
	hint   string
}

var acpCommandDefs = []cmdDesc{
	{cmdAsk, "自然言語で OpenOPPAI 生き字引に質問・自動実験", "Ask the OpenOPPAI guide or run an experiment in natural language", "<question>"},
	{cmdFig, "側面断面/正面メッシュ/軌道図（例: /fig 400 sports run_unseen）", "Side profile / front mesh / orbit figure (e.g. /fig 400 sports run_unseen)", "[volume] [condition] [motion] [profile|mesh|orbit|side|front|phase]"},
	{cmdFPS, "30fps vs 60fps 縮小率比較レンズ", "30fps vs 60fps attenuation comparison lens", "[volume] [condition] [motion]"},
	{cmdPhysBone, "NatuPy vs PhysBone（振幅一致 vs 位相一致硬化）比較レンズ", "NatuPy vs PhysBone (amp vs phase match) comparison lens", "[volume] [condition] [motion]"},
	{cmdGarment, "NONE | BRA | SPORTS 3 条件同時比較レンズ", "NONE | BRA | SPORTS 3-condition comparison lens", "[volume] [motion]"},
	{cmdFold, "半周期反転・片方向ストラップ非対称性実験", "Half-cycle overlay & one-sided strap asymmetry experiment", "[volume] [condition] [axis] [freq] [amp]"},
	{cmdSweep, "非線形共振マップ（Hz / BPM 168、bra 軸別比較対応）", "Nonlinear resonance map (Hz / BPM 168, bra axis diff)", "[volume] [condition] [axis|bra|compare <cond>]"},
	{cmdDoctor, "駆動 CSV 診断（/doctor <path.csv>）", "Inspect drive CSV (/doctor <path.csv>)", "<path.csv>"},
	{cmdModel, "ローカル edama-yure モデル＆llama-server 状態表示", "Show local edama-yure model & llama-server status", ""},
}

func availableCommands(en bool) []acp.AvailableCommand {
	out := make([]acp.AvailableCommand, len(acpCommandDefs))
	for i, d := range acpCommandDefs {
		desc := d.descJA
		if en {
			desc = d.descEN
		}
		var input *acp.AvailableCommandInput
		if d.hint != "" {
			input = cmdInputHint(d.hint)
		}
		out[i] = acp.AvailableCommand{
			Name:        d.name,
			Description: desc,
			Input:       input,
		}
	}
	return out
}

func slashUsageSummary(en bool) string {
	if en {
		return `Available commands:
- ` + "`/ask <question>`" + ` — Ask the OpenOPPAI guide or run an experiment
- ` + "`/fig [volume] [condition] [motion] [view]`" + ` — Side profile / mesh / orbit (e.g. ` + "`/fig 400 sports run_unseen`" + `)
- ` + "`/fps [volume] [condition] [motion]`" + ` — 30fps vs 60fps attenuation lens
- ` + "`/physbone [volume] [condition] [motion]`" + ` — NatuPy vs PhysBone lens
- ` + "`/garment [volume] [motion]`" + ` — NONE | BRA | SPORTS 3-condition lens
- ` + "`/fold [volume] [condition] [axis] [freq] [amp]`" + ` — Half-cycle asymmetry experiment
- ` + "`/sweep [volume] [condition] [axis|bra]`" + ` — Nonlinear resonance map (` + "`bra`" + ` compares axis suppression)
- ` + "`/doctor <path.csv>`" + ` — Inspect drive CSV
- ` + "`/model`" + ` — Show local ` + "`edama-yure`" + ` model & ` + "`llama-server`" + ` status`
	}
	return `利用可能なコマンド：
- ` + "`/ask <question>`" + ` — 自然言語で OpenOPPAI 生き字引に質問・自動実験
- ` + "`/fig [volume] [condition] [motion] [view]`" + ` — 側面断面/正面メッシュ/軌道図（例: ` + "`/fig 400 sports run_unseen`" + `）
- ` + "`/fps [volume] [condition] [motion]`" + ` — 30fps vs 60fps 縮小率比較レンズ
- ` + "`/physbone [volume] [condition] [motion]`" + ` — NatuPy vs PhysBone 比較レンズ
- ` + "`/garment [volume] [motion]`" + ` — NONE | BRA | SPORTS 3 条件同時比較レンズ
- ` + "`/fold [volume] [condition] [axis] [freq] [amp]`" + ` — 半周期反転・非対称性実験
- ` + "`/sweep [volume] [condition] [axis|bra]`" + ` — 非線形共振マップ（` + "`bra`" + ` 指定で軸別抑制比較）
- ` + "`/doctor <path.csv>`" + ` — 駆動 CSV 診断
- ` + "`/model`" + ` — ローカル ` + "`edama-yure`" + ` モデル＆` + "`llama-server`" + ` 状態表示`
}

type toolOutput struct {
	markdown  string
	rawOutput map[string]any
}

func (s *Server) runToolCall(
	ctx context.Context,
	sess *sessionState,
	name, title string,
	kind acp.ToolKind,
	rawInput map[string]any,
	locations []acp.ToolCallLocation,
	fn func(context.Context) (toolOutput, error),
) error {
	callID := s.nextToolCallID(sess)
	opts := []acp.ToolCallStartOpt{
		acp.WithStartName(name),
		acp.WithStartKind(kind),
		acp.WithStartStatus(acp.ToolCallStatusInProgress),
	}
	if rawInput != nil {
		opts = append(opts, acp.WithStartRawInput(rawInput))
	}
	if len(locations) > 0 {
		opts = append(opts, acp.WithStartLocations(locations))
	}
	if err := s.sendSessionUpdate(ctx, sess.id, acp.StartToolCall(callID, title, opts...)); err != nil {
		return err
	}

	out, err := fn(ctx)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			_ = s.sendSessionUpdate(
				context.WithoutCancel(ctx),
				sess.id,
				acp.UpdateToolCall(
					callID,
					acp.WithUpdateStatus(acp.ToolCallStatusFailed),
					acp.WithUpdateRawOutput(map[string]any{"cancelled": true}),
				),
			)
			return context.Canceled
		}
		_ = s.sendSessionUpdate(
			ctx,
			sess.id,
			acp.UpdateToolCall(
				callID,
				acp.WithUpdateStatus(acp.ToolCallStatusFailed),
				acp.WithUpdateRawOutput(map[string]any{"error": err.Error()}),
			),
		)
		return s.sendMessage(ctx, sess.id, s.tr("エラー: ", "Error: ")+err.Error())
	}

	updateOpts := []acp.ToolCallUpdateOpt{
		acp.WithUpdateStatus(acp.ToolCallStatusCompleted),
	}
	if out.rawOutput != nil {
		updateOpts = append(updateOpts, acp.WithUpdateRawOutput(out.rawOutput))
	}
	if err := s.sendSessionUpdate(ctx, sess.id, acp.UpdateToolCall(callID, updateOpts...)); err != nil {
		return err
	}
	return s.sendMessage(ctx, sess.id, out.markdown)
}

func (s *Server) dispatchSlashCommand(ctx context.Context, sess *sessionState, raw string) error {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return s.sendMessage(ctx, sess.id, slashUsageSummary(s.isEN()))
	}
	cmd := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	args := fields[1:]
	switch cmd {
	case cmdAsk:
		query := strings.TrimSpace(strings.TrimPrefix(raw, fields[0]))
		if query == "" {
			return s.sendMessage(ctx, sess.id, s.tr("使い方: `/ask <question>`", "Usage: `/ask <question>`"))
		}
		return s.handleNaturalLanguage(ctx, sess, query)
	case cmdFig:
		return s.handleFigCommand(ctx, sess, args)
	case cmdFPS:
		return s.handleLensCommand(ctx, sess, args, render.LensFPS)
	case cmdPhysBone:
		return s.handleLensCommand(ctx, sess, args, render.LensPhysBone)
	case cmdGarment:
		return s.handleGarmentCommand(ctx, sess, args)
	case cmdFold:
		return s.handleFoldCommand(ctx, sess, args)
	case cmdSweep:
		return s.handleSweepCommand(ctx, sess, args)
	case cmdDoctor:
		return s.handleDoctorCommand(ctx, sess, strings.TrimSpace(strings.TrimPrefix(raw, fields[0])))
	case cmdModel:
		return s.handleModelCommand(ctx, sess)
	default:
		return s.sendMessage(ctx, sess.id, fmt.Sprintf(s.tr("未知のコマンド: `/%s`\n\n%s", "Unknown command: `/%s`\n\n%s"), cmd, slashUsageSummary(s.isEN())))
	}
}

func (s *Server) snapshotDefaults(sess *sessionState) (vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return sess.volumeML, sess.condition, sess.motion, sess.view
}

func (s *Server) saveSessionParams(sess *sessionState, vol float64, cond string, motion physics.MotionPreset, view render.ViewSpec, lens render.LensMode) {
	s.mu.Lock()
	sess.volumeML = vol
	sess.condition = cond
	sess.motion = motion
	sess.view = view
	sess.lens = lens
	s.mu.Unlock()
}

type simArgs struct {
	volumeML  float64
	condition string
	motion    physics.MotionPreset
	view      render.ViewSpec
	lens      render.LensMode
}

func parseFlagPair(args []string, i int) (key, val string, next int, ok bool) {
	tok := args[i]
	if !strings.HasPrefix(tok, "--") {
		return "", "", i, false
	}
	trimmed := strings.TrimPrefix(tok, "--")
	if k, v, hasEq := strings.Cut(trimmed, "="); hasEq {
		return strings.ToLower(k), v, i, true
	}
	if i+1 < len(args) {
		return strings.ToLower(trimmed), args[i+1], i + 1, true
	}
	return strings.ToLower(trimmed), "", i, true
}

func applyViewToken(tok string, view *render.ViewSpec) bool {
	switch strings.ToLower(tok) {
	case string(render.ViewProfile):
		*view = render.ViewSpec{Mode: render.ViewProfile, Plane: render.PlaneSide}
		return true
	case string(render.ViewMesh):
		*view = render.ViewSpec{Mode: render.ViewMesh, Plane: render.PlaneFront}
		return true
	case string(render.ViewOrbit):
		*view = render.ViewSpec{Mode: render.ViewOrbit, Plane: render.PlaneFront}
		return true
	case string(render.PlaneSide):
		*view = render.ViewSpec{Mode: render.ViewProfile, Plane: render.PlaneSide}
		return true
	case string(render.PlaneFront):
		*view = render.ViewSpec{Mode: render.ViewOrbit, Plane: render.PlaneFront}
		return true
	case string(render.PlanePhase):
		*view = render.ViewSpec{Mode: render.ViewOrbit, Plane: render.PlanePhase}
		return true
	default:
		return false
	}
}

func looksLikeNumber(s string) bool {
	if s == "" {
		return false
	}
	hasDigit := false
	for i := range len(s) {
		ch := s[i]
		if ch >= '0' && ch <= '9' {
			hasDigit = true
			continue
		}
		if (ch == '.' || ch == '+' || ch == '-' || ch == 'e' || ch == 'E') && len(s) > 1 {
			continue
		}
		return false
	}
	return hasDigit
}

func parseVolumeToken(tok string) (float64, bool, error) {
	cleaned := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(tok), "ml"), "cc")
	if !looksLikeNumber(cleaned) {
		return 0, false, nil
	}
	v, err := strconv.ParseFloat(cleaned, 64)
	if err != nil {
		return 0, true, err
	}
	valid, err := physics.ValidateVolume(v)
	if err != nil {
		return 0, true, err
	}
	return valid, true, nil
}

func isConditionToken(tok string) (string, bool) {
	c, err := physics.NormalizeCondition(strings.ToLower(tok))
	if err != nil {
		return "", false
	}
	return c, true
}

func isMotionToken(tok string) (physics.MotionPreset, bool) {
	m, err := physics.ValidateMotionPreset(strings.ToLower(tok))
	if err != nil {
		return "", false
	}
	return m, true
}

func applySimFlag(key, val string, cfg *simArgs) error {
	switch key {
	case "volume", "vol":
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(val), "ml"), 64)
		if err != nil {
			return fmt.Errorf("invalid --%s %q", key, val)
		}
		valid, err := physics.ValidateVolume(v)
		if err != nil {
			return err
		}
		cfg.volumeML = valid
	case keyCondition, "cond":
		c, err := physics.NormalizeCondition(strings.ToLower(val))
		if err != nil {
			return err
		}
		cfg.condition = c
	case keyMotion:
		m, err := physics.ValidateMotionPreset(strings.ToLower(val))
		if err != nil {
			return err
		}
		cfg.motion = m
	case "view":
		spec, err := render.ResolveView(strings.ToLower(val), "", true, false)
		if err != nil {
			return err
		}
		cfg.view = spec
	case "plane":
		spec, err := render.ResolveView("", strings.ToLower(val), false, true)
		if err != nil {
			return err
		}
		cfg.view = spec
	case keyLens:
		l, err := render.ParseLens(strings.ToLower(val))
		if err != nil {
			return err
		}
		cfg.lens = l
	default:
		return fmt.Errorf("unknown flag --%s", key)
	}
	return nil
}

func applySimPositional(tok string, cfg *simArgs) error {
	if vol, isNum, err := parseVolumeToken(tok); isNum {
		if err != nil {
			return err
		}
		cfg.volumeML = vol
		return nil
	}
	if cond, ok := isConditionToken(tok); ok {
		cfg.condition = cond
		return nil
	}
	if motion, ok := isMotionToken(tok); ok {
		cfg.motion = motion
		return nil
	}
	if applyViewToken(tok, &cfg.view) {
		return nil
	}
	return fmt.Errorf("unrecognized argument %q (expected volume, condition, motion, or view)", tok)
}

func parseSimArgs(args []string, defaults simArgs) (simArgs, error) {
	cfg := defaults
	for i := 0; i < len(args); i++ {
		if key, val, next, ok := parseFlagPair(args, i); ok {
			if err := applySimFlag(key, val, &cfg); err != nil {
				return simArgs{}, err
			}
			i = next
			continue
		}
		if err := applySimPositional(args[i], &cfg); err != nil {
			return simArgs{}, err
		}
	}
	return cfg, nil
}

func pickText(en bool, ja, enStr string) string {
	if en {
		return enStr
	}
	return ja
}

func codeFence(lang, body string) string {
	return "```" + lang + "\n" + strings.TrimRight(stripANSI(body), "\n") + "\n```"
}

func renderFigOutput(cfg simArgs, en bool) (toolOutput, error) {
	opts := render.FigureOptions{
		View:     cfg.view,
		Cursor:   -1,
		ColW:     defaultColW,
		ColH:     defaultColH,
		UseColor: false,
	}
	switch cfg.lens {
	case render.LensGarment:
		return runGarmentSim(cfg, opts, en)
	case render.LensFPS:
		return runFPSSim(cfg, opts, en)
	case render.LensPhysBone:
		return runPhysBoneSim(cfg, opts, en)
	case render.LensAblation:
		act, err := physics.SimulatePreset(physics.Options{
			VolumeML:  cfg.volumeML,
			Condition: cfg.condition,
			Adult:     true,
		}, cfg.motion)
		if err != nil {
			return toolOutput{}, err
		}
		tw, err := physics.SimulatePreset(physics.Options{
			VolumeML:  cfg.volumeML,
			Condition: cfg.condition,
			Adult:     true,
			Parts:     new(physics.LinearTwinParts()),
		}, cfg.motion)
		if err != nil {
			return toolOutput{}, err
		}
		fig := render.Figure(act, tw, opts)
		aMax, aMin, aPtP := act.TipRangeMM()
		_, _, fPtP, hasFEM := act.FEMTipRangeMM()
		rmse, hasRMSE := act.RMSE19MM()
		summary := fmt.Sprintf(
			pickText(en,
				"**条件**: %s mL / `%s` / `%s` / `%s`  `[%s]`%s\n- **NatuPy N3 y**: `%+.1f / %+.1f mm` (PtP `%.1f mm`, AI `%+.3f`)",
				"**Case**: %s mL / `%s` / `%s` / `%s`  `[%s]`%s\n- **NatuPy N3 y**: `%+.1f / %+.1f mm` (PtP `%.1f mm`, AI `%+.3f`)",
			),
			physics.FormatVolume(act.VolumeML), act.Condition, act.Motion, cfg.view.ShortLabel(), traceEvidenceTag(act), interpRangeSuffix(act),
			aMax, aMin, aPtP, physics.AsymmetryIndex(aMax, aMin),
		)
		raw := map[string]any{
			keyVolumeML: act.VolumeML, keyCondition: act.Condition, keyMotion: act.Motion,
			"natupy_ptp_mm": aPtP,
		}
		attachTraceRawOutput(raw, act)
		if hasFEM && fPtP > 1e-9 {
			deltaPct := (aPtP - fPtP) / fPtP * 100.0
			summary += fmt.Sprintf("\n- **FEM PtP**: `%.1f mm` (vs FEM `%+.1f%%`)", fPtP, deltaPct)
			raw["fem_ptp_mm"] = fPtP
			raw["delta_ptp_pct"] = deltaPct
		}
		if hasRMSE {
			summary += fmt.Sprintf("\n- **RMSE19**: `%.2f mm`", rmse)
			raw["rmse_mm"] = rmse
		}
		return toolOutput{
			markdown:  codeFence("text", fig) + "\n\n" + summary,
			rawOutput: raw,
		}, nil
	default:
		return toolOutput{}, fmt.Errorf("invalid lens %q", cfg.lens)
	}
}

func traceEvidenceTag(tr *physics.Trace) string {
	if tr == nil {
		return string(physics.EvidenceModel)
	}
	if tr.Evidence == physics.EvidenceInterpolated && tr.IsDoubtful() {
		return "INTERP/DOUBT"
	}
	if tr.Evidence == "" {
		return string(physics.EvidenceModel)
	}
	return string(tr.Evidence)
}

func interpRangeSuffix(tr *physics.Trace) string {
	if tr != nil && tr.Interpolated {
		return fmt.Sprintf(" (%s–%s mL)", physics.FormatVolume(tr.InterpLoML), physics.FormatVolume(tr.InterpHiML))
	}
	return ""
}

func interpBadgeMarkdown(tr *physics.Trace) string {
	if tr != nil && tr.Interpolated {
		return fmt.Sprintf("  `[%s]`%s", traceEvidenceTag(tr), interpRangeSuffix(tr))
	}
	return ""
}

func attachInterpRawOutput(raw map[string]any, ev physics.EvidenceLevel, interpolated bool, lo, hi float64) {
	if ev == "" {
		ev = physics.EvidenceModel
	}
	raw["evidence"] = ev
	if interpolated {
		raw["interp_lo_ml"] = lo
		raw["interp_hi_ml"] = hi
	}
}

func attachTraceRawOutput(raw map[string]any, tr *physics.Trace) {
	if tr == nil {
		raw["evidence"] = physics.EvidenceModel
		return
	}
	attachInterpRawOutput(raw, tr.Evidence, tr.Interpolated, tr.InterpLoML, tr.InterpHiML)
	if tr.FEMQuality != "" {
		raw["fem_quality"] = tr.FEMQuality
	}
}

func runFPSSim(cfg simArgs, opts render.FigureOptions, en bool) (toolOutput, error) {
	res, err := physics.SimulateFPSComparison(cfg.volumeML, cfg.condition, cfg.motion, true)
	if err != nil {
		return toolOutput{}, err
	}
	fig := render.FigureFPS(res, opts)
	summary := fmt.Sprintf(
		pickText(en,
			"**FPS 比較**: %s mL / `%s` / `%s`%s\n- **Native (%.0f fps)**: PtP `%.1f mm`\n- **60 fps**: PtP `%.1f mm` (`%+.1f%%`)\n- **30 fps**: PtP `%.1f mm` (`%+.1f%%`)",
			"**FPS Comparison**: %s mL / `%s` / `%s`%s\n- **Native (%.0f fps)**: PtP `%.1f mm`\n- **60 fps**: PtP `%.1f mm` (`%+.1f%%`)\n- **30 fps**: PtP `%.1f mm` (`%+.1f%%`)",
		),
		physics.FormatVolume(res.VolumeML), res.Condition, res.Motion, interpBadgeMarkdown(res.Native),
		res.NativeFPS, res.NativePtPMM, res.FPS60PtPMM, res.Delta60Pct, res.FPS30PtPMM, res.Delta30Pct,
	)
	raw := map[string]any{
		keyVolumeML: res.VolumeML, keyCondition: res.Condition, keyMotion: res.Motion,
		"native_fps": res.NativeFPS, "delta_60_pct": res.Delta60Pct, "delta_30_pct": res.Delta30Pct,
	}
	attachTraceRawOutput(raw, res.Native)
	return toolOutput{
		markdown:  codeFence("text", fig) + "\n\n" + summary,
		rawOutput: raw,
	}, nil
}

func runPhysBoneSim(cfg simArgs, opts render.FigureOptions, en bool) (toolOutput, error) {
	res, err := physics.SimulatePhysBoneComparison(cfg.volumeML, cfg.condition, cfg.motion, true)
	if err != nil {
		return toolOutput{}, err
	}
	fig := render.FigurePhysBone(res, opts)
	summary := fmt.Sprintf(
		pickText(en,
			"**PhysBone 比較**: %s mL / `%s` / `%s`%s\n- **振幅一致 (PB AMP)**: `k=%.1fx`, PtP 比 `%.0f%%`, lag `%+.0f ms`\n- **位相一致 (PB PHASE)**: `k=%.1fx`, PtP 比 `%.0f%%`, lag `%+.0f ms`",
			"**PhysBone Comparison**: %s mL / `%s` / `%s`%s\n- **Amplitude match (PB AMP)**: `k=%.1fx`, PtP ratio `%.0f%%`, lag `%+.0f ms`\n- **Phase match (PB PHASE)**: `k=%.1fx`, PtP ratio `%.0f%%`, lag `%+.0f ms`",
		),
		physics.FormatVolume(res.VolumeML), res.Condition, res.Motion, interpBadgeMarkdown(res.NatuPy),
		res.AmpKScale, res.AmpPtPRatio*100.0, res.AmpLagMS,
		res.PhaseKScale, res.PhasePtPRatio*100.0, res.PhaseLagMS,
	)
	raw := map[string]any{
		keyVolumeML: res.VolumeML, keyCondition: res.Condition, keyMotion: res.Motion,
		"amp_k_scale": res.AmpKScale, "amp_lag_ms": res.AmpLagMS,
		"phase_k_scale": res.PhaseKScale, "phase_lag_ms": res.PhaseLagMS,
	}
	attachTraceRawOutput(raw, res.NatuPy)
	return toolOutput{
		markdown:  codeFence("text", fig) + "\n\n" + summary,
		rawOutput: raw,
	}, nil
}

func runGarmentSim(cfg simArgs, opts render.FigureOptions, en bool) (toolOutput, error) {
	res, err := physics.SimulateGarmentComparison(cfg.volumeML, cfg.motion, true)
	if err != nil {
		return toolOutput{}, err
	}
	fig := render.FigureGarment(res, opts)
	sportsNote := ""
	if res.Sports.IsDoubtful() {
		sportsNote = pickText(en, "（NatuPy v0.1.0 未検証/要確認条件）", " (unverified/doubtful in NatuPy v0.1.0)")
	}
	summary := fmt.Sprintf(
		pickText(en,
			"**着衣比較 (NONE | BRA | SPORTS)**: %s mL / `%s`%s\n- **NONE**: PtP `%.1f mm`\n- **BRA**: PtP `%.1f mm` (`%+.1f%%`)\n- **SPORTS**: PtP `%.1f mm` (`%+.1f%%`) — `[%s]`%s",
			"**Garment Comparison (NONE | BRA | SPORTS)**: %s mL / `%s`%s\n- **NONE**: PtP `%.1f mm`\n- **BRA**: PtP `%.1f mm` (`%+.1f%%`)\n- **SPORTS**: PtP `%.1f mm` (`%+.1f%%`) — `[%s]`%s",
		),
		physics.FormatVolume(res.VolumeML), res.Motion, interpBadgeMarkdown(res.None),
		res.NonePtPMM, res.BraPtPMM, res.BraDeltaPct, res.SportsPtPMM, res.SportsDeltaPct,
		traceEvidenceTag(res.Sports), sportsNote,
	)
	raw := map[string]any{
		keyVolumeML: res.VolumeML, keyMotion: res.Motion,
		"none_ptp_mm": res.NonePtPMM, "bra_ptp_mm": res.BraPtPMM, "sports_ptp_mm": res.SportsPtPMM,
		"bra_delta_pct": res.BraDeltaPct, "sports_delta_pct": res.SportsDeltaPct,
	}
	attachTraceRawOutput(raw, res.None)
	if res.Sports != nil {
		raw["sports_evidence"] = res.Sports.Evidence
		if res.Sports.FEMQuality != "" {
			raw["sports_fem_quality"] = res.Sports.FEMQuality
		}
	}
	return toolOutput{
		markdown:  codeFence("text", fig) + "\n\n" + summary,
		rawOutput: raw,
	}, nil
}

func (s *Server) handleFigCommand(ctx context.Context, sess *sessionState, args []string) error {
	vol, cond, motion, view := s.snapshotDefaults(sess)
	cfg, err := parseSimArgs(args, simArgs{
		volumeML:  vol,
		condition: cond,
		motion:    motion,
		view:      view,
		lens:      render.LensAblation,
	})
	if err != nil {
		return s.sendMessage(ctx, sess.id, s.tr("`/fig` 引数エラー: ", "`/fig` argument error: ")+err.Error())
	}
	s.saveSessionParams(sess, cfg.volumeML, cfg.condition, cfg.motion, cfg.view, cfg.lens)

	rawIn := map[string]any{
		keyVolumeML: cfg.volumeML, keyCondition: cfg.condition,
		keyMotion: cfg.motion, "view": cfg.view.ShortLabel(), keyLens: string(cfg.lens),
	}
	title := fmt.Sprintf("yure fig (%s mL / %s / %s / %s)",
		physics.FormatVolume(cfg.volumeML), cfg.condition, cfg.motion, cfg.lens)
	return s.runToolCall(ctx, sess, "yure_fig", title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
		return renderFigOutput(cfg, s.isEN())
	})
}

func (s *Server) handleLensCommand(ctx context.Context, sess *sessionState, args []string, lens render.LensMode) error {
	vol, cond, motion, view := s.snapshotDefaults(sess)
	cfg, err := parseSimArgs(args, simArgs{
		volumeML:  vol,
		condition: cond,
		motion:    motion,
		view:      view,
		lens:      lens,
	})
	if err != nil {
		return s.sendMessage(ctx, sess.id, fmt.Sprintf(s.tr("`/%s` 引数エラー: %s", "`/%s` argument error: %s"), lens, err.Error()))
	}
	cfg.lens = lens
	s.saveSessionParams(sess, cfg.volumeML, cfg.condition, cfg.motion, cfg.view, cfg.lens)

	rawIn := map[string]any{
		keyVolumeML: cfg.volumeML, keyCondition: cfg.condition, keyMotion: cfg.motion, keyLens: string(lens),
	}
	title := fmt.Sprintf("yure %s (%s mL / %s / %s)",
		lens, physics.FormatVolume(cfg.volumeML), cfg.condition, cfg.motion)
	return s.runToolCall(ctx, sess, "yure_"+string(lens), title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
		opts := render.FigureOptions{View: cfg.view, Cursor: -1, ColW: defaultColW, ColH: defaultColH, UseColor: false}
		if lens == render.LensFPS {
			return runFPSSim(cfg, opts, s.isEN())
		}
		return runPhysBoneSim(cfg, opts, s.isEN())
	})
}

func (s *Server) handleGarmentCommand(ctx context.Context, sess *sessionState, args []string) error {
	vol, cond, motion, view := s.snapshotDefaults(sess)
	cfg, err := parseSimArgs(args, simArgs{
		volumeML:  vol,
		condition: cond,
		motion:    motion,
		view:      view,
		lens:      render.LensGarment,
	})
	if err != nil {
		return s.sendMessage(ctx, sess.id, s.tr("`/garment` 引数エラー: ", "`/garment` argument error: ")+err.Error())
	}
	cfg.lens = render.LensGarment
	s.saveSessionParams(sess, cfg.volumeML, cfg.condition, cfg.motion, cfg.view, cfg.lens)

	rawIn := map[string]any{keyVolumeML: cfg.volumeML, keyMotion: cfg.motion}
	title := fmt.Sprintf("yure garment (%s mL / %s)", physics.FormatVolume(cfg.volumeML), cfg.motion)
	return s.runToolCall(ctx, sess, "yure_garment", title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
		opts := render.FigureOptions{View: cfg.view, Cursor: -1, ColW: defaultColW, ColH: defaultColH, UseColor: false}
		return runGarmentSim(cfg, opts, s.isEN())
	})
}

type foldArgs struct {
	volumeML  float64
	condition string
	axis      string
	freqHz    float64
	ampMS2    float64
}

func applyFoldFlag(key, val string, cfg *foldArgs) error {
	switch key {
	case "volume", "vol":
		v, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(val), "ml"), 64)
		if err != nil {
			return fmt.Errorf("invalid --%s %q", key, val)
		}
		valid, err := physics.ValidateVolume(v)
		if err != nil {
			return err
		}
		cfg.volumeML = valid
	case keyCondition, "cond":
		c, err := physics.NormalizeCondition(strings.ToLower(val))
		if err != nil {
			return err
		}
		cfg.condition = c
	case keyAxis:
		ax, err := physics.ValidateAxis(val)
		if err != nil {
			return err
		}
		cfg.axis = ax
	case "freq":
		f, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return fmt.Errorf("invalid --freq %q", val)
		}
		cfg.freqHz = f
	case "amp":
		a, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return fmt.Errorf("invalid --amp %q", val)
		}
		cfg.ampMS2 = a
	default:
		return fmt.Errorf("unknown flag --%s", key)
	}
	return nil
}

func parseFoldArgs(args []string, defaults foldArgs) (foldArgs, error) {
	cfg := defaults
	numIdx := 0
	for i := 0; i < len(args); i++ {
		if key, val, next, ok := parseFlagPair(args, i); ok {
			if err := applyFoldFlag(key, val, &cfg); err != nil {
				return foldArgs{}, err
			}
			i = next
			continue
		}
		tok := args[i]
		if cond, ok := isConditionToken(tok); ok {
			cfg.condition = cond
			continue
		}
		if ax, err := physics.ValidateAxis(tok); err == nil {
			cfg.axis = ax
			continue
		}
		if err := applyFoldNumber(tok, numIdx, &cfg); err != nil {
			return foldArgs{}, err
		}
		numIdx++
	}
	return cfg, nil
}

func applyFoldNumber(tok string, numIdx int, cfg *foldArgs) error {
	low := strings.ToLower(tok)
	if hzStr, ok := strings.CutSuffix(low, "hz"); ok {
		f, err := strconv.ParseFloat(hzStr, 64)
		if err != nil {
			return fmt.Errorf("invalid frequency %q", tok)
		}
		cfg.freqHz = f
		return nil
	}
	if mlStr, ok := strings.CutSuffix(low, "ml"); ok {
		v, err := physics.ValidateVolume(parseMustOrZero(mlStr))
		if err != nil {
			return err
		}
		cfg.volumeML = v
		return nil
	}
	val, err := strconv.ParseFloat(tok, 64)
	if err != nil {
		return fmt.Errorf("unrecognized argument %q", tok)
	}
	switch numIdx {
	case 0:
		v, err := physics.ValidateVolume(val)
		if err != nil {
			return err
		}
		cfg.volumeML = v
	case 1:
		cfg.freqHz = val
	case 2:
		cfg.ampMS2 = val
	default:
		return fmt.Errorf("unexpected extra numeric argument %q", tok)
	}
	return nil
}

func parseMustOrZero(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

func (s *Server) handleFoldCommand(ctx context.Context, sess *sessionState, args []string) error {
	vol, cond, _, _ := s.snapshotDefaults(sess)
	cfg, err := parseFoldArgs(args, foldArgs{
		volumeML:  vol,
		condition: cond,
		axis:      "y",
		freqHz:    2.7,
		ampMS2:    20.0,
	})
	if err != nil {
		return s.sendMessage(ctx, sess.id, s.tr("`/fold` 引数エラー: ", "`/fold` argument error: ")+err.Error())
	}
	rawIn := map[string]any{
		keyVolumeML: cfg.volumeML, keyCondition: cfg.condition,
		keyAxis: cfg.axis, "freq_hz": cfg.freqHz, "amp_ms2": cfg.ampMS2,
	}
	title := fmt.Sprintf("yure fold (%s mL / %s / axis=%s / %.2f Hz)",
		physics.FormatVolume(cfg.volumeML), cfg.condition, cfg.axis, cfg.freqHz)
	return s.runToolCall(ctx, sess, "yure_fold", title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
		res, err := physics.RunFoldExperiment(cfg.volumeML, cfg.condition, true, cfg.axis, cfg.ampMS2, cfg.freqHz)
		if err != nil {
			return toolOutput{}, err
		}
		fig := render.Fold(res, defaultFoldW, defaultFoldH, false)
		ev := res.Evidence
		if ev == "" {
			ev = physics.EvidenceModel
		}
		summary := fmt.Sprintf(
			s.tr(
				"**半周期反転解析**: %s mL / `%s` / axis=`%s` / `%.2f Hz` / `%.1f m/s²` `[%s]`\n- **NatuPy**: 上死点 `%+.2f mm` / 下死点 `%+.2f mm` / AI `%+.3f`（平均差 `%.2f mm`）\n- **Linear Twin**: 上死点 `%+.2f mm` / 下死点 `%+.2f mm` / AI `%+.3f`",
				"**Half-Cycle Overlay Analysis**: %s mL / `%s` / axis=`%s` / `%.2f Hz` / `%.1f m/s²` `[%s]`\n- **NatuPy**: Max up `%+.2f mm` / Max down `%+.2f mm` / AI `%+.3f` (mean gap `%.2f mm`)\n- **Linear Twin**: Max up `%+.2f mm` / Max down `%+.2f mm` / AI `%+.3f`",
			),
			physics.FormatVolume(res.VolumeML), res.Condition, res.Axis, res.FreqHz, res.AmpMS2, ev,
			res.MaxUpMM, -res.MaxDownMM, res.AI, res.MeanGapMM,
			res.LinearUpMM, -res.LinearDown, res.LinearAI,
		)
		raw := map[string]any{
			keyVolumeML: res.VolumeML, keyCondition: res.Condition, keyAxis: res.Axis,
			"ai": res.AI, "linear_ai": res.LinearAI, "mean_gap_mm": res.MeanGapMM,
		}
		attachInterpRawOutput(raw, ev, res.Interpolated, res.InterpLoML, res.InterpHiML)
		return toolOutput{
			markdown:  codeFence("text", fig) + "\n\n" + summary,
			rawOutput: raw,
		}, nil
	})
}

type sweepArgs struct {
	volumeML    float64
	condition   string
	compareCond string
	axis        string
	axes        []string
	freqs       []float64
	amps        []float64
}

func parseSweepColonRange(spec string, parts []string) ([]float64, error) {
	start, err1 := parseFinite(parts[0])
	end, err2 := parseFinite(parts[1])
	step, err3 := parseFinite(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || step <= 0 || end < start {
		return nil, fmt.Errorf("invalid range %q (expected start:end:step)", spec)
	}
	span := (end - start) / step
	if math.IsNaN(span) || math.IsInf(span, 0) || span > maxSweepPoints {
		return nil, fmt.Errorf("range %q exceeds %d points", spec, maxSweepPoints)
	}
	count := int(math.Floor(span+1e-9)) + 1
	if count <= 0 || count > maxSweepPoints {
		return nil, fmt.Errorf("range %q exceeds %d points", spec, maxSweepPoints)
	}
	out := make([]float64, count)
	for i := range count {
		out[i] = start + float64(i)*step
	}
	return out, nil
}

func parseSweepRange(spec string) ([]float64, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New("range specification must not be empty")
	}
	parts := strings.Split(spec, ":")
	if len(parts) == 3 {
		return parseSweepColonRange(spec, parts)
	}
	var out []float64
	for item := range strings.SplitSeq(spec, ",") {
		v, err := parseFinite(item)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if len(out) > maxSweepPoints {
			return nil, fmt.Errorf("range exceeds %d points", maxSweepPoints)
		}
	}
	return out, nil
}

func parseFinite(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid finite float %q", s)
	}
	return v, nil
}

func parseSweepVolumeFlag(val string) (float64, error) {
	v, err := parseFinite(strings.TrimSuffix(strings.ToLower(val), "ml"))
	if err != nil {
		return 0, err
	}
	return physics.ValidateVolume(v)
}

func parseSweepAxesFlag(val string) ([]string, error) {
	var axes []string
	for raw := range strings.SplitSeq(val, ",") {
		ax, err := physics.ValidateAxis(raw)
		if err != nil {
			return nil, err
		}
		axes = append(axes, ax)
	}
	return axes, nil
}

func applySweepFlag(key, val string, cfg *sweepArgs) error {
	var err error
	switch key {
	case "volume", "vol":
		cfg.volumeML, err = parseSweepVolumeFlag(val)
	case keyCondition, "cond":
		cfg.condition, err = physics.NormalizeCondition(strings.ToLower(val))
	case "compare":
		cfg.compareCond, err = physics.NormalizeCondition(strings.ToLower(val))
	case keyAxis:
		cfg.axis, err = physics.ValidateAxis(val)
	case "axes":
		cfg.axes, err = parseSweepAxesFlag(val)
	case "freqs":
		cfg.freqs, err = parseSweepRange(val)
	case "amps":
		cfg.amps, err = parseSweepRange(val)
	default:
		return fmt.Errorf("unknown flag --%s", key)
	}
	return err
}

func parseSweepArgs(args []string, defaults sweepArgs) (sweepArgs, error) {
	cfg := defaults
	for i := 0; i < len(args); i++ {
		if key, val, next, ok := parseFlagPair(args, i); ok {
			if err := applySweepFlag(key, val, &cfg); err != nil {
				return sweepArgs{}, err
			}
			i = next
			continue
		}
		tok := strings.ToLower(args[i])
		if tok == "compare" && i+1 < len(args) {
			i++
			c, err := physics.NormalizeCondition(strings.ToLower(args[i]))
			if err != nil {
				return sweepArgs{}, err
			}
			cfg.compareCond = c
			continue
		}
		if err := applySweepPositional(args[i], tok, &cfg); err != nil {
			return sweepArgs{}, err
		}
	}
	return cfg, nil
}

func applySweepPositional(rawTok, lowTok string, cfg *sweepArgs) error {
	if vol, isNum, err := parseVolumeToken(rawTok); isNum {
		if err != nil {
			return err
		}
		cfg.volumeML = vol
		return nil
	}
	if ax, err := physics.ValidateAxis(lowTok); err == nil {
		cfg.axis = ax
		return nil
	}
	if cond, ok := isConditionToken(lowTok); ok {
		if cond != physics.CondNone && cfg.compareCond == "" {
			cfg.compareCond = cond
		} else {
			cfg.condition = cond
		}
		return nil
	}
	return fmt.Errorf("unrecognized sweep argument %q", rawTok)
}

func defaultSweepFreqs() []float64 {
	freqs, err := parseSweepRange("1.0:5.5:0.25")
	if err != nil {
		return ai.DefaultSweepFreqs()
	}
	return freqs
}

func (s *Server) handleSweepCommand(ctx context.Context, sess *sessionState, args []string) error {
	vol, cond, _, _ := s.snapshotDefaults(sess)
	cfg, err := parseSweepArgs(args, sweepArgs{
		volumeML:  vol,
		condition: cond,
		axis:      "y",
		axes:      []string{"x", "y", "z"},
		freqs:     defaultSweepFreqs(),
		amps:      ai.DefaultSweepAmps(),
	})
	if err != nil {
		return s.sendMessage(ctx, sess.id, s.tr("`/sweep` 引数エラー: ", "`/sweep` argument error: ")+err.Error())
	}
	if cfg.compareCond != "" {
		rawIn := map[string]any{
			keyVolumeML: cfg.volumeML, "base_condition": cfg.condition,
			"compare_condition": cfg.compareCond, "axes": cfg.axes,
		}
		title := fmt.Sprintf("yure sweep diff (%s mL / %s vs %s)",
			physics.FormatVolume(cfg.volumeML), cfg.compareCond, cfg.condition)
		return s.runToolCall(ctx, sess, "yure_sweep_diff", title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
			sd, err := physics.RunSweepDiff(cfg.volumeML, cfg.condition, cfg.compareCond, true, cfg.axes, cfg.freqs, cfg.amps)
			if err != nil {
				return toolOutput{}, err
			}
			fig := render.SweepDiff(sd, false)
			ev := sd.Evidence
			if ev == "" {
				ev = physics.EvidenceModel
			}
			var b strings.Builder
			fmt.Fprintf(&b, s.tr("**軸別抑制率スイープ**: %s mL / `%s` vs `%s` `[%s]`", "**Axis Suppression Sweep**: %s mL / `%s` vs `%s` `[%s]`"),
				physics.FormatVolume(sd.VolumeML), sd.CompareCond, sd.BaseCond, ev)
			for _, ax := range sd.Axes {
				fmt.Fprintf(&b, "\n- **AXIS %s**: min `%+.1f%%`, mean `%+.1f%%`, max `%+.1f%%`",
					strings.ToUpper(ax.Axis), ax.MinDeltaPct, ax.MeanDeltaPct, ax.MaxDeltaPct)
			}
			raw := map[string]any{
				keyVolumeML: sd.VolumeML, "base_condition": sd.BaseCond, "compare_condition": sd.CompareCond,
			}
			attachInterpRawOutput(raw, ev, sd.Interpolated, sd.InterpLoML, sd.InterpHiML)
			return toolOutput{
				markdown:  codeFence("text", fig) + "\n\n" + b.String(),
				rawOutput: raw,
			}, nil
		})
	}

	rawIn := map[string]any{
		keyVolumeML: cfg.volumeML, keyCondition: cfg.condition, keyAxis: cfg.axis,
	}
	title := fmt.Sprintf("yure sweep (%s mL / %s / axis=%s)",
		physics.FormatVolume(cfg.volumeML), cfg.condition, cfg.axis)
	return s.runToolCall(ctx, sess, "yure_sweep", title, acp.ToolKindExecute, rawIn, nil, func(_ context.Context) (toolOutput, error) {
		sm, err := physics.RunSweepMap(cfg.volumeML, cfg.condition, true, cfg.axis, cfg.freqs, cfg.amps)
		if err != nil {
			return toolOutput{}, err
		}
		fig := render.Sweep(sm, false)
		topIdx := len(sm.Amps) - 1
		peak := sm.Grid[topIdx][sm.RidgeIdx[topIdx]]
		ev := sm.Evidence
		if ev == "" {
			ev = physics.EvidenceModel
		}
		summary := fmt.Sprintf(
			s.tr(
				"**非線形共振マップ**: %s mL / `%s` / axis=`%s` `[%s]`\n- 最大加振（`%.1f m/s²`）のピーク: `%.2f Hz`（`%.0f BPM`）, gain `%.1f`, AI `%+.2f`",
				"**Nonlinear Resonance Map**: %s mL / `%s` / axis=`%s` `[%s]`\n- Peak at max drive (`%.1f m/s²`): `%.2f Hz` (`%.0f BPM`), gain `%.1f`, AI `%+.2f`",
			),
			physics.FormatVolume(sm.VolumeML), sm.Condition, sm.Axis, ev,
			sm.Amps[topIdx], peak.FreqHz, physics.HzToBPM(peak.FreqHz), peak.Gain, peak.AI,
		)
		raw := map[string]any{
			keyVolumeML: sm.VolumeML, keyCondition: sm.Condition, keyAxis: sm.Axis,
			"peak_freq_hz": peak.FreqHz, "peak_gain": peak.Gain,
		}
		attachInterpRawOutput(raw, ev, sm.Interpolated, sm.InterpLoML, sm.InterpHiML)
		return toolOutput{
			markdown:  codeFence("text", fig) + "\n\n" + summary,
			rawOutput: raw,
		}, nil
	})
}

func resolveDoctorPath(cwd, rawPath string) string {
	cleaned := strings.Trim(strings.TrimSpace(rawPath), `"'`)
	if cleaned == "" || filepath.IsAbs(cleaned) || cwd == "" {
		return cleaned
	}
	return filepath.Join(cwd, cleaned)
}

func (s *Server) handleDoctorCommand(ctx context.Context, sess *sessionState, rawPath string) error {
	target := resolveDoctorPath(sess.cwd, rawPath)
	if target == "" {
		return s.sendMessage(ctx, sess.id, s.tr("使い方: `/doctor <path.csv>`", "Usage: `/doctor <path.csv>`"))
	}
	rawIn := map[string]any{"path": target}
	locs := []acp.ToolCallLocation{{Path: target}}
	return s.runToolCall(ctx, sess, "yure_doctor", "yure doctor "+filepath.Base(target), acp.ToolKindRead, rawIn, locs, func(_ context.Context) (toolOutput, error) {
		rep, err := doctor.InspectCSV(target)
		if err != nil {
			return toolOutput{}, err
		}
		okCount, warnCount, errCount := 0, 0, 0
		for _, f := range rep.Findings {
			switch f.Severity {
			case doctor.SeverityOK:
				okCount++
			case doctor.SeverityWarn:
				warnCount++
			case doctor.SeverityError:
				errCount++
			}
		}
		summary := fmt.Sprintf(
			s.tr(
				"**診断サマリー**: OK `%d` / WARN `%d` / ERROR `%d`（約 `%.1f fps`）",
				"**Diagnostic Summary**: OK `%d` / WARN `%d` / ERROR `%d` (~`%.1f fps`)",
			),
			okCount, warnCount, errCount, rep.EstFPS)
		return toolOutput{
			markdown: codeFence("text", rep.Format()) + "\n\n" + summary,
			rawOutput: map[string]any{
				"path": target, "rows": rep.Rows, "cols": rep.Cols,
				"est_fps": rep.EstFPS, "errors": errCount, "warnings": warnCount,
			},
		}, nil
	})
}

func (s *Server) handleModelCommand(ctx context.Context, sess *sessionState) error {
	return s.runToolCall(ctx, sess, "yure_model_status", "Check local edama-yure & llama-server status", acp.ToolKindRead, map[string]any{}, nil, func(callCtx context.Context) (toolOutput, error) {
		cacheDir, cacheErr := ai.DefaultModelDir()
		if cacheErr != nil {
			cacheDir = "(error: " + cacheErr.Error() + ")"
		}
		modelLine := "(not found) — run `yure model pull --url <gguf-url>`"
		if mp, err := ai.ResolveModelPath(s.opts.AutoClientOpts.ModelPath); err == nil {
			if info, statErr := os.Stat(mp); statErr == nil {
				modelLine = fmt.Sprintf("`%s` (%.1f MiB)", mp, float64(info.Size())/(1024*1024))
			} else {
				modelLine = "`" + mp + "`"
			}
		}
		serverLine := "(not found) — install `llama.cpp`"
		if sp, err := ai.ResolveLlamaServer(s.opts.AutoClientOpts.ServerBin); err == nil {
			serverLine = "`" + sp + "`"
		}
		baseURL, note, ready := s.currentLLMInfo(callCtx)
		safeURL := config.SanitizeURL(baseURL)
		connLine := cmp.Or(safeURL, "(not connected)")
		if note != "" {
			connLine += " — " + note
		}
		var md string
		if s.isEN() {
			md = fmt.Sprintf(
				"### yure Local Model Status\n\n- **Model**: %s\n- **llama-server**: %s\n- **Cache dir**: `%s`\n- **LLM connection**: %s\n- **LLM ready**: `%t`\n- **Auto-start**: `%t`",
				modelLine, serverLine, cacheDir, connLine, ready, !s.opts.AutoClientOpts.NoAutoLLM,
			)
		} else {
			md = fmt.Sprintf(
				"### yure ローカルモデル状態\n\n- **Model**: %s\n- **llama-server**: %s\n- **Cache dir**: `%s`\n- **LLM 接続**: %s\n- **LLM 準備完了**: `%t`\n- **Auto-start**: `%t`",
				modelLine, serverLine, cacheDir, connLine, ready, !s.opts.AutoClientOpts.NoAutoLLM,
			)
		}
		return toolOutput{
			markdown: md,
			rawOutput: map[string]any{
				"cache_dir": cacheDir, "llm_url": safeURL, "llm_ready": ready,
			},
		}, nil
	})
}

func (s *Server) handleNaturalLanguage(ctx context.Context, sess *sessionState, query string) error {
	lens := ai.DetectQueryLens(query)
	plan := ai.FallbackPlan(query)
	toolName := "yure_physics_sim"
	toolTitle := "yure physics simulation & grounded explanation"
	toolKind := acp.ToolKindExecute
	if lens == "" && plan.Action == "explain" {
		toolName = "yure_encyclopedia_rag"
		toolTitle = "OpenOPPAI encyclopedia RAG lookup"
		toolKind = acp.ToolKindSearch
	}
	rawIn := map[string]any{"query": query}
	if lens != "" {
		rawIn[keyLens] = lens
	}

	return s.runToolCall(ctx, sess, toolName, toolTitle, toolKind, rawIn, nil, func(callCtx context.Context) (toolOutput, error) {
		client, err := s.ensureLLM(callCtx)
		if err != nil {
			return toolOutput{}, err
		}
		raw, err := client.AskWithLensLang(callCtx, query, lens, string(s.lang()), true, false)
		if err != nil {
			return toolOutput{}, err
		}
		return toolOutput{
			markdown: formatAskMarkdown(raw, s.isEN()),
			rawOutput: map[string]any{
				"tool": toolName, keyLens: lens,
			},
		}, nil
	})
}

const (
	metricsBannerPrefix  = "─── GROUNDED METRICS "
	ragBannerPrefix      = "─── LOCAL RAG CONTEXT "
	aiAnswerBannerPrefix = "─── yure AI "
)

func formatAskMarkdown(raw string, en bool) string {
	cleaned := strings.TrimSpace(stripANSI(raw))
	if cleaned == "" {
		return ""
	}
	var planLine string
	rest := cleaned
	if strings.HasPrefix(cleaned, "PLAN:") {
		line, after, hasNL := strings.Cut(cleaned, "\n")
		planLine = strings.TrimSpace(line)
		if hasNL {
			rest = strings.TrimSpace(after)
		} else {
			rest = ""
		}
	}

	var sections []string
	if planLine != "" {
		sections = append(sections, "> `"+planLine+"`")
	}

	if visual, metricsBody, tail, hasMetrics := splitAskSections(rest); hasMetrics {
		if visual != "" {
			sections = append(sections, codeFence("text", visual))
		}
		if metricsBody != "" {
			sections = append(sections, "#### Grounded Metrics\n\n"+codeFence("json", metricsBody))
		}
		if tail != "" {
			sections = append(sections, formatExplainTail(tail, en))
		}
		return strings.Join(sections, "\n\n")
	}
	if rest != "" {
		sections = append(sections, formatExplainTail(rest, en))
	}
	return strings.Join(sections, "\n\n")
}

func splitAskSections(s string) (visual, metricsBody, tail string, hasMetrics bool) {
	idx := strings.Index(s, metricsBannerPrefix)
	if idx < 0 {
		return "", "", s, false
	}
	visual = strings.TrimSpace(s[:idx])
	afterBanner := s[idx:]
	_, body, ok := strings.Cut(afterBanner, "\n")
	if !ok {
		return visual, "", "", true
	}
	body = strings.TrimSpace(body)
	for _, marker := range []string{aiAnswerBannerPrefix, ragBannerPrefix} {
		if mIdx := strings.Index(body, marker); mIdx >= 0 {
			return visual, strings.TrimSpace(body[:mIdx]), strings.TrimSpace(body[mIdx:]), true
		}
	}
	if errIdx := strings.Index(body, "[LLM error:"); errIdx >= 0 {
		return visual, strings.TrimSpace(body[:errIdx]), strings.TrimSpace(body[errIdx:]), true
	}
	return visual, body, "", true
}

func formatExplainTail(tail string, en bool) string {
	switch {
	case strings.HasPrefix(tail, aiAnswerBannerPrefix):
		header, body, _ := strings.Cut(tail, "\n")
		heading := "#### yure AI 解説"
		if en {
			heading = "#### yure AI Explanation"
		}
		if strings.Contains(header, "fallback") {
			heading = "#### " + strings.Trim(strings.TrimSpace(header), "─ ")
		}
		return heading + "\n\n" + strings.TrimSpace(body)
	case strings.HasPrefix(tail, ragBannerPrefix):
		header, body, _ := strings.Cut(tail, "\n")
		cleanHeader := strings.Trim(strings.TrimSpace(header), "─ ")
		return "#### " + cleanHeader + "\n\n" + strings.TrimSpace(body)
	default:
		return tail
	}
}
