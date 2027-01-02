package tui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"github.com/hibalos/yure/internal/updater"
)

const (
	testUpdateCurVer = "v0.1.0"
	testUpdateNewVer = "v0.1.2"
)

func runAutoUpdateFromCmd(t *testing.T, m *LabModel, cmd tea.Cmd) bool {
	t.Helper()
	found := false
	for _, msg := range collectMsgs(cmd) {
		if done, ok := msg.(autoUpdateDoneMsg); ok {
			found = true
			_, _ = m.Update(done)
		}
	}
	return found
}

func TestAutoUpdateAgeGateAndSingleShot(t *testing.T) {
	t.Setenv(updater.EnvNoUpdateCheck, "")

	var calls atomic.Int32
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:       physics.ReferenceVolumeML,
		Condition:      physics.CondNone,
		Motion:         physics.MotionRunFitted,
		View:           render.DefaultView(),
		ShowAgeGate:    true,
		ShowSplash:     true,
		CurrentVersion: testUpdateCurVer,
		AutoUpdate:     true,
		UpdateCheckFn: func(_ context.Context, curVer string) updater.AutoUpdateResult {
			calls.Add(1)
			if curVer != testUpdateCurVer {
				t.Errorf("unexpected curVer %q", curVer)
			}
			return updater.AutoUpdateResult{Status: updater.AutoUpdateNoop}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Cleanup()
	m.useColor = false

	// Age gate init and decline must not trigger update check.
	if cmd := m.Init(); cmd != nil {
		t.Fatal("expected nil Init cmd on age gate")
	}
	if calls.Load() != 0 {
		t.Fatalf("expected 0 update calls on age gate, got %d", calls.Load())
	}

	// Accept -> splash triggers exactly once.
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if !runAutoUpdateFromCmd(t, m, cmd) || calls.Load() != 1 {
		t.Fatalf("expected 1 update call after accepting age gate, got %d", calls.Load())
	}
	// Transition splash -> lab must not trigger a second call.
	_, cmd2 := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if runAutoUpdateFromCmd(t, m, cmd2) || calls.Load() != 1 {
		t.Fatalf("expected no duplicate update call entering lab, got %d", calls.Load())
	}
	if m.statusMsg != "" {
		t.Fatalf("expected silent status on AutoUpdateNoop, got %q", m.statusMsg)
	}
}

func TestAutoUpdateDisabledByConfigOrEnv(t *testing.T) {
	cases := []struct {
		name       string
		envVal     string
		autoUpdate bool
	}{
		{name: "config_false", envVal: "", autoUpdate: false},
		{name: "env_disabled", envVal: "1", autoUpdate: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(updater.EnvNoUpdateCheck, tc.envVal)
			var calls atomic.Int32
			m, err := NewLabModelWithOptions(LabOptions{
				VolumeML:       physics.ReferenceVolumeML,
				Condition:      physics.CondNone,
				Motion:         physics.MotionRunFitted,
				View:           render.DefaultView(),
				CurrentVersion: testUpdateCurVer,
				AutoUpdate:     tc.autoUpdate,
				UpdateCheckFn: func(context.Context, string) updater.AutoUpdateResult {
					calls.Add(1)
					return updater.AutoUpdateResult{Status: updater.AutoUpdateApplied, LatestVersion: testUpdateNewVer}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer m.Cleanup()
			runAutoUpdateFromCmd(t, m, m.Init())
			if calls.Load() != 0 {
				t.Fatalf("%s: expected 0 calls, got %d", tc.name, calls.Load())
			}
		})
	}
}

func TestAutoUpdateNoticesAndWarmupPriority(t *testing.T) {
	t.Setenv(updater.EnvNoUpdateCheck, "")

	cases := []struct {
		name   string
		lang   config.Lang
		status updater.AutoUpdateStatus
		want   string
	}{
		{
			name:   "applied_ja",
			lang:   config.LangJA,
			status: updater.AutoUpdateApplied,
			want:   "v0.1.2 へ自動更新しました（次回起動から反映）",
		},
		{
			name:   "applied_en",
			lang:   config.LangEN,
			status: updater.AutoUpdateApplied,
			want:   "Auto-updated to v0.1.2 (restart to apply)",
		},
		{
			name:   "available_ja",
			lang:   config.LangJA,
			status: updater.AutoUpdateAvailable,
			want:   "新バージョン v0.1.2 あり — 'yure update' で更新",
		},
		{
			name:   "available_en",
			lang:   config.LangEN,
			status: updater.AutoUpdateAvailable,
			want:   "New version v0.1.2 available — run 'yure update'",
		},
	}

	for _, tc := range cases { //nolint:paralleltest // parent uses t.Setenv
		t.Run(tc.name, func(t *testing.T) {
			m, err := NewLabModelWithOptions(LabOptions{
				VolumeML:       physics.ReferenceVolumeML,
				Condition:      physics.CondNone,
				Motion:         physics.MotionRunFitted,
				View:           render.DefaultView(),
				Lang:           tc.lang,
				CurrentVersion: testUpdateCurVer,
				AutoUpdate:     true,
				UpdateCheckFn: func(context.Context, string) updater.AutoUpdateResult {
					return updater.AutoUpdateResult{
						Status:         tc.status,
						CurrentVersion: testUpdateCurVer,
						LatestVersion:  testUpdateNewVer,
					}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer m.Cleanup()
			m.useColor = false
			_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

			cmd := m.Init()
			if !runAutoUpdateFromCmd(t, m, cmd) {
				t.Fatal("expected autoUpdateDoneMsg")
			}
			if m.statusMsg != tc.want {
				t.Fatalf("statusMsg = %q, want %q", m.statusMsg, tc.want)
			}
			v := m.View()
			assertFitsSize(t, v, 120, 34)
			if !strings.Contains(v.Content, tc.want) {
				t.Fatalf("rendered 120x34 view missing %q:\n%s", tc.want, v.Content)
			}
			if tc.lang == config.LangEN {
				assertNoJapaneseText(t, tc.name, v.Content)
			}

			// Routine LLM warmup status arriving later must not overwrite the update notice.
			_, _ = m.Update(llmWarmupDoneMsg{status: "LLM connected (http://127.0.0.1:8080)", ready: true})
			if m.statusMsg != tc.want {
				t.Fatalf("LLM warmup overwrote update notice: got %q, want %q", m.statusMsg, tc.want)
			}
		})
	}
}
