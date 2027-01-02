package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "does-not-exist", "config.toml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(missing) err = %v", err)
	}
	want := Default()
	if cfg != want {
		t.Fatalf("Load(missing) = %+v, want %+v", cfg, want)
	}
}

func TestSaveLoadRoundTripAndComments(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "yure", "config.toml")
	in := Config{
		Lang:             "en",
		DefaultVolume:    500,
		DefaultCondition: "bra",
		Splash:           false,
		AutoLLM:          false,
		AutoUpdate:       false,
		Model:            "/Users/test/my models/edama #1.gguf",
		LLMURL:           "http://127.0.0.1:8088",
	}
	if err := Save(path, in); err != nil {
		t.Fatalf("Save err = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("config perms = %o, want 0600", info.Mode().Perm())
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load err = %v", err)
	}
	if got != in {
		t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", got, in)
	}

	commented := `
# user comment
lang = "ja" # inline comment
default_volume = 680.5
default_condition = 'スポブラ' # JP alias normalized
splash = true
auto_llm = false
model = '/tmp/a # b.gguf'
llm_url = ""
`
	parsed, err := ParseTOML(commented)
	if err != nil {
		t.Fatalf("ParseTOML(commented) err = %v", err)
	}
	if parsed.Lang != "ja" || parsed.DefaultVolume != 680.5 || parsed.DefaultCondition != "sports" || parsed.AutoLLM || !parsed.AutoUpdate || parsed.Model != "/tmp/a # b.gguf" {
		t.Fatalf("unexpected commented parse: %+v", parsed)
	}
}

func TestParseTOMLErrors(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		body string
	}{
		{name: "missing_eq", body: "lang ja"},
		{name: "empty_val", body: "lang = "},
		{name: "unknown_key", body: `foo = "bar"`},
		{name: "unquoted_string", body: "lang = en"},
		{name: "bad_lang", body: `lang = "fr"`},
		{name: "bad_volume_low", body: "default_volume = 50"},
		{name: "bad_volume_high", body: "default_volume = 999"},
		{name: "bad_condition", body: `default_condition = "corset"`},
		{name: "bad_bool", body: "splash = yes"},
		{name: "bad_url", body: `llm_url = "ftp://example.com"`},
		{name: "url_userinfo_user_pass", body: `llm_url = "` + "http://user" + ":" + "pass@127.0.0.1:8080" + `"`},
		{name: "url_userinfo_token", body: `llm_url = "http://token@127.0.0.1:8080"`},
		{name: "url_query_secret", body: `llm_url = "http://127.0.0.1:8080?key=secret"`},
		{name: "url_force_query", body: `llm_url = "http://127.0.0.1:8080?"`},
		{name: "duplicate_key", body: "lang = \"ja\"\nlang = \"en\"\n"},
		{name: "ctrl_nul", body: "model = \"abc\x00def\"\n"},
		{name: "ctrl_esc", body: "model = \"abc\x1bdef\"\n"},
		{name: "ctrl_bel", body: "lang = \"ja\"\x07\n"},
		{name: "escaped_newline_in_model", body: `model = "abc\ndef"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseTOML(tc.body)
			if err == nil {
				t.Fatalf("expected error for %s (%q)", tc.name, tc.body)
			}
			for _, secret := range []string{"pass", "token", "secret"} {
				if strings.Contains(tc.body, secret) && strings.Contains(err.Error(), secret) {
					t.Fatalf("error for %s leaked secret %q: %v", tc.name, secret, err)
				}
			}
		})
	}

	// Tabs and CRLF must remain accepted.
	okCRLF := "lang\t=\t\"ja\"\r\nmodel = \"a\tb\"\r\n"
	if parsed, err := ParseTOML(okCRLF); err != nil || parsed.Lang != "ja" || parsed.Model != "a\tb" {
		t.Fatalf("expected tab and CRLF to parse cleanly, got cfg=%+v err=%v", parsed, err)
	}
}

func TestSanitizeURLAndValidateRejectsCredentials(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want string
	}{
		{raw: "", want: ""},
		{raw: "  ", want: ""},
		{raw: "http://user" + ":" + "pass@127.0.0.1:8080/v1?api_key=secret#frag", want: "http://127.0.0.1:8080/v1"},
		{raw: "https://tok@example.com:8443?", want: "https://example.com:8443"},
		{raw: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{raw: "http://user" + ":" + "pass@bad host:8080/path?secret=1#x", want: "http://bad host:8080/path"},
	}
	for _, tc := range cases {
		if got := SanitizeURL(tc.raw); got != tc.want {
			t.Fatalf("SanitizeURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, bad := range []string{
		"http://user:pass@127.0.0.1:8080",
		"http://token@127.0.0.1:8080",
		"http://127.0.0.1:8080?key=secret",
		"http://127.0.0.1:8080?",
	} {
		cfg := Default()
		cfg.LLMURL = bad
		if err := Validate(cfg); err == nil {
			t.Fatalf("Validate accepted %q", bad)
		}
		if err := SetKey(&cfg, "llm_url", bad); err == nil {
			t.Fatalf("SetKey accepted %q", bad)
		}
	}

	// Load rejects duplicate key and control character in file.
	path := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(path, []byte("lang = \"ja\"\nlang = \"en\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected Load to reject duplicate key")
	}
	if err := os.WriteFile(path, []byte("model = \"a\x1bb\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected Load to reject control character")
	}
}

func TestSetKey(t *testing.T) {
	t.Parallel()
	cfg := Default()
	for _, kv := range [][2]string{
		{"lang", "EN"},
		{"default_volume", "500"},
		{"default_condition", "ブラ"},
		{"splash", "false"},
		{"auto_llm", "false"},
		{"auto_update", "false"},
		{"model", "/tmp/m.gguf"},
		{"llm_url", "https://localhost:8443"},
	} {
		if err := SetKey(&cfg, kv[0], kv[1]); err != nil {
			t.Fatalf("SetKey(%q, %q) err = %v", kv[0], kv[1], err)
		}
	}
	want := Config{
		Lang:             "en",
		DefaultVolume:    500,
		DefaultCondition: "bra",
		Splash:           false,
		AutoLLM:          false,
		AutoUpdate:       false,
		Model:            "/tmp/m.gguf",
		LLMURL:           "https://localhost:8443",
	}
	if cfg != want {
		t.Fatalf("cfg after SetKey = %+v, want %+v", cfg, want)
	}
	if err := SetKey(&cfg, "auto_update", "true"); err != nil || !cfg.AutoUpdate {
		t.Fatalf("SetKey(auto_update, true) = (%t, %v)", cfg.AutoUpdate, err)
	}
	if err := SetKey(&cfg, "auto_update", "yes"); err == nil {
		t.Fatal("expected error for non-strict bool auto_update=yes")
	}
	if err := SetKey(&cfg, "unknown", "x"); err == nil {
		t.Fatal("expected error for unknown key")
	}
	if err := SetKey(&cfg, "default_volume", "abc"); err == nil {
		t.Fatal("expected error for non-numeric volume")
	}
}

func TestResolveLangPrecedence(t *testing.T) {
	t.Parallel()
	const (
		locJA = "ja_JP.UTF-8"
		locEN = "en_US.UTF-8"
	)
	tests := []struct {
		name   string
		flag   string
		env    string
		cfg    string
		locale string
		want   Lang
	}{
		{name: "flag_overrides_all", flag: "en", env: "ja", cfg: "ja", locale: locJA, want: LangEN},
		{name: "flag_auto_uses_locale", flag: LangAuto, env: "ja", cfg: "ja", locale: locEN, want: LangEN},
		{name: "env_overrides_cfg", flag: "", env: "en", cfg: "ja", locale: locJA, want: LangEN},
		{name: "env_auto_uses_locale", flag: "", env: LangAuto, cfg: "en", locale: locJA, want: LangJA},
		{name: "cfg_overrides_locale", flag: "", env: "", cfg: "en", locale: locJA, want: LangEN},
		{name: "cfg_ja_overrides_en_locale", flag: "", env: "", cfg: "ja", locale: locEN, want: LangJA},
		{name: "locale_ja", flag: "", env: "", cfg: LangAuto, locale: locJA, want: LangJA},
		{name: "locale_en", flag: "", env: "", cfg: LangAuto, locale: locEN, want: LangEN},
		{name: "locale_c", flag: "", env: "", cfg: LangAuto, locale: "C", want: LangEN},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ResolveLang(tc.flag, tc.env, tc.cfg, tc.locale); got != tc.want {
				t.Fatalf("ResolveLang(%q,%q,%q,%q) = %q, want %q", tc.flag, tc.env, tc.cfg, tc.locale, got, tc.want)
			}
		})
	}
}

func TestDefaultPathUsesXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "yure", "config.toml")
	if got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
	if !strings.HasSuffix(filepath.ToSlash(got), "yure/config.toml") {
		t.Fatalf("unexpected suffix: %q", got)
	}
}
