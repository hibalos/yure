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
	"github.com/hibalos/yure/internal/dataset"
	"github.com/hibalos/yure/internal/doctor"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/tui"
	"github.com/mattn/go-runewidth"
	"golang.org/x/text/unicode/norm"
)

func init() {
	runewidth.DefaultCondition.EastAsianWidth = false
}

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, `yure — 2D TUI biomechanics workbench for soft-tissue motion physics (NatuPy Go port)

	Usage:
  yure fig    --adult [--volume 743.54] [--condition none] [--motion run_fitted] [--view profile|mesh|orbit] [--plane side|front|phase] [--lens ablation|garment|fps|physbone]
  yure lab     [--adult] [--yes] [--no-splash] [--volume 743.54] [--condition none] [--motion run_fitted] [--view profile|mesh|orbit] [--plane side|front|phase] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm]
  yure fold    --adult [--volume 400] [--condition none] [--axis y] [--freq 2.7] [--amp 20]
  yure sweep   --adult [--volume 743.54] [--condition none] [--axis y] [--compare bra|sports|bikini] [--axes x,y,z] [--freqs 1:5.5:0.25] [--amps 1,5,10,20]
  yure doctor  <motion.csv>
  yure ask     --adult [--lens ablation|garment|fps|physbone] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm] "<question>"
  yure model   status|path|pull [--url <url>] [--out <path>] [--model <path>]
  yure dataset --adult [-o train/data] [--seed 42]
  yure acp     [--adult] [--llm-url http://127.0.0.1:8080] [--model <path>] [--no-auto-llm]

Notes:
  • Volumes (mL, one side, discrete 9 values): 100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55
  • Conditions: none, bra, bikini, sports (sports is UNVERIFIED in NatuPy v0.1.0)
  • Views: profile (default, side cross-section Z-Y), mesh (front 19-pt lattice X-Y), orbit (N3 trace/phase)
  • Lenses: ablation (default), garment (NONE|BRA|SPORTS), fps (Native|60|30), physbone (Amp vs Phase)
  • --adult confirms adult-body scope (matching upstream NatuPy). In interactive TTY sessions, one-shot commands prompt if omitted.
  • yure lab starts with an 18+ age gate and NatuPy impulse splash; use --adult --yes to skip the gate or --no-splash to skip the animation.
`)
}

func main() {
	os.Exit(mainCode())
}

const adultConfirmPrompt = "yure simulates adult soft-tissue biomechanics (NatuPy adult=True; model estimate, not direct human measurement).\n" +
	"yure は成人の軟組織モデル（NatuPy adult=True・モデル推定、人体実測ではない）を使用します。\n" +
	"Are you 18 or older? / あなたは 18 歳以上ですか？ [y/N]: "

type cliIO struct {
	in       io.Reader
	out      io.Writer
	err      io.Writer
	isTTY    bool
	useColor bool
}

func isTerminalFile(f *os.File) bool {
	if f == nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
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

func runWithIO(ctx context.Context, argv []string, ioCfg cliIO) error {
	if len(argv) < 1 {
		usage(ioCfg.out)
		return errors.New("missing subcommand")
	}
	cmd := argv[0]
	args := argv[1:]

	switch cmd {
	case "fig":
		return runFig(args, ioCfg)
	case "lab":
		return runLab(ctx, args, ioCfg.err)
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
	case "dataset":
		return runDataset(args, ioCfg)
	case "acp":
		return runACP(ctx, args, ioCfg)
	case "-h", "--help", "help":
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

func runFig(args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("fig", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", physics.CondNone, "support condition (none|bra|bikini|sports)")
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

	viewSet, planeSet := visitedFlags(fs)
	spec, err := render.ResolveView(*viewFlag, *planeFlag, viewSet, planeSet)
	if err != nil {
		return err
	}
	lens, err := render.ParseLens(*lensFlag)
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
	out, err := renderFigLens(*vol, *cond, motion, confirmedAdult, lens, opts)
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

func runLab(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("lab", flag.ContinueOnError)
	fs.SetOutput(stderr)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	yes := fs.Bool("yes", false, "skip TUI age confirmation gate (requires --adult)")
	noSplash := fs.Bool("no-splash", false, "skip physics-driven startup splash animation")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", physics.CondNone, "support condition")
	motionFlag := fs.String("motion", string(physics.MotionRunFitted), "motion preset")
	viewFlag := fs.String("view", string(render.ViewProfile), "view mode (profile|mesh|orbit)")
	planeFlag := fs.String("plane", "", "projection plane (side|front|phase)")
	llmURL := fs.String("llm-url", "", "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", "", "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", false, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *yes && !*adult {
		return errors.New("--yes requires --adult to skip the age confirmation gate")
	}
	viewSet, planeSet := visitedFlags(fs)
	spec, err := render.ResolveView(*viewFlag, *planeFlag, viewSet, planeSet)
	if err != nil {
		return err
	}
	v, err := physics.ValidateVolume(*vol)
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
	return tui.RunLabWithOptions(ctx, tui.LabOptions{
		VolumeML:    v,
		Condition:   c,
		Motion:      motion,
		View:        spec,
		ShowAgeGate: !*yes,
		ShowSplash:  !*noSplash,
		AutoClientOpts: &ai.AutoClientOptions{
			LLMURL:    *llmURL,
			ModelPath: *modelPath,
			NoAutoLLM: *noAutoLLM,
		},
	})
}

func runFold(args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("fold", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 400.0, "volume in mL")
	cond := fs.String("condition", physics.CondNone, "support condition")
	axis := fs.String("axis", "y", "excitation axis (x|y|z)")
	freq := fs.Float64("freq", 2.7, "sine frequency in Hz")
	amp := fs.Float64("amp", 20.0, "acceleration amplitude in m/s^2")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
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

func runSweep(args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", physics.CondNone, "support condition")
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
	axisSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "axis" {
			axisSet = true
		}
	})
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
	if strings.TrimSpace(*compareCond) != "" {
		axes, err := resolveDiffAxes(*axis, *axesSpec, axisSet)
		if err != nil {
			return err
		}
		sd, err := physics.RunSweepDiff(*vol, *cond, *compareCond, confirmedAdult, axes, freqs, amps)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(ioCfg.out, render.SweepDiff(sd, ioCfg.useColor))
		return err
	}
	sm, err := physics.RunSweepMap(*vol, *cond, confirmedAdult, *axis, freqs, amps)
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
	case "-llm-url", "--llm-url", "-lens", "--lens", "-model", "--model":
		return true
	default:
		return false
	}
}

func reorderAskArgs(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			if isAskValueFlag(arg) && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func runAsk(ctx context.Context, args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	lens := fs.String("lens", "", "optional Compare3 lens override (ablation|garment|fps|physbone)")
	llmURL := fs.String("llm-url", "", "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", "", "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", false, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(reorderAskArgs(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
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
		LLMURL:    *llmURL,
		ModelPath: *modelPath,
		NoAutoLLM: *noAutoLLM,
	})
	if err != nil {
		return err
	}
	defer cleanup()
	if note != "" {
		_, _ = fmt.Fprintln(ioCfg.err, note)
	}
	out, err := client.AskWithLens(ctx, query, *lens, confirmedAdult, ioCfg.useColor)
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ioCfg.out, out)
	return err
}

func inferGGUFName(srcURL string) string {
	const fallbackName = "edama-yure-m20-v2.gguf"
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

func modelUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage:
  yure model status [--model <path>]
  yure model path   [--model <path>]
  yure model pull   [--url <url>] [--out <path>]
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
	case "-h", "--help", "help":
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
	cacheDir, cacheErr := ai.DefaultModelDir()
	if cacheErr != nil {
		cacheDir = "(error: " + cacheErr.Error() + ")"
	}
	modelLine := "(not found) — run `yure model pull --url <gguf-url>`"
	if mp, err := ai.ResolveModelPath(*modelFlag); err == nil {
		if info, statErr := os.Stat(mp); statErr == nil {
			modelLine = fmt.Sprintf("%s (%.1f MiB)", mp, float64(info.Size())/(1024*1024))
		} else {
			modelLine = mp
		}
	}
	serverLine := "(not found) — install llama.cpp"
	if sp, err := ai.ResolveLlamaServer(""); err == nil {
		serverLine = sp
	}
	_, err := fmt.Fprintf(stdout, "Model       : %s\nllama-server: %s\nCache dir   : %s\n", modelLine, serverLine, cacheDir)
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
	mp, err := ai.ResolveModelPath(*modelFlag)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, mp)
	return err
}

func runModelPull(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("model pull", flag.ContinueOnError)
	fs.SetOutput(stderr)
	urlFlag := fs.String("url", "", "HTTP(S) URL to edama-yure GGUF (or set YURE_MODEL_URL)")
	outFlag := fs.String("out", "", "destination path for downloaded GGUF")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	srcURL := strings.TrimSpace(*urlFlag)
	if srcURL == "" {
		srcURL = strings.TrimSpace(os.Getenv("YURE_MODEL_URL"))
	}
	if srcURL == "" {
		_, _ = fmt.Fprintln(stderr, "Usage: yure model pull --url <https://.../edama-yure-m20-v2.gguf> [--out <path>]")
		_, _ = fmt.Fprintln(stderr, "Or set YURE_MODEL_URL environment variable.")
		return errors.New("missing model URL (--url or YURE_MODEL_URL)")
	}
	dstPath := strings.TrimSpace(*outFlag)
	if dstPath == "" {
		cacheDir, err := ai.DefaultModelDir()
		if err != nil {
			return err
		}
		dstPath = filepath.Join(cacheDir, inferGGUFName(srcURL))
	}
	if err := ai.PullModel(ctx, srcURL, dstPath, stderr); err != nil {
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

func runACP(ctx context.Context, args []string, ioCfg cliIO) error {
	fs := flag.NewFlagSet("acp", flag.ContinueOnError)
	fs.SetOutput(ioCfg.err)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	llmURL := fs.String("llm-url", "", "local llama-server base URL (default http://127.0.0.1:8080)")
	modelPath := fs.String("model", "", "explicit local edama-yure GGUF model path")
	noAutoLLM := fs.Bool("no-auto-llm", false, "disable automatic llama-server sidecar startup")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	in := ioCfg.in
	if in == nil {
		in = os.Stdin
	}
	return acpserver.Run(ctx, in, ioCfg.out, acpserver.Options{
		Adult: *adult,
		AutoClientOpts: ai.AutoClientOptions{
			LLMURL:    *llmURL,
			ModelPath: *modelPath,
			NoAutoLLM: *noAutoLLM,
			Stderr:    ioCfg.err,
		},
		Stderr:  ioCfg.err,
		Version: acpserver.DefaultVersion,
	})
}
