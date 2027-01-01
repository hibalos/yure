package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/doctor"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/tui"
)

func usage() {
	fmt.Print(`yure — 2D TUI biomechanics workbench for soft-tissue motion physics (NatuPy Go port)

Usage:
  yure fig    --adult [--volume 743.54] [--condition none] [--motion run_fitted] [--plane front|side|phase]
  yure lab    --adult [--volume 743.54] [--condition none] [--motion run_fitted] [--plane front|side|phase]
  yure fold   --adult [--volume 400] [--condition none] [--axis y] [--freq 2.7] [--amp 20]
  yure sweep  --adult [--volume 743.54] [--condition none] [--axis y] [--freqs 1:5.5:0.25] [--amps 1,5,10,20]
  yure doctor <motion.csv>
  yure ask    --adult [--llm-url http://127.0.0.1:8080] "<question>"

Notes:
  • Volumes (mL, one side, discrete 9 values): 100, 200, 300, 400, 534.21, 635.07, 743.54, 859.93, 984.55
  • Conditions: none, bra, bikini, sports (sports is UNVERIFIED in NatuPy v0.1.0)
  • --adult is required to confirm adult-body scope, matching upstream NatuPy.
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	useColor := !render.NoColor()

	var err error
	switch cmd {
	case "fig":
		err = runFig(args, useColor)
	case "lab":
		err = runLab(args)
	case "fold":
		err = runFold(args, useColor)
	case "sweep":
		err = runSweep(args, useColor)
	case "doctor":
		err = runDoctor(args)
	case "ask":
		err = runAsk(args, useColor)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		usage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runFig(args []string, useColor bool) error {
	fs := flag.NewFlagSet("fig", flag.ContinueOnError)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", "none", "support condition (none|bra|bikini|sports)")
	motion := fs.String("motion", "run_fitted", "motion preset (run_fitted|run_unseen|dance|sine_y)")
	plane := fs.String("plane", "front", "projection plane (front|side|phase)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	act, err := physics.SimulatePreset(physics.Options{
		VolumeML:  *vol,
		Condition: *cond,
		Adult:     *adult,
	}, physics.MotionPreset(*motion))
	if err != nil {
		return err
	}
	linParts := physics.LinearTwinParts()
	tw, err := physics.SimulatePreset(physics.Options{
		VolumeML:  *vol,
		Condition: *cond,
		Adult:     *adult,
		Parts:     &linParts,
	}, physics.MotionPreset(*motion))
	if err != nil {
		return err
	}

	fmt.Print(render.RenderFig3Col(act, tw, render.ViewPlane(*plane), -1, 24, 11, useColor))
	return nil
}

func runLab(args []string) error {
	fs := flag.NewFlagSet("lab", flag.ContinueOnError)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", "none", "support condition")
	motion := fs.String("motion", "run_fitted", "motion preset")
	plane := fs.String("plane", "front", "projection plane")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*adult {
		return physics.ErrNotAdult
	}
	v, err := physics.ValidateVolume(*vol)
	if err != nil {
		return err
	}
	c, err := physics.NormalizeCondition(*cond)
	if err != nil {
		return err
	}
	return tui.RunLab(v, c, physics.MotionPreset(*motion), render.ViewPlane(*plane))
}

func runFold(args []string, useColor bool) error {
	fs := flag.NewFlagSet("fold", flag.ContinueOnError)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 400.0, "volume in mL")
	cond := fs.String("condition", "none", "support condition")
	axis := fs.String("axis", "y", "excitation axis (x|y|z)")
	freq := fs.Float64("freq", 2.7, "sine frequency in Hz")
	amp := fs.Float64("amp", 20.0, "acceleration amplitude in m/s^2")
	if err := fs.Parse(args); err != nil {
		return err
	}
	res, err := physics.RunFoldExperiment(*vol, *cond, *adult, *axis, *amp, *freq)
	if err != nil {
		return err
	}
	fmt.Print(render.RenderFold(res, 58, 11, useColor))
	return nil
}

func parseRange(spec string) ([]float64, error) {
	parts := strings.Split(spec, ":")
	if len(parts) == 3 {
		start, err1 := strconv.ParseFloat(parts[0], 64)
		end, err2 := strconv.ParseFloat(parts[1], 64)
		step, err3 := strconv.ParseFloat(parts[2], 64)
		if err1 != nil || err2 != nil || err3 != nil || step <= 0 || end < start {
			return nil, fmt.Errorf("invalid range %q (expected start:end:step)", spec)
		}
		var out []float64
		for v := start; v <= end+1e-9; v += step {
			out = append(out, v)
		}
		return out, nil
	}
	var out []float64
	for _, s := range strings.Split(spec, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil, fmt.Errorf("invalid float %q: %w", s, err)
		}
		out = append(out, v)
	}
	return out, nil
}

func runSweep(args []string, useColor bool) error {
	fs := flag.NewFlagSet("sweep", flag.ContinueOnError)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	vol := fs.Float64("volume", 743.54, "volume in mL")
	cond := fs.String("condition", "none", "support condition")
	axis := fs.String("axis", "y", "excitation axis (x|y|z)")
	freqSpec := fs.String("freqs", "1.0:5.5:0.25", "frequencies start:end:step or comma list")
	ampSpec := fs.String("amps", "1,5,10,15,20", "amplitudes m/s^2 comma list or start:end:step")
	if err := fs.Parse(args); err != nil {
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
	sm, err := physics.RunSweepMap(*vol, *cond, *adult, *axis, freqs, amps)
	if err != nil {
		return err
	}
	fmt.Print(render.RenderSweep(sm, useColor))
	return nil
}

func runDoctor(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: yure doctor <motion.csv>")
	}
	rep, err := doctor.InspectCSV(args[0])
	if err != nil {
		return err
	}
	fmt.Print(rep.Format())
	return nil
}

func runAsk(args []string, useColor bool) error {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	adult := fs.Bool("adult", false, "confirm adult-body model scope")
	llmURL := fs.String("llm-url", "", "local llama-server base URL (default http://127.0.0.1:8080)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		return fmt.Errorf("usage: yure ask --adult \"<question>\"")
	}
	client := ai.NewClient(*llmURL)
	out, err := client.Ask(query, *adult, useColor)
	if err != nil {
		return err
	}
	fmt.Print(out)
	return nil
}
