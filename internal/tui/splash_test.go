package tui

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func assertFitsSize(t *testing.T, v tea.View, maxW, maxH int) []string {
	t.Helper()
	out := v.Content
	trimmed := strings.TrimSuffix(out, "\n")
	lines := strings.Split(trimmed, "\n")
	if len(lines) > maxH {
		t.Fatalf("expected <= %d lines for %dx%d terminal, got %d:\n%s", maxH, maxW, maxH, len(lines), out)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > maxW {
			t.Fatalf("line %d exceeds width %d (width=%d): %q", i, maxW, w, line)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("expected no ANSI escapes when useColor=false:\n%q", out)
	}
	return lines
}

func assertFits80x24(t *testing.T, v tea.View) []string {
	t.Helper()
	return assertFitsSize(t, v, 80, 24)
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
	if m.ageGateAccept {
		t.Fatal("expected initial age gate selection to be No (ageGateAccept=false)")
	}

	v := m.View()
	if !v.AltScreen {
		t.Fatal("expected AltScreen=true on stageAgeGate")
	}
	if v.Cursor != nil {
		t.Fatal("expected Cursor=nil on stageAgeGate")
	}
	lines := assertFits80x24(t, v)
	out := v.Content
	assertContainsAll(t, out,
		"Age confirmation / 年齢確認",
		"Adult breast soft-tissue biomechanics workbench",
		"Model estimate, not direct human measurement.",
		"成人の胸部軟組織の動きを計算する生体力学ワークベンチです",
		"モデル推定であり人体実測では",
		"Are you 18 or older? / あなたは 18 歳以上ですか？",
		"  [ Y ] Yes, continue / はい、続ける",
		"> [ N ] No, exit / いいえ、終了する",
	)
	nonEmpty := 0
	maxLineW := 0
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			nonEmpty++
		}
		if w := lipgloss.Width(strings.TrimLeft(l, " ")); w > maxLineW {
			maxLineW = w
		}
	}
	if nonEmpty != 18 {
		t.Fatalf("expected 18-line age gate box, got %d non-empty lines:\n%s", nonEmpty, out)
	}
	if maxLineW != 72 {
		t.Fatalf("expected 72-col age gate box, got %d:\n%s", maxLineW, out)
	}
}

func TestAgeGateDecline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		msgs []tea.KeyPressMsg
	}{
		{name: "default_enter", msgs: []tea.KeyPressMsg{{Code: tea.KeyEnter}}},
		{name: "left_then_right_enter", msgs: []tea.KeyPressMsg{{Code: tea.KeyLeft}, {Code: tea.KeyRight}, {Code: tea.KeyEnter}}},
		{name: "lower_n", msgs: []tea.KeyPressMsg{{Code: 'n', Text: "n"}}},
		{name: "upper_N", msgs: []tea.KeyPressMsg{{Code: 'N', Text: "N"}}},
		{name: "fullwidth_n", msgs: []tea.KeyPressMsg{{Code: 'ｎ', Text: "ｎ"}}},
		{name: "fullwidth_N", msgs: []tea.KeyPressMsg{{Code: 'Ｎ', Text: "Ｎ"}}},
		{name: keyEsc, msgs: []tea.KeyPressMsg{{Code: tea.KeyEscape}}},
		{name: "lower_q", msgs: []tea.KeyPressMsg{{Code: 'q', Text: "q"}}},
		{name: "ctrl_c", msgs: []tea.KeyPressMsg{{Code: 'c', Mod: tea.ModCtrl}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var called atomic.Int32
			m := newAgeGateModel(t, true, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
				called.Add(1)
				return nil, func() {}, "", nil
			})
			var cmd tea.Cmd
			for _, msg := range tc.msgs {
				_, cmd = m.Update(msg)
			}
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

func assertAcceptToSplash(t *testing.T, msgs []tea.KeyPressMsg) {
	t.Helper()
	var ensureCalls, cleanCalls atomic.Int32
	fakeClient := ai.NewClient("http://127.0.0.1:18080")
	m := newAgeGateModel(t, true, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
		ensureCalls.Add(1)
		return fakeClient, func() { cleanCalls.Add(1) }, "[yure] auto-started local LLM (test.gguf)", nil
	})

	var cmd tea.Cmd
	for _, msg := range msgs {
		_, cmd = m.Update(msg)
	}
	if m.stage != stageSplash || m.DeclinedAgeGate() || !m.llmWarming {
		t.Fatalf("unexpected transition state: stage=%d declined=%t warming=%t", m.stage, m.DeclinedAgeGate(), m.llmWarming)
	}
	assertContainsAll(t, m.View().Content, "LLM: 起動中…")

	if !runWarmupFromCmd(t, m, cmd) || ensureCalls.Load() != 1 {
		t.Fatalf("expected ensureClient called once, got %d", ensureCalls.Load())
	}
	if m.llm != fakeClient || !m.llmReady || m.llmWarming || !strings.Contains(m.statusMsg, "auto-started local LLM") {
		t.Fatalf("unexpected warmup state: llm=%v ready=%t warming=%t status=%q", m.llm, m.llmReady, m.llmWarming, m.statusMsg)
	}
	assertContainsAll(t, m.View().Content, "LLM: 準備完了")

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
		msgs []tea.KeyPressMsg
	}{
		{name: "lower_y", msgs: []tea.KeyPressMsg{{Code: 'y', Text: "y"}}},
		{name: "upper_Y", msgs: []tea.KeyPressMsg{{Code: 'Y', Text: "Y"}}},
		{name: "fullwidth_y", msgs: []tea.KeyPressMsg{{Code: 'ｙ', Text: "ｙ"}}},
		{name: "fullwidth_Y", msgs: []tea.KeyPressMsg{{Code: 'Ｙ', Text: "Ｙ"}}},
		{name: "left_then_enter", msgs: []tea.KeyPressMsg{{Code: tea.KeyLeft}, {Code: tea.KeyEnter}}},
		{name: "tab_then_enter", msgs: []tea.KeyPressMsg{{Code: tea.KeyTab}, {Code: tea.KeyEnter}}},
	}

	for _, tc := range acceptKeys {
		t.Run("to_splash_"+tc.name, func(t *testing.T) {
			t.Parallel()
			assertAcceptToSplash(t, tc.msgs)
		})
	}

	t.Run("to_lab_without_splash", func(t *testing.T) {
		t.Parallel()
		var ensureCalls atomic.Int32
		m := newAgeGateModel(t, false, func(context.Context, ai.AutoClientOptions) (*ai.Client, func(), string, error) {
			ensureCalls.Add(1)
			return ai.NewClient("http://127.0.0.1:18080"), func() {}, "[yure] auto-started local LLM (test.gguf)", nil
		})
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		if m.stage != stageLab || m.active == nil || m.focus != focusInput {
			t.Fatalf("expected stageLab+focusInput with initialized trace, got stage=%d focus=%d active=%v", m.stage, m.focus, m.active)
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
		v := m.View()
		if v.Cursor != nil || !v.AltScreen {
			t.Fatalf("expected AltScreen=true and Cursor=nil on splash")
		}
		assertFits80x24(t, v)
		assertContainsAll(t, v.Content,
			"2D Soft-Tissue Biomechanics Workbench",
			"N3 y:",
			"f₁ =",
			"LLM:",
			"[いずれかのキーでスキップ]",
		)
	}

	m.splashFrame = peakIdx
	m.llmWarming = true
	assertContainsAll(t, m.View().Content, "LLM: 起動中…")
}

func TestSplashSkipAndAutoAdvance(t *testing.T) {
	t.Parallel()
	skipKeys := []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{name: "space", msg: tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}},
		{name: "enter", msg: tea.KeyPressMsg{Code: tea.KeyEnter}},
		{name: "esc", msg: tea.KeyPressMsg{Code: tea.KeyEscape}},
		{name: "rune_a", msg: tea.KeyPressMsg{Code: 'a', Text: "a"}},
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
			if m.stage != stageLab || m.active == nil || m.focus != focusInput {
				t.Fatalf("expected skip key %s to transition to stageLab+focusInput, got stage=%d focus=%d", tc.name, m.stage, m.focus)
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
		_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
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

func TestAgeGateAndSplashExactHeight(t *testing.T) {
	t.Parallel()
	sizes := []struct{ w, h int }{{80, 24}, {120, 34}, {80, 18}}
	for _, sz := range sizes {
		gate := newAgeGateModel(t, true, nil)
		_, _ = gate.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		gv := gate.View()
		if got := len(strings.Split(gv.Content, "\n")); got != sz.h {
			t.Fatalf("ageGate %dx%d: len(Split)=%d, want %d", sz.w, sz.h, got, sz.h)
		}
		if lines := assertFitsSize(t, gv, sz.w, sz.h); len(lines) != sz.h {
			t.Fatalf("ageGate %dx%d: assertFitsSize lines=%d, want %d", sz.w, sz.h, len(lines), sz.h)
		}

		sp, err := NewLabModelWithOptions(LabOptions{
			VolumeML:   physics.ReferenceVolumeML,
			Condition:  physics.CondNone,
			Motion:     physics.MotionRunFitted,
			View:       render.DefaultView(),
			ShowSplash: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		sp.useColor = false
		_, _ = sp.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		sv := sp.View()
		if got := len(strings.Split(sv.Content, "\n")); got != sz.h {
			t.Fatalf("splash %dx%d: len(Split)=%d, want %d", sz.w, sz.h, got, sz.h)
		}
		if lines := assertFitsSize(t, sv, sz.w, sz.h); len(lines) != sz.h {
			t.Fatalf("splash %dx%d: assertFitsSize lines=%d, want %d", sz.w, sz.h, len(lines), sz.h)
		}
	}
}
