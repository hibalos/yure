package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func newOfflineInstallTestModel(t *testing.T, lang config.Lang, w, h int) *LabModel {
	t.Helper()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      lang,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	m.llmReady = false
	m.llmWarming = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func drainInstallCmds(t *testing.T, m *LabModel, cmd tea.Cmd) {
	t.Helper()
	for range 20 {
		if cmd == nil {
			return
		}
		msgs := collectMsgs(cmd)
		cmd = nil
		for _, msg := range msgs {
			var next tea.Cmd
			_, next = m.Update(msg)
			if next != nil {
				cmd = next
			}
		}
	}
}

func TestInstallButtonVisibilityAndModelOnlyLabel(t *testing.T) {
	t.Parallel()
	for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
		m := newOfflineInstallTestModel(t, lang, 120, 34)
		wantFull := m.tr("[ローカルLLMを導入 (約500MB)]", "[Install Local LLM (~500MB)]")
		assertContainsAll(t, m.View().Content, wantFull)

		// Model-only present switches label to ~20MB runtime install.
		m.installModelFound = true
		m.installServerFound = false
		wantRT := m.tr("[llama-serverを導入 (~20MB)]", "[Install llama-server (~20MB)]")
		assertContainsAll(t, m.View().Content, wantRT)

		// Free Sway also renders button while offline.
		m.enterFreeSway()
		assertContainsAll(t, m.View().Content, wantRT)

		// Ready state hides button completely in both Compare & Free Sway.
		m.llmReady = true
		for _, mode := range []labMode{modeCompare, modeFreeSway} {
			if mode == modeCompare {
				m.enterCompare()
			} else {
				m.enterFreeSway()
			}
			out := m.View().Content
			if strings.Contains(out, wantFull) || strings.Contains(out, wantRT) || strings.Contains(out, "Install Local LLM") || strings.Contains(out, "ローカルLLMを導入") {
				t.Fatalf("lang=%s mode=%d: install button leaked while llmReady=true:\n%s", lang, mode, out)
			}
		}

		// Warming state also hides button.
		m.llmReady = false
		m.llmWarming = true
		outWarm := m.View().Content
		if strings.Contains(outWarm, wantFull) || strings.Contains(outWarm, wantRT) {
			t.Fatalf("lang=%s: install button leaked while llmWarming=true", lang)
		}
	}
}

func TestInstallRightPaneClick(t *testing.T) {
	t.Parallel()
	for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
		t.Run("right_pane_click_"+string(lang), func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			m := newOfflineInstallTestModel(t, lang, 120, 34)
			defer m.Cleanup()
			m.installFn = func(ctx context.Context, _ ai.InstallLocalLLMOptions, _ func(ai.InstallProgress)) (*ai.Client, func(), string, error) {
				calls.Add(1)
				<-ctx.Done()
				return nil, func() {}, "", ctx.Err()
			}

			lines := assertFitsSize(t, m.View(), 120, 34)
			hit := m.installBtnHit
			if !hit.valid {
				t.Fatal("expected valid installBtnHit when offline")
			}
			wantLbl := m.installButtonLabel(38)
			if !strings.Contains(lines[hit.y], wantLbl) {
				t.Fatalf("hit line %d (%q) missing label %q", hit.y, lines[hit.y], wantLbl)
			}
			_, cmd := m.Update(tea.MouseClickMsg{X: hit.x0 + 1, Y: hit.y, Button: tea.MouseLeft})
			if cmd == nil || !m.installActive {
				t.Fatalf("expected click on install button to start install (cmd=%v active=%t)", cmd, m.installActive)
			}
			m.cancelLocalLLMInstall()
			drainInstallCmds(t, m, cmd)
			if calls.Load() != 1 {
				t.Fatalf("expected 1 install call, got %d", calls.Load())
			}
		})
	}
}

func TestInstallSettingsTriggerAndReadyDisabled(t *testing.T) {
	t.Parallel()
	for _, trigger := range []string{"click", keyEnter, keyRight, keyLeft} {
		t.Run("settings_"+trigger, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			m := newOfflineInstallTestModel(t, config.LangJA, 120, 34)
			defer m.Cleanup()
			m.installFn = func(_ context.Context, _ ai.InstallLocalLLMOptions, _ func(ai.InstallProgress)) (*ai.Client, func(), string, error) {
				calls.Add(1)
				return nil, func() {}, "", context.Canceled
			}
			_ = m.openSettings(settingLocalLLM)
			assertContainsAll(t, m.View().Content, "ローカルLLM", "‹ 導入する (約500MB)")

			var cmd tea.Cmd
			if trigger == "click" {
				_, hits, _ := m.settingsModalLayout(120, 34)
				var found settingsRowHit
				for _, rh := range hits {
					if rh.item == settingLocalLLM {
						found = rh
					}
				}
				if found.y == 0 {
					t.Fatal("settingLocalLLM row missing from hits")
				}
				_, cmd = m.Update(tea.MouseClickMsg{X: found.rowX0 + 2, Y: found.y, Button: tea.MouseLeft})
			} else {
				_, cmd = m.Update(keyMsg(trigger))
			}
			if m.focus == focusSettings || !m.installActive || cmd == nil {
				t.Fatalf("settings trigger %q failed: focus=%d active=%t cmd=%v", trigger, m.focus, m.installActive, cmd)
			}
			drainInstallCmds(t, m, cmd)
			if calls.Load() != 1 {
				t.Fatalf("expected 1 install call for %q, got %d", trigger, calls.Load())
			}
		})
	}

	mReady := newOfflineInstallTestModel(t, config.LangEN, 120, 34)
	mReady.llmReady = true
	_ = mReady.openSettings(settingLocalLLM)
	readyOut := mReady.View().Content
	assertContainsAll(t, readyOut, "Local LLM", "Ready")
	if strings.Contains(readyOut, "‹ Ready") {
		t.Fatalf("expected no arrows for ready Local LLM row:\n%s", readyOut)
	}
	_, cmd := mReady.Update(keyMsg(keyEnter))
	if cmd != nil || mReady.installActive || mReady.focus != focusSettings {
		t.Fatalf("expected ready Local LLM row to stay inert: focus=%d active=%t cmd=%v", mReady.focus, mReady.installActive, cmd)
	}
}

func TestInstallProgressLayoutsAndPhysicsKeepRunning(t *testing.T) {
	t.Parallel()
	sizes := []struct{ w, h int }{{80, 24}, {120, 20}, {120, 34}}
	for _, sz := range sizes {
		for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
			for _, mode := range []labMode{modeCompare, modeFreeSway} {
				m := newOfflineInstallTestModel(t, lang, sz.w, sz.h)
				if mode == modeFreeSway {
					m.enterFreeSway()
				}
				m.installActive = true
				m.installPhase = ai.InstallPhaseModel
				m.installDoneBytes = 210 * 1024 * 1024
				m.installTotalBytes = 499 * 1024 * 1024
				m.installPercent = 42

				v := m.View()
				lines := assertFitsSize(t, v, sz.w, sz.h)
				if len(lines) != sz.h {
					t.Fatalf("%dx%d %s mode=%d: lines=%d want=%d", sz.w, sz.h, lang, mode, len(lines), sz.h)
				}
				assertContainsAll(t, v.Content, "42%", "210/499 MB", m.tr("Esc でキャンセル", "Esc to cancel"))
				if sz.w >= wideThreshold {
					assertContainsAll(t, v.Content, m.tr("● 導入中", "● Installing"))
				}
				if lang == config.LangEN {
					assertNoJapaneseText(t, "EN install progress", v.Content)
				}

				// Color mode also stays within width bounds.
				m.useColor = true
				cLines := strings.Split(strings.TrimSuffix(m.View().Content, "\n"), "\n")
				if len(cLines) != sz.h {
					t.Fatalf("color %dx%d %s mode=%d: lines=%d want=%d", sz.w, sz.h, lang, mode, len(cLines), sz.h)
				}
				for i, l := range cLines {
					if lw := lipgloss.Width(l); lw > sz.w {
						t.Fatalf("color line %d width %d > %d: %q", i, lw, sz.w, l)
					}
				}
			}
		}
	}

	// Physics simulation ticks continue advancing while install is active.
	mSim := newOfflineInstallTestModel(t, config.LangJA, 120, 34)
	mSim.installActive = true
	base := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	mSim.lastTick = base
	for i := 1; i <= 5; i++ {
		_, _ = mSim.Update(tickMsg(base.Add(time.Duration(i) * 33 * time.Millisecond)))
	}
	if mSim.cursor == 0 {
		t.Fatal("expected compare physics cursor to advance during install")
	}
}

func TestInstallEscCancel(t *testing.T) {
	t.Parallel()
	for _, startFocus := range []focusMode{focusInput, focusCanvas} {
		m := newOfflineInstallTestModel(t, config.LangJA, 120, 34)
		canceled := make(chan struct{}, 1)
		m.installFn = func(ctx context.Context, _ ai.InstallLocalLLMOptions, _ func(ai.InstallProgress)) (*ai.Client, func(), string, error) {
			<-ctx.Done()
			canceled <- struct{}{}
			return nil, func() {}, "", ctx.Err()
		}
		cmd := m.startLocalLLMInstall()
		_ = m.setFocus(startFocus)
		_, escCmd := m.Update(keyMsg(keyEsc))
		assertNotQuitCmd(t, escCmd, "Esc cancels install")
		waitSignal(t, canceled, "install ctx cancel")
		drainInstallCmds(t, m, cmd)
		if m.installActive || m.installErr != "" || !strings.Contains(m.statusMsg, "キャンセル") {
			t.Fatalf("focus=%d: unexpected state after Esc cancel: active=%t err=%q status=%q", startFocus, m.installActive, m.installErr, m.statusMsg)
		}
	}
}

func TestInstallErrorRetryAndReadyTransition(t *testing.T) {
	t.Parallel()
	for _, sz := range []struct{ w, h int }{{120, 34}, {80, 24}} {
		t.Run(fmt.Sprintf("retry_%dx%d", sz.w, sz.h), func(t *testing.T) {
			t.Parallel()
			var attempt, cleaned atomic.Int32
			fakeClient := ai.NewClient("http://127.0.0.1:19999")
			m := newOfflineInstallTestModel(t, config.LangEN, sz.w, sz.h)
			m.installFn = func(_ context.Context, _ ai.InstallLocalLLMOptions, onProgress func(ai.InstallProgress)) (*ai.Client, func(), string, error) {
				n := attempt.Add(1)
				onProgress(ai.InstallProgress{Phase: ai.InstallPhaseModel, DoneBytes: 100, TotalBytes: 200, Percent: 50})
				if n == 1 {
					return nil, func() {}, "", errors.New("network timeout")
				}
				return fakeClient, func() { cleaned.Add(1) }, "[yure] auto-started local LLM", nil
			}

			cmd1 := m.startLocalLLMInstall()
			drainInstallCmds(t, m, cmd1)
			if m.installActive || m.llmReady || !strings.Contains(m.installErr, "network timeout") {
				t.Fatalf("expected failure state, active=%t ready=%t err=%q", m.installActive, m.llmReady, m.installErr)
			}
			errLines := assertFitsSize(t, m.View(), sz.w, sz.h)
			retryHit := m.installBtnHit
			if !retryHit.valid || !strings.Contains(errLines[retryHit.y], "[Retry]") {
				t.Fatalf("%dx%d: expected clickable [Retry] button, hit=%+v view=\n%s", sz.w, sz.h, retryHit, m.View().Content)
			}

			_, cmd2 := m.Update(tea.MouseClickMsg{X: retryHit.x0 + 1, Y: retryHit.y, Button: tea.MouseLeft})
			drainInstallCmds(t, m, cmd2)
			if !m.llmReady || m.llm != fakeClient || m.installErr != "" {
				t.Fatalf("expected Ready transition after retry: ready=%t llm=%v err=%q", m.llmReady, m.llm, m.installErr)
			}
			if sz.w >= wideThreshold {
				assertContainsAll(t, m.View().Content, "● Ready")
			} else {
				assertContainsAll(t, m.View().Content, "Local LLM is ready.")
			}
			m.Cleanup()
			m.Cleanup()
			if cleaned.Load() != 1 {
				t.Fatalf("expected cleanup called once, got %d", cleaned.Load())
			}
		})
	}
}

func TestLocalLLMInstallCleanupWaitsForInFlightChildReap(t *testing.T) {
	t.Parallel()
	m := newOfflineInstallTestModel(t, config.LangEN, 120, 34)
	started := make(chan struct{})
	var reaped atomic.Bool
	m.installFn = func(ctx context.Context, _ ai.InstallLocalLLMOptions, _ func(ai.InstallProgress)) (*ai.Client, func(), string, error) {
		close(started)
		<-ctx.Done()
		// Simulate sidecar SIGTERM->SIGKILL teardown taking time after ctx cancellation.
		time.Sleep(80 * time.Millisecond)
		reaped.Store(true)
		return nil, nil, "", ctx.Err()
	}

	_ = m.startLocalLLMInstall()
	<-started
	m.Cleanup()
	if !reaped.Load() {
		t.Fatal("expected Cleanup() to wait for in-flight install/sidecar teardown before returning")
	}
}
