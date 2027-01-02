package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultRepo is the upstream GitHub repository slug.
	DefaultRepo = "hibalos/yure"
	// DefaultLatestURL is the GitHub releases redirect endpoint used to avoid API rate limits.
	DefaultLatestURL = "https://github.com/hibalos/yure/releases/latest"
	// DefaultAPILatestURL is the GitHub REST API fallback endpoint for latest release resolution.
	DefaultAPILatestURL = "https://api.github.com/repos/hibalos/yure/releases/latest"
	// DefaultDownloadBaseURL is the base URL serving versioned release archives and checksums.txt.
	DefaultDownloadBaseURL = "https://github.com/hibalos/yure/releases/download"
	// DefaultCheckTimeout bounds background latest-release checks.
	DefaultCheckTimeout = 3 * time.Second
	// DefaultDownloadTimeout bounds background self-update archive downloads.
	DefaultDownloadTimeout = 60 * time.Second

	goosWindows       = "windows"
	binUnix           = "yure"
	binWindows        = "yure.exe"
	maxChecksumsBytes = 1 << 20
	maxAPIBytes       = 1 << 20
	maxArchiveBytes   = 256 * 1024 * 1024
	maxBinaryBytes    = 256 * 1024 * 1024
)

var (
	// ErrNotWritable indicates that the running executable's directory cannot be modified.
	ErrNotWritable = errors.New("executable directory is not writable")
	// ErrChecksumMismatch indicates that a downloaded archive failed SHA-256 verification.
	ErrChecksumMismatch = errors.New("SHA-256 checksum mismatch")
	// ErrUnsupportedTarget indicates that the requested OS/architecture has no release artifact.
	ErrUnsupportedTarget = errors.New("unsupported platform for self-update")
)

// Options configures version resolution, caching, download endpoints, and target binary replacement.
type Options struct {
	CurrentVersion  string
	TargetVersion   string
	BaseURL         string
	LatestURL       string
	APILatestURL    string
	HTTPClient      *http.Client
	GOOS            string
	GOARCH          string
	ExecutablePath  string
	CachePath       string
	CheckTimeout    time.Duration
	DownloadTimeout time.Duration
	Now             func() time.Time
	renameFn        func(oldpath, newpath string) error
}

// UpdateResult summarizes a completed self-update.
type UpdateResult struct {
	CurrentVersion string
	TargetVersion  string
	ExecutablePath string
	ArchiveName    string
}

// AutoUpdateStatus describes the outcome of a background AutoUpdate pass.
type AutoUpdateStatus int

const (
	// AutoUpdateNoop means no action is needed or the check failed silently.
	AutoUpdateNoop AutoUpdateStatus = iota
	// AutoUpdateApplied means a newer release was downloaded, verified, and atomically installed.
	AutoUpdateApplied
	// AutoUpdateAvailable means a newer release exists but could not be applied automatically.
	AutoUpdateAvailable
)

// AutoUpdateResult carries the outcome and version metadata from AutoUpdate.
type AutoUpdateResult struct {
	Status         AutoUpdateStatus
	CurrentVersion string
	LatestVersion  string
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o Options) goos() string {
	return cmp.Or(strings.TrimSpace(o.GOOS), runtime.GOOS)
}

func (o Options) goarch() string {
	return cmp.Or(strings.TrimSpace(o.GOARCH), runtime.GOARCH)
}

func (o Options) httpClient() *http.Client {
	if o.HTTPClient != nil {
		return o.HTTPClient
	}
	return &http.Client{}
}

func (o Options) baseURL() string {
	raw := cmp.Or(strings.TrimSpace(o.BaseURL), DefaultDownloadBaseURL)
	return strings.TrimRight(raw, "/")
}

func (o Options) checkTimeout() time.Duration {
	if o.CheckTimeout > 0 {
		return o.CheckTimeout
	}
	return DefaultCheckTimeout
}

func (o Options) downloadTimeout() time.Duration {
	if o.DownloadTimeout > 0 {
		return o.DownloadTimeout
	}
	return DefaultDownloadTimeout
}

func (o Options) rename(oldpath, newpath string) error {
	if o.renameFn != nil {
		return o.renameFn(oldpath, newpath)
	}
	return os.Rename(oldpath, newpath)
}

func (o Options) resolveURLs() (latestURL, apiURL string) {
	if strings.TrimSpace(o.LatestURL) == "" {
		return DefaultLatestURL, cmp.Or(strings.TrimSpace(o.APILatestURL), DefaultAPILatestURL)
	}
	return strings.TrimSpace(o.LatestURL), strings.TrimSpace(o.APILatestURL)
}

// ArchiveNameForTarget returns the release archive name, extracted binary name, and zip flag for goos/goarch.
func ArchiveNameForTarget(version, goos, goarch string) (archiveName, binaryName string, isZip bool, err error) {
	if !IsSemVer(version) {
		return "", "", false, fmt.Errorf("%w: %q", ErrInvalidVersion, version)
	}
	switch goos + "/" + goarch {
	case "darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64":
		return fmt.Sprintf("yure_%s_%s_%s.tar.gz", version, goos, goarch), binUnix, false, nil
	case "windows/amd64", "windows/arm64":
		return fmt.Sprintf("yure_%s_windows_%s.zip", version, goarch), binWindows, true, nil
	default:
		return "", "", false, fmt.Errorf("%w: %s/%s", ErrUnsupportedTarget, goos, goarch)
	}
}

func extractTagFromLocation(loc string) string {
	const marker = "/releases/tag/"
	_, after, ok := strings.Cut(loc, marker)
	if !ok {
		return ""
	}
	if i := strings.IndexAny(after, "?#"); i >= 0 {
		after = after[:i]
	}
	return strings.TrimRight(strings.TrimSpace(after), "/")
}

func checkLatestViaRedirect(ctx context.Context, client *http.Client, latestURL string) (string, error) {
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "yure-updater")
	resp, err := noRedirect.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("unexpected status %d from %s", resp.StatusCode, latestURL)
	}
	loc := resp.Header.Get("Location")
	tag := extractTagFromLocation(loc)
	if !IsSemVer(tag) {
		return "", fmt.Errorf("%w: redirect tag %q is not strict SemVer", ErrInvalidVersion, tag)
	}
	return tag, nil
}

func checkLatestViaAPI(ctx context.Context, client *http.Client, apiURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "yure-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("release API returned HTTP %d", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAPIBytes)).Decode(&payload); err != nil {
		return "", fmt.Errorf("decode release API response: %w", err)
	}
	tag := strings.TrimSpace(payload.TagName)
	if !IsSemVer(tag) {
		return "", fmt.Errorf("%w: latest tag %q is not strict SemVer", ErrInvalidVersion, tag)
	}
	return tag, nil
}

// CheckLatest resolves the latest strict SemVer release tag via redirect first, falling back to the GitHub API.
func CheckLatest(ctx context.Context, opts Options) (string, error) {
	latestURL, apiURL := opts.resolveURLs()
	client := opts.httpClient()

	tag, redirErr := checkLatestViaRedirect(ctx, client, latestURL)
	if redirErr == nil {
		return tag, nil
	}
	if apiURL == "" {
		return "", redirErr
	}
	apiTag, apiErr := checkLatestViaAPI(ctx, client, apiURL)
	if apiErr == nil {
		return apiTag, nil
	}
	return "", fmt.Errorf("resolve latest release: redirect failed (%w); api failed (%w)", redirErr, apiErr)
}

func resolveExecutablePath(explicit string) (string, error) {
	exePath := strings.TrimSpace(explicit)
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("resolve executable path: %w", err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		return resolved, nil
	}
	return exePath, nil
}

func checkWritable(exePath string) error {
	dir := filepath.Dir(exePath)
	probe, err := os.CreateTemp(dir, ".yure-update-probe-*")
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrNotWritable, dir, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
	return nil
}

func isHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func parseChecksumForArchive(body io.Reader, archiveName string) (string, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, maxChecksumsBytes))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		if name == archiveName {
			if !isHexSHA256(sum) {
				return "", fmt.Errorf("invalid SHA-256 entry for %s", archiveName)
			}
			return sum, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("read checksums.txt: %w", err)
	}
	return "", fmt.Errorf("checksum entry for %s not found in checksums.txt", archiveName)
}

func fetchExpectedSHA256(ctx context.Context, client *http.Client, checksumURL, archiveName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "yure-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download checksums.txt: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download checksums.txt HTTP %d", resp.StatusCode)
	}
	return parseChecksumForArchive(resp.Body, archiveName)
}

func downloadAndVerifyArchive(ctx context.Context, client *http.Client, archiveURL, dstPath, expectedSHA string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "yure-updater")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download release archive: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download release archive HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(filepath.Clean(dstPath), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create temp archive file: %w", err)
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, hasher), io.LimitReader(resp.Body, maxArchiveBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("read release archive: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close temp archive file: %w", closeErr)
	}
	if written == 0 {
		return errors.New("downloaded release archive is empty")
	}
	if written > maxArchiveBytes {
		return fmt.Errorf("release archive exceeds maximum size (%d bytes)", maxArchiveBytes)
	}
	gotSHA := hex.EncodeToString(hasher.Sum(nil))
	if gotSHA != strings.ToLower(expectedSHA) {
		return fmt.Errorf("%w: got %s, want %s", ErrChecksumMismatch, gotSHA, expectedSHA)
	}
	return nil
}

func validateArchiveEntryPath(rawName string) (string, error) {
	if strings.ContainsRune(rawName, '\x00') {
		return "", fmt.Errorf("invalid archive entry %q: contains NUL", rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.HasPrefix(rawName, `\`) || strings.Contains(rawName, ":") {
		return "", fmt.Errorf("invalid archive entry %q: absolute or drive path forbidden", rawName)
	}
	slash := strings.ReplaceAll(rawName, `\`, "/")
	for seg := range strings.SplitSeq(slash, "/") {
		if seg == ".." {
			return "", fmt.Errorf("invalid archive entry %q: path traversal forbidden", rawName)
		}
	}
	trimmed := strings.TrimSuffix(strings.TrimPrefix(slash, "./"), "/")
	if trimmed == "" || trimmed == "." {
		return "", nil
	}
	cleaned := path.Clean(trimmed)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("invalid archive entry %q: escapes archive root", rawName)
	}
	return cleaned, nil
}

func writeExtractedBinary(dstPath string, r io.Reader) error {
	f, err := os.OpenFile(filepath.Clean(dstPath), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755) //nolint:gosec // extracted executable needs 0755 permissions
	if err != nil {
		return fmt.Errorf("create extracted binary: %w", err)
	}
	n, copyErr := io.Copy(f, io.LimitReader(r, maxBinaryBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("extract binary: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close extracted binary: %w", closeErr)
	}
	if n == 0 {
		return errors.New("extracted binary is empty")
	}
	if n > maxBinaryBytes {
		return fmt.Errorf("extracted binary exceeds maximum size (%d bytes)", maxBinaryBytes)
	}
	return nil
}

func extractBinaryFromTarGz(archivePath, binName, dstPath string) error {
	f, err := os.Open(filepath.Clean(archivePath))
	if err != nil {
		return fmt.Errorf("open archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip stream: %w", err)
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)
	found := false
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}
		cleaned, err := validateArchiveEntryPath(hdr.Name)
		if err != nil {
			return err
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			return fmt.Errorf("archive entry %q: symlinks and hardlinks are forbidden", hdr.Name)
		}
		if hdr.Typeflag != tar.TypeReg || cleaned != binName {
			continue
		}
		if err := writeExtractedBinary(dstPath, tr); err != nil {
			return err
		}
		found = true
	}
	if !found {
		return fmt.Errorf("archive does not contain %s", binName)
	}
	return nil
}

func extractBinaryFromZip(archivePath, binName, dstPath string) error {
	zr, err := zip.OpenReader(filepath.Clean(archivePath))
	if err != nil {
		return fmt.Errorf("open zip archive: %w", err)
	}
	defer func() { _ = zr.Close() }()

	found := false
	for _, zf := range zr.File {
		cleaned, err := validateArchiveEntryPath(zf.Name)
		if err != nil {
			return err
		}
		if zf.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip entry %q: symlinks are forbidden", zf.Name)
		}
		if zf.FileInfo().IsDir() || cleaned != binName {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			return fmt.Errorf("open zip entry %q: %w", zf.Name, err)
		}
		writeErr := writeExtractedBinary(dstPath, rc)
		closeErr := rc.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return fmt.Errorf("close zip entry %q: %w", zf.Name, closeErr)
		}
		found = true
	}
	if !found {
		return fmt.Errorf("zip archive does not contain %s", binName)
	}
	return nil
}

func stageReplacementFile(dir, srcPath string) (string, error) {
	src, err := os.Open(filepath.Clean(srcPath))
	if err != nil {
		return "", fmt.Errorf("open extracted binary: %w", err)
	}
	defer func() { _ = src.Close() }()

	tmp, err := os.CreateTemp(dir, ".yure-new-*")
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return "", fmt.Errorf("%w: %s: %w", ErrNotWritable, dir, err)
		}
		return "", fmt.Errorf("create staged binary: %w", err)
	}
	stagedPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(stagedPath)
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("write staged binary: %w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("chmod staged binary: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("sync staged binary: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close staged binary: %w", err)
	}
	cleanup = false
	return stagedPath, nil
}

func replaceBinary(exePath, extractedPath, goos string, opts Options) error {
	dir := filepath.Dir(exePath)
	stagedPath, err := stageReplacementFile(dir, extractedPath)
	if err != nil {
		return err
	}
	removeStaged := true
	defer func() {
		if removeStaged {
			_ = os.Remove(stagedPath)
		}
	}()

	if goos != goosWindows {
		if err := opts.rename(stagedPath, exePath); err != nil {
			if errors.Is(err, os.ErrPermission) {
				return fmt.Errorf("%w: %s: %w", ErrNotWritable, dir, err)
			}
			return fmt.Errorf("replace executable %s: %w", exePath, err)
		}
		removeStaged = false
		return nil
	}

	oldPath := exePath + windowsOldSuffix
	_ = os.Remove(oldPath)
	if err := opts.rename(exePath, oldPath); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("%w: %s: %w", ErrNotWritable, dir, err)
		}
		return fmt.Errorf("move existing Windows executable aside: %w", err)
	}
	if err := opts.rename(stagedPath, exePath); err != nil {
		if rbErr := opts.rename(oldPath, exePath); rbErr != nil {
			return fmt.Errorf("install new Windows executable (%w) and rollback failed (%w); previous binary remains at %s", err, rbErr, oldPath)
		}
		return fmt.Errorf("install new Windows executable (rolled back): %w", err)
	}
	removeStaged = false
	return nil
}

// SelfUpdate downloads, SHA-256 verifies, safely extracts, and atomically installs opts.TargetVersion.
func SelfUpdate(ctx context.Context, opts Options) (UpdateResult, error) {
	goos := opts.goos()
	goarch := opts.goarch()
	archiveName, binName, isZip, err := ArchiveNameForTarget(opts.TargetVersion, goos, goarch)
	if err != nil {
		return UpdateResult{}, err
	}
	exePath, err := resolveExecutablePath(opts.ExecutablePath)
	if err != nil {
		return UpdateResult{}, err
	}
	if err := checkWritable(exePath); err != nil {
		return UpdateResult{}, err
	}

	dlBase := opts.baseURL() + "/" + opts.TargetVersion
	client := opts.httpClient()
	expectedSHA, err := fetchExpectedSHA256(ctx, client, dlBase+"/checksums.txt", archiveName)
	if err != nil {
		return UpdateResult{}, err
	}

	tmpDir, err := os.MkdirTemp("", "yure-update-*")
	if err != nil {
		return UpdateResult{}, fmt.Errorf("create update temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	archivePath := filepath.Join(tmpDir, archiveName)
	if err := downloadAndVerifyArchive(ctx, client, dlBase+"/"+archiveName, archivePath, expectedSHA); err != nil {
		return UpdateResult{}, err
	}

	extractedPath := filepath.Join(tmpDir, binName)
	if isZip {
		err = extractBinaryFromZip(archivePath, binName, extractedPath)
	} else {
		err = extractBinaryFromTarGz(archivePath, binName, extractedPath)
	}
	if err != nil {
		return UpdateResult{}, err
	}

	if err := replaceBinary(exePath, extractedPath, goos, opts); err != nil {
		return UpdateResult{}, err
	}
	return UpdateResult{
		CurrentVersion: opts.CurrentVersion,
		TargetVersion:  opts.TargetVersion,
		ExecutablePath: exePath,
		ArchiveName:    archiveName,
	}, nil
}

const windowsOldSuffix = ".yure-update-old"

// CleanupOldBinary silently removes a leftover updater-owned backup file created by a Windows self-update.
// On non-Windows platforms self-updates use atomic rename and never create a backup file, so this is a no-op.
func CleanupOldBinary() {
	if runtime.GOOS != "windows" {
		return
	}
	exePath, err := resolveExecutablePath("")
	if err != nil {
		return
	}
	CleanupOldBinaryForPath(exePath)
}

// CleanupOldBinaryForPath silently removes the updater-owned Windows backup (exePath+windowsOldSuffix) if it exists.
func CleanupOldBinaryForPath(exePath string) {
	if strings.TrimSpace(exePath) == "" {
		return
	}
	_ = os.Remove(exePath + windowsOldSuffix)
}

// AutoUpdate performs a cached, silent background update check and applies the new binary when writable.
func AutoUpdate(ctx context.Context, opts Options) AutoUpdateResult {
	if IsCheckDisabled() {
		return AutoUpdateResult{Status: AutoUpdateNoop}
	}
	cachePath := strings.TrimSpace(opts.CachePath)
	if cachePath == "" {
		var err error
		cachePath, err = DefaultCachePath()
		if err != nil {
			return AutoUpdateResult{Status: AutoUpdateNoop}
		}
	}
	now := opts.now()
	if ok, _ := ShouldCheck(cachePath, now); !ok {
		return AutoUpdateResult{Status: AutoUpdateNoop}
	}

	checkCtx, cancel := context.WithTimeout(ctx, opts.checkTimeout())
	latest, err := CheckLatest(checkCtx, opts)
	cancel()
	if err != nil {
		_ = RecordCheck(cachePath, now, "")
		return AutoUpdateResult{Status: AutoUpdateNoop}
	}
	_ = RecordCheck(cachePath, now, latest)

	if !IsSemVer(opts.CurrentVersion) {
		return AutoUpdateResult{
			Status:         AutoUpdateAvailable,
			CurrentVersion: opts.CurrentVersion,
			LatestVersion:  latest,
		}
	}
	cmpRes, err := CompareVersions(opts.CurrentVersion, latest)
	if err != nil || cmpRes >= 0 {
		return AutoUpdateResult{Status: AutoUpdateNoop}
	}

	dlOpts := opts
	dlOpts.TargetVersion = latest
	dlCtx, dlCancel := context.WithTimeout(ctx, opts.downloadTimeout())
	defer dlCancel()
	if _, err := SelfUpdate(dlCtx, dlOpts); err != nil {
		if errors.Is(err, ErrNotWritable) {
			return AutoUpdateResult{
				Status:         AutoUpdateAvailable,
				CurrentVersion: opts.CurrentVersion,
				LatestVersion:  latest,
			}
		}
		return AutoUpdateResult{Status: AutoUpdateNoop}
	}
	return AutoUpdateResult{
		Status:         AutoUpdateApplied,
		CurrentVersion: opts.CurrentVersion,
		LatestVersion:  latest,
	}
}
