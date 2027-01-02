package ai

import (
	"archive/tar"
	"archive/zip"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/hibalos/yure/internal/config"
)

// Official local model and llama.cpp runtime constants.
const (
	DefaultModelFilename       = "edama-yure-m20-v2.gguf"
	DefaultModelURL            = "https://github.com/hibalos/yure/releases/download/models-v2/edama-yure-m20-v2.gguf"
	DefaultModelSHA256         = "8af4be51bd59010a5d97084437462f034972ecdfc950f4595667d1183938aaac"
	DefaultModelBytes    int64 = 523219392

	LlamaRuntimeTag    = "b13895"
	LlamaRuntimeSubdir = "llama-b13895"

	goosDarwin = "darwin"
	goosLinux  = "linux"

	maxExtractedFileBytes  int64 = 512 * 1024 * 1024
	maxExtractedTotalBytes int64 = 1024 * 1024 * 1024
	progressEmitInterval         = 80 * time.Millisecond
	progressEmitBytes      int64 = 256 * 1024
)

// ErrUnsupportedRuntime indicates that automatic llama-server installation does not support the target platform.
var ErrUnsupportedRuntime = errors.New("unsupported platform for automatic llama-server install")

// ErrChecksumMismatch indicates that a downloaded file did not match its expected SHA-256 digest.
var ErrChecksumMismatch = errors.New("SHA-256 checksum mismatch")

// ArchiveFormat identifies the archive container format for a runtime release asset.
type ArchiveFormat string

// Supported runtime archive formats.
const (
	ArchiveTarGz ArchiveFormat = "tar.gz"
	ArchiveZip   ArchiveFormat = "zip"
)

// RuntimeAssetSpec describes a pinned official llama-server release artifact.
type RuntimeAssetSpec struct {
	Tag        string
	GOOS       string
	GOARCH     string
	URL        string
	SHA256     string
	Format     ArchiveFormat
	BinaryName string
}

// InstallPhase identifies the current step of InstallLocalLLM.
type InstallPhase string

// Local LLM installation phases.
const (
	InstallPhaseChecking InstallPhase = "checking"
	InstallPhaseRuntime  InstallPhase = "runtime"
	InstallPhaseExtract  InstallPhase = "extract"
	InstallPhaseModel    InstallPhase = "model"
	InstallPhaseStarting InstallPhase = "starting"
	InstallPhaseReady    InstallPhase = "ready"
)

// InstallProgress reports progress during local LLM installation.
type InstallProgress struct {
	Phase      InstallPhase
	Message    string
	DoneBytes  int64
	TotalBytes int64
	Percent    int
}

// PullModelOptions configures verified model downloading.
type PullModelOptions struct {
	ExpectedSHA256 string
	ProgressWriter io.Writer
	OnProgress     func(doneBytes, totalBytes int64)
	HTTPClient     *http.Client
}

// InstallLocalLLMOptions configures integrated local LLM and runtime installation.
type InstallLocalLLMOptions struct {
	AutoClientOpts      AutoClientOptions
	ModelURL            string
	ModelSHA256         string
	ModelDstPath        string
	RuntimeSpecOverride *RuntimeAssetSpec
	RuntimeDstDir       string
	StartSidecar        bool
	ResolveServerFn     func(string) (string, error)
	ResolveModelFn      func(string) (string, error)
	HTTPClient          *http.Client
}

func llamaServerFilenameForOS(goos string) string {
	if goos == goosWindows {
		return llamaServerExe
	}
	return llamaServerBin
}

// DefaultRuntimeDir returns the cache directory used to store yure's managed llama-server runtime.
func DefaultRuntimeDir() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, "yure", "runtime", LlamaRuntimeSubdir), nil
	}
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "yure", "runtime", LlamaRuntimeSubdir), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve runtime cache directory: %w", err)
	}
	return filepath.Join(home, ".cache", "yure", "runtime", LlamaRuntimeSubdir), nil
}

// DefaultRuntimeServerPath returns the cached llama-server executable path for the current OS.
func DefaultRuntimeServerPath() (string, error) {
	dir, err := DefaultRuntimeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, llamaServerFilenameForOS(runtime.GOOS)), nil
}

func runtimeServerFallbackPaths(goos string) []string {
	binName := llamaServerFilenameForOS(goos)
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return []string{filepath.Join(xdg, "yure", "runtime", LlamaRuntimeSubdir, binName)}
	}
	var out []string
	if dir, err := DefaultRuntimeDir(); err == nil && dir != "" {
		out = append(out, filepath.Join(dir, binName))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		fb := filepath.Join(home, ".cache", "yure", "runtime", LlamaRuntimeSubdir, binName)
		if !slices.Contains(out, fb) {
			out = append(out, fb)
		}
	}
	return out
}

// ResolveRuntimeAssetSpec returns the pinned ggml-org/llama.cpp b13895 asset spec for goos/goarch.
func ResolveRuntimeAssetSpec(goos, goarch string) (RuntimeAssetSpec, error) {
	const base = "https://github.com/ggml-org/llama.cpp/releases/download/" + LlamaRuntimeTag + "/"
	switch goos + "/" + goarch {
	case "darwin/arm64":
		return RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			GOOS:       goos,
			GOARCH:     goarch,
			URL:        base + "llama-b13895-bin-macos-arm64.tar.gz",
			SHA256:     "64fbdb46d3868fc7782ecd2f1e4e17d6002773afa1a6c900b7d7fef910c90fc1",
			Format:     ArchiveTarGz,
			BinaryName: llamaServerBin,
		}, nil
	case "linux/arm64":
		return RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			GOOS:       goos,
			GOARCH:     goarch,
			URL:        base + "llama-b13895-bin-ubuntu-arm64.tar.gz",
			SHA256:     "93bfb9d08bb6fe02f9434aed0e5a017cb89d4ae7da1f1017477b5e3bfc61b706",
			Format:     ArchiveTarGz,
			BinaryName: llamaServerBin,
		}, nil
	case "linux/amd64":
		return RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			GOOS:       goos,
			GOARCH:     goarch,
			URL:        base + "llama-b13895-bin-ubuntu-x64.tar.gz",
			SHA256:     "81ceae9d635a396eb11a4e4d57249a70f5a59861aa32b8f43ff191abae753ae3",
			Format:     ArchiveTarGz,
			BinaryName: llamaServerBin,
		}, nil
	case "windows/arm64":
		return RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			GOOS:       goos,
			GOARCH:     goarch,
			URL:        base + "llama-b13895-bin-win-cpu-arm64.zip",
			SHA256:     "06622ab3aff65531f51c9c359013c6df919951a8e369caaa3035b5012bcf4226",
			Format:     ArchiveZip,
			BinaryName: llamaServerExe,
		}, nil
	case "windows/amd64":
		return RuntimeAssetSpec{
			Tag:        LlamaRuntimeTag,
			GOOS:       goos,
			GOARCH:     goarch,
			URL:        base + "llama-b13895-bin-win-cpu-x64.zip",
			SHA256:     "9e87a9f60fbe5dede619faf3e40b4926008b3c6f6c8e9438ec98ce192b1e9fe4",
			Format:     ArchiveZip,
			BinaryName: llamaServerExe,
		}, nil
	case "darwin/amd64":
		return RuntimeAssetSpec{}, fmt.Errorf("%w: darwin/amd64 (Intel Mac) — install via `brew install llama.cpp` or set YURE_LLAMA_SERVER", ErrUnsupportedRuntime)
	default:
		return RuntimeAssetSpec{}, fmt.Errorf("%w: %s/%s — install llama.cpp via your package manager or set YURE_LLAMA_SERVER", ErrUnsupportedRuntime, goos, goarch)
	}
}

func sidecarEnv(base []string, serverBin, goos string) []string {
	var envKey string
	switch goos {
	case goosDarwin:
		envKey = "DYLD_LIBRARY_PATH"
	case goosLinux:
		envKey = "LD_LIBRARY_PATH"
	default:
		return base
	}
	dir := filepath.Dir(serverBin)
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	prefix := envKey + "="
	out := make([]string, len(base), len(base)+1)
	copy(out, base)
	for i, kv := range out {
		if !strings.HasPrefix(kv, prefix) {
			continue
		}
		cur := strings.TrimPrefix(kv, prefix)
		if cur == "" {
			out[i] = prefix + dir
			return out
		}
		first, _, _ := strings.Cut(cur, ":")
		if first == dir {
			return out
		}
		out[i] = prefix + dir + ":" + cur
		return out
	}
	return append(out, prefix+dir)
}

func calcPercent(done, total int64) int {
	if total <= 0 {
		return 0
	}
	if done >= total {
		return 100
	}
	if done <= 0 {
		return 0
	}
	return int((done * 100) / total)
}

type progressCallbackWriter struct {
	fn        func(doneBytes, totalBytes int64)
	total     int64
	written   int64
	lastBytes int64
	lastEmit  time.Time
}

func (p *progressCallbackWriter) Write(b []byte) (int, error) {
	n := len(b)
	p.written += int64(n)
	if p.fn != nil {
		now := time.Now()
		if p.written-p.lastBytes >= progressEmitBytes || now.Sub(p.lastEmit) >= progressEmitInterval || (p.total > 0 && p.written >= p.total) {
			p.lastBytes = p.written
			p.lastEmit = now
			p.fn(p.written, p.total)
		}
	}
	return n, nil
}

func normalizeSHA256(sum string) string {
	return strings.ToLower(strings.TrimSpace(sum))
}

func parseHTTPURL(raw string, label string) (*url.URL, string, error) {
	safeURL := config.SanitizeURL(raw)
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, safeURL, fmt.Errorf("invalid %s URL %q (expected http:// or https://)", label, safeURL)
	}
	return parsed, safeURL, nil
}

func openDownloadResponse(ctx context.Context, httpClient *http.Client, srcURL string) (resp *http.Response, safeURL string, err error) {
	parsed, safeURL, err := parseHTTPURL(srcURL, "download")
	if err != nil {
		return nil, safeURL, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, safeURL, fmt.Errorf("build download request for %s: %s", safeURL, sanitizeNetErr(err))
	}
	hc := httpClient
	if hc == nil {
		hc = &http.Client{}
	}
	resp, err = hc.Do(req)
	if err != nil {
		return nil, safeURL, fmt.Errorf("download from %s: %s", safeURL, sanitizeNetErr(err))
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, safeURL, fmt.Errorf("download %s HTTP %d: %s", safeURL, resp.StatusCode, resp.Status)
	}
	return resp, safeURL, nil
}

func verifyDownloadedSHA256(gotBytes []byte, expectedSHA256 string) error {
	want := normalizeSHA256(expectedSHA256)
	if want == "" {
		return nil
	}
	got := hex.EncodeToString(gotBytes)
	if got != want {
		return fmt.Errorf("%w: got %s, want %s", ErrChecksumMismatch, got, want)
	}
	return nil
}

func downloadVerifiedFile(
	ctx context.Context,
	httpClient *http.Client,
	srcURL string,
	partFile *os.File,
	expectedSHA256 string,
	fallbackTotal int64,
	progressWriter io.Writer,
	onProgress func(doneBytes, totalBytes int64),
) (int64, error) {
	resp, _, err := openDownloadResponse(ctx, httpClient, srcURL)
	if err != nil {
		_ = partFile.Close()
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	total := resp.ContentLength
	if total <= 0 && fallbackTotal > 0 {
		total = fallbackTotal
	}
	if onProgress != nil {
		onProgress(0, total)
	}

	hasher := sha256.New()
	writers := []io.Writer{partFile, hasher}
	if progressWriter != nil {
		writers = append(writers, &progressWriterAdapter{w: progressWriter, total: total})
	}
	var cb *progressCallbackWriter
	if onProgress != nil {
		cb = &progressCallbackWriter{fn: onProgress, total: total, lastEmit: time.Now()}
		writers = append(writers, cb)
	}
	written, copyErr := io.Copy(io.MultiWriter(writers...), resp.Body)
	if progressWriter != nil && written > 0 {
		_, _ = fmt.Fprintln(progressWriter)
	}
	if err := finalizeDownloadStream(partFile, written, total, copyErr, cb, onProgress); err != nil {
		return 0, err
	}
	if err := verifyDownloadedSHA256(hasher.Sum(nil), expectedSHA256); err != nil {
		return written, err
	}
	return written, nil
}

func finalizeDownloadStream(
	partFile *os.File,
	written, total int64,
	copyErr error,
	cb *progressCallbackWriter,
	onProgress func(doneBytes, totalBytes int64),
) error {
	if copyErr != nil {
		_ = partFile.Close()
		return fmt.Errorf("download stream: %w", copyErr)
	}
	if written == 0 {
		_ = partFile.Close()
		return errors.New("downloaded file is empty")
	}
	if onProgress != nil && (cb == nil || cb.lastBytes != written) {
		onProgress(written, max(total, written))
	}
	if err := partFile.Sync(); err != nil {
		_ = partFile.Close()
		return fmt.Errorf("sync downloaded file: %w", err)
	}
	if err := partFile.Close(); err != nil {
		return fmt.Errorf("close downloaded file: %w", err)
	}
	return nil
}

type progressWriterAdapter struct {
	w         io.Writer
	total     int64
	written   int64
	lastPrint int64
}

func (p *progressWriterAdapter) Write(b []byte) (int, error) {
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

// PullModelWithOptions downloads a GGUF file to a temp .part file, verifies its header
// and optional SHA-256 digest, and atomically renames it into dstPath on success.
func PullModelWithOptions(ctx context.Context, srcURL, dstPath string, opts PullModelOptions) error {
	if _, _, err := parseHTTPURL(srcURL, "model"); err != nil {
		return err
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

	var fallbackTotal int64
	if strings.TrimSpace(srcURL) == DefaultModelURL {
		fallbackTotal = DefaultModelBytes
	}
	if _, err := downloadVerifiedFile(
		ctx, opts.HTTPClient, srcURL, tmp, opts.ExpectedSHA256, fallbackTotal, opts.ProgressWriter, opts.OnProgress,
	); err != nil {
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

// PullModelVerified downloads a GGUF model, verifying its GGUF header and expected SHA-256 digest.
func PullModelVerified(
	ctx context.Context,
	srcURL, dstPath, expectedSHA256 string,
	onProgress func(doneBytes, totalBytes int64),
) error {
	return PullModelWithOptions(ctx, srcURL, dstPath, PullModelOptions{
		ExpectedSHA256: expectedSHA256,
		OnProgress:     onProgress,
	})
}

func hasPathTraversalSegment(p string) bool {
	for seg := range strings.SplitSeq(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

func isForbiddenArchivePath(rawName string) error {
	if strings.ContainsRune(rawName, '\x00') {
		return fmt.Errorf("invalid archive entry path %q: contains NUL", rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, ":") {
		return fmt.Errorf("invalid archive entry path %q: absolute or drive path forbidden", rawName)
	}
	return nil
}

func stripArchivePrefix(slash, stripPrefix string) (trimmed string, skip bool) {
	trimmed = strings.TrimSuffix(strings.TrimPrefix(slash, "./"), "/")
	if trimmed == "" || trimmed == "." {
		return "", true
	}
	if stripPrefix == "" {
		return trimmed, false
	}
	pref := strings.Trim(stripPrefix, "/")
	if trimmed == pref {
		return "", true
	}
	if after, ok := strings.CutPrefix(trimmed, pref+"/"); ok {
		return after, false
	}
	return trimmed, false
}

func normalizeArchiveRelPath(rawName, stripPrefix string) (rel string, skip bool, err error) {
	if err := isForbiddenArchivePath(rawName); err != nil {
		return "", false, err
	}
	slash := strings.ReplaceAll(rawName, `\`, "/")
	if hasPathTraversalSegment(slash) {
		return "", false, fmt.Errorf("invalid archive entry path %q: path traversal forbidden", rawName)
	}
	trimmed, skip := stripArchivePrefix(slash, stripPrefix)
	if skip {
		return "", true, nil
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || strings.HasPrefix(cleaned, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false, fmt.Errorf("invalid archive entry path %q", rawName)
	}
	return filepath.FromSlash(cleaned), false, nil
}

func ensureWithinDir(baseDir, target string) error {
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return fmt.Errorf("resolve path %q: %w", target, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("archive entry escapes destination: %q", target)
	}
	return nil
}

func ensureNoSymlinkAncestors(stagingDir, target string) error {
	rel, err := filepath.Rel(stagingDir, filepath.Dir(target))
	if err != nil {
		return err
	}
	if rel == "." || rel == "" {
		return nil
	}
	cur := stagingDir
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, statErr := os.Lstat(cur)
		if errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
		if statErr != nil {
			return statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("archive entry traverses symlink directory %q", rel)
		}
	}
	return nil
}

func shouldExtractRuntimeFile(relPath string) bool {
	base := strings.ToLower(filepath.Base(relPath))
	if base == llamaServerBin || base == llamaServerExe {
		return true
	}
	if strings.HasPrefix(base, "license") {
		return true
	}
	if strings.HasSuffix(base, ".dylib") ||
		strings.HasSuffix(base, ".dll") ||
		strings.HasSuffix(base, ".metal") ||
		strings.HasSuffix(base, ".so") ||
		strings.Contains(base, ".so.") {
		return true
	}
	return false
}

func runtimeFileMode(relPath string) os.FileMode {
	base := strings.ToLower(filepath.Base(relPath))
	if base == llamaServerBin || base == llamaServerExe ||
		strings.HasSuffix(base, ".dylib") ||
		strings.HasSuffix(base, ".dll") ||
		strings.HasSuffix(base, ".so") ||
		strings.Contains(base, ".so.") {
		return 0o755
	}
	return 0o644
}

func writeLimitedFile(dstPath string, r io.Reader, mode os.FileMode, totalWritten *int64) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Clean(dstPath), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(r, maxExtractedFileBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxExtractedFileBytes {
		return fmt.Errorf("archive entry %q exceeds max file size (%d bytes)", filepath.Base(dstPath), maxExtractedFileBytes)
	}
	*totalWritten += n
	if *totalWritten > maxExtractedTotalBytes {
		return fmt.Errorf("extracted runtime archive exceeds max total size (%d bytes)", maxExtractedTotalBytes)
	}
	return nil
}

func validateSymlinkTarget(stagingDir, targetPath, linkname string) error {
	if linkname == "" || strings.ContainsRune(linkname, '\x00') {
		return fmt.Errorf("invalid symlink target %q", linkname)
	}
	if strings.HasPrefix(linkname, "/") || strings.HasPrefix(linkname, `\`) || strings.Contains(linkname, `\`) || strings.Contains(linkname, ":") {
		return fmt.Errorf("forbidden symlink target %q", linkname)
	}
	if hasPathTraversalSegment(linkname) {
		return fmt.Errorf("symlink target traversal forbidden: %q", linkname)
	}
	resolved := filepath.Clean(filepath.Join(filepath.Dir(targetPath), filepath.FromSlash(linkname)))
	return ensureWithinDir(stagingDir, resolved)
}

func extractTarSymlink(stagingDir, rel, targetPath, linkname string) error {
	if err := validateSymlinkTarget(stagingDir, targetPath, linkname); err != nil {
		return err
	}
	if !shouldExtractRuntimeFile(rel) {
		return nil
	}
	if err := ensureNoSymlinkAncestors(stagingDir, targetPath); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o750); err != nil {
		return err
	}
	return os.Symlink(filepath.FromSlash(linkname), targetPath)
}

func extractTarEntry(tr *tar.Reader, hdr *tar.Header, stagingDir, stripPrefix string, totalWritten *int64) error {
	rel, skip, err := normalizeArchiveRelPath(hdr.Name, stripPrefix)
	if err != nil {
		return err
	}
	if skip {
		return nil
	}
	targetPath := filepath.Join(stagingDir, rel)
	if err := ensureWithinDir(stagingDir, targetPath); err != nil {
		return err
	}
	switch hdr.Typeflag {
	case tar.TypeReg:
		if !shouldExtractRuntimeFile(rel) {
			return nil
		}
		if err := ensureNoSymlinkAncestors(stagingDir, targetPath); err != nil {
			return err
		}
		return writeLimitedFile(targetPath, tr, runtimeFileMode(rel), totalWritten)
	case tar.TypeSymlink:
		return extractTarSymlink(stagingDir, rel, targetPath, hdr.Linkname)
	case tar.TypeLink:
		linkRel, linkSkip, linkErr := normalizeArchiveRelPath(hdr.Linkname, stripPrefix)
		if linkErr != nil {
			return fmt.Errorf("invalid hardlink target %q: %w", hdr.Linkname, linkErr)
		}
		if linkSkip || !shouldExtractRuntimeFile(rel) {
			return nil
		}
		return ensureWithinDir(stagingDir, filepath.Join(stagingDir, linkRel))
	default:
		return nil
	}
}

func extractTarGzRuntime(archivePath, stagingDir, stripPrefix string) error {
	f, err := os.Open(filepath.Clean(archivePath))
	if err != nil {
		return fmt.Errorf("open runtime archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)
	var totalWritten int64
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}
		if err := extractTarEntry(tr, hdr, stagingDir, stripPrefix, &totalWritten); err != nil {
			return err
		}
	}
}

func extractZipRuntime(archivePath, stagingDir, stripPrefix string) error {
	zr, err := zip.OpenReader(filepath.Clean(archivePath))
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer func() { _ = zr.Close() }()

	var totalWritten int64
	for _, zf := range zr.File {
		rel, skip, err := normalizeArchiveRelPath(zf.Name, stripPrefix)
		if err != nil {
			return err
		}
		if skip || zf.FileInfo().IsDir() || !shouldExtractRuntimeFile(rel) {
			continue
		}
		if zf.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink %q in zip archive", zf.Name)
		}
		targetPath := filepath.Join(stagingDir, rel)
		if err := ensureWithinDir(stagingDir, targetPath); err != nil {
			return err
		}
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %q: %w", zf.Name, err)
		}
		writeErr := writeLimitedFile(targetPath, rc, runtimeFileMode(rel), &totalWritten)
		closeErr := rc.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func randomHex8() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func atomicReplaceDir(stagingDir, dstDir string) error {
	if _, err := os.Lstat(dstDir); errors.Is(err, os.ErrNotExist) {
		return os.Rename(stagingDir, dstDir)
	} else if err != nil {
		return err
	}
	backupDir := filepath.Join(filepath.Dir(dstDir), ".yure-runtime-old-"+randomHex8())
	if err := os.Rename(dstDir, backupDir); err != nil {
		return fmt.Errorf("rotate existing runtime directory: %w", err)
	}
	if err := os.Rename(stagingDir, dstDir); err != nil {
		_ = os.Rename(backupDir, dstDir)
		return fmt.Errorf("place new runtime directory: %w", err)
	}
	_ = os.RemoveAll(backupDir)
	return nil
}

func extractRuntimeArchive(archivePath, dstDir string, spec RuntimeAssetSpec) (string, error) {
	parent := filepath.Dir(dstDir)
	stagingDir, err := os.MkdirTemp(parent, ".yure-runtime-stage-*")
	if err != nil {
		return "", fmt.Errorf("create runtime staging dir: %w", err)
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stagingDir)
		}
	}()
	stripPrefix := "llama-" + cmp.Or(spec.Tag, LlamaRuntimeTag)
	switch spec.Format {
	case ArchiveTarGz:
		err = extractTarGzRuntime(archivePath, stagingDir, stripPrefix)
	case ArchiveZip:
		err = extractZipRuntime(archivePath, stagingDir, stripPrefix)
	default:
		err = fmt.Errorf("unsupported runtime archive format %q", spec.Format)
	}
	if err != nil {
		return "", err
	}
	binName := cmp.Or(spec.BinaryName, llamaServerFilenameForOS(runtime.GOOS))
	stagedBin := filepath.Join(stagingDir, binName)
	info, err := os.Lstat(stagedBin)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("runtime archive missing %s binary", binName)
	}
	if err := os.Chmod(stagedBin, 0o755); err != nil { //nolint:gosec // llama-server binary must be executable
		return "", fmt.Errorf("chmod %s: %w", binName, err)
	}
	if err := atomicReplaceDir(stagingDir, dstDir); err != nil {
		return "", err
	}
	cleanupStage = false
	return filepath.Join(dstDir, binName), nil
}

func installRuntime(
	ctx context.Context,
	httpClient *http.Client,
	spec RuntimeAssetSpec,
	dstDir string,
	emit func(InstallProgress),
) (string, error) {
	if _, _, err := parseHTTPURL(spec.URL, "runtime"); err != nil {
		return "", err
	}
	if strings.TrimSpace(dstDir) == "" {
		return "", errors.New("runtime destination directory must not be empty")
	}
	if err := os.MkdirAll(filepath.Dir(dstDir), 0o750); err != nil {
		return "", fmt.Errorf("create runtime cache parent directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dstDir), ".yure-runtime-*.part")
	if err != nil {
		return "", fmt.Errorf("create temp runtime archive: %w", err)
	}
	partPath := tmp.Name()
	defer func() { _ = os.Remove(partPath) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("chmod temp runtime archive: %w", err)
	}
	if _, err := downloadVerifiedFile(
		ctx, httpClient, spec.URL, tmp, spec.SHA256, 0, nil,
		func(done, total int64) {
			emit(InstallProgress{
				Phase:      InstallPhaseRuntime,
				Message:    "downloading llama-server",
				DoneBytes:  done,
				TotalBytes: total,
				Percent:    calcPercent(done, total),
			})
		},
	); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	emit(InstallProgress{
		Phase:   InstallPhaseExtract,
		Message: "extracting llama-server",
	})
	return extractRuntimeArchive(partPath, dstDir, spec)
}

func emitProgress(fn func(InstallProgress), p InstallProgress) {
	if fn != nil {
		fn(p)
	}
}

func resolveInstallRuntime(
	ctx context.Context,
	opts InstallLocalLLMOptions,
	emit func(InstallProgress),
) (string, error) {
	resolveServer := opts.ResolveServerFn
	if resolveServer == nil {
		resolveServer = ResolveLlamaServer
	}
	if sp, err := resolveServer(opts.AutoClientOpts.ServerBin); err == nil {
		return sp, nil
	}
	var spec RuntimeAssetSpec
	var err error
	if opts.RuntimeSpecOverride != nil {
		spec = *opts.RuntimeSpecOverride
	} else {
		spec, err = ResolveRuntimeAssetSpec(runtime.GOOS, runtime.GOARCH)
		if err != nil {
			return "", err
		}
	}
	dstDir := strings.TrimSpace(opts.RuntimeDstDir)
	if dstDir == "" {
		dstDir, err = DefaultRuntimeDir()
		if err != nil {
			return "", err
		}
	}
	return installRuntime(ctx, opts.HTTPClient, spec, dstDir, emit)
}

func resolveInstallModel(
	ctx context.Context,
	opts InstallLocalLLMOptions,
	emit func(InstallProgress),
) (string, error) {
	resolveModel := opts.ResolveModelFn
	if resolveModel == nil {
		resolveModel = ResolveModelPath
	}
	if mp, err := resolveModel(opts.AutoClientOpts.ModelPath); err == nil {
		return mp, nil
	}
	modelURL := cmp.Or(strings.TrimSpace(opts.ModelURL), DefaultModelURL)
	modelSHA := strings.TrimSpace(opts.ModelSHA256)
	if modelSHA == "" && modelURL == DefaultModelURL {
		modelSHA = DefaultModelSHA256
	}
	dstPath := strings.TrimSpace(opts.ModelDstPath)
	if dstPath == "" {
		cacheDir, err := DefaultModelDir()
		if err != nil {
			return "", err
		}
		dstPath = filepath.Join(cacheDir, DefaultModelFilename)
	}
	err := PullModelWithOptions(ctx, modelURL, dstPath, PullModelOptions{
		ExpectedSHA256: modelSHA,
		HTTPClient:     opts.HTTPClient,
		OnProgress: func(done, total int64) {
			emit(InstallProgress{
				Phase:      InstallPhaseModel,
				Message:    "downloading model",
				DoneBytes:  done,
				TotalBytes: total,
				Percent:    calcPercent(done, total),
			})
		},
	})
	if err != nil {
		return "", err
	}
	return dstPath, nil
}

// InstallLocalLLM ensures llama-server and the official model exist, skipping already-installed
// components, and optionally starts the managed sidecar immediately without restarting the app.
func InstallLocalLLM(
	ctx context.Context,
	opts InstallLocalLLMOptions,
	onProgress func(InstallProgress),
) (client *Client, cleanup func(), note string, err error) {
	noop := func() {}
	emit := func(p InstallProgress) { emitProgress(onProgress, p) }
	emit(InstallProgress{Phase: InstallPhaseChecking, Message: "checking local LLM"})

	baseClient := NewClient(opts.AutoClientOpts.LLMURL)
	if baseClient.Healthy(ctx) {
		emit(InstallProgress{Phase: InstallPhaseReady, Message: "already connected", Percent: 100})
		return baseClient, noop, "", nil
	}
	if err := ctx.Err(); err != nil {
		return nil, noop, "", err
	}

	serverBin, err := resolveInstallRuntime(ctx, opts, emit)
	if err != nil {
		return nil, noop, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, noop, "", err
	}

	modelPath, err := resolveInstallModel(ctx, opts, emit)
	if err != nil {
		return nil, noop, "", err
	}
	if err := ctx.Err(); err != nil {
		return nil, noop, "", err
	}

	if !opts.StartSidecar {
		emit(InstallProgress{Phase: InstallPhaseReady, Message: "installed", Percent: 100})
		return baseClient, noop, "", nil
	}

	emit(InstallProgress{Phase: InstallPhaseStarting, Message: "starting llama-server"})
	startOpts := opts.AutoClientOpts
	startOpts.ModelPath = modelPath
	startOpts.ServerBin = serverBin
	startOpts.NoAutoLLM = false
	if !isDefaultLocalLLMURL(startOpts.LLMURL) {
		srv, srvErr := StartManagedServer(ctx, SidecarOptions{
			ModelPath:      modelPath,
			ServerBin:      serverBin,
			CtxSize:        startOpts.CtxSize,
			StartupTimeout: startOpts.StartupTimeout,
			Stderr:         startOpts.Stderr,
		})
		if srvErr != nil {
			return nil, noop, "", srvErr
		}
		note = fmt.Sprintf("[yure] auto-started local LLM (%s) on %s", filepath.Base(modelPath), srv.URL())
		emit(InstallProgress{Phase: InstallPhaseReady, Message: "ready", Percent: 100})
		return NewClient(srv.URL()), func() { _ = srv.Close() }, note, nil
	}
	client, cleanup, note, err = EnsureClient(ctx, startOpts)
	if err != nil {
		return nil, noop, "", err
	}
	probeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	healthy := strings.HasPrefix(note, "[yure] auto-started") || client.Healthy(probeCtx)
	cancel()
	if !healthy {
		cleanup()
		if note != "" {
			return nil, noop, "", errors.New(strings.TrimPrefix(note, "[yure] "))
		}
		return nil, noop, "", errors.New("failed to start llama-server sidecar")
	}
	emit(InstallProgress{Phase: InstallPhaseReady, Message: "ready", Percent: 100})
	return client, cleanup, note, nil
}
