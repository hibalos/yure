package main

import (
	"bytes"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/physics"
)

func TestParseRange(t *testing.T) {
	t.Parallel()
	tooMany := strings.TrimSuffix(strings.Repeat("1,", 201), ",")
	tests := []struct {
		name    string
		spec    string
		want    []float64
		wantErr bool
	}{
		{name: "colon_range", spec: "1.0:2.0:0.5", want: []float64{1.0, 1.5, 2.0}},
		{name: "comma_list", spec: "1, 5, 10", want: []float64{1, 5, 10}},
		{name: "invalid_step", spec: "1:2:0", wantErr: true},
		{name: "end_lt_start", spec: "2:1:0.5", wantErr: true},
		{name: "nan_range", spec: "NaN:2:0.5", wantErr: true},
		{name: "inf_range", spec: "1:Inf:0.5", wantErr: true},
		{name: "too_many_colon", spec: "0:1000:1", wantErr: true},
		{name: "too_many_comma", spec: tooMany, wantErr: true},
		{name: "empty", spec: "  ", wantErr: true},
		{name: "invalid_float", spec: "1,abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseRange(tt.spec)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseRange(%q) err = %v, wantErr = %v", tt.spec, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len=%d, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if math.Abs(got[i]-tt.want[i]) > 1e-9 {
					t.Fatalf("got[%d]=%g, want %g", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestRunSubcommands(t *testing.T) {
	t.Parallel()
	csvPath := filepath.Join(t.TempDir(), "drive.csv")
	csvData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.016,0,-9.81,0,0.1,0,0,0,0,0\n" +
		"0.032,0,-9.81,0,0.1,0,0,0,0,0\n"
	if err := os.WriteFile(csvPath, []byte(csvData), 0o600); err != nil {
		t.Fatal(err)
	}

	badCSVPath := filepath.Join(t.TempDir(), "bad_drive.csv")
	badCSVData := "t,fx,fy,fz,wx,wy,wz,ax,ay,az\n" +
		"0.000,0,0,-9.81,0,0,0,0,0,0\n" +
		"0.016,0,0,-9.81,0,0,0,0,0,0\n"
	if err := os.WriteFile(badCSVPath, []byte(badCSVData), 0o600); err != nil {
		t.Fatal(err)
	}

	const (
		cmdFig     = "fig"
		cmdLab     = "lab"
		cmdDoctor  = "doctor"
		cmdModel   = "model"
		flagAdult  = "--adult"
		flagVolume = "--volume"
		flagLens   = "--lens"
		flagModel  = "--model"
		volRef     = "743.54"
	)

	tests := []struct {
		name       string
		args       []string
		wantOut    string
		wantStderr string
		wantErr    bool
	}{
		{name: "help", args: []string{"help"}, wantOut: "yure acp"},
		{name: "acp_help", args: []string{"acp", "--help"}, wantStderr: "confirm adult-body model scope"},
		{name: "unknown", args: []string{"bogus"}, wantErr: true},
		{name: "fig_missing_adult", args: []string{cmdFig}, wantErr: true},
		{name: "fig_default_profile", args: []string{cmdFig, flagAdult, flagVolume, "400"}, wantOut: "SIDE PROFILE (Z-Y projected, virtual chest wall)"},
		{name: "fig_lens_garment", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "garment"}, wantOut: "GARMENT"},
		{name: "fig_lens_fps", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "fps"}, wantOut: "30 FPS"},
		{name: "fig_lens_physbone", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "physbone"}, wantOut: "PB PHASE"},
		{name: "fig_invalid_lens", args: []string{cmdFig, flagAdult, flagLens, "bogus"}, wantErr: true},
		{name: "sweep_compare_axes", args: []string{"sweep", flagAdult, flagVolume, volRef, "--condition", "none", "--compare", "bra", "--axes", "x,y", "--freqs", "2,3", "--amps", "5"}, wantOut: "SWEEP DIFF"},
		{name: "fig_mesh", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "mesh"}, wantOut: "FRONT MESH (X-Y)"},
		{name: "fig_orbit_front", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "orbit", "--plane", "front"}, wantOut: "ORBIT FRONT (X-Y)"},
		{name: "fig_plane_phase", args: []string{cmdFig, flagAdult, flagVolume, "400", "--plane", "phase"}, wantOut: "PHASE (Y-Vy)"},
		{name: "fig_invalid_view", args: []string{cmdFig, flagAdult, "--view", "bad"}, wantErr: true},
		{name: "lab_invalid_motion", args: []string{cmdLab, flagAdult, "--motion", "jump"}, wantErr: true},
		{name: "lab_accepts_llm_url", args: []string{cmdLab, flagAdult, "--llm-url", "http://127.0.0.1:1", "--motion", "jump"}, wantErr: true},
		{name: "fold", args: []string{"fold", flagAdult, flagVolume, "400"}, wantOut: "FOLD (Half-Cycle Overlay)"},
		{name: cmdDoctor, args: []string{cmdDoctor, csvPath}, wantOut: "yure doctor"},
		{name: "doctor_error_exit", args: []string{cmdDoctor, badCSVPath}, wantOut: "[ERROR]", wantErr: true},
		{name: "doctor_help", args: []string{cmdDoctor, "--help"}, wantStderr: "Usage: yure doctor"},
		{name: "ask_flag_after_positional", args: []string{"ask", "400mL ストラップ", flagAdult, "--llm-url", "http://127.0.0.1:1"}, wantOut: "PLAN: FALLBACK"},
		{name: "ask_no_auto_llm", args: []string{"ask", flagAdult, "--no-auto-llm", "--llm-url", "http://127.0.0.1:1", "400mL ストラップ"}, wantOut: "PLAN: FALLBACK"},
		{name: "ask_missing_adult_skips_sidecar", args: []string{"ask", flagModel, "/nonexistent/model.gguf", "test"}, wantErr: true},
		{name: "model_usage_error", args: []string{cmdModel}, wantStderr: "yure model status", wantErr: true},
		{name: "model_path_missing", args: []string{cmdModel, "path", flagModel, "/nonexistent/model.gguf"}, wantErr: true},
		{name: "model_pull_missing_url", args: []string{cmdModel, "pull"}, wantStderr: "YURE_MODEL_URL", wantErr: true},
		{name: "dataset_missing_adult", args: []string{"dataset"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			err := run(t.Context(), tt.args, &stdout, &stderr, false)
			if (err != nil) != tt.wantErr {
				t.Fatalf("run(%v) err = %v, wantErr = %v (stderr=%s)", tt.args, err, tt.wantErr, stderr.String())
			}
			if tt.wantOut != "" && !strings.Contains(stdout.String(), tt.wantOut) {
				t.Fatalf("run(%v) output missing %q:\n%s", tt.args, tt.wantOut, stdout.String())
			}
			if tt.wantStderr != "" && !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("run(%v) stderr missing %q:\n%s", tt.args, tt.wantStderr, stderr.String())
			}
		})
	}
}

func TestRunModelCommands(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	fakeGGUF := filepath.Join(dir, "edama-yure-test.gguf")
	if err := os.WriteFile(fakeGGUF, []byte("GGUF123456"), 0o600); err != nil {
		t.Fatal(err)
	}

	const (
		cmdModel  = "model"
		flagModel = "--model"
	)
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{cmdModel, "status", flagModel, fakeGGUF}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model status failed: %v (stderr=%s)", err, stderr.String())
	}
	for _, want := range []string{"Model       :", fakeGGUF, "llama-server:", "Cache dir   :"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("model status missing %q:\n%s", want, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdModel, "path", flagModel, fakeGGUF}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model path failed: %v (stderr=%s)", err, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != fakeGGUF {
		t.Fatalf("model path = %q, want %q", got, fakeGGUF)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("GGUF-remote-data"))
	}))
	defer srv.Close()

	pullDst := filepath.Join(dir, "downloaded.gguf")
	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdModel, "pull", "--url", srv.URL + "/edama-yure-m20-v2.gguf", "--out", pullDst}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model pull failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), pullDst) {
		t.Fatalf("model pull stdout missing path: %s", stdout.String())
	}
	got, err := os.ReadFile(pullDst) //nolint:gosec // reads test output under t.TempDir()
	if err != nil || string(got) != "GGUF-remote-data" {
		t.Fatalf("unexpected downloaded file: %q err=%v", string(got), err)
	}
}

func TestReorderAskArgsWithModel(t *testing.T) {
	t.Parallel()
	const flagModel = "--model"
	got := reorderAskArgs([]string{"NatuRust とは", "--adult", flagModel, "/tmp/m.gguf", "--no-auto-llm"})
	want := []string{"--adult", flagModel, "/tmp/m.gguf", "--no-auto-llm", "NatuRust とは"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("reorderAskArgs = %v, want %v", got, want)
	}
}

func TestRunDatasetWritesFiles(t *testing.T) {
	t.Parallel()
	outDir := filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"dataset", "--adult", "-o", outDir, "--seed", "42"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("run dataset failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Generated ") {
		t.Fatalf("unexpected dataset stdout: %s", stdout.String())
	}
	for _, name := range []string{"train.jsonl", "eval.jsonl", "blind_test.jsonl", "manifest.json"} {
		info, err := os.Stat(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("missing generated file %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("generated file %s is empty", name)
		}
	}
}

func TestConfirmAdultInteractive(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		input      string
		isTTY      bool
		wantErr    bool
		wantPrompt bool
	}{
		{name: "lower_y", input: "y\n", isTTY: true, wantPrompt: true},
		{name: "upper_Y", input: "Y\n", isTTY: true, wantPrompt: true},
		{name: "fullwidth_y", input: "ｙ\n", isTTY: true, wantPrompt: true},
		{name: "jp_hai", input: "はい\n", isTTY: true, wantPrompt: true},
		{name: "lower_yes", input: "yes\n", isTTY: true, wantPrompt: true},
		{name: "upper_YES_eof", input: "  YES ", isTTY: true, wantPrompt: true},
		{name: "lower_n", input: "n\n", isTTY: true, wantErr: true, wantPrompt: true},
		{name: "word_no", input: "no\n", isTTY: true, wantErr: true, wantPrompt: true},
		{name: "empty_line", input: "\n", isTTY: true, wantErr: true, wantPrompt: true},
		{name: "empty_eof", input: "", isTTY: true, wantErr: true, wantPrompt: true},
		{name: "non_tty", input: "y\n", isTTY: false, wantErr: true, wantPrompt: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stderr bytes.Buffer
			err := confirmAdultInteractive(strings.NewReader(tt.input), &stderr, tt.isTTY)
			if tt.wantErr {
				if !errors.Is(err, physics.ErrNotAdult) {
					t.Fatalf("err = %v, want physics.ErrNotAdult", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			hasPrompt := strings.Contains(stderr.String(), "Are you 18 or older?") &&
				strings.Contains(stderr.String(), "あなたは 18 歳以上ですか？")
			if hasPrompt != tt.wantPrompt {
				t.Fatalf("hasPrompt=%t, want %t (stderr=%q)", hasPrompt, tt.wantPrompt, stderr.String())
			}
		})
	}
}

func TestRunLabYesRequiresAdult(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), []string{"lab", "--yes"}, &stdout, &stderr, false)
	if err == nil || !strings.Contains(err.Error(), "--adult") {
		t.Fatalf("expected error requiring --adult when passing --yes alone, got %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	err = run(t.Context(), []string{"lab", "--no-splash", "--motion", "jump"}, &stdout, &stderr, false)
	if err == nil || !strings.Contains(err.Error(), "motion preset") {
		t.Fatalf("expected lab without --adult to proceed to motion validation, got %v", err)
	}
}

func TestRunInteractiveAdultPromptForOneShot(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	err := runWithIO(t.Context(), []string{"fig", "--volume", "400"}, cliIO{
		in:       strings.NewReader("y\n"),
		out:      &stdout,
		err:      &stderr,
		isTTY:    true,
		useColor: false,
	})
	if err != nil {
		t.Fatalf("expected interactive 'y' to allow fig, got %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "18 歳以上") || !strings.Contains(stdout.String(), "SIDE PROFILE") {
		t.Fatalf("unexpected prompt/stdout: stderr=%q stdout_len=%d", stderr.String(), stdout.Len())
	}

	stdout.Reset()
	stderr.Reset()
	err = runWithIO(t.Context(), []string{"fig", "--volume", "400"}, cliIO{
		in:       strings.NewReader("n\n"),
		out:      &stdout,
		err:      &stderr,
		isTTY:    true,
		useColor: false,
	})
	if !errors.Is(err, physics.ErrNotAdult) {
		t.Fatalf("expected interactive 'n' to return ErrNotAdult, got %v", err)
	}
}

func TestRunACPHelpStdoutClean(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"acp", "--help"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("acp --help failed: %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected 0 bytes on stdout for acp --help, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Usage of acp:") {
		t.Fatalf("expected help text on stderr, got %q", stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{"acp", "--unknown-flag"}, &stdout, &stderr, false); err == nil {
		t.Fatal("expected error for unknown acp flag")
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected 0 bytes on stdout for invalid acp flag, got %q", stdout.String())
	}
}
