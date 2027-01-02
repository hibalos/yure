// Command yure is a 2D TUI biomechanics workbench for soft-tissue motion physics (NatuPy Go port).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hibalos/yure/internal/acpserver"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/dataset"
	"github.com/hibalos/yure/internal/doctor"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/tui"
	"github.com/hibalos/yure/internal/updater"
	"github.com/mattn/go-runewidth"
	"golang.org/x/term"
	"golang.org/x/text/unicode/norm"
)

func init() {
	runewidth.DefaultCondition.EastAsianWidth = false
}

// version is overridden at release build time via -ldflags "-X main.version=vX.Y.Z".
var version = "v0.1.1"

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, `yure — 2D TUI biomechanics workbench for soft-tissue motion physics (NatuPy Go port)

Usage:
  yure         [lab flags...]   (launch interactive 2D TUI workbench; same as "yure lab")
  yure fig     --adult [--lang auto|ja|en] [--volume 743.54] [--condition none] [--motion run_fitted] [--view profile|mesh|orbit] [--plane side|front|phase] [--lens ablation|garment|fps|physbone]
  yure lab     [--adult] [--yes] [--no-splash] [--lang auto|ja|en] [--volume 743.54] [--condition none] [--motion run_fitted] [--view profile|mesh|orbit] [--plane side|front|phase] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm]
  yure fold    --adult [--lang auto|ja|en] [--volume 743.54] [--condition none] [--axis y] [--freq 2.7] [--amp 20]
  yure sweep   --adult [--lang auto|ja|en] [--volume 743.54] [--condition none] [--axis y] [--compare bra|sports|bikini] [--axes x,y,z] [--freqs 1:5.5:0.25] [--amps 1,5,10,15,20]
  yure doctor  <motion.csv>
  yure ask     --adult [--lang auto|ja|en] [--lens ablation|garment|fps|physbone] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm] "<question>"
  yure model   status|path|pull [--url <url>] [--sha256 <hex>] [--out <path>] [--model <path>]
  yure config  show|path|set <key> <value>
  yure dataset --adult [-o train/data] [--seed 42]
  yure acp     [--adult] [--lang auto|ja|en] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm]
  yure update  [--check] [--version vX.Y.Z]
  yure version | --version | -v

Notes:
  • Volumes (mL, one side): 100.0–984.55 (discrete FEM-anchored: 100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55; intermediate values are [INTERPOLATED])
  • Conditions: none, bra, bikini, sports (sports is UNVERIFIED in NatuPy v0.1.0)
  • Views: profile (default, side cross-section Z-Y), mesh (front 19-pt lattice X-Y), orbit (N3 trace/phase)
  • Lenses: ablation (default), garment (NONE|BRA|SPORTS), fps (Native|60|30), physbone (Amp vs Phase)
  • Language: --lang auto|ja|en > YURE_LANG > ~/.config/yure/config.toml > OS locale (LC_ALL/LC_MESSAGES/LANG)
  • --adult confirms adult-body scope (matching upstream NatuPy). In interactive TTY sessions, one-shot commands prompt if omitted.
  • yure lab starts with an 18+ age gate and NatuPy impulse splash; use --adult --yes to skip the gate or --no-splash to skip the animation.
`)
}

func main() {
	os.Exit(mainCode())
}

const (
	flagHelp = "--help"
	cmdHelp  = "help"

	adultConfirmPrompt = "yure simulates adult soft-tissue biomechanics (NatuPy adult=True; model estimate, not direct human measurement).\n" +
		"yure は成人の軟組織モデル（NatuPy adult=True・モデル推定、人体実測ではない）を使用します。\n" +
		"Are you 18 or older? / あなたは 18 歳以上ですか？ [y/N]: "
)

type cliIO struct {
	in          io.Reader
	out         io.Writer
	err         io.Writer
	isTTY       bool
	useColor    bool
	langFlag    string
	runLabFn    func(context.Context, tui.LabOptions) error
	updaterOpts *updater.Options
}

func isTerminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	fd := f.Fd()
	if fd > math.MaxInt {
		return false
	}
	return term.IsTerminal(int(fd))
}

func rejectExtraArgs(fs *flag.FlagSet) error {
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected extra arguments: %v", fs.Args())
	}
	return nil
}

func confirmAdultInteractive(stdin io.Reader, stderr io.Writer, isTTY bool) error {
	if !isTTY || stdin == nil {
		return physics.ErrNotAdult
	}
	if stderr != nil {
		_, _ = fmt.Fprint(stderr, adultConfirmPrompt)
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return physics.ErrNotAdult
	}
	ans := strings.ToLower(strings.TrimSpace(norm.NFC.String(line)))
	if ans == "y" || ans == "yes" || ans == "ｙ" || ans == "はい" {
		return nil
	}
	return physics.ErrNotAdult
}

func resolveAdult(adultFlag bool, ioCfg cliIO) (bool, error) {
	if adultFlag {
		return true, nil
	}
	if err := confirmAdultInteractive(ioCfg.in, ioCfg.err, ioCfg.isTTY); err != nil {
		return false, err
	}
	return true, nil
}

func mainCode() int {
	updater.CleanupOldBinary()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ioCfg := cliIO{
		in:       os.Stdin,
		out:      os.Stdout,
		err:      os.Stderr,
		isTTY:    isTerminalFile(os.Stdin),
		useColor: !render.NoColor(),
	}
	if err := runWithIO(ctx, os.Args[1:], ioCfg); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func run(ctx context.Context, argv []string, stdout, stderr io.Writer, useColor bool) error {
	return runWithIO(ctx, argv, cliIO{
		out:      stdout,
		err:      stderr,
		useColor: useColor,
	})
}

func extractGlobalLang(argv []string) (lang string, rest []string, err error) {
	i := 0
	for i < len(argv) {
		arg := argv[i]
		if arg == "--lang" || arg == "-lang" {
			if i+1 >= len(argv) {
				return "", nil, errors.New("missing value for --lang (expected auto|ja|en)")
			}
			v, vErr := config.ValidateLangSetting(argv[i+1])
			if vErr != nil {
				return "", nil, vErr
			}
			lang = v
			i += 2
			continue
		}
		if raw, ok := strings.CutPrefix(arg, "--lang="); ok {
			v, vErr := config.ValidateLangSetting(raw)
			if vErr != nil {
				return "", nil, vErr
			}
			lang = v
			i++
			continue
		}
		if raw, ok := strings.CutPrefix(arg, "-lang="); ok {
			v, vErr := config.ValidateLangSetting(raw)
			if vErr != nil {
				return "", nil, vErr
			}
			lang = v
			i++
			continue
		}
		break
	}
	return lang, argv[i:], nil
}

func loadRuntimeConfig() (config.Config, string, error) {
	path, err := config.DefaultPath()
	if err != nil {
		return config.Default(), "", err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return config.Default(), path, err
	}
	return cfg, path, nil
}

func visitedMap(fs *flag.FlagSet) map[string]bool {
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) {
		seen[f.Name] = true
	})
	return seen
}

func resolveEffectiveLang(subFlag, globalFlag string) (string, error) {
	if strings.TrimSpace(subFlag) != "" {
		return config.ValidateLangSetting(subFlag)
	}
	return globalFlag, nil
}

func runWithIO(ctx context.Context, argv []string, ioCfg cliIO) error {
	langFlag, rest, err := extractGlobalLang(argv)
	if err != nil {
		return err
	}
	if langFlag != "" {
		ioCfg.langFlag = langFlag
	}
	if len(rest) < 1 {
		return runLab(ctx, nil, ioCfg)
	}
	cmd := rest[0]
	args := rest[1:]
	if strings.HasPrefix(cmd, "-") && cmd != "-h" && cmd != flagHelp && cmd != "-v" && cmd != "--version" {
		return runLab(ctx, rest, ioCfg)
	}
	return dispatchCommand(ctx, cmd, args, ioCfg)
}

func runVersion(args []string, ioCfg cliIO) error {
	if len(args) > 0 {
		if isHelpArg(args[0]) {
			usage(ioCfg.out)
			return nil
		}
		return fmt.Errorf("unexpected extra arguments: %v", args)
	}
	_, err := fmt.Fprintf(ioCfg.out, "yure %s\n", version)
	return err
}

func dispatchCommand(ctx context.Context, cmd string, args []string, ioCfg cliIO) error {
	switch cmd {
	case "fig":
		return runFig(args, ioCfg)
	case "lab":
		return runLab(ctx, args, ioCfg)
	case "fold":
		return runFold(args, ioCfg)
	case "sweep":
		return runSweep(args, ioCfg)
	case "doctor":
		return runDoctor(args, ioCfg.out, ioCfg.err)
	case "ask":
		return runAsk(ctx, args, ioCfg)
	case "model":
		return runModel(ctx, args, ioCfg.out, ioCfg.err)
	case "config":
		return runConfig(args, ioCfg)
	case "dataset":
		return runDataset(args, ioCfg)
	case "acp":
		return runACP(ctx, args, ioCfg)
	case "update":
		return runUpdate(ctx, args, ioCfg)
	case "-v", "--version", "version":
		return runVersion(args, ioCfg)
	case "-h", flagHelp, cmdHelp:
		usage(ioCfg.out)
		return nil
	default:
		_, _ = fmt.Fprintf(ioCfg.err, "unknown command: %s\n\n", cmd)
		usage(ioCfg.err)
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func visitedFlags(fs *flag.FlagSet) (viewSet, planeSet bool) {
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "view":
			viewSet = true
		case "plane":
			planeSet = true
		}
	})
	return viewSet, planeSet
}

func resolveFlagEnvConfig(flagVal string, flagSet bool, envKey, cfgVal string) string {
	if flagSet {
		return strings.TrimSpace(flagVal)
	}
	if envVal := strings.TrimSpace(os.Getenv(envKey)); envVal != "" {
		return envVal
	}
	return strings.TrimSpace(cfgVal)
}

func isHelpArg(s string) bool {
	return s == "-h" || s == flagHelp || s == cmdHelp
}

func runFig(args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("fig", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	vol := fs.Float64("volume", defCfg.DefaultVolume, "volume in mL (100.0–984.55)")
	cond := fs.String("condition", defCfg.DefaultCondition, "support condition (none|bra|bikini|sports)")
	motionFlag := fs.String("motion", string(physics.MotionRunFitted), "motion preset (run_fitted|run_unseen|dance|sine_y)")
	viewFlag := fs.String("view", string(render.ViewProfile), "view mode (profile|mesh|orbit)")
	planeFlag := fs.String("plane", "", "projection plane (side|front|phase)")
	lensFlag := fs.String("lens", string(render.LensAblation), "comparison lens (ablation|garment|fps|physbone)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	if !seen["volume"] {
		*vol = cfg.DefaultVolume
	}
	if !seen["condition"] {
		*cond = cfg.DefaultCondition
	}
	if _, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag); err != nil {
		return err
	}

	viewSet, planeSet := visitedFlags(fs)
	spec, err := render.ResolveView(*viewFlag, *planeFlag, viewSet, planeSet)
	if err != nil {
		return err
	}
	lens, err := render.ParseLens(*lensFlag)
	if err != nil {
		return err
	}
	c, err := physics.NormalizeCondition(*cond)
	if err != nil {
		return err
	}
	motion, err := physics.ValidateMotionPreset(*motionFlag)
	if err != nil {
		return err
	}
	confirmedAdult, err := resolveAdult(*adult, ioCfg)
	if err != nil {
		return err
	}
	opts := render.FigureOptions{
		View:     spec,
		Cursor:   -1,
		ColW:     24,
		ColH:     12,
		UseColor: ioCfg.useColor,
	}
	out, err := renderFigLens(*vol, c, motion, confirmedAdult, lens, opts)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ioCfg.out, out)
	return err
}

func renderFigLens(vol float64, cond string, motion physics.MotionPreset, adult bool, lens render.LensMode, opts render.FigureOptions) (string, error) {
	switch lens {
	case render.LensGarment:
		res, err := physics.SimulateGarmentComparison(vol, motion, adult)
		if err != nil {
			return "", err
		}
		return render.FigureGarment(res, opts), nil
	case render.LensFPS:
		res, err := physics.SimulateFPSComparison(vol, cond, motion, adult)
		if err != nil {
			return "", err
		}
		return render.FigureFPS(res, opts), nil
	case render.LensPhysBone:
		res, err := physics.SimulatePhysBoneComparison(vol, cond, motion, adult)
		if err != nil {
			return "", err
		}
		return render.FigurePhysBone(res, opts), nil
	case render.LensAblation:
		act, err := physics.SimulatePreset(physics.Options{
			VolumeML:  vol,
			Condition: cond,
			Adult:     adult,
		}, motion)
		if err != nil {
			return "", err
		}
		tw, err := physics.SimulatePreset(physics.Options{
			VolumeML:  vol,
			Condition: cond,
			Adult:     adult,
			Parts:     new(physics.LinearTwinParts()),
		}, motion)
		if err != nil {
			return "", err
		}
		return render.Figure(act, tw, opts), nil
	default:
		return "", fmt.Errorf("invalid --lens %q", lens)
	}
}

func runLab(ctx context.Context, args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("lab", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	yes := fs.Bool("yes", false, "skip TUI age confirmation gate (requires --adult)")
	noSplash := fs.Bool("no-splash", false, "skip physics-driven startup splash animation")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	vol := fs.Float64("volume", defCfg.DefaultVolume, "volume in mL (100.0–984.55)")
	cond := fs.String("condition", defCfg.DefaultCondition, "support condition")
	motionFlag := fs.String("motion", string(physics.MotionRunFitted), "motion preset")
	viewFlag := fs.String("view", string(render.ViewProfile), "view mode (profile|mesh|orbit)")
	planeFlag := fs.String("plane", "", "projection plane (side|front|phase)")
	llmURL := fs.String("llm-url", defCfg.LLMURL, "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", defCfg.Model, "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", !defCfg.AutoLLM, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	cfg, cfgPath, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	if !seen["volume"] {
		*vol = cfg.DefaultVolume
	}
	if !seen["condition"] {
		*cond = cfg.DefaultCondition
	}
	effLLMURL := resolveFlagEnvConfig(*llmURL, seen["llm-url"], "YURE_LLM_URL", cfg.LLMURL)
	effModel := resolveFlagEnvConfig(*modelPath, seen["model"], "YURE_MODEL", cfg.Model)
	effNoAutoLLM := resolveNoAutoLLM(*noAutoLLM, seen["no-auto-llm"], cfg.AutoLLM)
	if *yes && !*adult {
		return errors.New("--yes requires --adult to skip the age confirmation gate")
	}
	effLang, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag)
	if err != nil {
		return err
	}
	opts, err := buildLabOptions(*vol, *cond, *motionFlag, *viewFlag, *planeFlag, seen, cfg, cfgPath, effLang, *noSplash, effLLMURL, effModel, effNoAutoLLM, !*yes)
	if err != nil {
		return err
	}
	if ioCfg.runLabFn != nil {
		return ioCfg.runLabFn(ctx, opts)
	}
	if !ioCfg.isTTY {
		return errors.New("interactive TUI requires a terminal (TTY) on stdin; run 'yure --help' for non-interactive commands")
	}
	return tui.RunLabWithOptions(ctx, opts)
}

func resolveNoAutoLLM(flagVal, flagSet, cfgAutoLLM bool) bool {
	if flagSet {
		return flagVal
	}
	return !cfgAutoLLM
}

func buildLabOptions(
	vol float64,
	cond, motionFlag, viewFlag, planeFlag string,
	seen map[string]bool,
	cfg config.Config,
	cfgPath, effLang string,
	noSplash bool,
	effLLMURL, effModel string,
	effNoAutoLLM, showAgeGate bool,
) (tui.LabOptions, error) {
	spec, err := render.ResolveView(viewFlag, planeFlag, seen["view"], seen["plane"])
	if err != nil {
		return tui.LabOptions{}, err
	}
	v, err := physics.ValidateVolume(vol)
	if err != nil {
		return tui.LabOptions{}, err
	}
	c, err := physics.NormalizeCondition(cond)
	if err != nil {
		return tui.LabOptions{}, err
	}
	motion, err := physics.ValidateMotionPreset(motionFlag)
	if err != nil {
		return tui.LabOptions{}, err
	}
	showSplash := cfg.Splash
	if seen["no-splash"] {
		showSplash = !noSplash
	}
	return tui.LabOptions{
		VolumeML:       v,
		Condition:      c,
		Motion:         motion,
		View:           spec,
		Lang:           config.ResolveLangFromEnv(effLang, cfg),
		ConfigPath:     cfgPath,
		CurrentVersion: version,
		AutoUpdate:     cfg.AutoUpdate,
		ShowAgeGate:    showAgeGate,
		ShowSplash:     showSplash,
		AutoClientOpts: &ai.AutoClientOptions{
			LLMURL:    effLLMURL,
			ModelPath: effModel,
			NoAutoLLM: effNoAutoLLM,
		},
	}, nil
}

func runFold(args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("fold", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	vol := fs.Float64("volume", defCfg.DefaultVolume, "volume in mL (100.0–984.55)")
	cond := fs.String("condition", defCfg.DefaultCondition, "support condition")
	axis := fs.String("axis", "y", "excitation axis (x|y|z)")
	freq := fs.Float64("freq", 2.7, "sine frequency in Hz")
	amp := fs.Float64("amp", 20.0, "acceleration amplitude in m/s^2")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	if !seen["volume"] {
		*vol = cfg.DefaultVolume
	}
	if !seen["condition"] {
		*cond = cfg.DefaultCondition
	}
	if _, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag); err != nil {
		return err
	}
	confirmedAdult, err := resolveAdult(*adult, ioCfg)
	if err != nil {
		return err
	}
	res, err := physics.RunFoldExperiment(*vol, *cond, confirmedAdult, *axis, *amp, *freq)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ioCfg.out, render.Fold(res, 58, 11, ioCfg.useColor))
	return err
}

const maxRangePoints = 200

func parseFiniteFloat(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid finite float %q", s)
	}
	return v, nil
}

func parseColonRange(spec string, parts []string) ([]float64, error) {
	start, err1 := parseFiniteFloat(parts[0])
	end, err2 := parseFiniteFloat(parts[1])
	step, err3 := parseFiniteFloat(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || step <= 0 || end < start {
		return nil, fmt.Errorf("invalid range %q (expected finite start:end:step with step > 0)", spec)
	}
	span := (end - start) / step
	if math.IsNaN(span) || math.IsInf(span, 0) || span > float64(maxRangePoints) {
		return nil, fmt.Errorf("range %q exceeds maximum %d points", spec, maxRangePoints)
	}
	count := int(math.Floor(span+1e-9)) + 1
	if count <= 0 || count > maxRangePoints {
		return nil, fmt.Errorf("range %q exceeds maximum %d points", spec, maxRangePoints)
	}
	out := make([]float64, count)
	for i := range count {
		out[i] = start + float64(i)*step
	}
	return out, nil
}

func parseRange(spec string) ([]float64, error) {
	if strings.TrimSpace(spec) == "" {
		return nil, errors.New("range specification must not be empty")
	}
	parts := strings.Split(spec, ":")
	if len(parts) == 3 {
		return parseColonRange(spec, parts)
	}
	var out []float64
	for s := range strings.SplitSeq(spec, ",") {
		v, err := parseFiniteFloat(s)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if len(out) > maxRangePoints {
			return nil, fmt.Errorf("list exceeds maximum %d points", maxRangePoints)
		}
	}
	return out, nil
}

func parseAxesList(spec string) ([]string, error) {
	var out []string
	for raw := range strings.SplitSeq(spec, ",") {
		ax, err := physics.ValidateAxis(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, ax)
	}
	if len(out) == 0 {
		return nil, errors.New("axes list must not be empty")
	}
	return out, nil
}

func resolveDiffAxes(axis, axesSpec string, axisSet bool) ([]string, error) {
	if strings.TrimSpace(axesSpec) != "" {
		return parseAxesList(axesSpec)
	}
	if axisSet {
		return []string{axis}, nil
	}
	return []string{"x", "y", "z"}, nil
}

func validateSweepAxesFlag(seenAxes bool, axesSpec, compareCond string) error {
	if !seenAxes && strings.TrimSpace(axesSpec) == "" {
		return nil
	}
	if _, err := parseAxesList(axesSpec); err != nil {
		return err
	}
	if strings.TrimSpace(compareCond) == "" {
		return errors.New("--axes requires --compare <condition>")
	}
	return nil
}

func runSweep(args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	vol := fs.Float64("volume", defCfg.DefaultVolume, "volume in mL (100.0–984.55)")
	cond := fs.String("condition", defCfg.DefaultCondition, "support condition")
	axis := fs.String("axis", "y", "excitation axis (x|y|z)")
	compareCond := fs.String("compare", "", "compare condition (none|bra|bikini|sports) for axis suppression heatmap")
	axesSpec := fs.String("axes", "", "comma-separated axes for --compare (e.g. x,y,z)")
	freqSpec := fs.String("freqs", "1.0:5.5:0.25", "frequencies start:end:step or comma list")
	ampSpec := fs.String("amps", "1,5,10,15,20", "amplitudes m/s^2 comma list or start:end:step")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	if !seen["volume"] {
		*vol = cfg.DefaultVolume
	}
	if !seen["condition"] {
		*cond = cfg.DefaultCondition
	}
	if _, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag); err != nil {
		return err
	}
	if err := validateSweepAxesFlag(seen["axes"], *axesSpec, *compareCond); err != nil {
		return err
	}
	freqs, err := parseRange(*freqSpec)
	if err != nil {
		return err
	}
	amps, err := parseRange(*ampSpec)
	if err != nil {
		return err
	}
	confirmedAdult, err := resolveAdult(*adult, ioCfg)
	if err != nil {
		return err
	}
	return executeSweep(*vol, *cond, *compareCond, *axis, *axesSpec, confirmedAdult, seen["axis"], freqs, amps, ioCfg)
}

func executeSweep(vol float64, cond, compareCond, axis, axesSpec string, adult, axisSet bool, freqs, amps []float64, ioCfg cliIO) error {
	if strings.TrimSpace(compareCond) != "" {
		axes, err := resolveDiffAxes(axis, axesSpec, axisSet)
		if err != nil {
			return err
		}
		sd, err := physics.RunSweepDiff(vol, cond, compareCond, adult, axes, freqs, amps)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(ioCfg.out, render.SweepDiff(sd, ioCfg.useColor))
		return err
	}
	sm, err := physics.RunSweepMap(vol, cond, adult, axis, freqs, amps)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ioCfg.out, render.Sweep(sm, ioCfg.useColor))
	return err
}

func runDoctor(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: yure doctor <motion.csv>")
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: yure doctor <motion.csv>")
	}
	rep, err := doctor.InspectCSV(fs.Arg(0))
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(stdout, rep.Format()); err != nil {
		return err
	}
	if rep.HasErrors() {
		return errors.New("doctor reported one or more errors")
	}
	return nil
}

func isAskValueFlag(arg string) bool {
	switch arg {
	case "-llm-url", "--llm-url", "-lens", "--lens", "-model", "--model", "-lang", "--lang":
		return true
	default:
		return false
	}
}

func isNegativeNumberToken(arg string) bool {
	return len(arg) >= 2 && arg[0] == '-' && arg[1] >= '0' && arg[1] <= '9'
}

func reorderAskArgs(args []string) []string {
	var flags, positional []string
	hadDoubleDash := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			hadDoubleDash = true
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" && !isNegativeNumberToken(arg) {
			flags = append(flags, arg)
			if isAskValueFlag(arg) && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	if len(positional) > 0 && (hadDoubleDash || strings.HasPrefix(positional[0], "-")) {
		flags = append(flags, "--")
	}
	return append(flags, positional...)
}

func runAsk(ctx context.Context, args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	lens := fs.String("lens", "", "optional Compare3 lens override (ablation|garment|fps|physbone)")
	llmURL := fs.String("llm-url", defCfg.LLMURL, "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", defCfg.Model, "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", !defCfg.AutoLLM, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(reorderAskArgs(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	effLLMURL := resolveFlagEnvConfig(*llmURL, seen["llm-url"], "YURE_LLM_URL", cfg.LLMURL)
	effModel := resolveFlagEnvConfig(*modelPath, seen["model"], "YURE_MODEL", cfg.Model)
	effNoAutoLLM := !cfg.AutoLLM
	if seen["no-auto-llm"] {
		effNoAutoLLM = *noAutoLLM
	}
	effLang, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag)
	if err != nil {
		return err
	}
	resolvedLang := config.ResolveLangFromEnv(effLang, cfg)
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return errors.New("usage: yure ask --adult \"<question>\"")
	}
	confirmedAdult, err := resolveAdult(*adult, ioCfg)
	if err != nil {
		return err
	}
	if *lens != "" {
		if _, err := render.ParseLens(*lens); err != nil {
			return err
		}
	}
	client, cleanup, note, err := ai.EnsureClient(ctx, ai.AutoClientOptions{
		LLMURL:    effLLMURL,
		ModelPath: effModel,
		NoAutoLLM: effNoAutoLLM,
	})
	if err != nil {
		return err
	}
	defer cleanup()
	if note != "" {
		_, _ = fmt.Fprintln(ioCfg.err, note)
	}
	client.Lang = string(resolvedLang)
	out, err := client.AskWithLensLang(ctx, query, *lens, string(resolvedLang), confirmedAdult, ioCfg.useColor)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ioCfg.out, out)
	return err
}

func inferGGUFName(srcURL string) string {
	const fallbackName = ai.DefaultModelFilename
	parsed, err := url.Parse(srcURL)
	if err != nil {
		return fallbackName
	}
	base := path.Base(parsed.Path)
	if base == "" || base == "/" || base == "." || !strings.HasSuffix(strings.ToLower(base), ".gguf") {
		return fallbackName
	}
	return base
}

func resolveModelPullSource(urlFlag, envURL, shaFlag string) (srcURL, expectedSHA string) {
	srcURL = strings.TrimSpace(urlFlag)
	if srcURL == "" {
		srcURL = strings.TrimSpace(envURL)
	}
	if srcURL == "" {
		srcURL = ai.DefaultModelURL
	}
	expectedSHA = strings.TrimSpace(shaFlag)
	if expectedSHA == "" && srcURL == ai.DefaultModelURL {
		expectedSHA = ai.DefaultModelSHA256
	}
	return srcURL, expectedSHA
}

func modelUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage:
  yure model status [--model <path>]
  yure model path   [--model <path>]
  yure model pull   [--url <url>] [--sha256 <hex>] [--out <path>]

When --url and YURE_MODEL_URL are omitted, pull downloads the official
edama-yure-m20-v2.gguf model and verifies its pinned SHA-256 digest.
`)
}

func runModel(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		modelUsage(stderr)
		return errors.New("usage: yure model status|path|pull")
	}
	switch args[0] {
	case "status":
		return runModelStatus(args[1:], stdout, stderr)
	case "path":
		return runModelPath(args[1:], stdout, stderr)
	case "pull":
		return runModelPull(ctx, args[1:], stdout, stderr)
	case "-h", flagHelp, cmdHelp:
		modelUsage(stdout)
		return nil
	default:
		modelUsage(stderr)
		return fmt.Errorf("unknown model subcommand: %s", args[0])
	}
}

func runModelStatus(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("model status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	modelFlag := fs.String("model", "", "explicit GGUF model path")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	effModel := resolveFlagEnvConfig(*modelFlag, seen["model"], "YURE_MODEL", cfg.Model)
	cacheDir, cacheErr := ai.DefaultModelDir()
	if cacheErr != nil {
		cacheDir = "(error: " + cacheErr.Error() + ")"
	}
	runtimeDir, rtErr := ai.DefaultRuntimeDir()
	if rtErr != nil {
		runtimeDir = "(error: " + rtErr.Error() + ")"
	}
	cachedServerPath, cachedSrvErr := ai.DefaultRuntimeServerPath()
	modelLine := "(not found) — run `yure model pull`"
	if mp, err := ai.ResolveModelPath(effModel); err == nil {
		if info, statErr := os.Stat(mp); statErr == nil {
			modelLine = fmt.Sprintf("%s (%.1f MiB)", mp, float64(info.Size())/(1024*1024))
		} else {
			modelLine = mp
		}
	}
	serverLine := "(not found) — install llama.cpp or use the TUI install button"
	if sp, err := ai.ResolveLlamaServer(""); err == nil {
		serverLine = sp
		if cachedSrvErr == nil && filepath.Clean(sp) == filepath.Clean(cachedServerPath) {
			serverLine += " (cached runtime)"
		}
	}
	_, err = fmt.Fprintf(stdout, "Model       : %s\nllama-server: %s\nCache dir   : %s\nRuntime dir : %s\n", modelLine, serverLine, cacheDir, runtimeDir)
	return err
}

func runModelPath(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("model path", flag.ContinueOnError)
	fs.SetOutput(stderr)
	modelFlag := fs.String("model", "", "explicit GGUF model path")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	effModel := resolveFlagEnvConfig(*modelFlag, seen["model"], "YURE_MODEL", cfg.Model)
	mp, err := ai.ResolveModelPath(effModel)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, mp)
	return err
}

func runModelPull(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("model pull", flag.ContinueOnError)
	fs.SetOutput(stderr)
	urlFlag := fs.String("url", "", "HTTP(S) URL to edama-yure GGUF (defaults to official release; or set YURE_MODEL_URL)")
	shaFlag := fs.String("sha256", "", "expected SHA-256 hex digest (defaults to official pinned digest)")
	outFlag := fs.String("out", "", "destination path for downloaded GGUF")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	srcURL, expectedSHA := resolveModelPullSource(*urlFlag, os.Getenv("YURE_MODEL_URL"), *shaFlag)
	dstPath := strings.TrimSpace(*outFlag)
	if dstPath == "" {
		cacheDir, err := ai.DefaultModelDir()
		if err != nil {
			return err
		}
		dstPath = filepath.Join(cacheDir, inferGGUFName(srcURL))
	}
	if err := ai.PullModelWithOptions(ctx, srcURL, dstPath, ai.PullModelOptions{
		ExpectedSHA256: expectedSHA,
		ProgressWriter: stderr,
	}); err != nil {
		return err
	}
	info, err := os.Stat(dstPath) //nolint:gosec // user-specified output path for downloaded GGUF
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Downloaded %s (%.1f MiB)\n", dstPath, float64(info.Size())/(1024*1024))
	return err
}

func runDataset(args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("dataset", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	outDir := fs.String("o", "train/data", "output directory for JSONL dataset and manifest")
	seed := fs.Int64("seed", 42, "deterministic PRNG seed")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	confirmedAdult, err := resolveAdult(*adult, ioCfg)
	if err != nil {
		return err
	}
	start := time.Now()
	res, err := dataset.Generate(dataset.Options{
		Seed:  *seed,
		Adult: confirmedAdult,
	})
	if err != nil {
		return err
	}
	if err := dataset.Write(*outDir, res); err != nil {
		return err
	}
	m := res.Manifest
	_, err = fmt.Fprintf(
		ioCfg.out,
		"Generated %d records (train=%d, eval=%d, blind_test=%d) in %dms -> %s\n"+
			"  tasks: lab_control=%d ask_plan=%d grounded_explain=%d openoppai_encyclopedia=%d\n",
		m.Total,
		m.Splits[dataset.SplitTrain],
		m.Splits[dataset.SplitEval],
		m.Splits[dataset.SplitBlindTest],
		time.Since(start).Milliseconds(),
		*outDir,
		m.Tasks[dataset.TaskLabControl],
		m.Tasks[dataset.TaskAskPlan],
		m.Tasks[dataset.TaskGroundedExplain],
		m.Tasks[dataset.TaskEncyclopedia],
	)
	return err
}

func configUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage:
  yure config show
  yure config path
  yure config set <key> <value>

Keys: lang (auto|ja|en), default_volume (100.0–984.55), default_condition (none|bra|bikini|sports),
      splash (true|false), auto_llm (true|false), auto_update (true|false), model (<path>), llm_url (<url>)
`)
}

func runConfigPath(args []string, ioCfg cliIO) error {
	if len(args) > 1 && isHelpArg(args[1]) {
		configUsage(ioCfg.out)
		return nil
	}
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(ioCfg.out, cfgPath)
	return err
}

func runConfigShow(args []string, ioCfg cliIO) error {
	if len(args) > 1 && isHelpArg(args[1]) {
		configUsage(ioCfg.out)
		return nil
	}
	cfg, cfgPath, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	state := "loaded"
	if _, statErr := os.Stat(cfgPath); errors.Is(statErr, os.ErrNotExist) {
		state = "default (not created)"
	}
	effLang := config.ResolveLangFromEnv(ioCfg.langFlag, cfg)
	modelStr := cfg.Model
	if modelStr == "" {
		modelStr = "(unset)"
	}
	urlStr := config.SanitizeURL(cfg.LLMURL)
	if urlStr == "" {
		urlStr = "(unset)"
	}
	_, err = fmt.Fprintf(
		ioCfg.out,
		"path              : %s (%s)\neffective_lang    : %s\nlang              : %s\ndefault_volume    : %s\ndefault_condition : %s\nsplash            : %t\nauto_llm          : %t\nauto_update       : %t\nmodel             : %s\nllm_url           : %s\n",
		cfgPath, state, effLang, cfg.Lang, physics.FormatVolume(cfg.DefaultVolume), cfg.DefaultCondition, cfg.Splash, cfg.AutoLLM, cfg.AutoUpdate, modelStr, urlStr,
	)
	return err
}

func runConfigSet(args []string, ioCfg cliIO) error {
	if len(args) == 2 && isHelpArg(args[1]) {
		configUsage(ioCfg.out)
		return nil
	}
	if len(args) != 3 {
		configUsage(ioCfg.err)
		return errors.New("usage: yure config set <key> <value>")
	}
	cfgPath, err := config.DefaultPath()
	if err != nil {
		return err
	}
	cfg, loadErr := config.Load(cfgPath)
	if loadErr != nil {
		_, _ = fmt.Fprintf(ioCfg.err, "warning: existing config could not be loaded (%v); rebuilding from defaults\n", loadErr)
		cfg = config.Default()
	}
	if err := config.SetKey(&cfg, args[1], args[2]); err != nil {
		return err
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		return err
	}
	_, err = fmt.Fprintf(ioCfg.out, "Set %s = %s (%s)\n", args[1], args[2], cfgPath)
	return err
}

func runConfig(args []string, ioCfg cliIO) error {
	if len(args) < 1 {
		configUsage(ioCfg.err)
		return errors.New("usage: yure config show|path|set <key> <value>")
	}
	switch args[0] {
	case "path":
		return runConfigPath(args, ioCfg)
	case "show":
		return runConfigShow(args, ioCfg)
	case "set":
		return runConfigSet(args, ioCfg)
	case "-h", flagHelp, cmdHelp:
		configUsage(ioCfg.out)
		return nil
	default:
		configUsage(ioCfg.err)
		return fmt.Errorf("unknown config subcommand: %s", args[0])
	}
}

func runACP(ctx context.Context, args []string, ioCfg cliIO) error {
	defCfg := config.Default()
	fs := flag.NewFlagSet("acp", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	langFlag := fs.String("lang", "", "UI language (auto|ja|en)")
	llmURL := fs.String("llm-url", defCfg.LLMURL, "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", defCfg.Model, "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", !defCfg.AutoLLM, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}
	cfg, _, err := loadRuntimeConfig()
	if err != nil {
		return err
	}
	seen := visitedMap(fs)
	effLLMURL := resolveFlagEnvConfig(*llmURL, seen["llm-url"], "YURE_LLM_URL", cfg.LLMURL)
	effModel := resolveFlagEnvConfig(*modelPath, seen["model"], "YURE_MODEL", cfg.Model)
	effNoAutoLLM := !cfg.AutoLLM
	if seen["no-auto-llm"] {
		effNoAutoLLM = *noAutoLLM
	}
	effLang, err := resolveEffectiveLang(*langFlag, ioCfg.langFlag)
	if err != nil {
		return err
	}
	resolvedLang := config.ResolveLangFromEnv(effLang, cfg)
	in := ioCfg.in
	if in == nil {
		in = os.Stdin
	}
	return acpserver.Run(ctx, in, ioCfg.out, acpserver.Options{
		Adult:            *adult,
		Lang:             resolvedLang,
		DefaultVolume:    cfg.DefaultVolume,
		DefaultCondition: cfg.DefaultCondition,
		AutoClientOpts: ai.AutoClientOptions{
			LLMURL:    effLLMURL,
			ModelPath: effModel,
			NoAutoLLM: effNoAutoLLM,
			Stderr:    ioCfg.err,
		},
		Stderr:  ioCfg.err,
		Version: strings.TrimPrefix(version, "v"),
	})
}

func recordUpdateCacheBestEffort(opts updater.Options, latest string) {
	cachePath := strings.TrimSpace(opts.CachePath)
	if cachePath == "" {
		var err error
		cachePath, err = updater.DefaultCachePath()
		if err != nil {
			return
		}
	}
	now := time.Now()
	if opts.Now != nil {
		now = opts.Now()
	}
	_ = updater.RecordCheck(cachePath, now, latest)
}

func formatUpdateError(err error) error {
	if errors.Is(err, updater.ErrNotWritable) {
		return fmt.Errorf("permission denied: cannot overwrite executable directory (%w). If yure was installed via Homebrew or into a root-managed path, update using that package manager or run with appropriate permissions", err)
	}
	return err
}

func applyTargetUpdate(ctx context.Context, ioCfg cliIO, opts updater.Options, target string, checkOnly bool) error {
	if checkOnly {
		if updater.IsSemVer(opts.CurrentVersion) {
			cmpRes, err := updater.CompareVersions(opts.CurrentVersion, target)
			if err == nil && cmpRes >= 0 {
				_, err = fmt.Fprintf(ioCfg.out, "yure %s is already up to date (target %s).\n", opts.CurrentVersion, target)
				return err
			}
		}
		_, err := fmt.Fprintf(ioCfg.out, "Update available: %s -> %s (run 'yure update --version %s' to install)\n", opts.CurrentVersion, target, target)
		return err
	}
	opts.TargetVersion = target
	res, err := updater.SelfUpdate(ctx, opts)
	if err != nil {
		return formatUpdateError(err)
	}
	recordUpdateCacheBestEffort(opts, res.TargetVersion)
	_, err = fmt.Fprintf(ioCfg.out, "Updated yure %s -> %s\n", opts.CurrentVersion, res.TargetVersion)
	return err
}

func runUpdate(ctx context.Context, args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	fs.Usage = func() {
		_, _ = fmt.Fprintln(ioCfg.err, "Usage: yure update [--check] [--version vX.Y.Z]")
		fs.PrintDefaults()
	}
	checkOnly := fs.Bool("check", false, "check for a newer release without modifying the binary")
	targetFlag := fs.String("version", "", "install an explicit release version (vX.Y.Z)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if err := rejectExtraArgs(fs); err != nil {
		return err
	}

	opts := updater.Options{CurrentVersion: version}
	if ioCfg.updaterOpts != nil {
		opts = *ioCfg.updaterOpts
		if strings.TrimSpace(opts.CurrentVersion) == "" {
			opts.CurrentVersion = version
		}
	}

	if strings.TrimSpace(*targetFlag) != "" {
		target, err := updater.NormalizeExplicitVersion(*targetFlag)
		if err != nil {
			return err
		}
		return applyTargetUpdate(ctx, ioCfg, opts, target, *checkOnly)
	}

	latest, err := updater.CheckLatest(ctx, opts)
	if err != nil {
		return err
	}
	recordUpdateCacheBestEffort(opts, latest)
	if !updater.IsSemVer(opts.CurrentVersion) {
		_, err := fmt.Fprintf(ioCfg.out, "Current version %s is not a release build (latest: %s). Run 'yure update --version %s' to install explicitly.\n", opts.CurrentVersion, latest, latest)
		return err
	}
	cmpRes, err := updater.CompareVersions(opts.CurrentVersion, latest)
	if err != nil {
		return err
	}
	if cmpRes >= 0 {
		_, err = fmt.Fprintf(ioCfg.out, "yure %s is already up to date.\n", opts.CurrentVersion)
		return err
	}
	if *checkOnly {
		_, err = fmt.Fprintf(ioCfg.out, "Update available: %s -> %s (run 'yure update' to install)\n", opts.CurrentVersion, latest)
		return err
	}
	opts.TargetVersion = latest
	res, err := updater.SelfUpdate(ctx, opts)
	if err != nil {
		return formatUpdateError(err)
	}
	_, err = fmt.Fprintf(ioCfg.out, "Updated yure %s -> %s\n", opts.CurrentVersion, res.TargetVersion)
	return err
}
