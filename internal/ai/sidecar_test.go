package ai

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	testJSONChoices = "choices"
	testJSONContent = "content"
	testJSONFinish  = "finish_reason"
	testFinishStop  = "stop"
)

func encodeFakeChoice(w http.ResponseWriter, finish, content string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		testJSONChoices: []map[string]any{
			{testJSONFinish: finish, "message": map[string]string{testJSONContent: content}},
		},
	})
}

func parseHelperPort(args []string) string {
	for i := range len(args) - 1 {
		if args[i] == "--port" {
			return args[i+1]
		}
	}
	return "0"
}

func runFakeLlamaHelper(t *testing.T, mode, port string) {
	t.Helper()
	switch mode {
	case "crash":
		_, _ = fmt.Fprintln(os.Stderr, "simulated fatal load error")
		os.Exit(2)
	case "ignore_term":
		signal.Ignore(syscall.SIGTERM)
	}

	var hits atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc(healthPath, func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if mode == "hang" || (mode == "ok" && n <= 2) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"message":"Loading model"}}`))
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, _ *http.Request) {
		encodeFakeChoice(w, testFinishStop, "fake ok")
	})

	srv := &http.Server{
		Addr:              "127.0.0.1:" + port,
		Handler:           mux,
		ReadHeaderTimeout: 2 * time.Second,
	}
	sigCh := make(chan os.Signal, 1)
	if mode != "ignore_term" {
		signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	}
	go func() {
		<-sigCh
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()
	err := srv.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestHelperFakeLlamaServer(t *testing.T) {
	t.Parallel()
	if os.Getenv("YURE_FAKE_LLAMA_HELPER") != "1" {
		return
	}
	runFakeLlamaHelper(t, os.Getenv("YURE_FAKE_LLAMA_MODE"), parseHelperPort(os.Args))
}

func writeFakeServerWrapper(t *testing.T, mode string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == goosWindows {
		wrapper := filepath.Join(t.TempDir(), "llama-server.cmd")
		script := fmt.Sprintf("@echo off\r\nset YURE_FAKE_LLAMA_HELPER=1\r\nset YURE_FAKE_LLAMA_MODE=%s\r\n\"%s\" -test.run=TestHelperFakeLlamaServer -- %%*\r\n", mode, exe)
		if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil { //nolint:gosec // executable test wrapper script inside t.TempDir()
			t.Fatal(err)
		}
		return wrapper
	}
	wrapper := filepath.Join(t.TempDir(), "llama-server")
	script := fmt.Sprintf("#!/bin/sh\nYURE_FAKE_LLAMA_HELPER=1 YURE_FAKE_LLAMA_MODE=%q exec %q -test.run=TestHelperFakeLlamaServer -- \"$@\"\n", mode, exe)
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil { //nolint:gosec // executable test wrapper script inside t.TempDir()
		t.Fatal(err)
	}
	return wrapper
}

func touchFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertResolvedModel(t *testing.T, label, explicit, envM, cwd, exeDir, cacheDir, want string) {
	t.Helper()
	got, err := resolveModelPathWith(explicit, envM, cwd, exeDir, []string{cacheDir})
	if err != nil || got != want {
		t.Fatalf("%s: got=%q err=%v want=%q", label, got, err, want)
	}
}

func TestResolveModelPathPriority(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cwd := filepath.Join(root, "cwd")
	exeDir := filepath.Join(root, "bin")
	cacheDir := filepath.Join(root, "cache")

	cacheGlob := touchFile(t, filepath.Join(cacheDir, "z-custom.gguf"), "cg")
	assertResolvedModel(t, "tier8 cache glob", "", "", cwd, exeDir, cacheDir, cacheGlob)
	cacheV1 := touchFile(t, filepath.Join(cacheDir, modelFileV1), "cv1")
	assertResolvedModel(t, "tier7 cache v1", "", "", cwd, exeDir, cacheDir, cacheV1)
	cacheV2 := touchFile(t, filepath.Join(cacheDir, modelFileV2), "cv2")
	assertResolvedModel(t, "tier6 cache v2", "", "", cwd, exeDir, cacheDir, cacheV2)
	_ = touchFile(t, filepath.Join(exeDir, "edama-yure-m20-v1.gguf"), "ev1")
	exeV2 := touchFile(t, filepath.Join(exeDir, "edama-yure-m20-v2.gguf"), "ev2")
	assertResolvedModel(t, "tier5 exe dir desc", "", "", cwd, exeDir, cacheDir, exeV2)
	cwdV1 := touchFile(t, filepath.Join(cwd, "train", "outputs", "m20_v1", modelFileV1), "w1")
	assertResolvedModel(t, "tier4 cwd v1", "", "", cwd, exeDir, cacheDir, cwdV1)
	cwdV2 := touchFile(t, filepath.Join(cwd, "train", "outputs", "m20_v2", modelFileV2), "w2")
	assertResolvedModel(t, "tier3 cwd v2", "", "", cwd, exeDir, cacheDir, cwdV2)
	envM := touchFile(t, filepath.Join(root, "env.gguf"), "env")
	assertResolvedModel(t, "tier2 env", "", envM, cwd, exeDir, cacheDir, envM)
	explicitM := touchFile(t, filepath.Join(root, "explicit.gguf"), "exp")
	assertResolvedModel(t, "tier1 explicit", explicitM, envM, cwd, exeDir, cacheDir, explicitM)
	if _, err := resolveModelPathWith(filepath.Join(root, "missing.gguf"), envM, cwd, exeDir, []string{cacheDir}); !errors.Is(err, ErrModelNotFound) {
		t.Fatalf("expected ErrModelNotFound for missing explicit path, got %v", err)
	}
	if _, err := resolveModelPathWith("", "", t.TempDir(), t.TempDir(), []string{t.TempDir()}); !errors.Is(err, ErrModelNotFound) {
		t.Fatalf("expected ErrModelNotFound when empty, got %v", err)
	}
}

func TestDefaultModelDirRespectsXDGCacheHome(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", xdg)
	got, err := DefaultModelDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(xdg, "yure", "models")
	if got != want {
		t.Fatalf("DefaultModelDir() = %q, want %q", got, want)
	}
}

func isLlamaServerName(name string) bool {
	return name == llamaServerBin || (runtime.GOOS == goosWindows && name == llamaServerExe)
}

func TestResolveLlamaServerPriority(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	makeExec := func(name string) string {
		if runtime.GOOS == goosWindows {
			name += ".exe"
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // test executable inside t.TempDir()
			t.Fatal(err)
		}
		return p
	}
	exp := makeExec("exp-server")
	env := makeExec("env-server")
	pathBin := makeExec("path-server")
	fb := makeExec("fb-server")
	noLook := func(string) (string, error) { return "", errors.New("not found") }
	foundLook := func(name string) (string, error) {
		if isLlamaServerName(name) {
			return pathBin, nil
		}
		return "", errors.New("not found")
	}

	if got, err := resolveLlamaServerWith(exp, env, foundLook, []string{fb}); err != nil || got != exp {
		t.Fatalf("explicit: got=%q err=%v", got, err)
	}
	if _, err := resolveLlamaServerWith(filepath.Join(dir, "missing"), env, foundLook, []string{fb}); !errors.Is(err, ErrLlamaServerNotFound) {
		t.Fatalf("missing explicit: got err=%v", err)
	}
	if got, err := resolveLlamaServerWith("", env, foundLook, []string{fb}); err != nil || got != env {
		t.Fatalf("env: got=%q err=%v", got, err)
	}
	if got, err := resolveLlamaServerWith("", "", foundLook, []string{fb}); err != nil || got != pathBin {
		t.Fatalf("lookPath: got=%q err=%v", got, err)
	}
	if got, err := resolveLlamaServerWith("", "", noLook, []string{fb}); err != nil || got != fb {
		t.Fatalf("fallback: got=%q err=%v", got, err)
	}
	if _, err := resolveLlamaServerWith("", "", noLook, []string{filepath.Join(dir, "nope")}); !errors.Is(err, ErrLlamaServerNotFound) {
		t.Fatalf("expected ErrLlamaServerNotFound, got %v", err)
	}
}

func TestResolveLlamaServerWindows(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	winExe := touchFile(t, filepath.Join(dir, "llama.cpp", llamaServerExe), "mz")
	nonExe := touchFile(t, filepath.Join(dir, "notes.txt"), "text")
	pathExe := touchFile(t, filepath.Join(dir, "path", llamaServerExe), "mz")

	noLook := func(string) (string, error) { return "", errors.New("not found") }
	exeOnlyLook := func(name string) (string, error) {
		if name == llamaServerExe {
			return pathExe, nil
		}
		return "", errors.New("not found")
	}

	if got, err := resolveLlamaServerForOS("", "", goosWindows, exeOnlyLook, []string{winExe}); err != nil || got != pathExe {
		t.Fatalf("windows lookPath(llama-server.exe): got=%q err=%v want=%q", got, err, pathExe)
	}
	if got, err := resolveLlamaServerForOS("", "", goosWindows, noLook, []string{winExe}); err != nil || got != winExe {
		t.Fatalf("windows fallback: got=%q err=%v want=%q", got, err, winExe)
	}
	if _, err := resolveLlamaServerForOS(nonExe, "", goosWindows, noLook, nil); !errors.Is(err, ErrLlamaServerNotFound) {
		t.Fatalf("expected .txt to be rejected as non-executable on Windows, got %v", err)
	}
	if _, err := resolveLlamaServerForOS("", "", goosWindows, noLook, []string{filepath.Join(dir, "missing.exe")}); !errors.Is(err, ErrLlamaServerNotFound) || !strings.Contains(err.Error(), llamaServerExe) {
		t.Fatalf("expected Windows ErrLlamaServerNotFound mentioning %s, got %v", llamaServerExe, err)
	}
}

func TestStartManagedServerLifecycle(t *testing.T) {
	t.Parallel()
	model := touchFile(t, filepath.Join(t.TempDir(), modelFileV1), "gguf")

	t.Run("waits_503_then_200_and_closes_idempotently", func(t *testing.T) {
		t.Parallel()
		wrapper := writeFakeServerWrapper(t, "ok")
		srv, err := StartManagedServer(t.Context(), SidecarOptions{
			ModelPath:      model,
			ServerBin:      wrapper,
			CtxSize:        2048,
			StartupTimeout: 5 * time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		client := NewClient(srv.URL())
		if !client.Healthy(t.Context()) {
			t.Fatalf("expected managed server to be healthy at %s", srv.URL())
		}
		reply, err := client.complete(t.Context(), []chatMsg{{Role: roleUser, Content: "hi"}}, completeOpts{maxTokens: 8})
		if err != nil || reply != "fake ok" {
			t.Fatalf("unexpected completion: reply=%q err=%v", reply, err)
		}
		_ = srv.Close()
		_ = srv.Close()
		if client.Healthy(t.Context()) {
			t.Fatalf("expected server to be stopped after Close()")
		}
	})

	t.Run("early_crash_reports_stderr", func(t *testing.T) {
		t.Parallel()
		wrapper := writeFakeServerWrapper(t, "crash")
		_, err := StartManagedServer(t.Context(), SidecarOptions{
			ModelPath:      model,
			ServerBin:      wrapper,
			StartupTimeout: 3 * time.Second,
		})
		if err == nil || !strings.Contains(err.Error(), "simulated fatal load error") {
			t.Fatalf("expected crash error with stderr detail, got %v", err)
		}
	})

	t.Run("startup_timeout_cleans_up", func(t *testing.T) {
		t.Parallel()
		wrapper := writeFakeServerWrapper(t, "hang")
		_, err := StartManagedServer(t.Context(), SidecarOptions{
			ModelPath:      model,
			ServerBin:      wrapper,
			StartupTimeout: 350 * time.Millisecond,
		})
		if err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("expected timeout error, got %v", err)
		}
	})

	t.Run("sigkill_escalation_when_sigterm_ignored", func(t *testing.T) {
		t.Parallel()
		if runtime.GOOS == goosWindows {
			t.Skip("Windows has no SIGTERM ignore semantics")
		}
		wrapper := writeFakeServerWrapper(t, "ignore_term")
		srv, err := StartManagedServer(t.Context(), SidecarOptions{
			ModelPath:      model,
			ServerBin:      wrapper,
			StartupTimeout: 5 * time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		srv.graceTimeout = 150 * time.Millisecond
		_ = srv.Close()
		if NewClient(srv.URL()).Healthy(t.Context()) {
			t.Fatalf("expected SIGKILL to terminate ignoring process")
		}
	})
}

func TestEnsureClientPrefersExisting(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()
	c, cleanup, note, err := EnsureClient(t.Context(), AutoClientOptions{
		LLMURL:    srv.URL,
		ModelPath: filepath.Join(t.TempDir(), "should-not-load.gguf"),
	})
	defer cleanup()
	if err != nil || note != "" || c.BaseURL != srv.URL {
		t.Fatalf("expected reuse of existing server, got url=%q note=%q err=%v", c.BaseURL, note, err)
	}
}

func TestEnsureClientAutoAndFallback(t *testing.T) {
	t.Setenv("YURE_LLM_URL", defaultLLMURL)
	cOff, cleanupOff, noteOff, errOff := EnsureClient(t.Context(), AutoClientOptions{NoAutoLLM: true})
	defer cleanupOff()
	if errOff != nil || noteOff != "" || cOff == nil {
		t.Fatalf("NoAutoLLM should skip sidecar silently: note=%q err=%v", noteOff, errOff)
	}
	if NewClient("").Healthy(t.Context()) {
		t.Skip("real local llama-server is already running on :8080")
	}

	model := touchFile(t, filepath.Join(t.TempDir(), modelFileV1), "gguf")
	wrapper := writeFakeServerWrapper(t, "ok")
	c, cleanup, note, err := EnsureClient(t.Context(), AutoClientOptions{
		ModelPath:      model,
		ServerBin:      wrapper,
		StartupTimeout: 5 * time.Second,
	})
	defer cleanup()
	if err != nil || !strings.Contains(note, "auto-started local LLM ("+modelFileV1+")") {
		t.Fatalf("unexpected auto-start result: note=%q err=%v", note, err)
	}
	if !c.Healthy(t.Context()) {
		t.Fatalf("expected auto-started client to be healthy at %s", c.BaseURL)
	}
	cleanup()

	c2, cleanup2, note2, err2 := EnsureClient(t.Context(), AutoClientOptions{
		ModelPath: filepath.Join(t.TempDir(), "missing.gguf"),
	})
	defer cleanup2()
	if err2 != nil || c2 == nil || !strings.Contains(note2, "yure model status") {
		t.Fatalf("expected graceful missing-model fallback note, got note=%q err=%v", note2, err2)
	}
}

func makeValidGGUF(version uint32, extra string) []byte {
	var buf bytes.Buffer
	buf.WriteString("GGUF")
	var ver [4]byte
	binary.LittleEndian.PutUint32(ver[:], version)
	buf.Write(ver[:])
	buf.Write(make([]byte, 16))
	buf.WriteString(extra)
	return buf.Bytes()
}

func assertNoPullTempFiles(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".yure-pull-*.part"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) > 0 {
		t.Fatalf("expected no temp pull files in %s, found %v", dir, matches)
	}
}

func TestPullModel(t *testing.T) {
	t.Parallel()
	payload := makeValidGGUF(3, "-test-model-bytes-0123456789")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/model.gguf":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		case "/missing.gguf":
			w.WriteHeader(http.StatusNotFound)
		case "/slow.gguf":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		}
	}))
	defer srv.Close()

	dst := filepath.Join(t.TempDir(), "models", modelFileV2)
	var prog strings.Builder
	if err := PullModel(t.Context(), srv.URL+"/model.gguf", dst, &prog); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst) //nolint:gosec // reads test output written under t.TempDir()
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded bytes mismatch err=%v len=%d want=%d", err, len(got), len(payload))
	}
	assertNoPullTempFiles(t, filepath.Dir(dst))

	missingDst := filepath.Join(t.TempDir(), "missing.gguf")
	if err := PullModel(t.Context(), srv.URL+"/missing.gguf", missingDst, nil); err == nil {
		t.Fatal("expected HTTP 404 error")
	}
	assertNoPullTempFiles(t, filepath.Dir(missingDst))

	cancelCtx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	slowDst := filepath.Join(t.TempDir(), "slow.gguf")
	if err := PullModel(cancelCtx, srv.URL+"/slow.gguf", slowDst, nil); err == nil {
		t.Fatal("expected cancellation error")
	}
	assertNoPullTempFiles(t, filepath.Dir(slowDst))
}

func TestPullModelRejectsInvalidGGUFAndPreservesExisting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dst := filepath.Join(dir, modelFileV2)
	existing := makeValidGGUF(3, "existing-good-model")
	if err := os.WriteFile(dst, existing, 0o600); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		switch r.URL.Path {
		case "/html":
			_, _ = w.Write([]byte("<html><body>login required</body></html>"))
		case "/short":
			_, _ = w.Write([]byte("GGUF\x03\x00\x00\x00"))
		case "/v1":
			_, _ = w.Write(makeValidGGUF(1, "old"))
		case "/v99":
			_, _ = w.Write(makeValidGGUF(99, "future"))
		}
	}))
	defer srv.Close()

	for _, p := range []string{"/html", "/short", "/v1", "/v99"} {
		if err := PullModel(t.Context(), srv.URL+p, dst, nil); err == nil {
			t.Fatalf("expected PullModel(%s) to reject invalid GGUF", p)
		}
		got, err := os.ReadFile(dst) //nolint:gosec // reads test fixture under t.TempDir()
		if err != nil || !bytes.Equal(got, existing) {
			t.Fatalf("existing model altered after %s: err=%v got=%q", p, err, string(got))
		}
		assertNoPullTempFiles(t, dir)
	}
}

func TestPullModelRedactsURLCredentials(t *testing.T) {
	t.Parallel()
	dst := filepath.Join(t.TempDir(), modelFileV2)
	urls := []string{
		"ftp://user:supersecret@example.com/m.gguf?token=tok123",
		"http://user:supersecret@bad host/m.gguf?token=tok123",
		"http://user:supersecret@127.0.0.1:1/m.gguf?token=tok123",
	}
	for _, raw := range urls {
		err := PullModel(t.Context(), raw, dst, nil)
		if err == nil {
			t.Fatalf("expected error for %s", raw)
		}
		msg := err.Error()
		for _, secret := range []string{"user", "supersecret", "tok123"} {
			if strings.Contains(msg, secret) {
				t.Fatalf("PullModel error leaked %q for URL %s: %q", secret, raw, msg)
			}
		}
	}
}
