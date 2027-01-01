package ai

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hibalos/yure/internal/config"
)

const (
	defaultLLMURL          = "http://127.0.0.1:8080"
	defaultCtxSize         = 2048
	defaultStartupTimeout  = 30 * time.Second
	defaultGraceTimeout    = 2 * time.Second
	healthPollInterval     = 100 * time.Millisecond
	maxCapturedStderrBytes = 4096
	modelFileV2            = "edama-yure-m20-v2.gguf"
	modelFileV1            = "edama-yure-m20-v1.gguf"
	goosWindows            = "windows"
	llamaServerBin         = "llama-server"
	llamaServerExe         = "llama-server.exe"
)

// ErrModelNotFound indicates that no local edama-yure GGUF model could be located.
var ErrModelNotFound = errors.New("edama-yure GGUF model not found")

// ErrLlamaServerNotFound indicates that the llama-server executable could not be located.
var ErrLlamaServerNotFound = errors.New("llama-server binary not found")

// ModelCandidate describes one checked location during local GGUF discovery.
type ModelCandidate struct {
	Path   string
	Source string
	Size   int64
	Exists bool
}

// DefaultModelDir returns the cache directory used to store downloaded yure GGUF models.
func DefaultModelDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "yure", "models"), nil
	}
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "yure", "models"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve model cache directory: %w", err)
	}
	return filepath.Join(home, ".cache", "yure", "models"), nil
}

func cacheSearchDirs() []string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return []string{filepath.Join(xdg, "yure", "models")}
	}
	var dirs []string
	if def, err := DefaultModelDir(); err == nil && def != "" {
		dirs = append(dirs, def)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		fallback := filepath.Join(home, ".cache", "yure", "models")
		if !slices.Contains(dirs, fallback) {
			dirs = append(dirs, fallback)
		}
	}
	return dirs
}

func discoveryEnv() (cwd, exeDir string, cacheDirs []string) {
	cwd, _ = os.Getwd()
	if exe, err := os.Executable(); err == nil && exe != "" {
		exeDir = filepath.Dir(exe)
	}
	return cwd, exeDir, cacheSearchDirs()
}

func regularFileSize(path string) (int64, bool) {
	if strings.TrimSpace(path) == "" {
		return 0, false
	}
	info, err := os.Stat(path) //nolint:gosec // checks existence/size of resolved local GGUF path
	if err != nil || info.IsDir() {
		return 0, false
	}
	return info.Size(), true
}

func globRegularDesc(pattern string) []string {
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) == 0 {
		return nil
	}
	slices.SortFunc(matches, func(a, b string) int {
		return cmp.Compare(b, a)
	})
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if _, ok := regularFileSize(m); ok {
			out = append(out, m)
		}
	}
	return out
}

func collectModelCandidates(explicit, envModel, cwd, exeDir string, cacheDirs []string) []ModelCandidate {
	var list []ModelCandidate
	addPath := func(path, source string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		sz, ok := regularFileSize(path)
		list = append(list, ModelCandidate{Path: path, Source: source, Size: sz, Exists: ok})
	}
	addGlob := func(pattern, source string) {
		for _, m := range globRegularDesc(pattern) {
			addPath(m, source)
		}
	}

	if strings.TrimSpace(explicit) != "" {
		addPath(explicit, "flag:--model")
		return list
	}
	if strings.TrimSpace(envModel) != "" {
		addPath(envModel, "env:YURE_MODEL")
	}
	if cwd != "" {
		addPath(filepath.Join(cwd, "train", "outputs", "m20_v2", modelFileV2), "cwd:m20_v2")
		addPath(filepath.Join(cwd, "train", "outputs", "m20_v1", modelFileV1), "cwd:m20_v1")
	}
	if exeDir != "" {
		addGlob(filepath.Join(exeDir, "edama-yure-*.gguf"), "exe_dir")
	}
	for _, dir := range cacheDirs {
		addPath(filepath.Join(dir, modelFileV2), "cache:m20_v2")
	}
	for _, dir := range cacheDirs {
		addPath(filepath.Join(dir, modelFileV1), "cache:m20_v1")
	}
	for _, dir := range cacheDirs {
		addGlob(filepath.Join(dir, "*.gguf"), "cache:glob")
	}
	return list
}

func resolveModelPathWith(explicit, envModel, cwd, exeDir string, cacheDirs []string) (string, error) {
	candidates := collectModelCandidates(explicit, envModel, cwd, exeDir, cacheDirs)
	if strings.TrimSpace(explicit) != "" {
		if len(candidates) > 0 && candidates[0].Exists {
			return candidates[0].Path, nil
		}
		return "", fmt.Errorf("%w: --model %q does not exist or is a directory", ErrModelNotFound, explicit)
	}
	for _, c := range candidates {
		if c.Exists {
			return c.Path, nil
		}
	}
	return "", fmt.Errorf("%w: checked YURE_MODEL, ./train/outputs/m20_v{2,1}, executable dir, and cache dir", ErrModelNotFound)
}

// ListModelCandidates returns all model paths inspected for diagnostics in priority order.
func ListModelCandidates(explicit string) []ModelCandidate {
	cwd, exeDir, cacheDirs := discoveryEnv()
	return collectModelCandidates(explicit, os.Getenv("YURE_MODEL"), cwd, exeDir, cacheDirs)
}

// ResolveModelPath locates the highest-priority local edama-yure GGUF model.
func ResolveModelPath(explicit string) (string, error) {
	cwd, exeDir, cacheDirs := discoveryEnv()
	return resolveModelPathWith(explicit, os.Getenv("YURE_MODEL"), cwd, exeDir, cacheDirs)
}

func isWindowsExecutableExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".bat", ".cmd", ".com":
		return true
	default:
		return false
	}
}

func isExecutableFileForOS(path, goos string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path) //nolint:gosec // checks executable bit or extension of resolved local llama-server binary
	if err != nil || info.IsDir() {
		return false
	}
	if goos == goosWindows {
		return isWindowsExecutableExt(path)
	}
	return info.Mode()&0o111 != 0
}

func lookUpLlamaServer(goos string, lookPath func(string) (string, error)) (string, error) {
	if goos == goosWindows {
		if p, err := lookPath(llamaServerExe); err == nil {
			return p, nil
		}
	}
	return lookPath(llamaServerBin)
}

func llamaServerFallbacks(goos string) []string {
	if goos == goosWindows {
		var out []string
		if localApp := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localApp != "" {
			out = append(out,
				filepath.Join(localApp, "llama.cpp", llamaServerExe),
				filepath.Join(localApp, "Programs", "llama.cpp", llamaServerExe),
				filepath.Join(localApp, "Microsoft", "WinGet", "Links", llamaServerExe),
			)
		}
		if progFiles := strings.TrimSpace(os.Getenv("ProgramFiles")); progFiles != "" {
			out = append(out, filepath.Join(progFiles, "llama.cpp", llamaServerExe))
		}
		if profile := strings.TrimSpace(os.Getenv("USERPROFILE")); profile != "" {
			out = append(out, filepath.Join(profile, "scoop", "shims", llamaServerExe))
		}
		return out
	}
	return []string{"/opt/homebrew/bin/llama-server", "/usr/local/bin/llama-server"}
}

func resolveLlamaServerForOS(
	explicit string,
	envBin string,
	goos string,
	lookPath func(string) (string, error),
	fallbacks []string,
) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		if isExecutableFileForOS(explicit, goos) {
			return explicit, nil
		}
		if p, err := lookPath(explicit); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("%w: %q is not executable", ErrLlamaServerNotFound, explicit)
	}
	if strings.TrimSpace(envBin) != "" {
		if isExecutableFileForOS(envBin, goos) {
			return envBin, nil
		}
		if p, err := lookPath(envBin); err == nil {
			return p, nil
		}
	}
	if p, err := lookUpLlamaServer(goos, lookPath); err == nil {
		return p, nil
	}
	for _, fb := range fallbacks {
		if isExecutableFileForOS(fb, goos) {
			return fb, nil
		}
	}
	if goos == goosWindows {
		return "", fmt.Errorf("%w: checked YURE_LLAMA_SERVER, PATH (llama-server.exe), %%LOCALAPPDATA%%\\llama.cpp, %%ProgramFiles%%\\llama.cpp, and scoop shims", ErrLlamaServerNotFound)
	}
	return "", fmt.Errorf("%w: checked YURE_LLAMA_SERVER, PATH, /opt/homebrew/bin, and /usr/local/bin", ErrLlamaServerNotFound)
}

func resolveLlamaServerWith(
	explicit string,
	envBin string,
	lookPath func(string) (string, error),
	fallbacks []string,
) (string, error) {
	return resolveLlamaServerForOS(explicit, envBin, runtime.GOOS, lookPath, fallbacks)
}

// ResolveLlamaServer locates the llama-server executable.
func ResolveLlamaServer(explicit string) (string, error) {
	return resolveLlamaServerForOS(
		explicit,
		os.Getenv("YURE_LLAMA_SERVER"),
		runtime.GOOS,
		exec.LookPath,
		llamaServerFallbacks(runtime.GOOS),
	)
}

// SidecarOptions configures a managed local llama-server child process.
type SidecarOptions struct {
	ModelPath      string
	ServerBin      string
	CtxSize        int
	StartupTimeout time.Duration
	Stderr         io.Writer
}

// ManagedServer represents a yure-owned local llama-server sidecar process.
type ManagedServer struct {
	baseURL      string
	modelPath    string
	cmd          *exec.Cmd
	procCancel   context.CancelFunc
	waitDone     chan struct{}
	waitErr      error
	closeOnce    sync.Once
	closeErr     error
	graceTimeout time.Duration
}

// URL returns the local HTTP base URL served by the managed llama-server.
func (s *ManagedServer) URL() string {
	return s.baseURL
}

// ModelPath returns the GGUF path loaded by the managed llama-server.
func (s *ManagedServer) ModelPath() string {
	return s.modelPath
}

// Close idempotently stops the managed llama-server process group (SIGTERM, then SIGKILL).
func (s *ManagedServer) Close() error {
	s.closeOnce.Do(func() {
		defer s.procCancel()
		select {
		case <-s.waitDone:
			s.closeErr = s.waitErr
			return
		default:
		}
		if s.cmd != nil && s.cmd.Process != nil {
			_ = signalProcessGroup(s.cmd.Process.Pid, false)
		}
		grace := s.graceTimeout
		if grace <= 0 {
			grace = defaultGraceTimeout
		}
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-s.waitDone:
		case <-timer.C:
			if s.cmd != nil && s.cmd.Process != nil {
				_ = signalProcessGroup(s.cmd.Process.Pid, true)
			}
			s.procCancel()
			<-s.waitDone
		}
		s.closeErr = s.waitErr
	})
	return s.closeErr
}

type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return len(p), nil
	}
	if len(p) >= b.max {
		b.buf.Reset()
		b.buf.Write(p[len(p)-b.max:])
		return len(p), nil
	}
	if overflow := b.buf.Len() + len(p) - b.max; overflow > 0 {
		data := b.buf.Bytes()[overflow:]
		b.buf.Reset()
		b.buf.Write(data)
	}
	b.buf.Write(p)
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(b.buf.String())
}

func pickFreePort(ctx context.Context) (int, error) {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("allocate free port: %w", err)
	}
	defer func() { _ = ln.Close() }()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("allocate free port: unexpected listener address type")
	}
	return addr.Port, nil
}

func probeHealth(ctx context.Context, hc *http.Client, healthURL string) (ready bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return false
	}
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

func waitForSidecarReady(ctx context.Context, s *ManagedServer, timeout time.Duration, stderrTail *tailBuffer) error {
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	hc := &http.Client{Timeout: healthTimeout}
	healthURL := s.baseURL + healthPath
	ticker := time.NewTicker(healthPollInterval)
	defer timerStop(ticker)

	for {
		if probeHealth(waitCtx, hc, healthURL) {
			return nil
		}
		select {
		case <-s.waitDone:
			detail := stderrTail.String()
			if detail != "" {
				return fmt.Errorf("llama-server exited during startup (%w): %s", s.waitErr, detail)
			}
			return fmt.Errorf("llama-server exited during startup: %w", s.waitErr)
		case <-waitCtx.Done():
			detail := stderrTail.String()
			if detail != "" {
				return fmt.Errorf("llama-server startup timed out/canceled (%w): %s", waitCtx.Err(), detail)
			}
			return fmt.Errorf("llama-server startup timed out/canceled: %w", waitCtx.Err())
		case <-ticker.C:
		}
	}
}

func timerStop(t *time.Ticker) {
	t.Stop()
}

// StartManagedServer spawns llama-server on an ephemeral localhost port and waits for HTTP 200 /health.
func StartManagedServer(ctx context.Context, opts SidecarOptions) (*ManagedServer, error) {
	modelPath := opts.ModelPath
	if strings.TrimSpace(modelPath) == "" {
		var err error
		modelPath, err = ResolveModelPath("")
		if err != nil {
			return nil, err
		}
	} else if _, ok := regularFileSize(modelPath); !ok {
		return nil, fmt.Errorf("%w: %q does not exist or is a directory", ErrModelNotFound, modelPath)
	}
	serverBin := opts.ServerBin
	if strings.TrimSpace(serverBin) == "" {
		var err error
		serverBin, err = ResolveLlamaServer("")
		if err != nil {
			return nil, err
		}
	}
	ctxSize := opts.CtxSize
	if ctxSize <= 0 {
		ctxSize = defaultCtxSize
	}
	startupTimeout := opts.StartupTimeout
	if startupTimeout <= 0 {
		startupTimeout = defaultStartupTimeout
	}

	port, err := pickFreePort(ctx)
	if err != nil {
		return nil, err
	}
	procCtx, procCancel := context.WithCancel(context.Background())
	args := []string{
		"-m", modelPath,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--ctx-size", strconv.Itoa(ctxSize),
		"--log-disable",
	}
	cmd := exec.CommandContext(procCtx, serverBin, args...) //nolint:gosec // serverBin and modelPath are resolved local paths for llama-server sidecar
	configureProcessGroup(cmd)

	stderrTail := &tailBuffer{max: maxCapturedStderrBytes}
	if opts.Stderr != nil {
		cmd.Stderr = io.MultiWriter(opts.Stderr, stderrTail)
	} else {
		cmd.Stderr = stderrTail
	}
	if err := cmd.Start(); err != nil {
		procCancel()
		return nil, fmt.Errorf("start llama-server: %w", err)
	}

	srv := &ManagedServer{
		baseURL:      fmt.Sprintf("http://127.0.0.1:%d", port),
		modelPath:    modelPath,
		cmd:          cmd,
		procCancel:   procCancel,
		waitDone:     make(chan struct{}),
		graceTimeout: defaultGraceTimeout,
	}
	go func() {
		srv.waitErr = cmd.Wait()
		close(srv.waitDone)
	}()

	if err := waitForSidecarReady(ctx, srv, startupTimeout, stderrTail); err != nil {
		_ = srv.Close()
		return nil, err
	}
	return srv, nil
}

// AutoClientOptions configures automatic reuse or sidecar startup for a local LLM Client.
type AutoClientOptions struct {
	LLMURL         string
	ModelPath      string
	ServerBin      string
	NoAutoLLM      bool
	CtxSize        int
	StartupTimeout time.Duration
	Stderr         io.Writer
}

func isDefaultLocalLLMURL(explicitURL string) bool {
	effective := strings.TrimRight(cmp.Or(explicitURL, os.Getenv("YURE_LLM_URL"), defaultLLMURL), "/")
	return effective == defaultLLMURL || effective == "http://localhost:8080"
}

// EnsureClient returns a healthy existing Client, auto-starts a managed llama-server
// sidecar when using the default local URL, or gracefully falls back to offline mode.
func EnsureClient(ctx context.Context, opts AutoClientOptions) (client *Client, cleanup func(), note string, err error) {
	noop := func() {}
	baseClient := NewClient(opts.LLMURL)
	if baseClient.Healthy(ctx) {
		return baseClient, noop, "", nil
	}
	if opts.NoAutoLLM || !isDefaultLocalLLMURL(opts.LLMURL) {
		return baseClient, noop, "", nil
	}

	modelPath, err := ResolveModelPath(opts.ModelPath)
	if err != nil {
		note = fmt.Sprintf(
			"[yure] local LLM model not found (%v); falling back to offline mode. Run `yure model status` or `yure model pull --url <gguf-url>`.",
			err,
		)
		return baseClient, noop, note, nil
	}
	serverBin, err := ResolveLlamaServer(opts.ServerBin)
	if err != nil {
		note = fmt.Sprintf(
			"[yure] llama-server not found (%v); falling back to offline mode. Install llama.cpp and run `yure model status`.",
			err,
		)
		return baseClient, noop, note, nil
	}

	srv, err := StartManagedServer(ctx, SidecarOptions{
		ModelPath:      modelPath,
		ServerBin:      serverBin,
		CtxSize:        opts.CtxSize,
		StartupTimeout: opts.StartupTimeout,
		Stderr:         opts.Stderr,
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, noop, "", ctx.Err()
		}
		note = fmt.Sprintf("[yure] failed to auto-start local LLM (%v); falling back to offline mode.", err)
		return baseClient, noop, note, nil
	}
	note = fmt.Sprintf("[yure] auto-started local LLM (%s) on %s", filepath.Base(modelPath), srv.URL())
	return NewClient(srv.URL()), func() { _ = srv.Close() }, note, nil
}

type progressWriter struct {
	w         io.Writer
	total     int64
	written   int64
	lastPrint int64
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n := len(b)
	p.written += int64(n)
	const step = 16 * 1024 * 1024
	if p.w != nil && (p.written-p.lastPrint >= step || (p.total > 0 && p.written == p.total)) {
		p.lastPrint = p.written
		if p.total > 0 {
			_, _ = fmt.Fprintf(p.w, "\rdownloaded %.1f / %.1f MiB", float64(p.written)/(1024*1024), float64(p.total)/(1024*1024))
		} else {
			_, _ = fmt.Fprintf(p.w, "\rdownloaded %.1f MiB", float64(p.written)/(1024*1024))
		}
	}
	return n, nil
}

const minGGUFHeaderBytes = 24

func validateGGUFFile(path string) error {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("open downloaded model file: %w", err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat downloaded model file: %w", err)
	}
	if info.Size() < minGGUFHeaderBytes {
		return fmt.Errorf("invalid GGUF file: size %d bytes is smaller than minimum header (%d bytes)", info.Size(), minGGUFHeaderBytes)
	}
	var hdr [8]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return fmt.Errorf("read GGUF header: %w", err)
	}
	if string(hdr[0:4]) != "GGUF" {
		return errors.New("invalid GGUF file: missing GGUF magic header")
	}
	ver := binary.LittleEndian.Uint32(hdr[4:8])
	if ver != 2 && ver != 3 {
		return fmt.Errorf("invalid GGUF file: unsupported version %d (expected 2 or 3)", ver)
	}
	return nil
}

func writeStreamToFile(ctx context.Context, srcURL string, f *os.File, progress io.Writer) (int64, error) {
	safeURL := config.SanitizeURL(srcURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		_ = f.Close()
		return 0, fmt.Errorf("build download request for %s: %s", safeURL, sanitizeNetErr(err))
	}
	httpClient := &http.Client{}
	resp, err := httpClient.Do(req)
	if err != nil {
		_ = f.Close()
		return 0, fmt.Errorf("download model from %s: %s", safeURL, sanitizeNetErr(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		_ = f.Close()
		return 0, fmt.Errorf("download model %s HTTP %d: %s", safeURL, resp.StatusCode, resp.Status)
	}

	var dst io.Writer = f
	if progress != nil {
		dst = io.MultiWriter(f, &progressWriter{w: progress, total: resp.ContentLength})
	}
	written, copyErr := io.Copy(dst, resp.Body)
	if progress != nil && written > 0 {
		_, _ = fmt.Fprintln(progress)
	}
	if copyErr != nil {
		_ = f.Close()
		return 0, fmt.Errorf("download model stream: %w", copyErr)
	}
	if written == 0 {
		_ = f.Close()
		return 0, errors.New("downloaded model file is empty")
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return 0, fmt.Errorf("sync model file: %w", err)
	}
	if err := f.Close(); err != nil {
		return 0, fmt.Errorf("close model file: %w", err)
	}
	return written, nil
}

// PullModel downloads a GGUF file over HTTP(S) to a unique temp file, validates its header,
// and atomically renames it into place so existing models stay intact on failure.
func PullModel(ctx context.Context, srcURL, dstPath string, progress io.Writer) error {
	safeURL := config.SanitizeURL(srcURL)
	parsed, err := url.Parse(strings.TrimSpace(srcURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid model URL %q (expected http:// or https://)", safeURL)
	}
	if strings.TrimSpace(dstPath) == "" {
		return errors.New("destination model path must not be empty")
	}
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create model directory: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".yure-pull-*.part")
	if err != nil {
		return fmt.Errorf("create temp model file: %w", err)
	}
	partPath := tmp.Name()
	removePart := true
	defer func() {
		if removePart {
			_ = os.Remove(partPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp model file: %w", err)
	}

	if _, err := writeStreamToFile(ctx, parsed.String(), tmp, progress); err != nil {
		return err
	}
	if err := validateGGUFFile(partPath); err != nil {
		return err
	}
	if err := os.Rename(partPath, dstPath); err != nil {
		return fmt.Errorf("finalize model file: %w", err)
	}
	removePart = false
	return nil
}
