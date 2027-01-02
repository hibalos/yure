package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/tui"
	"github.com/hibalos/yure/internal/updater"
)

const (
	testFlagLang = "--lang"
	testFlagYes  = "--yes"
)

func TestMain(m *testing.M) {
	tmpCfg, err := os.MkdirTemp("", "yure-cmd-test-cfg-*")
	if err != nil {
		panic(err)
	}
	origXDG, hadXDG := os.LookupEnv("XDG_CONFIG_HOME")
	origLang, hadLang := os.LookupEnv("YURE_LANG")
	origURL, hadURL := os.LookupEnv("YURE_LLM_URL")
	origModel, hadModel := os.LookupEnv("YURE_MODEL")
	origNoUpdate, hadNoUpdate := os.LookupEnv(updater.EnvNoUpdateCheck)
	_ = os.Setenv("XDG_CONFIG_HOME", tmpCfg)
	_ = os.Unsetenv("YURE_LANG")
	_ = os.Unsetenv("YURE_LLM_URL")
	_ = os.Unsetenv("YURE_MODEL")
	_ = os.Setenv(updater.EnvNoUpdateCheck, "1")
	code := m.Run()
	restore := func(k, v string, ok bool) {
		if ok {
			_ = os.Setenv(k, v)
		} else {
			_ = os.Unsetenv(k)
		}
	}
	restore("XDG_CONFIG_HOME", origXDG, hadXDG)
	restore("YURE_LANG", origLang, hadLang)
	restore("YURE_LLM_URL", origURL, hadURL)
	restore("YURE_MODEL", origModel, hadModel)
	restore(updater.EnvNoUpdateCheck, origNoUpdate, hadNoUpdate)
	_ = os.RemoveAll(tmpCfg)
	os.Exit(code)
}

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
		cmdFig        = "fig"
		cmdLab        = "lab"
		cmdFold       = "fold"
		cmdSweep      = "sweep"
		cmdAsk        = "ask"
		cmdACP        = "acp"
		cmdDoctor     = "doctor"
		cmdModel      = "model"
		cmdConfig     = "config"
		subPath       = "path"
		subPull       = "pull"
		flagAdult     = "--adult"
		flagVolume    = "--volume"
		flagCond      = "--condition"
		flagMotion    = "--motion"
		flagLens      = "--lens"
		flagModel     = "--model"
		flagHelp      = "--help"
		flagLLMURL    = "--llm-url"
		flagNoAutoLLM = "--no-auto-llm"
		flagURL       = "--url"
		volRef        = "743.54"
	)

	tests := []struct {
		name       string
		args       []string
		wantOut    string
		wantStderr string
		wantErr    bool
	}{
		{name: cmdHelp, args: []string{cmdHelp}, wantOut: "yure acp"},
		{name: "acp_help", args: []string{cmdACP, flagHelp}, wantStderr: "confirm adult-body model scope"},
		{name: "unknown", args: []string{"bogus"}, wantErr: true},
		{name: "fig_missing_adult", args: []string{cmdFig}, wantErr: true},
		{name: "fig_default_profile", args: []string{cmdFig, flagAdult, flagVolume, "400"}, wantOut: "SIDE PROFILE (Z-Y projected, virtual chest wall)"},
		{name: "fig_lens_garment", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "garment"}, wantOut: "GARMENT"},
		{name: "fig_lens_fps", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "fps"}, wantOut: "30 FPS"},
		{name: "fig_lens_physbone", args: []string{cmdFig, flagAdult, flagVolume, volRef, flagLens, "physbone"}, wantOut: "PB PHASE"},
		{name: "fig_invalid_lens", args: []string{cmdFig, flagAdult, flagLens, "bogus"}, wantErr: true},
		{name: "sweep_compare_axes", args: []string{cmdSweep, flagAdult, flagVolume, volRef, flagCond, physics.CondNone, "--compare", "bra", "--axes", "x,y", "--freqs", "2,3", "--amps", "5"}, wantOut: "SWEEP DIFF"},
		{name: "fig_mesh", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "mesh"}, wantOut: "FRONT MESH (X-Y)"},
		{name: "fig_orbit_front", args: []string{cmdFig, flagAdult, flagVolume, "400", "--view", "orbit", "--plane", "front"}, wantOut: "ORBIT FRONT (X-Y)"},
		{name: "fig_plane_phase", args: []string{cmdFig, flagAdult, flagVolume, "400", "--plane", "phase"}, wantOut: "PHASE (Y-Vy)"},
		{name: "fig_invalid_view", args: []string{cmdFig, flagAdult, "--view", "bad"}, wantErr: true},
		{name: "lab_invalid_motion", args: []string{cmdLab, flagAdult, flagMotion, "jump"}, wantErr: true},
		{name: "lab_accepts_llm_url", args: []string{cmdLab, flagAdult, flagLLMURL, testOfflineURL, flagMotion, "jump"}, wantErr: true},
		{name: cmdFold, args: []string{cmdFold, flagAdult, flagVolume, "400"}, wantOut: "FOLD (Half-Cycle Overlay)"},
		{name: "fig_interp_500", args: []string{cmdFig, flagAdult, flagVolume, "500", flagCond, physics.CondNone, flagMotion, "run_fitted"}, wantOut: "[INTERPOLATED]"},
		{name: "fold_interp_500", args: []string{cmdFold, flagAdult, flagVolume, "500", flagCond, physics.CondNone}, wantOut: "[INTERPOLATED]"},
		{name: "sweep_interp_500", args: []string{cmdSweep, flagAdult, flagVolume, "500", flagCond, physics.CondNone, "--axis", "y", "--freqs", "2,3", "--amps", "5"}, wantOut: "[INTERPOLATED]"},
		{name: "global_lang_invalid", args: []string{testFlagLang, "fr", cmdHelp}, wantErr: true},
		{name: "config_usage_error", args: []string{cmdConfig}, wantStderr: "yure config show", wantErr: true},
		{name: cmdDoctor, args: []string{cmdDoctor, csvPath}, wantOut: "yure doctor"},
		{name: "doctor_error_exit", args: []string{cmdDoctor, badCSVPath}, wantOut: "[ERROR]", wantErr: true},
		{name: "doctor_help", args: []string{cmdDoctor, flagHelp}, wantStderr: "Usage: yure doctor"},
		{name: "ask_flag_after_positional", args: []string{cmdAsk, "400mL ストラップ", flagAdult, flagLLMURL, testOfflineURL}, wantOut: "PLAN: FALLBACK"},
		{name: "ask_no_auto_llm", args: []string{cmdAsk, flagAdult, flagNoAutoLLM, flagLLMURL, testOfflineURL, "400mL ストラップ"}, wantOut: "PLAN: FALLBACK"},
		{name: "ask_missing_adult_skips_sidecar", args: []string{cmdAsk, flagModel, "/nonexistent/model.gguf", "test"}, wantErr: true},
		{name: "model_usage_error", args: []string{cmdModel}, wantStderr: "yure model status", wantErr: true},
		{name: "model_path_missing", args: []string{cmdModel, subPath, flagModel, "/nonexistent/model.gguf"}, wantErr: true},
		{name: "model_pull_help", args: []string{cmdModel, subPull, flagHelp}, wantStderr: "official release"},
		{name: "model_pull_invalid_url", args: []string{cmdModel, subPull, flagURL, "ftp://invalid.example/m.gguf"}, wantErr: true},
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
		subPull   = "pull"
		flagModel = "--model"
		flagURL   = "--url"
	)
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{cmdModel, "status", flagModel, fakeGGUF}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model status failed: %v (stderr=%s)", err, stderr.String())
	}
	for _, want := range []string{"Model       :", fakeGGUF, "llama-server:", "Cache dir   :", "Runtime dir :"} {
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

	validGGUF := func(extra string) []byte {
		var buf bytes.Buffer
		buf.WriteString("GGUF")
		var ver [4]byte
		binary.LittleEndian.PutUint32(ver[:], 3)
		buf.Write(ver[:])
		buf.Write(make([]byte, 16))
		buf.WriteString(extra)
		return buf.Bytes()
	}
	wantGGUF := validGGUF("-remote-data")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(wantGGUF)
	}))
	defer srv.Close()

	pullDst := filepath.Join(dir, "downloaded.gguf")
	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdModel, subPull, flagURL, srv.URL + "/edama-yure-m20-v2.gguf", "--out", pullDst}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model pull failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), pullDst) {
		t.Fatalf("model pull stdout missing path: %s", stdout.String())
	}
	got, err := os.ReadFile(pullDst) //nolint:gosec // reads test output under t.TempDir()
	if err != nil || !bytes.Equal(got, wantGGUF) {
		t.Fatalf("unexpected downloaded file: len=%d err=%v", len(got), err)
	}

	// Verify --sha256 accepts matching digest and rejects mismatching digest.
	sum := sha256.Sum256(wantGGUF)
	hexSum := hex.EncodeToString(sum[:])
	shaDst := filepath.Join(dir, "verified.gguf")
	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdModel, subPull, flagURL, srv.URL + "/m.gguf", "--sha256", hexSum, "--out", shaDst}, &stdout, &stderr, false); err != nil {
		t.Fatalf("model pull --sha256 valid failed: %v (stderr=%s)", err, stderr.String())
	}
	badDst := filepath.Join(dir, "bad.gguf")
	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdModel, subPull, flagURL, srv.URL + "/m.gguf", "--sha256", strings.Repeat("0", 64), "--out", badDst}, &stdout, &stderr, false); !errors.Is(err, ai.ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch for bad --sha256, got %v", err)
	}
	if _, statErr := os.Stat(badDst); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected bad.gguf not to be created, statErr=%v", statErr)
	}
}

func TestResolveModelPullSourceDefaults(t *testing.T) {
	t.Parallel()
	src, sha := resolveModelPullSource("", "", "")
	if src != ai.DefaultModelURL || sha != ai.DefaultModelSHA256 {
		t.Fatalf("default source=(%q,%q), want (%q,%q)", src, sha, ai.DefaultModelURL, ai.DefaultModelSHA256)
	}
	srcEnv, shaEnv := resolveModelPullSource("", "https://example.com/env.gguf", "")
	if srcEnv != "https://example.com/env.gguf" || shaEnv != "" {
		t.Fatalf("env source=(%q,%q)", srcEnv, shaEnv)
	}
	srcFlag, shaFlag := resolveModelPullSource("https://example.com/flag.gguf", "https://example.com/env.gguf", "abcd")
	if srcFlag != "https://example.com/flag.gguf" || shaFlag != "abcd" {
		t.Fatalf("flag source=(%q,%q)", srcFlag, shaFlag)
	}
}

func TestReorderAskArgsWithModel(t *testing.T) {
	t.Parallel()
	const (
		flagAdult = "--adult"
		flagModel = "--model"
	)
	got := reorderAskArgs([]string{"NatuRust とは", flagAdult, flagModel, "/tmp/m.gguf", "--no-auto-llm"})
	want := []string{flagAdult, flagModel, "/tmp/m.gguf", "--no-auto-llm", "NatuRust とは"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("reorderAskArgs = %v, want %v", got, want)
	}
}

const (
	testFlagAdult     = "--adult"
	testCmdLab        = "lab"
	testCmdSweep      = "sweep"
	testFlagLLMURL    = "--llm-url"
	testFlagNoAutoLLM = "--no-auto-llm"
	testOfflineURL    = "http://127.0.0.1:1"
)

func TestRunDatasetWritesFiles(t *testing.T) {
	t.Parallel()
	outDir := filepath.Join(t.TempDir(), "data")
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"dataset", testFlagAdult, "-o", outDir, "--seed", "42"}, &stdout, &stderr, false); err != nil {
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
	err := run(t.Context(), []string{testCmdLab, testFlagYes}, &stdout, &stderr, false)
	if err == nil || !strings.Contains(err.Error(), testFlagAdult) {
		t.Fatalf("expected error requiring --adult when passing --yes alone, got %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	err = run(t.Context(), []string{testCmdLab, "--no-splash", "--motion", "jump"}, &stdout, &stderr, false)
	if err == nil || !strings.Contains(err.Error(), "motion preset") {
		t.Fatalf("expected lab without --adult to proceed to motion validation, got %v", err)
	}
}

func TestRunInteractiveAdultPromptForOneShot(t *testing.T) {
	t.Parallel()
	const (
		cmdFig     = "fig"
		flagVolume = "--volume"
	)
	var stdout, stderr bytes.Buffer
	err := runWithIO(t.Context(), []string{cmdFig, flagVolume, "400"}, cliIO{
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
	err = runWithIO(t.Context(), []string{cmdFig, flagVolume, "400"}, cliIO{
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

func mustRunCapture(t *testing.T, args []string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), args, &stdout, &stderr, false); err != nil {
		t.Fatalf("run(%v) err = %v (stderr=%s)", args, err, stderr.String())
	}
	return stdout.String()
}

func assertContainsStrings(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
}

func TestRunConfigSubcommandsAndDefaults(t *testing.T) {
	const (
		cmdConfig  = "config"
		cmdFig     = "fig"
		cmdFold    = "fold"
		subPath    = "path"
		subShow    = "show"
		subSet     = "set"
		flagAdult  = "--adult"
		flagVolume = "--volume"
	)
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	t.Setenv("YURE_LANG", "")
	wantPath := filepath.Join(cfgHome, "yure", "config.toml")

	if got := strings.TrimSpace(mustRunCapture(t, []string{cmdConfig, subPath})); got != wantPath {
		t.Fatalf("config path = %q, want %q", got, wantPath)
	}
	mustRunCapture(t, []string{cmdConfig, subSet, "lang", "en"})
	mustRunCapture(t, []string{cmdConfig, subSet, "default_volume", "500"})

	showOut := mustRunCapture(t, []string{cmdConfig, subShow})
	assertContainsStrings(t, showOut, wantPath, "effective_lang    : en", "lang              : en", "default_volume    : 500", "auto_update       : true")

	mustRunCapture(t, []string{cmdConfig, subSet, "auto_update", "false"})
	showOutAfter := mustRunCapture(t, []string{cmdConfig, subShow})
	assertContainsStrings(t, showOutAfter, "auto_update       : false")

	// Global --lang ja overrides config.toml lang=en.
	overrideOut := mustRunCapture(t, []string{testFlagLang, "ja", cmdConfig, subShow})
	assertContainsStrings(t, overrideOut, "effective_lang    : ja")

	// Default volume=500 propagates to fig; explicit --volume 400 overrides it.
	defFigOut := mustRunCapture(t, []string{cmdFig, flagAdult})
	assertContainsStrings(t, defFigOut, "500 mL", "[INTERPOLATED]")

	expFigOut := mustRunCapture(t, []string{cmdFig, flagAdult, flagVolume, "400"})
	assertContainsStrings(t, expFigOut, "400 mL")
	if strings.Contains(expFigOut, "[INTERPOLATED]") {
		t.Fatalf("expected explicit --volume 400 to override config:\n%s", expFigOut)
	}

	// Default volume=500 and condition=bra propagate to fold; explicit flags override.
	mustRunCapture(t, []string{cmdConfig, subSet, "default_condition", "bra"})
	defFoldOut := mustRunCapture(t, []string{cmdFold, flagAdult})
	assertContainsStrings(t, defFoldOut, "500 mL / bra", "[INTERPOLATED]")
	expFoldOut := mustRunCapture(t, []string{cmdFold, flagAdult, flagVolume, "400", "--condition", "none"})
	assertContainsStrings(t, expFoldOut, "400 mL / none")
}

func TestConfigPrecedenceAndBrokenConfigRecovery(t *testing.T) {
	const (
		cmdConfig = "config"
		cmdFold   = "fold"
		cmdAsk    = "ask"
		cmdACP    = "acp"
		cmdModel  = "model"
		subPath   = "path"
		subSet    = "set"
		flagHelp  = "--help"
	)
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	t.Setenv("YURE_MODEL", "")
	t.Setenv("YURE_LLM_URL", "")
	t.Setenv("YURE_LANG", "")

	dir := t.TempDir()
	cfgModel := filepath.Join(dir, "cfg.gguf")
	envModel := filepath.Join(dir, "env.gguf")
	flagModel := filepath.Join(dir, "flag.gguf")
	for _, p := range []string{cfgModel, envModel, flagModel} {
		if err := os.WriteFile(p, []byte("GGUF"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// model path & status respect flag > env > config.toml.
	mustRunCapture(t, []string{cmdConfig, subSet, cmdModel, cfgModel})
	if got := strings.TrimSpace(mustRunCapture(t, []string{cmdModel, subPath})); got != cfgModel {
		t.Fatalf("model path from config = %q, want %q", got, cfgModel)
	}
	assertContainsStrings(t, mustRunCapture(t, []string{cmdModel, "status"}), cfgModel)

	t.Setenv("YURE_MODEL", envModel)
	if got := strings.TrimSpace(mustRunCapture(t, []string{cmdModel, subPath})); got != envModel {
		t.Fatalf("model path from env = %q, want %q", got, envModel)
	}
	if got := strings.TrimSpace(mustRunCapture(t, []string{cmdModel, subPath, "--model", flagModel})); got != flagModel {
		t.Fatalf("model path from flag = %q, want %q", got, flagModel)
	}

	// resolveFlagEnvConfig honors flag > env > config.
	t.Setenv("YURE_LLM_URL", "http://127.0.0.1:9001")
	if got := resolveFlagEnvConfig("http://127.0.0.1:9002", true, "YURE_LLM_URL", "http://127.0.0.1:9000"); got != "http://127.0.0.1:9002" {
		t.Fatalf("flag precedence failed: %q", got)
	}
	if got := resolveFlagEnvConfig("", false, "YURE_LLM_URL", "http://127.0.0.1:9000"); got != "http://127.0.0.1:9001" {
		t.Fatalf("env precedence failed: %q", got)
	}
	t.Setenv("YURE_LLM_URL", "")
	if got := resolveFlagEnvConfig("", false, "YURE_LLM_URL", "http://127.0.0.1:9000"); got != "http://127.0.0.1:9000" {
		t.Fatalf("config precedence failed: %q", got)
	}

	// Broken config.toml must not break --help or `yure config set` recovery.
	cfgPath := filepath.Join(cfgHome, "yure", "config.toml")
	if err := os.WriteFile(cfgPath, []byte("lang = \"broken\"\nlang = \"dup\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, helpArgs := range [][]string{
		{"fig", flagHelp},
		{testCmdLab, flagHelp},
		{cmdFold, flagHelp},
		{testCmdSweep, flagHelp},
		{cmdAsk, flagHelp},
		{cmdACP, flagHelp},
		{cmdModel, "status", flagHelp},
		{cmdModel, subPath, flagHelp},
		{cmdConfig, subSet, flagHelp},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(t.Context(), helpArgs, &stdout, &stderr, false); err != nil {
			t.Fatalf("help %v failed with broken config: %v", helpArgs, err)
		}
	}

	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{cmdConfig, subSet, "lang", "en"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("config set recovery failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stderr.String(), "warning:") {
		t.Fatalf("expected recovery warning on stderr, got %q", stderr.String())
	}
	assertContainsStrings(t, mustRunCapture(t, []string{cmdConfig, "show"}), "lang              : en")
}

func TestIsTerminalFileRejectsDevNull(t *testing.T) {
	t.Parallel()
	if isTerminalFile(nil) {
		t.Fatal("expected nil file not to be a terminal")
	}
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = devNull.Close() }()
	if isTerminalFile(devNull) {
		t.Fatalf("expected %s not to be detected as a terminal", os.DevNull)
	}
	reg, err := os.CreateTemp(t.TempDir(), "reg-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reg.Close() }()
	if isTerminalFile(reg) {
		t.Fatal("expected regular file not to be detected as a terminal")
	}
}

func TestRejectExtraArgsAndFlagCombos(t *testing.T) {
	t.Parallel()
	const extraArg = "extra"
	cases := [][]string{
		{"fig", testFlagAdult, extraArg},
		{testCmdLab, testFlagAdult, extraArg},
		{"fold", testFlagAdult, extraArg},
		{testCmdSweep, testFlagAdult, extraArg},
		{"acp", testFlagAdult, extraArg},
		{"dataset", testFlagAdult, extraArg},
		{"fig", testFlagAdult, "--lens", "garment", "--condition", "bad"},
		{testCmdSweep, testFlagAdult, "--axes", "invalid"},
		{testCmdSweep, testFlagAdult, "--axes", "x,y"},
	}
	for _, argv := range cases {
		var stdout, stderr bytes.Buffer
		if err := run(t.Context(), argv, &stdout, &stderr, false); err == nil {
			t.Fatalf("expected error for %v, got nil", argv)
		}
	}
}

func TestAskLangENAndUsageAmps(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{cmdHelp}, &stdout, &stderr, false); err != nil {
		t.Fatal(err)
	}
	assertContainsStrings(t, stdout.String(), "--amps 1,5,10,15,20", "--lang auto|ja|en")

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{"ask", testFlagAdult, testFlagLang, "en", testFlagNoAutoLLM, testFlagLLMURL, testOfflineURL, "400mL running"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("ask --lang en failed: %v (stderr=%s)", err, stderr.String())
	}
	assertContainsStrings(t, stdout.String(), "not a direct human measurement", "To connect a local model")
}

func TestAskNegativeVolumeIsRangeErrorNotFlagError(t *testing.T) {
	t.Parallel()
	for _, argv := range [][]string{
		{"ask", testFlagAdult, testFlagNoAutoLLM, "-500mL 走行"},
		{"ask", testFlagAdult, testFlagNoAutoLLM, "--", "-500mL 走行"},
	} {
		var stdout, stderr bytes.Buffer
		err := run(t.Context(), argv, &stdout, &stderr, false)
		if err == nil {
			t.Fatalf("expected range error for %v, got nil", argv)
		}
		if strings.Contains(err.Error(), "flag provided but not defined") {
			t.Fatalf("negative volume query was misparsed as flag for %v: %v", argv, err)
		}
		if !strings.Contains(err.Error(), "100") || !strings.Contains(err.Error(), "984.55") {
			t.Fatalf("expected volume range error for %v, got: %v", argv, err)
		}
	}
}

func TestVersionFlags(t *testing.T) {
	t.Parallel()
	want := "yure " + version + "\n"
	for _, arg := range []string{"version", "--version", "-v"} {
		var stdout, stderr bytes.Buffer
		if err := run(t.Context(), []string{arg}, &stdout, &stderr, false); err != nil {
			t.Fatalf("run(%q) failed: %v (stderr=%s)", arg, err, stderr.String())
		}
		if stdout.String() != want {
			t.Fatalf("run(%q) stdout = %q, want %q", arg, stdout.String(), want)
		}
		if stderr.Len() != 0 {
			t.Fatalf("run(%q) expected empty stderr, got %q", arg, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{"version", "extra"}, &stdout, &stderr, false); err == nil {
		t.Fatal("expected error for extra argument to version")
	}

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{"version", "--help"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("version --help failed: %v", err)
	}
	assertContainsStrings(t, stdout.String(), "--version", "yure version")

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdHelp}, &stdout, &stderr, false); err != nil {
		t.Fatalf("help failed: %v", err)
	}
	assertContainsStrings(t, stdout.String(), "yure version | --version | -v")
}

func TestBareYureLaunchesLab(t *testing.T) {
	t.Parallel()
	var gotOpts tui.LabOptions
	called := 0
	var stdout, stderr bytes.Buffer
	ioCfg := cliIO{
		out: &stdout,
		err: &stderr,
		runLabFn: func(_ context.Context, opts tui.LabOptions) error {
			called++
			gotOpts = opts
			return nil
		},
	}

	if err := runWithIO(t.Context(), nil, ioCfg); err != nil {
		t.Fatalf("bare yure failed: %v", err)
	}
	if called != 1 || !gotOpts.ShowAgeGate {
		t.Fatalf("expected bare yure to invoke lab with age gate, called=%d opts=%+v", called, gotOpts)
	}

	if err := runWithIO(t.Context(), []string{testFlagLang, "en", testFlagAdult, testFlagYes, "--volume", "500"}, ioCfg); err != nil {
		t.Fatalf("yure with root lab flags failed: %v", err)
	}
	if called != 2 || gotOpts.ShowAgeGate || gotOpts.VolumeML != 500 || gotOpts.Lang != "en" {
		t.Fatalf("unexpected opts for root lab flags: called=%d opts=%+v", called, gotOpts)
	}

	if err := runWithIO(t.Context(), []string{testFlagYes}, ioCfg); err == nil {
		t.Fatal("expected error for root --yes without --adult")
	}
	if gotOpts.CurrentVersion != version || !gotOpts.AutoUpdate {
		t.Fatalf("expected LabOptions CurrentVersion=%q AutoUpdate=true, got %q %t", version, gotOpts.CurrentVersion, gotOpts.AutoUpdate)
	}

	// Redirected / non-TTY stdin (e.g. `yure < /dev/null` even with a controlling /dev/tty)
	// must fail fast instead of hanging in Bubble Tea.
	for _, argv := range [][]string{nil, {testCmdLab}, {testFlagAdult, testFlagYes, "--no-splash", testFlagNoAutoLLM}} {
		stdout.Reset()
		stderr.Reset()
		err := runWithIO(t.Context(), argv, cliIO{
			in:    strings.NewReader(""),
			out:   &stdout,
			err:   &stderr,
			isTTY: false,
		})
		if err == nil || !strings.Contains(err.Error(), "TTY") {
			t.Fatalf("runWithIO(%v) with isTTY=false = %v, want TTY error", argv, err)
		}
	}
}

func makeTestTarGz(t *testing.T, binName string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	hdr := &tar.Header{
		Name:     binName,
		Mode:     0o755,
		Size:     int64(len(data)),
		Typeflag: tar.TypeReg,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newMockUpdateFixture(t *testing.T, verLatest string) (opts updater.Options, dir string, newBin []byte) {
	t.Helper()
	archiveName, binName, _, err := updater.ArchiveNameForTarget(verLatest, "darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	newBin = []byte("fake-yure-" + verLatest)
	archiveData := makeTestTarGz(t, binName, newBin)
	sum := sha256.Sum256(archiveData)
	checksums := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			w.Header().Set("Location", "https://github.com/hibalos/yure/releases/tag/"+verLatest)
			w.WriteHeader(http.StatusFound)
		case "/" + verLatest + "/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		case "/" + verLatest + "/" + archiveName:
			_, _ = w.Write(archiveData)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	dir = t.TempDir()
	exePath := filepath.Join(dir, "yure")
	if err := os.WriteFile(exePath, []byte("old-v0.1.0"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	return updater.Options{
		CurrentVersion: "v0.1.0",
		LatestURL:      srv.URL + "/latest",
		BaseURL:        srv.URL,
		GOOS:           "darwin",
		GOARCH:         "arm64",
		ExecutablePath: exePath,
		CachePath:      filepath.Join(dir, "update_check.json"),
	}, dir, newBin
}

func runUpdateCapture(t *testing.T, args []string, opts updater.Options) (stdout, stderr string, err error) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	err = runWithIO(t.Context(), args, cliIO{out: &outBuf, err: &errBuf, updaterOpts: &opts})
	return outBuf.String(), errBuf.String(), err
}

func TestUpdateSubcommand(t *testing.T) {
	t.Parallel()
	const (
		cmdUpdate = "update"
		verLatest = "v0.1.2"
	)

	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), []string{cmdHelp}, &stdout, &stderr, false); err != nil {
		t.Fatal(err)
	}
	assertContainsStrings(t, stdout.String(), "yure update")

	stdout.Reset()
	stderr.Reset()
	if err := run(t.Context(), []string{cmdUpdate, "--help"}, &stdout, &stderr, false); err != nil {
		t.Fatalf("update --help failed: %v", err)
	}
	assertContainsStrings(t, stderr.String(), "Usage: yure update")

	opts, _, newBin := newMockUpdateFixture(t, verLatest)
	out, _, err := runUpdateCapture(t, []string{cmdUpdate, "--check"}, opts)
	if err != nil {
		t.Fatalf("update --check failed: %v", err)
	}
	assertContainsStrings(t, out, "Update available: v0.1.0 -> v0.1.2")
	if gotBefore, _ := os.ReadFile(opts.ExecutablePath); string(gotBefore) != "old-v0.1.0" {
		t.Fatalf("--check modified binary: %q", gotBefore)
	}

	upToDate := opts
	upToDate.CurrentVersion = verLatest
	out, _, err = runUpdateCapture(t, []string{cmdUpdate}, upToDate)
	if err != nil {
		t.Fatalf("update (up to date) failed: %v", err)
	}
	assertContainsStrings(t, out, "yure v0.1.2 is already up to date.")

	out, _, err = runUpdateCapture(t, []string{cmdUpdate}, opts)
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	assertContainsStrings(t, out, "Updated yure v0.1.0 -> v0.1.2")
	if gotAfter, _ := os.ReadFile(opts.ExecutablePath); !bytes.Equal(gotAfter, newBin) {
		t.Fatalf("binary not replaced: got %q", gotAfter)
	}
}

func TestUpdateSubcommandDevAndReadOnly(t *testing.T) {
	t.Parallel()
	const (
		cmdUpdate = "update"
		verLatest = "v0.1.2"
	)
	opts, dir, _ := newMockUpdateFixture(t, verLatest)
	devOpts := opts
	devOpts.CurrentVersion = "dev"
	devExe := filepath.Join(dir, "yure-dev")
	if err := os.WriteFile(devExe, []byte("dev"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	devOpts.ExecutablePath = devExe

	out, _, err := runUpdateCapture(t, []string{cmdUpdate}, devOpts)
	if err != nil {
		t.Fatalf("update on dev failed: %v", err)
	}
	assertContainsStrings(t, out, "not a release build", "--version v0.1.2")
	if gotDev, _ := os.ReadFile(devExe); string(gotDev) != "dev" { //nolint:gosec // reads test temp file
		t.Fatalf("dev binary must not be overwritten without --version: %q", gotDev)
	}

	out, _, err = runUpdateCapture(t, []string{cmdUpdate, "--version", verLatest}, devOpts)
	if err != nil {
		t.Fatalf("update --version on dev failed: %v", err)
	}
	assertContainsStrings(t, out, "Updated yure dev -> v0.1.2")

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		roDir := filepath.Join(t.TempDir(), "ro")
		_ = os.Mkdir(roDir, 0o755) //nolint:gosec // test dir
		roExe := filepath.Join(roDir, "yure")
		_ = os.WriteFile(roExe, []byte("ro"), 0o755)     //nolint:gosec // mock executable
		_ = os.Chmod(roDir, 0o555)                       //nolint:gosec // read-only permission test
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) }) //nolint:gosec // restore perms for TempDir cleanup
		roOpts := opts
		roOpts.ExecutablePath = roExe
		_, _, err = runUpdateCapture(t, []string{cmdUpdate}, roOpts)
		if err == nil || !errors.Is(err, updater.ErrNotWritable) || !strings.Contains(err.Error(), "permission denied") {
			t.Fatalf("expected permission denied + ErrNotWritable, got %v", err)
		}
	}
}
