package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// CheckInterval is the minimum interval between automatic background update checks.
	CheckInterval = 6 * time.Hour

	// EnvNoUpdateCheck disables automatic background update checks when set to "1" or "true".
	EnvNoUpdateCheck = "YURE_NO_UPDATE_CHECK"

	cacheDirName  = "yure"
	cacheFileName = "update_check.json"
)

// CheckCache records the timestamp and latest version from the last background update check.
type CheckCache struct {
	LastCheckedAt time.Time `json:"last_checked_at"`
	LatestVersion string    `json:"latest_version"`
}

// IsCheckDisabled reports whether background update checks are disabled via YURE_NO_UPDATE_CHECK.
func IsCheckDisabled() bool {
	val := strings.TrimSpace(os.Getenv(EnvNoUpdateCheck))
	return val == "1" || strings.EqualFold(val, "true")
}

// DefaultCachePath returns the update check cache file path under XDG_CACHE_HOME, os.UserCacheDir, or ~/.cache.
func DefaultCachePath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CACHE_HOME")); xdg != "" {
		return filepath.Join(xdg, cacheDirName, cacheFileName), nil
	}
	if base, err := os.UserCacheDir(); err == nil && strings.TrimSpace(base) != "" {
		return filepath.Join(base, cacheDirName, cacheFileName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve update cache directory: %w", err)
	}
	return filepath.Join(home, ".cache", cacheDirName, cacheFileName), nil
}

// ShouldCheck reports whether an update check should run at now based on the cache file.
// Missing, unreadable, or corrupt cache files return (true, CheckCache{}).
func ShouldCheck(cachePath string, now time.Time) (bool, CheckCache) {
	if strings.TrimSpace(cachePath) == "" {
		return true, CheckCache{}
	}
	data, err := os.ReadFile(cachePath) //nolint:gosec // reads yure update check cache file
	if err != nil {
		return true, CheckCache{}
	}
	var c CheckCache
	if err := json.Unmarshal(data, &c); err != nil || c.LastCheckedAt.IsZero() {
		return true, CheckCache{}
	}
	if now.Before(c.LastCheckedAt) || now.Sub(c.LastCheckedAt) >= CheckInterval {
		return true, c
	}
	return false, c
}

// RecordCheck atomically writes the latest check timestamp and version to cachePath.
func RecordCheck(cachePath string, now time.Time, latestVersion string) error {
	if strings.TrimSpace(cachePath) == "" {
		return nil
	}
	dir := filepath.Dir(cachePath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create update cache directory: %w", err)
	}
	payload, err := json.Marshal(CheckCache{
		LastCheckedAt: now.UTC(),
		LatestVersion: latestVersion,
	})
	if err != nil {
		return fmt.Errorf("marshal update check cache: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".update-check-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp update cache file: %w", err)
	}
	tmpPath := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp update cache file: %w", err)
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp update cache file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp update cache file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp update cache file: %w", err)
	}
	if err := os.Rename(tmpPath, cachePath); err != nil {
		return fmt.Errorf("replace update cache file: %w", err)
	}
	removeTmp = false
	return nil
}
