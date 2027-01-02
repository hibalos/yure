// Package config manages persistent user preferences in ~/.config/yure/config.toml.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/hibalos/yure/internal/physics"
)

// Lang represents the resolved display language for yure.
type Lang string

const (
	// LangJA selects Japanese UI strings.
	LangJA Lang = "ja"
	// LangEN selects English UI strings.
	LangEN Lang = "en"
	// LangAuto selects language automatically from OS locale environment variables.
	LangAuto = "auto"

	configFileDir  = "yure"
	configFileName = "config.toml"
)

// Config stores persistent yure settings.
type Config struct {
	Lang             string
	DefaultVolume    float64
	DefaultCondition string
	Splash           bool
	AutoLLM          bool
	AutoUpdate       bool
	Model            string
	LLMURL           string
}

// Default returns the built-in default configuration.
func Default() Config {
	return Config{
		Lang:             LangAuto,
		DefaultVolume:    physics.ReferenceVolumeML,
		DefaultCondition: physics.CondNone,
		Splash:           true,
		AutoLLM:          true,
		AutoUpdate:       true,
		Model:            "",
		LLMURL:           "",
	}
}

// DefaultPath returns $XDG_CONFIG_HOME/yure/config.toml, %AppData%\yure\config.toml on Windows,
// or ~/.config/yure/config.toml on Unix platforms.
func DefaultPath() (string, error) {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, configFileDir, configFileName), nil
	}
	if runtime.GOOS == "windows" {
		if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
			return filepath.Join(cfgDir, configFileDir, configFileName), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	return filepath.Join(home, ".config", configFileDir, configFileName), nil
}

// ValidateLangSetting normalizes and validates a lang config/flag value ("auto" | "ja" | "en").
func ValidateLangSetting(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	switch norm {
	case LangAuto, string(LangJA), string(LangEN):
		return norm, nil
	default:
		return "", fmt.Errorf("lang must be one of [auto ja en]: %q", s)
	}
}

func firstDisallowedControlChar(s string) (rune, bool) {
	for _, r := range s {
		if r < 0x20 && r != '\t' {
			return r, true
		}
	}
	return 0, false
}

// SanitizeURL strips userinfo credentials, query parameters, and fragments from a URL string.
func SanitizeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err == nil {
		parsed.User = nil
		parsed.RawQuery = ""
		parsed.ForceQuery = false
		parsed.Fragment = ""
		return parsed.String()
	}
	s := trimmed
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s = s[:i]
	}
	if scheme, rest, ok := strings.Cut(s, "://"); ok {
		if slashIdx := strings.IndexByte(rest, '/'); slashIdx >= 0 {
			hostPart := rest[:slashIdx]
			if _, afterAt, hasAt := strings.CutLast(hostPart, "@"); hasAt {
				rest = afterAt + rest[slashIdx:]
			}
		} else if _, afterAt, hasAt := strings.CutLast(rest, "@"); hasAt {
			rest = afterAt
		}
		return scheme + "://" + rest
	}
	return s
}

func validateLLMURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if ch, bad := firstDisallowedControlChar(trimmed); bad {
		return fmt.Errorf("llm_url contains disallowed control character %q", ch)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("llm_url must be empty or a valid http(s) URL: %q", SanitizeURL(raw))
	}
	if parsed.User != nil {
		return errors.New("llm_url must not contain userinfo credentials")
	}
	if parsed.RawQuery != "" || parsed.ForceQuery {
		return errors.New("llm_url must not contain query parameters")
	}
	return nil
}

func validateNoControlChars(field, val string) error {
	if ch, bad := firstDisallowedControlChar(val); bad {
		return fmt.Errorf("%s contains disallowed control character %q", field, ch)
	}
	return nil
}

// Validate checks every field of cfg.
func Validate(cfg Config) error {
	if err := validateNoControlChars("lang", cfg.Lang); err != nil {
		return err
	}
	if _, err := ValidateLangSetting(cfg.Lang); err != nil {
		return err
	}
	if _, err := physics.ValidateVolume(cfg.DefaultVolume); err != nil {
		return fmt.Errorf("default_volume: %w", err)
	}
	if err := validateNoControlChars("default_condition", cfg.DefaultCondition); err != nil {
		return err
	}
	if _, err := physics.NormalizeCondition(cfg.DefaultCondition); err != nil {
		return fmt.Errorf("default_condition: %w", err)
	}
	if err := validateNoControlChars("model", cfg.Model); err != nil {
		return err
	}
	return validateLLMURL(cfg.LLMURL)
}

// FormatTOML renders cfg as a clean, human-readable TOML file.
func FormatTOML(cfg Config) string {
	return fmt.Sprintf(`lang = %q
default_volume = %s
default_condition = %q
splash = %t
auto_llm = %t
auto_update = %t
model = %q
llm_url = %q
`,
		cfg.Lang,
		physics.FormatVolume(cfg.DefaultVolume),
		cfg.DefaultCondition,
		cfg.Splash,
		cfg.AutoLLM,
		cfg.AutoUpdate,
		cfg.Model,
		cfg.LLMURL,
	)
}

func stripInlineComment(line string) string {
	inDouble := false
	inSingle := false
	escaped := false
	for i := range len(line) {
		ch := line[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '#' && !inDouble && !inSingle {
			return line[:i]
		}
	}
	return line
}

func unquoteTOMLString(raw string) (string, error) {
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return strconv.Unquote(raw)
	}
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return raw[1 : len(raw)-1], nil
	}
	return "", fmt.Errorf("expected quoted string, got %q", raw)
}

func applyTOMLKey(cfg *Config, key, rawVal string) error {
	switch key {
	case "lang", "default_condition", "model", "llm_url":
		val, err := unquoteTOMLString(rawVal)
		if err != nil {
			return err
		}
		return SetKey(cfg, key, val)
	case "default_volume", "splash", "auto_llm", "auto_update":
		return SetKey(cfg, key, rawVal)
	default:
		return fmt.Errorf("unknown config key %q", key)
	}
}

// ParseTOML parses yure's TOML config format starting from defaults.
func ParseTOML(data string) (Config, error) {
	cfg := Default()
	seenKeys := map[string]int{}
	for i, rawLine := range strings.Split(data, "\n") {
		noCR := strings.TrimSuffix(rawLine, "\r")
		if ch, bad := firstDisallowedControlChar(noCR); bad {
			return Config{}, fmt.Errorf("line %d: disallowed control character %q", i+1, ch)
		}
		line := strings.TrimSpace(stripInlineComment(noCR))
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return Config{}, fmt.Errorf("line %d: expected key = value, got %q", i+1, line)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key == "" || val == "" {
			return Config{}, fmt.Errorf("line %d: invalid assignment %q", i+1, line)
		}
		if prev, dup := seenKeys[key]; dup {
			return Config{}, fmt.Errorf("line %d: duplicate config key %q (previously defined on line %d)", i+1, key, prev)
		}
		if err := applyTOMLKey(&cfg, key, val); err != nil {
			return Config{}, fmt.Errorf("line %d: %w", i+1, err)
		}
		seenKeys[key] = i + 1
	}
	if err := Validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Load reads config.toml from path. A missing file returns defaults with a nil error.
func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		return Default(), nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // reads user-configured or XDG config.toml path
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	cfg, err := ParseTOML(string(data))
	if err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	return cfg, nil
}

func writeFileAtomic(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.toml.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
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
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("replace config %s: %w", path, err)
	}
	removeTmp = false
	return nil
}

// Save validates cfg and writes it atomically to path (0o750 dir, 0o600 file).
func Save(path string, cfg Config) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("config path must not be empty")
	}
	normLang, err := ValidateLangSetting(cfg.Lang)
	if err != nil {
		return err
	}
	cfg.Lang = normLang
	vol, err := physics.ValidateVolume(cfg.DefaultVolume)
	if err != nil {
		return fmt.Errorf("default_volume: %w", err)
	}
	cfg.DefaultVolume = vol
	cond, err := physics.NormalizeCondition(cfg.DefaultCondition)
	if err != nil {
		return fmt.Errorf("default_condition: %w", err)
	}
	cfg.DefaultCondition = cond
	cfg.LLMURL = strings.TrimSpace(cfg.LLMURL)
	if err := validateLLMURL(cfg.LLMURL); err != nil {
		return err
	}
	return writeFileAtomic(path, FormatTOML(cfg))
}

func parseStrictBool(value string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("expected true or false, got %q", value)
	}
}

func setBoolKey(dst *bool, key, value string) error {
	b, err := parseStrictBool(value)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	*dst = b
	return nil
}

func setVolumeKey(dst *float64, value string) error {
	num, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return fmt.Errorf("default_volume must be a number: %q", value)
	}
	vol, err := physics.ValidateVolume(num)
	if err != nil {
		return fmt.Errorf("default_volume: %w", err)
	}
	*dst = vol
	return nil
}

func setKeyString(cfg *Config, key, value string) error {
	if err := validateNoControlChars(key, value); err != nil {
		return err
	}
	switch key {
	case "lang":
		v, err := ValidateLangSetting(value)
		if err != nil {
			return err
		}
		cfg.Lang = v
	case "default_condition":
		cond, err := physics.NormalizeCondition(strings.TrimSpace(value))
		if err != nil {
			return fmt.Errorf("default_condition: %w", err)
		}
		cfg.DefaultCondition = cond
	case "model":
		cfg.Model = value
	case "llm_url":
		trimmed := strings.TrimSpace(value)
		if err := validateLLMURL(trimmed); err != nil {
			return err
		}
		cfg.LLMURL = trimmed
	}
	return nil
}

// SetKey validates value and assigns it to the named configuration field.
func SetKey(cfg *Config, key, value string) error {
	if cfg == nil {
		return errors.New("config pointer must not be nil")
	}
	k := strings.TrimSpace(key)
	switch k {
	case "lang", "default_condition", "model", "llm_url":
		return setKeyString(cfg, k, value)
	case "default_volume":
		return setVolumeKey(&cfg.DefaultVolume, value)
	case "splash":
		return setBoolKey(&cfg.Splash, k, value)
	case "auto_llm":
		return setBoolKey(&cfg.AutoLLM, k, value)
	case "auto_update":
		return setBoolKey(&cfg.AutoUpdate, k, value)
	default:
		return fmt.Errorf("unknown config key %q (allowed: lang, default_volume, default_condition, splash, auto_llm, auto_update, model, llm_url)", k)
	}
}

// DetectLocale returns the first non-empty locale variable among LC_ALL, LC_MESSAGES, and LANG.
func DetectLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func localeToLang(locale string) Lang {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "ja") {
		return LangJA
	}
	return LangEN
}

// ResolveLang determines the effective UI language following precedence:
// flagLang > envLang > cfgLang (non-"auto") > locale.
func ResolveLang(flagLang, envLang, cfgLang, locale string) Lang {
	for _, candidate := range []string{flagLang, envLang} {
		switch strings.ToLower(strings.TrimSpace(candidate)) {
		case string(LangJA):
			return LangJA
		case string(LangEN):
			return LangEN
		case LangAuto:
			return localeToLang(locale)
		}
	}
	switch strings.ToLower(strings.TrimSpace(cfgLang)) {
	case string(LangJA):
		return LangJA
	case string(LangEN):
		return LangEN
	default:
		return localeToLang(locale)
	}
}

// ResolveLangFromEnv resolves the effective UI language using YURE_LANG and OS locale vars.
func ResolveLangFromEnv(flagLang string, cfg Config) Lang {
	return ResolveLang(flagLang, os.Getenv("YURE_LANG"), cfg.Lang, DetectLocale())
}
