package ai

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testTarServerEntry = "llama-b13895/llama-server"
	testEnvFoo         = "FOO=1"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

type tarTestEntry struct {
	name     string
	body     string
	mode     int64
	typeflag byte
	linkname string
}

func buildTarGz(t *testing.T, entries []tarTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for _, e := range entries {
		tf := e.typeflag
		if tf == 0 {
			tf = tar.TypeReg
		}
		mode := e.mode
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Name:     e.name,
			Mode:     mode,
			Typeflag: tf,
			Linkname: e.linkname,
		}
		if tf == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if tf == tar.TypeReg && e.body != "" {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type zipTestEntry struct {
	name string
	body string
	mode os.FileMode
}

func buildZipArchive(t *testing.T, entries []zipTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if e.body != "" {
			if _, err := w.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func assertNoRuntimeTempFiles(t *testing.T, parentDir string) {
	t.Helper()
	for _, pat := range []string{".yure-runtime-*.part", ".yure-runtime-stage-*", ".yure-runtime-old-*"} {
		matches, err := filepath.Glob(filepath.Join(parentDir, pat))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) > 0 {
			t.Fatalf("unexpected temp runtime artifacts in %s matching %s: %v", parentDir, pat, matches)
		}
	}
}

func TestPullModelVerifiedProgressAndChecksum(t *testing.T) {
	t.Parallel()
	payload := makeValidGGUF(3, strings.Repeat("x", 4096))
	wantSHA := sha256Hex(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/model.gguf":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		case "/slow.gguf":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:16])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	dst := filepath.Join(dir, DefaultModelFilename)
	var mu sync.Mutex
	var events [][2]int64
	err := PullModelVerified(t.Context(), srv.URL+"/model.gguf", dst, strings.ToUpper(wantSHA), func(done, total int64) {
		mu.Lock()
		events = append(events, [2]int64{done, total})
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("PullModelVerified valid failed: %v", err)
	}
	mu.Lock()
	if len(events) < 2 || events[0][0] != 0 || events[len(events)-1][0] != int64(len(payload)) {
		t.Fatalf("unexpected progress events: %+v", events)
	}
	mu.Unlock()
	assertNoPullTempFiles(t, dir)

	// Bad checksum preserves existing file and removes .part file.
	badErr := PullModelVerified(t.Context(), srv.URL+"/model.gguf", dst, strings.Repeat("a", 64), nil)
	if !errors.Is(badErr, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", badErr)
	}
	got, readErr := os.ReadFile(filepath.Clean(dst))
	if readErr != nil || !bytes.Equal(got, payload) {
		t.Fatalf("existing model altered after checksum mismatch: err=%v len=%d", readErr, len(got))
	}
	assertNoPullTempFiles(t, dir)

	// Cancellation cleans up .part file.
	cancelCtx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	slowDst := filepath.Join(dir, "slow.gguf")
	if err := PullModelVerified(cancelCtx, srv.URL+"/slow.gguf", slowDst, wantSHA, nil); err == nil {
		t.Fatal("expected cancel error")
	}
	assertNoPullTempFiles(t, dir)
}

func TestResolveRuntimeAssetSpec(t *testing.T) {
	t.Parallel()
	cases := []struct {
		goos, goarch string
		wantFile     string
		wantSHA      string
		wantFmt      ArchiveFormat
		wantBin      string
	}{
		{"darwin", "arm64", "llama-b13895-bin-macos-arm64.tar.gz", "64fbdb46d3868fc7782ecd2f1e4e17d6002773afa1a6c900b7d7fef910c90fc1", ArchiveTarGz, llamaServerBin},
		{"linux", "arm64", "llama-b13895-bin-ubuntu-arm64.tar.gz", "93bfb9d08bb6fe02f9434aed0e5a017cb89d4ae7da1f1017477b5e3bfc61b706", ArchiveTarGz, llamaServerBin},
		{"linux", "amd64", "llama-b13895-bin-ubuntu-x64.tar.gz", "81ceae9d635a396eb11a4e4d57249a70f5a59861aa32b8f43ff191abae753ae3", ArchiveTarGz, llamaServerBin},
		{"windows", "arm64", "llama-b13895-bin-win-cpu-arm64.zip", "06622ab3aff65531f51c9c359013c6df919951a8e369caaa3035b5012bcf4226", ArchiveZip, llamaServerExe},
		{"windows", "amd64", "llama-b13895-bin-win-cpu-x64.zip", "9e87a9f60fbe5dede619faf3e40b4926008b3c6f6c8e9438ec98ce192b1e9fe4", ArchiveZip, llamaServerExe},
	}
	for _, tc := range cases {
		spec, err := ResolveRuntimeAssetSpec(tc.goos, tc.goarch)
		if err != nil {
			t.Fatalf("%s/%s: unexpected err: %v", tc.goos, tc.goarch, err)
		}
		if !strings.HasSuffix(spec.URL, "/b13895/"+tc.wantFile) || spec.SHA256 != tc.wantSHA || spec.Format != tc.wantFmt || spec.BinaryName != tc.wantBin {
			t.Fatalf("%s/%s: unexpected spec %+v", tc.goos, tc.goarch, spec)
		}
	}
	_, err := ResolveRuntimeAssetSpec("darwin", "amd64")
	if !errors.Is(err, ErrUnsupportedRuntime) || !strings.Contains(err.Error(), "brew install llama.cpp") {
		t.Fatalf("darwin/amd64: expected ErrUnsupportedRuntime with brew guidance, got %v", err)
	}
}

func TestExtractTarGzRuntimeAndSymlinks(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == goosWindows {
		t.Skip("symlink extraction test targets Unix platforms")
	}
	archive := buildTarGz(t, []tarTestEntry{
		{name: "llama-b13895/", typeflag: tar.TypeDir, mode: 0o755},
		{name: testTarServerEntry, body: "#!/bin/sh\necho ok\n", mode: 0o644},
		{name: "llama-b13895/libggml.1.4.0.dylib", body: "dylib-data", mode: 0o644},
		{name: "llama-b13895/libggml.1.dylib", typeflag: tar.TypeSymlink, linkname: "libggml.1.4.0.dylib"},
		{name: "llama-b13895/libggml.dylib", typeflag: tar.TypeSymlink, linkname: "libggml.1.dylib"},
		{name: "llama-b13895/ggml-metal.metal", body: "// metal", mode: 0o644},
		{name: "llama-b13895/LICENSE", body: "MIT", mode: 0o644},
		{name: "llama-b13895/README.txt", body: "ignore me", mode: 0o644},
	})
	parent := t.TempDir()
	archivePath := filepath.Join(parent, "rt.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o600); err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(parent, LlamaRuntimeSubdir)
	binPath, err := extractRuntimeArchive(archivePath, dstDir, RuntimeAssetSpec{
		Tag:        LlamaRuntimeTag,
		Format:     ArchiveTarGz,
		BinaryName: llamaServerBin,
	})
	if err != nil {
		t.Fatalf("extractRuntimeArchive failed: %v", err)
	}
	info, err := os.Stat(binPath)
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("expected executable llama-server, info=%v err=%v", info, err)
	}
	target1, err := os.Readlink(filepath.Join(dstDir, "libggml.dylib"))
	if err != nil || target1 != "libggml.1.dylib" {
		t.Fatalf("libggml.dylib readlink=%q err=%v", target1, err)
	}
	target2, err := os.Readlink(filepath.Join(dstDir, "libggml.1.dylib"))
	if err != nil || target2 != "libggml.1.4.0.dylib" {
		t.Fatalf("libggml.1.dylib readlink=%q err=%v", target2, err)
	}
	for _, want := range []string{"ggml-metal.metal", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(dstDir, want)); err != nil {
			t.Fatalf("expected %s extracted: %v", want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dstDir, "README.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected README.txt skipped, err=%v", err)
	}
	assertNoRuntimeTempFiles(t, parent)
}

func TestExtractArchiveRejectsTraversalAndSymlinkEscape(t *testing.T) {
	t.Parallel()
	tarCases := []struct {
		name    string
		entries []tarTestEntry
	}{
		{name: "dotdot", entries: []tarTestEntry{{name: "llama-b13895/../../evil.dylib", body: "x"}}},
		{name: "abs", entries: []tarTestEntry{{name: "/etc/passwd", body: "x"}}},
		{name: "backslash", entries: []tarTestEntry{{name: `llama-b13895\..\evil.dll`, body: "x"}}},
		{name: "symlink_escape", entries: []tarTestEntry{
			{name: testTarServerEntry, body: "bin"},
			{name: "llama-b13895/libbad.dylib", typeflag: tar.TypeSymlink, linkname: "../../outside.dylib"},
		}},
		{name: "symlink_abs", entries: []tarTestEntry{
			{name: testTarServerEntry, body: "bin"},
			{name: "llama-b13895/libbad.dylib", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"},
		}},
	}
	for _, tc := range tarCases {
		t.Run("tar_"+tc.name, func(t *testing.T) {
			t.Parallel()
			parent := t.TempDir()
			data := buildTarGz(t, tc.entries)
			archivePath := filepath.Join(parent, "bad.tar.gz")
			if err := os.WriteFile(archivePath, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := extractRuntimeArchive(archivePath, filepath.Join(parent, "out"), RuntimeAssetSpec{
				Tag: LlamaRuntimeTag, Format: ArchiveTarGz, BinaryName: llamaServerBin,
			}); err == nil {
				t.Fatalf("expected error for malicious tar %s", tc.name)
			}
			assertNoRuntimeTempFiles(t, parent)
		})
	}

	// Zip extraction + ZipSlip rejection.
	parent := t.TempDir()
	goodZip := buildZipArchive(t, []zipTestEntry{
		{name: "llama-b13895/llama-server.exe", body: "mz-bin"},
		{name: "llama-b13895/ggml.dll", body: "mz-dll"},
		{name: "llama-b13895/LICENSE.txt", body: "MIT"},
		{name: "llama-b13895/notes.md", body: "skip"},
	})
	goodZipPath := filepath.Join(parent, "good.zip")
	if err := os.WriteFile(goodZipPath, goodZip, 0o600); err != nil {
		t.Fatal(err)
	}
	dstDir := filepath.Join(parent, "win-rt")
	exePath, err := extractRuntimeArchive(goodZipPath, dstDir, RuntimeAssetSpec{
		Tag: LlamaRuntimeTag, Format: ArchiveZip, BinaryName: llamaServerExe,
	})
	if err != nil {
		t.Fatalf("good zip extract failed: %v", err)
	}
	if _, err := os.Stat(exePath); err != nil {
		t.Fatalf("missing extracted exe: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "ggml.dll")); err != nil {
		t.Fatalf("missing extracted dll: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstDir, "notes.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected notes.md skipped, err=%v", err)
	}

	badZip := buildZipArchive(t, []zipTestEntry{
		{name: "../escape.dll", body: "evil"},
	})
	badZipPath := filepath.Join(parent, "bad.zip")
	if err := os.WriteFile(badZipPath, badZip, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := extractRuntimeArchive(badZipPath, filepath.Join(parent, "bad-rt"), RuntimeAssetSpec{
		Tag: LlamaRuntimeTag, Format: ArchiveZip, BinaryName: llamaServerExe,
	}); err == nil {
		t.Fatal("expected ZipSlip error")
	}
}

func TestInstallRuntimeRejectsBadSHA256AndPreservesExisting(t *testing.T) {
	t.Parallel()
	archive := buildTarGz(t, []tarTestEntry{
		{name: testTarServerEntry, body: "new-bin", mode: 0o755},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archive)
	}))
	defer srv.Close()

	parent := t.TempDir()
	dstDir := filepath.Join(parent, LlamaRuntimeSubdir)
	existingBin := touchFile(t, filepath.Join(dstDir, llamaServerBin), "old-good-bin")

	_, err := installRuntime(t.Context(), srv.Client(), RuntimeAssetSpec{
		Tag:        LlamaRuntimeTag,
		URL:        srv.URL + "/rt.tar.gz",
		SHA256:     strings.Repeat("f", 64),
		Format:     ArchiveTarGz,
		BinaryName: llamaServerBin,
	}, dstDir, func(InstallProgress) {})
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	got, readErr := os.ReadFile(filepath.Clean(existingBin))
	if readErr != nil || string(got) != "old-good-bin" {
		t.Fatalf("existing runtime bin altered: err=%v got=%q", readErr, string(got))
	}
	assertNoRuntimeTempFiles(t, parent)
}

func TestResolveLlamaServerCacheFallbackAndSidecarEnv(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", xdg)
	rtDir, err := DefaultRuntimeDir()
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(xdg, "yure", "runtime", LlamaRuntimeSubdir)
	if rtDir != wantDir {
		t.Fatalf("DefaultRuntimeDir() = %q, want %q", rtDir, wantDir)
	}
	cachedBin, err := DefaultRuntimeServerPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(cachedBin), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachedBin, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // test executable under t.TempDir()
		t.Fatal(err)
	}
	noLook := func(string) (string, error) { return "", errors.New("not found") }
	got, err := resolveLlamaServerForOS("", "", runtime.GOOS, noLook, runtimeServerFallbackPaths(runtime.GOOS))
	if err != nil || got != cachedBin {
		t.Fatalf("expected cached runtime fallback %q, got %q err=%v", cachedBin, got, err)
	}

	// sidecarEnv prepends directory on darwin and linux, deduplicates when first, leaves Windows alone.
	envBinPath := filepath.Join(t.TempDir(), llamaServerBin)
	wantEnvDir := filepath.Dir(envBinPath)
	darwinEnv := sidecarEnv([]string{testEnvFoo, "DYLD_LIBRARY_PATH=/usr/lib"}, envBinPath, goosDarwin)
	if !strings.Contains(strings.Join(darwinEnv, "\n"), "DYLD_LIBRARY_PATH="+wantEnvDir+":/usr/lib") {
		t.Fatalf("unexpected darwin env: %v", darwinEnv)
	}
	darwinDedup := sidecarEnv(darwinEnv, envBinPath, goosDarwin)
	if strings.Join(darwinDedup, "\n") != strings.Join(darwinEnv, "\n") {
		t.Fatalf("expected deduped darwin env: got %v want %v", darwinDedup, darwinEnv)
	}
	linuxEnv := sidecarEnv([]string{testEnvFoo}, envBinPath, goosLinux)
	if !strings.Contains(strings.Join(linuxEnv, "\n"), "LD_LIBRARY_PATH="+wantEnvDir) {
		t.Fatalf("unexpected linux env: %v", linuxEnv)
	}
	winBase := []string{testEnvFoo}
	winEnv := sidecarEnv(winBase, `C:\rt\llama-server.exe`, goosWindows)
	if strings.Join(winEnv, "\n") != testEnvFoo {
		t.Fatalf("unexpected windows env: %v", winEnv)
	}
}

func TestInstallLocalLLMSkipsExistingAndHealthy(t *testing.T) {
	t.Parallel()
	var dlHits atomic.Int32
	dlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		dlHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer dlSrv.Close()

	// Case 1: Already healthy server URL -> 0 download requests.
	healthySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == healthPath {
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer healthySrv.Close()
	c, cleanup, _, err := InstallLocalLLM(t.Context(), InstallLocalLLMOptions{
		AutoClientOpts: AutoClientOptions{LLMURL: healthySrv.URL},
		ModelURL:       dlSrv.URL + "/model.gguf",
		RuntimeSpecOverride: &RuntimeAssetSpec{
			Tag: LlamaRuntimeTag, URL: dlSrv.URL + "/rt.tar.gz", Format: ArchiveTarGz, BinaryName: llamaServerBin,
		},
		StartSidecar: true,
	}, nil)
	defer cleanup()
	if err != nil || c.BaseURL != healthySrv.URL || dlHits.Load() != 0 {
		t.Fatalf("healthy reuse failed: url=%q hits=%d err=%v", c.BaseURL, dlHits.Load(), err)
	}

	// Case 2: Both server and model already resolved locally -> 0 download requests.
	existingModel := touchFile(t, filepath.Join(t.TempDir(), DefaultModelFilename), "gguf")
	existingSrv := touchFile(t, filepath.Join(t.TempDir(), llamaServerBin), "bin")
	_, cleanup2, _, err := InstallLocalLLM(t.Context(), InstallLocalLLMOptions{
		AutoClientOpts: AutoClientOptions{LLMURL: "http://127.0.0.1:1"},
		ModelURL:       dlSrv.URL + "/model.gguf",
		RuntimeSpecOverride: &RuntimeAssetSpec{
			Tag: LlamaRuntimeTag, URL: dlSrv.URL + "/rt.tar.gz", Format: ArchiveTarGz, BinaryName: llamaServerBin,
		},
		ResolveServerFn: func(string) (string, error) { return existingSrv, nil },
		ResolveModelFn:  func(string) (string, error) { return existingModel, nil },
		StartSidecar:    false,
	}, nil)
	defer cleanup2()
	if err != nil || dlHits.Load() != 0 {
		t.Fatalf("expected skip downloads when both exist, hits=%d err=%v", dlHits.Load(), err)
	}
}

func TestInstallLocalLLMEndToEndWithMockServerAndSidecar(t *testing.T) {
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var rtArchive []byte
	var rtFmt ArchiveFormat
	var rtBin string
	if runtime.GOOS == goosWindows {
		rtFmt = ArchiveZip
		rtBin = llamaServerExe
		script := fmt.Sprintf("@echo off\r\nset YURE_FAKE_LLAMA_HELPER=1\r\nset YURE_FAKE_LLAMA_MODE=ok\r\n\"%s\" -test.run=TestHelperFakeLlamaServer -- %%*\r\n", exe)
		rtArchive = buildZipArchive(t, []zipTestEntry{{name: "llama-b13895/llama-server.exe", body: script}})
	} else {
		rtFmt = ArchiveTarGz
		rtBin = llamaServerBin
		script := fmt.Sprintf("#!/bin/sh\nYURE_FAKE_LLAMA_HELPER=1 YURE_FAKE_LLAMA_MODE=ok exec %q -test.run=TestHelperFakeLlamaServer -- \"$@\"\n", exe)
		rtArchive = buildTarGz(t, []tarTestEntry{{name: testTarServerEntry, body: script, mode: 0o755}})
	}
	modelBytes := makeValidGGUF(3, "-integrated-install-model")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rt":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(rtArchive)
		case "/model.gguf":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(modelBytes)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	var phases []InstallPhase
	var mu sync.Mutex
	startSidecar := runtime.GOOS != goosWindows
	client, cleanup, note, err := InstallLocalLLM(t.Context(), InstallLocalLLMOptions{
		AutoClientOpts: AutoClientOptions{
			LLMURL:         "http://127.0.0.1:1",
			StartupTimeout: 5 * time.Second,
		},
		ModelURL:     srv.URL + "/model.gguf",
		ModelSHA256:  sha256Hex(modelBytes),
		ModelDstPath: filepath.Join(root, "models", DefaultModelFilename),
		RuntimeSpecOverride: &RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			URL:        srv.URL + "/rt",
			SHA256:     sha256Hex(rtArchive),
			Format:     rtFmt,
			BinaryName: rtBin,
		},
		RuntimeDstDir:   filepath.Join(root, "runtime", LlamaRuntimeSubdir),
		StartSidecar:    startSidecar,
		ResolveServerFn: func(string) (string, error) { return "", ErrLlamaServerNotFound },
		ResolveModelFn:  func(string) (string, error) { return "", ErrModelNotFound },
	}, func(p InstallProgress) {
		mu.Lock()
		phases = append(phases, p.Phase)
		mu.Unlock()
	})
	if err != nil {
		t.Fatalf("InstallLocalLLM end-to-end failed: %v", err)
	}
	defer cleanup()
	if startSidecar {
		if !strings.Contains(note, "auto-started") || !client.Healthy(t.Context()) {
			t.Fatalf("expected healthy auto-started sidecar, note=%q url=%q", note, client.BaseURL)
		}
		cleanup()
		if client.Healthy(t.Context()) {
			t.Fatal("expected sidecar stopped after cleanup")
		}
	}

	mu.Lock()
	defer mu.Unlock()
	wantPhases := []InstallPhase{InstallPhaseChecking, InstallPhaseRuntime, InstallPhaseExtract, InstallPhaseModel, InstallPhaseReady}
	if startSidecar {
		wantPhases = append(wantPhases, InstallPhaseStarting)
	}
	for _, want := range wantPhases {
		if !slices.Contains(phases, want) {
			t.Fatalf("missing install phase %q in %v", want, phases)
		}
	}
}

func TestInstallLocalLLMCancelCleansUp(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Millisecond)
	defer cancel()
	_, cleanup, _, err := InstallLocalLLM(ctx, InstallLocalLLMOptions{
		AutoClientOpts: AutoClientOptions{LLMURL: "http://127.0.0.1:1"},
		RuntimeSpecOverride: &RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			URL:        srv.URL + "/rt.tar.gz",
			SHA256:     strings.Repeat("0", 64),
			Format:     ArchiveTarGz,
			BinaryName: llamaServerBin,
		},
		RuntimeDstDir:   filepath.Join(root, "runtime", LlamaRuntimeSubdir),
		ResolveServerFn: func(string) (string, error) { return "", ErrLlamaServerNotFound },
		ResolveModelFn:  func(string) (string, error) { return "", ErrModelNotFound },
	}, nil)
	defer cleanup()
	if err == nil {
		t.Fatal("expected cancel error")
	}
	assertNoRuntimeTempFiles(t, filepath.Join(root, "runtime"))
}
