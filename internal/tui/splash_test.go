package tui

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func assertFits80x24(t *testing.T, out string) []string {
	t.Helper()
	trimmed := strings.TrimSuffix(out, "\n")
	lines := strings.Split(trimmed, "\n")
	if len(lines) > 24 {
		t.Fatalf("expected <= 24 lines for 80x24 terminal, got %d:\n%s", len(lines), out)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Fatalf("line %d exceeds width 80 (width=%d): %q", i, w, line)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("expected no ANSI escapes when useColor=false:\n%q", out)
	}
	return lines
}

func newAgeGateModel(t *testing.T, showSplash bool, ensureFn ensureClientFunc) *LabModel {
	t.Helper()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:       physics.ReferenceVolumeML,
		Condition:      physics.CondNone,
		Motion:         physics.MotionRunFitted,
		View:           render.DefaultView(),
		ShowAgeGate:    true,
		ShowSplash:     showSplash,
		AutoClientOpts: &ai.AutoClientOptions{NoAutoLLM: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	m.ensureClient = ensureFn
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return m
}

func TestAgeGateFits80x24(t *testing.T) {
	t.Parallel()
	var called atomic.Int32
	m := newAgeGateModel(t, true, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		called.Add(1)
		return nil, func() {}, "", nil
	})
	if cmd := m.Init(); cmd != nil {
		t.Fatal("expected Init() to return nil on stageAgeGate")
	}
	if m.active != nil || m.splash != nil {
		t.Fatal("expected no simulation or splash initialized before age confirmation")
	}
	if called.Load() != 0 {
		t.Fatalf("expected ensureClient not called on age gate init, got %d", called.Load())
	}

	out := m.View()
	assertFits80x24(t, out)
	assertContainsAll(t, out,
		"AGE & SCOPE CONFIRMATION / 年齢・対象範囲の確認",
		"yure は成人モデル（NatuPy v0.1.0, adult=True）を用いた",
		"2D 軟組織生体力学ワークベンチです。",
		"• 対象：18 歳以上（成人モデル範囲）",
		"• 注記：FEM 縮約モデルであり人体での直接実測ではありません",
		"あなたは 18 歳以上であり、成人モデル範囲に同意しますか？",
		"[y / Enter] はい（18歳以上・続行）",
		"[n / Esc / q] いいえ（終了）",
	)
	t.Logf("stageAgeGate 80x24 (NO_COLOR=1):\n%s", out)
}

func TestAgeGateDecline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		msg  tea.KeyMsg
	}{
		{name: "lower_n", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}},
		{name: "upper_N", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'N'}}},
		{name: "esc", msg: tea.KeyMsg{Type: tea.KeyEsc}},
		{name: "lower_q", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}},
		{name: "ctrl_c", msg: tea.KeyMsg{Type: tea.KeyCtrlC}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var called atomic.Int32
			m := newAgeGateModel(t, true, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
				called.Add(1)
				return nil, func() {}, "", nil
			})
			_, cmd := m.Update(tc.msg)
			if cmd == nil {
				t.Fatalf("expected quit cmd for %s", tc.name)
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatalf("expected tea.QuitMsg for %s", tc.name)
			}
			if !m.DeclinedAgeGate() {
				t.Fatalf("expected DeclinedAgeGate() == true for %s", tc.name)
			}
			if called.Load() != 0 {
				t.Fatalf("expected LLM warmup never started on decline, calls=%d", called.Load())
			}
		})
	}
}

func collectMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, sub := range batch {
			out = append(out, collectMsgs(sub)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func runWarmupFromCmd(t *testing.T, m *LabModel, cmd tea.Cmd) bool {
	t.Helper()
	found := false
	for _, msg := range collectMsgs(cmd) {
		if done, ok := msg.(llmWarmupDoneMsg); ok {
			found = true
			_, _ = m.Update(done)
		}
	}
	return found
}

func assertAcceptToSplash(t *testing.T, key tea.KeyMsg) {
	t.Helper()
	var ensureCalls, cleanCalls atomic.Int32
	fakeClient := ai.NewClient("http://127.0.0.1:18080")
	m := newAgeGateModel(t, true, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		ensureCalls.Add(1)
		return fakeClient, func() { cleanCalls.Add(1) }, "[yure] auto-started local LLM (test.gguf)", nil
	})

	_, cmd := m.Update(key)
	if m.stage != stageSplash || m.DeclinedAgeGate() || !m.llmWarming {
		t.Fatalf("unexpected transition state: stage=%d declined=%t warming=%t", m.stage, m.DeclinedAgeGate(), m.llmWarming)
	}
	assertContainsAll(t, m.View(), "LLM: warming up...")

	if !runWarmupFromCmd(t, m, cmd) || ensureCalls.Load() != 1 {
		t.Fatalf("expected ensureClient called once, got %d", ensureCalls.Load())
	}
	if m.llm != fakeClient || !m.llmReady || m.llmWarming || !strings.Contains(m.statusMsg, "auto-started local LLM") {
		t.Fatalf("unexpected warmup state: llm=%v ready=%t warming=%t status=%q", m.llm, m.llmReady, m.llmWarming, m.statusMsg)
	}
	assertContainsAll(t, m.View(), "LLM: ready")

	m.Cleanup()
	m.Cleanup()
	if cleanCalls.Load() != 1 {
		t.Fatalf("expected cleanup called exactly once, got %d", cleanCalls.Load())
	}
}

func TestAgeGateAcceptTransitions(t *testing.T) {
	t.Parallel()
	acceptKeys := []struct {
		name string
		msg  tea.KeyMsg
	}{
		{name: "lower_y", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}},
		{name: "upper_Y", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Y'}}},
		{name: "enter", msg: tea.KeyMsg{Type: tea.KeyEnter}},
	}

	for _, tc := range acceptKeys {
		t.Run("to_splash_"+tc.name, func(t *testing.T) {
			t.Parallel()
			assertAcceptToSplash(t, tc.msg)
		})
	}

	t.Run("to_lab_without_splash", func(t *testing.T) {
		t.Parallel()
		var ensureCalls atomic.Int32
		m := newAgeGateModel(t, false, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
			ensureCalls.Add(1)
			return ai.NewClient("http://127.0.0.1:18080"), func() {}, "[yure] auto-started local LLM (test.gguf)", nil
		})
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		if m.stage != stageLab || m.active == nil {
			t.Fatalf("expected stageLab with initialized trace, got stage=%d active=%v", m.stage, m.active)
		}
		runWarmupFromCmd(t, m, cmd)
		if ensureCalls.Load() != 1 || !m.llmReady {
			t.Fatalf("expected async warmup to run when skipping splash (calls=%d ready=%t)", ensureCalls.Load(), m.llmReady)
		}
	})
}

func TestSplashPhysicsImpulseAndDecay(t *testing.T) {
	t.Parallel()
	sp, err := initSplashTrace()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(sp.trace.Frames); got != splashFrameCount {
		t.Fatalf("expected %d frames, got %d", splashFrameCount, got)
	}
	if math.Abs(sp.trace.DT-(1.0/splashHz)) > 1e-12 {
		t.Fatalf("expected 60 Hz DT, got %g", sp.trace.DT)
	}

	maxY, minY, _ := sp.trace.TipRangeMM()
	peakAbsY := max(math.Abs(maxY), math.Abs(minY))
	if peakAbsY <= 5.0 || maxY <= 0 || minY >= 0 {
		t.Fatalf("expected clear upward and downward impulse response, got maxY=%+.2f minY=%+.2f", maxY, minY)
	}
	if sp.maxStrap <= 0 {
		t.Fatalf("expected non-zero one-sided strap engagement, got maxStrap=%g", sp.maxStrap)
	}

	tailStart := len(sp.trace.Frames) - 18 // final 0.30 s
	var tailPeak float64
	for _, fr := range sp.trace.Frames[tailStart:] {
		tailPeak = max(tailPeak, math.Abs(fr.DispMM[physics.TipIndex][1]))
	}
	if tailPeak >= 0.45*peakAbsY {
		t.Fatalf("expected damped decay in final 0.3s: tailPeak=%.2fmm vs peakAbsY=%.2fmm", tailPeak, peakAbsY)
	}
	if math.Abs(sp.f1Hz-2.74) > 0.15 {
		t.Fatalf("expected f₁ ≈ 2.74 Hz, got %.3f Hz", sp.f1Hz)
	}
	t.Logf("splash physics: maxY=%+.2fmm minY=%+.2fmm peakAbs=%.2fmm tailPeak=%.2fmm (%.1f%%) maxStrap=%.4f f1=%.2fHz (%.0f BPM)",
		maxY, minY, peakAbsY, tailPeak, tailPeak/peakAbsY*100, sp.maxStrap, sp.f1Hz, sp.f1BPM)
}

func TestSplashFits80x24AndTelemetry(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:    physics.ReferenceVolumeML,
		Condition:   physics.CondNone,
		Motion:      physics.MotionRunFitted,
		View:        render.DefaultView(),
		ShowSplash:  true,
		ShowAgeGate: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	peakIdx := 0
	var peakAbs float64
	for i, fr := range m.splash.trace.Frames {
		if a := math.Abs(fr.DispMM[physics.TipIndex][1]); a > peakAbs {
			peakAbs = a
			peakIdx = i
		}
	}

	for _, idx := range []int{0, peakIdx, len(m.splash.trace.Frames) - 1} {
		m.splashFrame = idx
		out := m.View()
		assertFits80x24(t, out)
		assertContainsAll(t, out,
			"2D Soft-Tissue Biomechanics Workbench",
			"N3 y:",
			"f₁ =",
			"LLM:",
			"[press any key to skip]",
		)
	}

	m.splashFrame = peakIdx
	m.llmWarming = true
	peakOut := m.View()
	assertContainsAll(t, peakOut, "LLM: warming up...")
	t.Logf("stageSplash peak frame #%d (t=%.2fs) 80x24 (NO_COLOR=1):\n%s",
		peakIdx, m.splash.trace.Frames[peakIdx].TimeSec, peakOut)
}

func TestSplashSkipAndAutoAdvance(t *testing.T) {
	t.Parallel()
	skipKeys := []struct {
		name string
		msg  tea.KeyMsg
	}{
		{name: "space", msg: tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}},
		{name: "enter", msg: tea.KeyMsg{Type: tea.KeyEnter}},
		{name: "esc", msg: tea.KeyMsg{Type: tea.KeyEsc}},
		{name: "rune_a", msg: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}},
	}

	for _, tc := range skipKeys {
		t.Run("skip_"+tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := NewLabModelWithOptions(LabOptions{
				VolumeML:   physics.ReferenceVolumeML,
				Condition:  physics.CondNone,
				Motion:     physics.MotionRunFitted,
				View:       render.DefaultView(),
				ShowSplash: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			_, _ = m.Update(tc.msg)
			if m.stage != stageLab || m.active == nil {
				t.Fatalf("expected skip key %s to transition to stageLab, got stage=%d", tc.name, m.stage)
			}
		})
	}

	t.Run("ctrl_c_quits", func(t *testing.T) {
		t.Parallel()
		m, err := NewLabModelWithOptions(LabOptions{
			VolumeML:   physics.ReferenceVolumeML,
			Condition:  physics.CondNone,
			Motion:     physics.MotionRunFitted,
			View:       render.DefaultView(),
			ShowSplash: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
		if cmd == nil {
			t.Fatal("expected quit cmd on Ctrl+C during splash")
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatal("expected tea.QuitMsg on Ctrl+C during splash")
		}
		if m.DeclinedAgeGate() {
			t.Fatal("expected DeclinedAgeGate() == false when quitting from splash")
		}
	})

	t.Run("auto_advance_on_ticks", func(t *testing.T) {
		t.Parallel()
		m, err := NewLabModelWithOptions(LabOptions{
			VolumeML:   physics.ReferenceVolumeML,
			Condition:  physics.CondNone,
			Motion:     physics.MotionRunFitted,
			View:       render.DefaultView(),
			ShowSplash: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		base := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := range splashFrameCount/splashFrameStep + 1 {
			_, _ = m.Update(splashTickMsg(base.Add(time.Duration(i) * splashTickInterval)))
			if m.stage == stageLab {
				break
			}
		}
		if m.stage != stageLab || m.active == nil {
			t.Fatalf("expected splash ticks to auto-advance to stageLab, got stage=%d frame=%d", m.stage, m.splashFrame)
		}
	})
}

func TestLLMCleanupGuardLateRegistration(t *testing.T) {
	t.Parallel()
	var canceled, cleaned atomic.Int32
	var guard llmCleanupGuard
	guard.setCancel(func() { canceled.Add(1) })
	guard.Close()
	guard.Close()
	if canceled.Load() != 1 {
		t.Fatalf("expected cancel called once, got %d", canceled.Load())
	}
	ok := guard.registerCleanup(func() { cleaned.Add(1) })
	if ok {
		t.Fatal("expected registerCleanup to return false after Close()")
	}
	if cleaned.Load() != 1 {
		t.Fatalf("expected late cleanup invoked immediately once, got %d", cleaned.Load())
	}
}
