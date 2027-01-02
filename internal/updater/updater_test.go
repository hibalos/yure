package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testVerOld     = "v0.1.0"
	testVerNew     = "v0.1.1"
	testVerNext    = "v0.2.0"
	testPathLatest = "/latest"
	testArchARM64  = "arm64"
	testArchAMD64  = "amd64"
)

func makeTarGzBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, body := range entries {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o755,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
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

func makeZipBytes(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func newReleaseServer(t *testing.T, ver, archiveName string, archiveData []byte, checksumOverride string, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	sum := checksumOverride
	if sum == "" {
		sum = sha256Hex(archiveData)
	}
	checksums := fmt.Sprintf("%s  %s\n", sum, archiveName)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		switch r.URL.Path {
		case "/" + ver + "/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		case "/" + ver + "/" + archiveName:
			_, _ = w.Write(archiveData)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestParseSemVerAndCompareVersions(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"v0.0.0", testVerOld, testVerNew, testVerNext, "v12.34.56"} {
		if !IsSemVer(valid) {
			t.Fatalf("expected %q to be valid SemVer", valid)
		}
	}
	for _, invalid := range []string{"", "dev", "models-v2", "0.1.1", "v0.1", "v01.0.0", "v0.1.1-rc1", "v0.1.1+build", "v1.2.3.4"} {
		if IsSemVer(invalid) {
			t.Fatalf("expected %q to be rejected as non-SemVer", invalid)
		}
	}

	cases := []struct {
		a, b string
		want int
	}{
		{testVerOld, testVerNew, -1},
		{testVerNew, testVerNext, -1},
		{testVerNext, testVerNew, 1},
		{testVerNew, testVerNew, 0},
		{"v0.9.9", "v1.0.0", -1},
	}
	for _, tc := range cases {
		got, err := CompareVersions(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Fatalf("CompareVersions(%q, %q) = (%d, %v), want (%d, nil)", tc.a, tc.b, got, err, tc.want)
		}
	}
	if _, err := CompareVersions("dev", testVerNew); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("expected ErrInvalidVersion for dev comparison, got %v", err)
	}
	if got, err := NormalizeExplicitVersion("0.1.1"); err != nil || got != testVerNew {
		t.Fatalf("NormalizeExplicitVersion(0.1.1) = (%q, %v), want (%q, nil)", got, err, testVerNew)
	}
	if _, err := NormalizeExplicitVersion("models-v2"); !errors.Is(err, ErrInvalidVersion) {
		t.Fatalf("expected ErrInvalidVersion for models-v2, got %v", err)
	}
}

func TestCheckLatestRedirectAndFallback(t *testing.T) {
	t.Parallel()
	t.Run("redirect_strips_query_and_fragment", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == testPathLatest {
				w.Header().Set("Location", "https://github.com/hibalos/yure/releases/tag/"+testVerNew+"?utm=1#top")
				w.WriteHeader(http.StatusFound)
				return
			}
			t.Errorf("API fallback should not be hit for valid redirect, got %s", r.URL.Path)
			http.NotFound(w, r)
		}))
		t.Cleanup(srv.Close)

		got, err := CheckLatest(t.Context(), Options{
			LatestURL:    srv.URL + testPathLatest,
			APILatestURL: srv.URL + "/api",
		})
		if err != nil || got != testVerNew {
			t.Fatalf("CheckLatest() = (%q, %v), want (%q, nil)", got, err, testVerNew)
		}
	})

	t.Run("redirect_500_falls_back_to_api", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == testPathLatest {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"` + testVerNext + `"}`))
		}))
		t.Cleanup(srv.Close)

		got, err := CheckLatest(t.Context(), Options{
			LatestURL:    srv.URL + testPathLatest,
			APILatestURL: srv.URL + "/api",
		})
		if err != nil || got != testVerNext {
			t.Fatalf("CheckLatest() = (%q, %v), want (%q, nil)", got, err, testVerNext)
		}
	})

	t.Run("non_semver_redirect_ignored_then_api_used", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == testPathLatest {
				w.Header().Set("Location", "https://github.com/hibalos/yure/releases/tag/models-v2")
				w.WriteHeader(http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(`{"tag_name":"` + testVerNew + `"}`))
		}))
		t.Cleanup(srv.Close)

		got, err := CheckLatest(t.Context(), Options{
			LatestURL:    srv.URL + testPathLatest,
			APILatestURL: srv.URL + "/api",
		})
		if err != nil || got != testVerNew {
			t.Fatalf("CheckLatest() = (%q, %v), want (%q, nil)", got, err, testVerNew)
		}
	})

	t.Run("both_non_semver_rejected", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == testPathLatest {
				w.Header().Set("Location", "https://github.com/hibalos/yure/releases/tag/models-v2")
				w.WriteHeader(http.StatusFound)
				return
			}
			_, _ = w.Write([]byte(`{"tag_name":"models-v2"}`))
		}))
		t.Cleanup(srv.Close)

		if _, err := CheckLatest(t.Context(), Options{
			LatestURL:    srv.URL + testPathLatest,
			APILatestURL: srv.URL + "/api",
		}); !errors.Is(err, ErrInvalidVersion) {
			t.Fatalf("expected ErrInvalidVersion, got %v", err)
		}
	})
}

func TestCacheShouldCheckAndRecord(t *testing.T) {
	t.Parallel()
	cachePath := filepath.Join(t.TempDir(), "yure", "update_check.json")
	t0 := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

	if ok, _ := ShouldCheck(cachePath, t0); !ok {
		t.Fatal("expected missing cache to trigger check")
	}
	if err := RecordCheck(cachePath, t0, testVerNew); err != nil {
		t.Fatalf("RecordCheck failed: %v", err)
	}
	if ok, c := ShouldCheck(cachePath, t0.Add(CheckInterval-time.Second)); ok || c.LatestVersion != testVerNew {
		t.Fatalf("expected cache within 6h to skip check, ok=%t cache=%+v", ok, c)
	}
	if ok, _ := ShouldCheck(cachePath, t0.Add(CheckInterval)); !ok {
		t.Fatal("expected cache at >=6h to trigger check")
	}
	if err := os.WriteFile(cachePath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := ShouldCheck(cachePath, t0); !ok {
		t.Fatal("expected corrupt cache to trigger check")
	}
}

func TestEnvNoUpdateCheck(t *testing.T) {
	t.Setenv(EnvNoUpdateCheck, "1")
	if !IsCheckDisabled() {
		t.Fatal("expected IsCheckDisabled() true when YURE_NO_UPDATE_CHECK=1")
	}
	res := AutoUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		CachePath:      filepath.Join(t.TempDir(), "cache.json"),
		LatestURL:      "http://127.0.0.1:1/latest",
	})
	if res.Status != AutoUpdateNoop {
		t.Fatalf("expected AutoUpdateNoop when disabled, got %+v", res)
	}
}

func TestSelfUpdateUnixTarGzAndSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	realExe := filepath.Join(dir, "yure-real")
	linkExe := filepath.Join(dir, "yure")
	if err := os.WriteFile(realExe, []byte("old-binary"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	if err := os.Symlink(realExe, linkExe); err != nil {
		t.Fatal(err)
	}

	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, "darwin", testArchARM64)
	if err != nil {
		t.Fatal(err)
	}
	newBin := []byte("new-unix-binary-v0.1.1")
	archiveData := makeTarGzBytes(t, map[string][]byte{
		binUnix:     newBin,
		"README.md": []byte("readme"),
	})
	srv := newReleaseServer(t, testVerNew, archiveName, archiveData, "", nil)

	res, err := SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           "darwin",
		GOARCH:         testArchARM64,
		ExecutablePath: linkExe,
	})
	if err != nil {
		t.Fatalf("SelfUpdate failed: %v", err)
	}
	resolvedReal, _ := filepath.EvalSymlinks(realExe)
	if res.ExecutablePath != resolvedReal {
		t.Fatalf("ExecutablePath = %q, want resolved %q", res.ExecutablePath, resolvedReal)
	}
	got, err := os.ReadFile(realExe) //nolint:gosec // reads test temp file
	if err != nil || !bytes.Equal(got, newBin) {
		t.Fatalf("unexpected replaced binary: got=%q err=%v", got, err)
	}
	info, err := os.Stat(realExe)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != goosWindows && info.Mode().Perm() != 0o755 {
		t.Fatalf("binary mode = %o, want 0755", info.Mode().Perm())
	}
}

func TestSelfUpdateWindowsZipCleanupAndRollback(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exePath := filepath.Join(dir, "yure.exe")
	oldBin := []byte("old-win-binary")
	newBin := []byte("new-win-binary-v0.1.1")
	if err := os.WriteFile(exePath, oldBin, 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}

	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, goosWindows, testArchAMD64)
	if err != nil {
		t.Fatal(err)
	}
	archiveData := makeZipBytes(t, map[string][]byte{
		"yure.exe":  newBin,
		"README.md": []byte("readme"),
	})
	srv := newReleaseServer(t, testVerNew, archiveName, archiveData, "", nil)

	if _, err := SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           goosWindows,
		GOARCH:         testArchAMD64,
		ExecutablePath: exePath,
	}); err != nil {
		t.Fatalf("Windows SelfUpdate failed: %v", err)
	}
	got, err := os.ReadFile(exePath) //nolint:gosec // reads test temp file
	if err != nil || !bytes.Equal(got, newBin) {
		t.Fatalf("unexpected Windows binary: got=%q err=%v", got, err)
	}
	oldBackup, err := os.ReadFile(exePath + windowsOldSuffix) //nolint:gosec // reads test temp file
	if err != nil || !bytes.Equal(oldBackup, oldBin) {
		t.Fatalf("expected %s backup %q, got %q err=%v", windowsOldSuffix, oldBin, oldBackup, err)
	}
	// User's manual .old backup must never be touched by CleanupOldBinaryForPath.
	manualOld := exePath + ".old"
	if err := os.WriteFile(manualOld, []byte("manual-backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	CleanupOldBinaryForPath(exePath)
	if _, err := os.Stat(exePath + windowsOldSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s removed by CleanupOldBinaryForPath, err=%v", windowsOldSuffix, err)
	}
	if _, err := os.Stat(manualOld); err != nil {
		t.Fatalf("expected manual .old backup preserved, err=%v", err)
	}
}

func TestSelfUpdateWindowsRollback(t *testing.T) {
	t.Parallel()
	oldBin := []byte("old-win-binary")
	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, goosWindows, testArchAMD64)
	if err != nil {
		t.Fatal(err)
	}
	archiveData := makeZipBytes(t, map[string][]byte{"yure.exe": []byte("new-win-binary")})
	srv := newReleaseServer(t, testVerNew, archiveName, archiveData, "", nil)

	// Verify rollback if moving the staged executable into place fails.
	failDir := t.TempDir()
	failExe := filepath.Join(failDir, "yure.exe")
	if err := os.WriteFile(failExe, oldBin, 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	var renameCalls int
	_, err = SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           goosWindows,
		GOARCH:         testArchAMD64,
		ExecutablePath: failExe,
		renameFn: func(oldpath, newpath string) error {
			renameCalls++
			if renameCalls == 2 {
				return errors.New("simulated swap failure")
			}
			return os.Rename(oldpath, newpath)
		},
	})
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("expected rollback error, got %v", err)
	}
	restored, err := os.ReadFile(failExe) //nolint:gosec // reads test temp file
	if err != nil || !bytes.Equal(restored, oldBin) {
		t.Fatalf("expected original binary restored after rollback, got %q err=%v", restored, err)
	}
}

func TestSelfUpdateWindowsDoubleRollbackFailure(t *testing.T) {
	t.Parallel()
	oldBin := []byte("old-win-binary")
	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, goosWindows, testArchAMD64)
	if err != nil {
		t.Fatal(err)
	}
	archiveData := makeZipBytes(t, map[string][]byte{"yure.exe": []byte("new-win-binary")})
	srv := newReleaseServer(t, testVerNew, archiveName, archiveData, "", nil)

	dblDir := t.TempDir()
	dblExe := filepath.Join(dblDir, "yure.exe")
	if err := os.WriteFile(dblExe, oldBin, 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	resolvedDbl, _ := filepath.EvalSymlinks(dblExe)
	if resolvedDbl == "" {
		resolvedDbl = dblExe
	}
	var dblCalls int
	_, err = SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           goosWindows,
		GOARCH:         testArchAMD64,
		ExecutablePath: dblExe,
		renameFn: func(oldpath, newpath string) error {
			dblCalls++
			if dblCalls >= 2 {
				return errors.New("simulated double failure")
			}
			return os.Rename(oldpath, newpath)
		},
	})
	if err == nil || strings.Contains(err.Error(), "rolled back") || !strings.Contains(err.Error(), "rollback failed") || !strings.Contains(err.Error(), resolvedDbl+windowsOldSuffix) {
		t.Fatalf("expected explicit rollback failure with backup path %q, got %v", resolvedDbl+windowsOldSuffix, err)
	}
}

func TestAutoUpdateNetworkFailureBackoff(t *testing.T) {
	t.Parallel()
	netCache := filepath.Join(t.TempDir(), "net_fail_cache.json")
	var netHits int
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		netHits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failSrv.Close)
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	netOpts := Options{
		CurrentVersion: testVerOld,
		CachePath:      netCache,
		LatestURL:      failSrv.URL + "/latest",
		APILatestURL:   failSrv.URL + "/api",
		Now:            func() time.Time { return now },
	}
	if res := AutoUpdate(t.Context(), netOpts); res.Status != AutoUpdateNoop {
		t.Fatalf("expected noop on network error, got %+v", res)
	}
	firstHits := netHits
	if firstHits == 0 {
		t.Fatal("expected initial check attempt")
	}
	if res := AutoUpdate(t.Context(), netOpts); res.Status != AutoUpdateNoop {
		t.Fatalf("expected cached noop on immediate retry, got %+v", res)
	}
	if netHits != firstHits {
		t.Fatalf("expected 6-hour backoff after network failure, hits %d -> %d", firstHits, netHits)
	}
}

func TestSelfUpdateChecksumMismatchPreservesBinary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exePath := filepath.Join(dir, "yure")
	orig := []byte("original-intact-binary")
	if err := os.WriteFile(exePath, orig, 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, "linux", testArchAMD64)
	if err != nil {
		t.Fatal(err)
	}
	archiveData := makeTarGzBytes(t, map[string][]byte{binUnix: []byte("tampered")})
	srv := newReleaseServer(t, testVerNew, archiveName, archiveData, strings.Repeat("0", 64), nil)

	_, err = SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           "linux",
		GOARCH:         testArchAMD64,
		ExecutablePath: exePath,
	})
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch, got %v", err)
	}
	got, err := os.ReadFile(exePath) //nolint:gosec // reads test temp file
	if err != nil || !bytes.Equal(got, orig) {
		t.Fatalf("original binary was modified on checksum mismatch: %q err=%v", got, err)
	}
}

func TestSelfUpdateZipSlipAndTarSlipRejected(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		goos    string
		goarch  string
		binName string
		evil    string
		zipFmt  bool
	}{
		{name: "zip_slip", goos: "windows", goarch: testArchARM64, binName: binWindows, evil: "../../evil.sh", zipFmt: true},
		{name: "tar_slip", goos: "linux", goarch: testArchARM64, binName: binUnix, evil: "../escapedbin", zipFmt: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			exePath := filepath.Join(dir, tc.binName)
			orig := []byte("orig-" + tc.name)
			if err := os.WriteFile(exePath, orig, 0o755); err != nil { //nolint:gosec // mock executable
				t.Fatal(err)
			}
			archiveName, _, _, err := ArchiveNameForTarget(testVerNew, tc.goos, tc.goarch)
			if err != nil {
				t.Fatal(err)
			}
			entries := map[string][]byte{tc.binName: []byte("new"), tc.evil: []byte("pwn")}
			var archiveData []byte
			if tc.zipFmt {
				archiveData = makeZipBytes(t, entries)
			} else {
				archiveData = makeTarGzBytes(t, entries)
			}
			srv := newReleaseServer(t, testVerNew, archiveName, archiveData, "", nil)
			_, err = SelfUpdate(t.Context(), Options{
				CurrentVersion: testVerOld,
				TargetVersion:  testVerNew,
				BaseURL:        srv.URL,
				GOOS:           tc.goos,
				GOARCH:         tc.goarch,
				ExecutablePath: exePath,
			})
			if err == nil || !strings.Contains(err.Error(), "traversal") {
				t.Fatalf("expected path traversal rejection for %s, got %v", tc.name, err)
			}
			got, _ := os.ReadFile(exePath) //nolint:gosec // reads test temp file
			if !bytes.Equal(got, orig) {
				t.Fatalf("original binary changed after %s error: %q", tc.name, got)
			}
		})
	}
}

func TestSelfUpdateNotWritable(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == goosWindows || os.Geteuid() == 0 {
		t.Skip("skipping chmod directory permission test on Windows or root")
	}
	roDir := filepath.Join(t.TempDir(), "readonly")
	if err := os.Mkdir(roDir, 0o755); err != nil { //nolint:gosec // test dir
		t.Fatal(err)
	}
	exePath := filepath.Join(roDir, "yure")
	if err := os.WriteFile(exePath, []byte("orig"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	if err := os.Chmod(roDir, 0o555); err != nil { //nolint:gosec // read-only permission test
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(roDir, 0o755) //nolint:gosec // restore perms for TempDir cleanup
	})

	var hits atomic.Int32
	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, "linux", testArchAMD64)
	if err != nil {
		t.Fatal(err)
	}
	srv := newReleaseServer(t, testVerNew, archiveName, []byte("unused"), "", &hits)
	_, err = SelfUpdate(t.Context(), Options{
		CurrentVersion: testVerOld,
		TargetVersion:  testVerNew,
		BaseURL:        srv.URL,
		GOOS:           "linux",
		GOARCH:         testArchAMD64,
		ExecutablePath: exePath,
	})
	if !errors.Is(err, ErrNotWritable) {
		t.Fatalf("expected ErrNotWritable, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected no download attempt when dir is not writable, got %d hits", hits.Load())
	}
}

func newAutoUpdateTestServer(t *testing.T, archiveName string, archiveData []byte, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case testPathLatest:
			w.Header().Set("Location", "https://github.com/hibalos/yure/releases/tag/"+testVerNew)
			w.WriteHeader(http.StatusFound)
		case "/" + testVerNew + "/checksums.txt":
			_, _ = fmt.Fprintf(w, "%s  %s\n", sha256Hex(archiveData), archiveName)
		case "/" + testVerNew + "/" + archiveName:
			_, _ = w.Write(archiveData)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func makeReadOnlyExe(t *testing.T) string {
	t.Helper()
	roDir := filepath.Join(t.TempDir(), "ro")
	if err := os.Mkdir(roDir, 0o755); err != nil { //nolint:gosec // test dir
		t.Fatal(err)
	}
	roExe := filepath.Join(roDir, binUnix)
	if err := os.WriteFile(roExe, []byte("ro-old"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	if err := os.Chmod(roDir, 0o555); err != nil { //nolint:gosec // read-only permission test
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0o755) }) //nolint:gosec // restore perms for TempDir cleanup
	return roExe
}

func TestAutoUpdateFlows(t *testing.T) {
	t.Setenv(EnvNoUpdateCheck, "")

	dir := t.TempDir()
	exePath := filepath.Join(dir, binUnix)
	if err := os.WriteFile(exePath, []byte("old"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	archiveName, _, _, err := ArchiveNameForTarget(testVerNew, "darwin", testArchARM64)
	if err != nil {
		t.Fatal(err)
	}
	archiveData := makeTarGzBytes(t, map[string][]byte{binUnix: []byte("new-auto")})
	var hits atomic.Int32
	srv := newAutoUpdateTestServer(t, archiveName, archiveData, &hits)

	t0 := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	baseOpts := Options{
		CurrentVersion: testVerOld,
		BaseURL:        srv.URL,
		LatestURL:      srv.URL + testPathLatest,
		GOOS:           "darwin",
		GOARCH:         testArchARM64,
		ExecutablePath: exePath,
		CachePath:      filepath.Join(t.TempDir(), "update_check.json"),
		Now:            func() time.Time { return t0 },
	}

	if res := AutoUpdate(t.Context(), baseOpts); res.Status != AutoUpdateApplied || res.LatestVersion != testVerNew {
		t.Fatalf("expected AutoUpdateApplied(%s), got %+v", testVerNew, res)
	}
	hitsAfterFirst := hits.Load()
	if res2 := AutoUpdate(t.Context(), baseOpts); res2.Status != AutoUpdateNoop || hits.Load() != hitsAfterFirst {
		t.Fatalf("expected cached AutoUpdateNoop, got %+v hits=%d (was %d)", res2, hits.Load(), hitsAfterFirst)
	}

	assertAutoUpdateEdgeCases(t, baseOpts)
}

func assertAutoUpdateEdgeCases(t *testing.T, baseOpts Options) {
	t.Helper()
	devExe := filepath.Join(t.TempDir(), binUnix)
	if err := os.WriteFile(devExe, []byte("dev-build"), 0o755); err != nil { //nolint:gosec // mock executable
		t.Fatal(err)
	}
	devOpts := baseOpts
	devOpts.CurrentVersion = "dev"
	devOpts.ExecutablePath = devExe
	devOpts.CachePath = filepath.Join(t.TempDir(), "dev_cache.json")
	if got := AutoUpdate(t.Context(), devOpts); got.Status != AutoUpdateAvailable || got.LatestVersion != testVerNew {
		t.Fatalf("expected AutoUpdateAvailable for dev, got %+v", got)
	}
	if gotDev, _ := os.ReadFile(devExe); string(gotDev) != "dev-build" { //nolint:gosec // reads test temp file
		t.Fatalf("dev binary must not be overwritten, got %q", gotDev)
	}

	sameOpts := baseOpts
	sameOpts.CurrentVersion = testVerNew
	sameOpts.CachePath = filepath.Join(t.TempDir(), "same_cache.json")
	if got := AutoUpdate(t.Context(), sameOpts); got.Status != AutoUpdateNoop {
		t.Fatalf("expected AutoUpdateNoop when up to date, got %+v", got)
	}

	offOpts := baseOpts
	offOpts.LatestURL = "http://127.0.0.1:1/latest"
	offOpts.CachePath = filepath.Join(t.TempDir(), "off_cache.json")
	if got := AutoUpdate(t.Context(), offOpts); got.Status != AutoUpdateNoop {
		t.Fatalf("expected AutoUpdateNoop when offline, got %+v", got)
	}

	if runtime.GOOS != goosWindows && os.Geteuid() != 0 {
		roOpts := baseOpts
		roOpts.ExecutablePath = makeReadOnlyExe(t)
		roOpts.CachePath = filepath.Join(t.TempDir(), "ro_cache.json")
		if got := AutoUpdate(t.Context(), roOpts); got.Status != AutoUpdateAvailable || got.LatestVersion != testVerNew {
			t.Fatalf("expected AutoUpdateAvailable when not writable, got %+v", got)
		}
	}
}
