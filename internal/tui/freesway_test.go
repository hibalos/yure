package tui

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

const testHealthPath = "/health"

func newFreeSwayTestModel(t *testing.T, vol float64, cond string, lang config.Lang) *LabModel {
	t.Helper()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  vol,
		Condition: cond,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      lang,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m.enterFreeSway()
	return m
}

func findHitByKind(t *testing.T, hits []barHit, kind barActionKind, cond string) barHit {
	t.Helper()
	for _, h := range hits {
		if h.action.kind == kind && (cond == "" || h.action.cond == cond) {
			return h
		}
	}
	t.Fatalf("barHit not found for kind=%d cond=%q in %+v", kind, cond, hits)
	return barHit{}
}

func TestFreeSwayPhysicsDirectionsAndDecay(t *testing.T) {
	t.Parallel()
	for _, cond := range []string{physics.CondNone, physics.CondSports} {
		t.Run("side_"+cond, func(t *testing.T) {
			t.Parallel()
			m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, cond, config.LangJA)
			_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
			_, _ = m.Update(tea.MouseMotionMsg{X: 20, Y: 7, Button: tea.MouseLeft})
			for range 15 {
				_ = m.freeSway.stepPhysicsOnce()
			}
			upY := m.freeSway.curDispMM[physics.TipIndex][1]
			if upY <= 1.0 {
				t.Fatalf("cond=%s: drag UP expected N3.y > 1.0 mm, got %.3f", cond, upY)
			}

			// Release and confirm decay amplitude shrinks after free oscillation.
			_, _ = m.Update(tea.MouseReleaseMsg{X: 20, Y: 7, Button: tea.MouseLeft})
			if m.freeSway.dragActive || !m.freeSway.currentRec.Valid {
				t.Fatalf("cond=%s: expected drag released and release record started", cond)
			}
			peakEarly := 0.0
			for range 30 {
				_ = m.freeSway.stepPhysicsOnce()
				peakEarly = max(peakEarly, math.Abs(m.freeSway.curDispMM[physics.TipIndex][1]))
			}
			for range 120 {
				_ = m.freeSway.stepPhysicsOnce()
			}
			lateAmp := 0.0
			for range 30 {
				_ = m.freeSway.stepPhysicsOnce()
				lateAmp = max(lateAmp, math.Abs(m.freeSway.curDispMM[physics.TipIndex][1]))
			}
			if lateAmp >= peakEarly {
				t.Fatalf("cond=%s: expected free decay lateAmp (%.3f) < peakEarly (%.3f)", cond, lateAmp, peakEarly)
			}

			// Drag right in Side Profile -> +Z forward.
			m2 := newFreeSwayTestModel(t, physics.ReferenceVolumeML, cond, config.LangJA)
			_, _ = m2.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
			_, _ = m2.Update(tea.MouseMotionMsg{X: 28, Y: 12, Button: tea.MouseLeft})
			for range 15 {
				_ = m2.freeSway.stepPhysicsOnce()
			}
			fwdZ := m2.freeSway.curDispMM[physics.TipIndex][2]
			if fwdZ <= 1.0 {
				t.Fatalf("cond=%s: drag RIGHT (side) expected N3.z > 1.0 mm, got %.3f", cond, fwdZ)
			}
		})
	}

	// Front Mesh drag right -> +X lateral.
	mf := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	mf.toggleFreeSwayView()
	_, _ = mf.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = mf.Update(tea.MouseMotionMsg{X: 28, Y: 12, Button: tea.MouseLeft})
	for range 15 {
		_ = mf.freeSway.stepPhysicsOnce()
	}
	latX := mf.freeSway.curDispMM[physics.TipIndex][0]
	if latX <= 1.0 {
		t.Fatalf("drag RIGHT (front mesh) expected N3.x > 1.0 mm, got %.3f", latX)
	}
}

func TestFreeSwayClickImpulseAndDragHysteresis(t *testing.T) {
	t.Parallel()
	m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)

	// Press and release moving only 1 cell -> triggers fixed 100ms 20 m/s² vertical impulse.
	_, _ = m.Update(tea.MouseClickMsg{X: 15, Y: 12, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseMotionMsg{X: 16, Y: 12, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseReleaseMsg{X: 16, Y: 12, Button: tea.MouseLeft})
	if !m.freeSway.impulseActive || m.freeSway.impulseAmp != freeSwayImpulseAmpMS2 || !m.freeSway.currentRec.IsImpulse {
		t.Fatalf("expected click impulse active (amp=%g, isImpulse=%t)", m.freeSway.impulseAmp, m.freeSway.currentRec.IsImpulse)
	}
	for range 3 {
		_ = m.freeSway.stepPhysicsOnce()
	}
	if m.freeSway.curDispMM[physics.TipIndex][1] <= 0.1 {
		t.Fatalf("expected vertical impulse to move N3 up, got %.4f mm", m.freeSway.curDispMM[physics.TipIndex][1])
	}
	for range 6 {
		_ = m.freeSway.stepPhysicsOnce()
	}
	if m.freeSway.impulseActive {
		t.Fatal("expected 6-step (100ms) impulse to finish strictly after 6 steps")
	}

	// Move >= 2 cells then return to start before release -> treated as drag release, NOT click impulse.
	m2 := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	_, _ = m2.Update(tea.MouseClickMsg{X: 15, Y: 12, Button: tea.MouseLeft})
	_, _ = m2.Update(tea.MouseMotionMsg{X: 17, Y: 12, Button: tea.MouseLeft})
	_, _ = m2.Update(tea.MouseMotionMsg{X: 15, Y: 12, Button: tea.MouseLeft})
	_, _ = m2.Update(tea.MouseReleaseMsg{X: 15, Y: 12, Button: tea.MouseLeft})
	if m2.freeSway.impulseActive || !m2.freeSway.currentRec.Valid || m2.freeSway.currentRec.IsImpulse {
		t.Fatalf("expected return-to-origin drag to release as drag, not click (impulse=%t rec=%+v)",
			m2.freeSway.impulseActive, m2.freeSway.currentRec)
	}
}

func TestFreeSwayBulletproofDragRelease(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		event func(m *LabModel)
	}{
		{
			name: "release_outside_on_control_bar",
			event: func(m *LabModel) {
				_, hits := m.buildControlBar(120)
				spHit := findHitByKind(t, hits, barActCond, physics.CondSports)
				_, _ = m.Update(tea.MouseReleaseMsg{X: spHit.x0, Y: 1, Button: tea.MouseLeft})
				if physics.Conditions[m.condIdx] != physics.CondNone {
					t.Fatalf("releasing drag over control bar fired garment button (cond=%s)", physics.Conditions[m.condIdx])
				}
			},
		},
		{
			name: "release_mouse_none",
			event: func(m *LabModel) {
				_, _ = m.Update(tea.MouseReleaseMsg{X: 25, Y: 10, Button: tea.MouseNone})
			},
		},
		{
			name: "motion_without_button",
			event: func(m *LabModel) {
				_, _ = m.Update(tea.MouseMotionMsg{X: 25, Y: 10, Button: tea.MouseNone})
			},
		},
		{
			name: "blur_msg",
			event: func(m *LabModel) {
				_, _ = m.Update(tea.BlurMsg{})
			},
		},
		{
			name: "esc_key",
			event: func(m *LabModel) {
				_, _ = m.Update(keyMsg(keyEsc))
			},
		},
		{
			name: "window_resize",
			event: func(m *LabModel) {
				_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
			},
		},
		{
			name: "mode_switch",
			event: func(m *LabModel) {
				_, hits := m.buildHeaderBar(120)
				cmpHit := findHitByKind(t, hits, barActModeCompare, "")
				_, _ = m.Update(tea.MouseClickMsg{X: cmpHit.x0, Y: 0, Button: tea.MouseLeft})
				if m.mode != modeCompare {
					t.Fatalf("expected 1-click switch to modeCompare, got %d", m.mode)
				}
			},
		},
		{
			name: "control_bar_click_while_stuck",
			event: func(m *LabModel) {
				_, hits := m.buildControlBar(120)
				spHit := findHitByKind(t, hits, barActCond, physics.CondSports)
				_, _ = m.Update(tea.MouseClickMsg{X: spHit.x0, Y: 1, Button: tea.MouseLeft})
				if physics.Conditions[m.condIdx] != physics.CondSports {
					t.Fatalf("expected 1-click control bar activation while stuck, got cond=%s", physics.Conditions[m.condIdx])
				}
			},
		},
		{
			name: "next_click_while_stuck",
			event: func(m *LabModel) {
				_, _ = m.Update(tea.MouseClickMsg{X: 30, Y: 10, Button: tea.MouseLeft})
				if !m.freeSway.currentRec.Valid || m.freeSway.dragMoved || m.freeSway.dragStartX != 30 {
					t.Fatalf("expected stuck drag released and new click started at X=30, got recValid=%t moved=%t startX=%d",
						m.freeSway.currentRec.Valid, m.freeSway.dragMoved, m.freeSway.dragStartX)
				}
				_, _ = m.Update(tea.MouseReleaseMsg{X: 30, Y: 10, Button: tea.MouseLeft})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
			if !m.View().ReportFocus {
				t.Fatal("expected View().ReportFocus == true")
			}
			_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
			_, _ = m.Update(tea.MouseMotionMsg{X: 24, Y: 8, Button: tea.MouseLeft})
			if !m.freeSway.dragActive || !m.freeSway.dragMoved {
				t.Fatal("expected active drag before release trigger")
			}
			tc.event(m)
			if m.freeSway.dragActive {
				t.Fatalf("%s failed to release drag", tc.name)
			}
		})
	}
}

func clickBarHit(t *testing.T, m *LabModel, y int, hits []barHit, kind barActionKind, cond string) {
	t.Helper()
	h := findHitByKind(t, hits, kind, cond)
	_, _ = m.Update(tea.MouseClickMsg{X: h.x0, Y: y, Button: tea.MouseLeft})
}

func assertInputDraftPreserved(t *testing.T, m *LabModel, want string) {
	t.Helper()
	if m.focus != focusInput || m.input.Value() != want {
		t.Fatalf("focus=%d draft=%q, want focusInput and %q", m.focus, m.input.Value(), want)
	}
}

func assertVolumeClamping(t *testing.T, m *LabModel) {
	t.Helper()
	m.setVolume(physics.MinVolumeML)
	if m.canStepVolume(-1) || m.stepDiscreteVolumeClamped(-1) {
		t.Fatal("expected min volume prev step to clamp")
	}
	m.setVolume(physics.MaxVolumeML)
	if m.canStepVolume(1) || m.stepDiscreteVolumeClamped(1) {
		t.Fatal("expected max volume next step to clamp")
	}
	m.setVolume(physics.ReferenceVolumeML)
}

func TestControlBarClicksAndFocusPreservation(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	typeText(m, "draft text")

	// Volume next/prev via control bar keeps focusInput and draft intact.
	_, hits := m.buildControlBar(120)
	clickBarHit(t, m, 1, hits, barActVolNext, "")
	if m.volumeML != 859.93 {
		t.Fatalf("after vol next: vol=%g, want 859.93", m.volumeML)
	}
	assertInputDraftPreserved(t, m, "draft text")
	clickBarHit(t, m, 1, hits, barActVolPrev, "")
	if m.volumeML != physics.ReferenceVolumeML {
		t.Fatalf("after vol prev: vol=%g, want 743.54", m.volumeML)
	}
	assertVolumeClamping(t, m)

	// Garment click while in LensGarment auto-returns to LensAblation.
	m.lensIdx = 1
	m.applyRecompute()
	_, hits = m.buildControlBar(120)
	clickBarHit(t, m, 1, hits, barActCond, physics.CondSports)
	if m.ActiveLens() != render.LensAblation || physics.Conditions[m.condIdx] != physics.CondSports || !strings.Contains(m.statusMsg, "モデル比較") {
		t.Fatalf("expected auto-return from garment lens: lens=%s cond=%s status=%q",
			m.ActiveLens(), physics.Conditions[m.condIdx], m.statusMsg)
	}
	assertInputDraftPreserved(t, m, "draft text")

	// View & Motion cycle via bar clicks.
	_, hits = m.buildControlBar(120)
	clickBarHit(t, m, 1, hits, barActViewNext, "")
	clickBarHit(t, m, 1, hits, barActMotionNext, "")
	if m.viewIdx != 1 || m.motionIdx != 1 {
		t.Fatalf("expected viewIdx=1 motionIdx=1, got viewIdx=%d motionIdx=%d", m.viewIdx, m.motionIdx)
	}
}

func assertSettingsModalVolumeClicks(t *testing.T, m *LabModel) {
	t.Helper()
	_, hits := m.buildControlBar(120)
	clickBarHit(t, m, 1, hits, barActOpenSettings, "")
	if m.focus != focusSettings {
		t.Fatalf("expected focusSettings after Settings click, got %d", m.focus)
	}
	_, sHits, _ := m.settingsModalLayout(120, 34)
	var volHit settingsRowHit
	for _, rh := range sHits {
		if rh.item == settingVolume {
			volHit = rh
		}
	}
	_, _ = m.Update(tea.MouseClickMsg{X: volHit.rowX0 + 2, Y: volHit.y, Button: tea.MouseLeft})
	if m.settingsCursor != settingVolume {
		t.Fatalf("expected cursor on settingVolume after label click, got %d", m.settingsCursor)
	}
	_, _ = m.Update(tea.MouseClickMsg{X: volHit.nextX0, Y: volHit.y, Button: tea.MouseLeft})
	if m.volumeML != 859.93 {
		t.Fatalf("expected volume 859.93 after clicking ›, got %g", m.volumeML)
	}
	_, _ = m.Update(tea.MouseClickMsg{X: volHit.prevX0, Y: volHit.y, Button: tea.MouseLeft})
	if m.volumeML != physics.ReferenceVolumeML {
		t.Fatalf("expected volume 743.54 after clicking ‹, got %g", m.volumeML)
	}
}

func TestModeSwitchPreservesViewFocusAndSettingsClicks(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondSports,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	typeText(m, "draft text")
	m.viewIdx = 4 // Phase plot (non-front -> Free Sway Side Profile)

	_, hHits := m.buildHeaderBar(120)
	clickBarHit(t, m, 0, hHits, barActModeFreeSway, "")
	if m.mode != modeFreeSway || m.freeSway.view != render.ViewProfile {
		t.Fatalf("expected Free Sway profile, got mode=%d view=%s", m.mode, m.freeSway.view)
	}
	assertInputDraftPreserved(t, m, "draft text")
	_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseMotionMsg{X: 24, Y: 8, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseReleaseMsg{X: 24, Y: 8, Button: tea.MouseLeft})
	assertInputDraftPreserved(t, m, "draft text")
	_, fHits := m.buildControlBar(120)
	clickBarHit(t, m, 1, fHits, barActSpeedNext, "")
	if m.freeSpeedIdx != 0 {
		t.Fatalf("expected speed wrap from 1.00x (2) to 0.25x (0), got %d", m.freeSpeedIdx)
	}
	clickBarHit(t, m, 0, hHits, barActModeCompare, "")
	if m.mode != modeCompare || m.viewIdx != 4 {
		t.Fatalf("expected return to Compare restoring viewIdx=4, got mode=%d viewIdx=%d", m.mode, m.viewIdx)
	}

	assertSettingsModalVolumeClicks(t, m)
	lines := assertFitsSize(t, m.View(), 120, 34)
	if !strings.Contains(lines[0], "[比較]") || !strings.Contains(lines[0], "[日本語]") {
		t.Fatalf("NO_COLOR header missing [ ] selections: %q", lines[0])
	}
	_, _ = m.Update(keyMsg(keyEsc))
	linesLab := assertFitsSize(t, m.View(), 120, 34)
	if !strings.Contains(linesLab[1], "[スポブラ]") {
		t.Fatalf("NO_COLOR control bar missing [スポブラ]: %q", linesLab[1])
	}
}

func TestFreeSwayChatSwitchAndSnapshotIntegrity(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Switch to Free Sway + sports bra via chat.
	m.applyLabCommand(ai.ParseLabCommandFallback("自由揺れでスポブラにして"))
	if m.mode != modeFreeSway || physics.Conditions[m.condIdx] != physics.CondSports {
		t.Fatalf("expected Free Sway + sports, got mode=%d cond=%s", m.mode, physics.Conditions[m.condIdx])
	}
	snap := m.buildLabSnapshot()
	if snap.Motion != "free_sway" || snap.HasFEM || snap.Evidence != physics.EvidenceModel {
		t.Fatalf("unexpected discrete Free Sway snapshot: %+v", snap)
	}

	// Interpolated Free Sway snapshot reports EvidenceInterpolated and HasFEM=false.
	m.setVolume(500)
	m.applyRecompute()
	snapInterp := m.buildLabSnapshot()
	if snapInterp.HasFEM || snapInterp.Evidence != physics.EvidenceInterpolated {
		t.Fatalf("unexpected interp Free Sway snapshot: %+v", snapInterp)
	}

	// Compare-only commands auto-return to Compare mode.
	for _, q := range []string{"ダンスにして", "30fpsと比べて", "PhysBone見せて", "FEM比較が見たい"} {
		m.enterFreeSway()
		m.applyLabCommand(ai.ParseLabCommandFallback(q))
		if m.mode != modeCompare {
			t.Fatalf("query %q did not auto-switch Free Sway -> Compare", q)
		}
	}
}

func TestAllLayoutsNoOverflowAndFreeSwayNoFEMBadge(t *testing.T) {
	t.Parallel()
	sizes := []struct{ w, h int }{{80, 24}, {120, 20}, {120, 34}}
	langs := []config.Lang{config.LangJA, config.LangEN}
	vols := []struct {
		vol  float64
		cond string
	}{
		{physics.ReferenceVolumeML, physics.CondNone},
		{500, physics.CondNone},
		{500, physics.CondSports},
	}

	for _, sz := range sizes {
		for _, lang := range langs {
			for _, vc := range vols {
				m, err := NewLabModelWithOptions(LabOptions{
					VolumeML:  vc.vol,
					Condition: vc.cond,
					Motion:    physics.MotionRunUnseen, // longest motion label
					View:      render.DefaultView(),
					Lang:      lang,
				})
				if err != nil {
					t.Fatal(err)
				}
				m.useColor = false
				_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})

				// Compare mode
				cmpV := m.View()
				cmpLines := assertFitsSize(t, cmpV, sz.w, sz.h)
				if len(cmpLines) != sz.h {
					t.Fatalf("Compare %dx%d %s vol=%g cond=%s: lines=%d want=%d", sz.w, sz.h, lang, vc.vol, vc.cond, len(cmpLines), sz.h)
				}
				if lang == config.LangEN {
					assertNoJapaneseText(t, "Compare EN", cmpV.Content)
				}

				// Free Sway mode
				m.enterFreeSway()
				fsV := m.View()
				fsLines := assertFitsSize(t, fsV, sz.w, sz.h)
				if len(fsLines) != sz.h {
					t.Fatalf("FreeSway %dx%d %s vol=%g cond=%s: lines=%d want=%d", sz.w, sz.h, lang, vc.vol, vc.cond, len(fsLines), sz.h)
				}
				for _, forbidden := range []string{"FEM 照合あり", "FEM Verified", "FEM Ref"} {
					if strings.Contains(fsV.Content, forbidden) {
						t.Fatalf("FreeSway %dx%d %s vol=%g cond=%s leaked %q:\n%s", sz.w, sz.h, lang, vc.vol, vc.cond, forbidden, fsLines[0])
					}
				}
				if lang == config.LangEN {
					assertNoJapaneseText(t, "FreeSway EN", fsV.Content)
				}
			}
		}
	}

	// Emit visual snapshots for manual review in test logs.
	mJA := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	_, _ = mJA.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = mJA.Update(tea.MouseMotionMsg{X: 25, Y: 8, Button: tea.MouseLeft})
	for range 12 {
		_ = mJA.freeSway.stepPhysicsOnce()
	}
	t.Logf("=== Free Sway JA 120x34 (pulling) ===\n%s", mJA.View().Content)
	_, _ = mJA.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	t.Logf("=== Free Sway JA 80x24 ===\n%s", mJA.View().Content)
}

func TestFreeSwayModeIsolationForExportAndPin(t *testing.T) {
	t.Parallel()
	for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()
			m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, lang)
			m.exportDir = t.TempDir()
			m.pinned = &pinnedSnapshot{Label: "saved", MaxY: 10, MinY: -5, AI: 0.33}
			if div := m.renderBottomDivider(120); strings.Contains(div, "PIN ") {
				t.Fatalf("PIN delta leaked into Free Sway divider: %q", div)
			}

			_ = m.setFocus(focusCanvas)
			_, _ = m.Update(keyMsg("e"))
			matches, _ := filepath.Glob(filepath.Join(m.exportDir, "*"))
			if len(matches) != 0 || m.statusMsg == "" {
				t.Fatalf("expected export blocked in Free Sway, files=%v status=%q", matches, m.statusMsg)
			}

			for _, k := range []string{"p", "b", "P"} {
				m.clearStatus()
				_, _ = m.Update(keyMsg(k))
				if m.statusMsg == "" || m.pinned == nil {
					t.Fatalf("key %q in Free Sway should be blocked and keep existing pin, status=%q pinned=%v", k, m.statusMsg, m.pinned)
				}
			}

			m.enterCompare()
			m.clearStatus()
			if div := m.renderBottomDivider(120); !strings.Contains(div, "PIN ") {
				t.Fatalf("expected PIN delta restored in Compare divider, got %q", div)
			}
		})
	}
}

func TestFreeSwayRebuildResetsCurrentRecAndArchivesSettled(t *testing.T) {
	t.Parallel()
	m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	m.freeSway.currentRec = freeReleaseRecord{
		Valid: true, VolumeML: physics.ReferenceVolumeML, Condition: physics.CondNone,
		MaxUpMM: 18.5, MaxDownMM: -7.2, Settled: true, SettleSec: 0.95,
	}
	m.setVolume(400)
	m.applyRecompute()
	if m.freeSway.currentRec.Valid {
		t.Fatalf("expected currentRec cleared on rebuild, got %+v", m.freeSway.currentRec)
	}
	if !m.freeSway.prevRec.Valid || m.freeSway.prevRec.VolumeML != physics.ReferenceVolumeML || m.freeSway.prevRec.MaxUpMM != 18.5 {
		t.Fatalf("expected settled currentRec archived to prevRec with metadata, got %+v", m.freeSway.prevRec)
	}
	snap := m.buildFreeSwaySnapshot()
	if snap.N3MaxYMM == 18.5 || snap.N3MinYMM == -7.2 || strings.Contains(snap.LensSummary, "0.95s") {
		t.Fatalf("old condition metrics leaked into buildFreeSwaySnapshot: %+v", snap)
	}
	relRows := strings.Join(m.renderFreeSwayReleaseBlock(38), "\n")
	if !strings.Contains(relRows, "744") {
		t.Fatalf("expected previous condition volume tag in release block:\n%s", relRows)
	}

	// Unsettled record must be discarded rather than overwriting prevRec.
	m.freeSway.currentRec = freeReleaseRecord{Valid: true, VolumeML: 400, Condition: physics.CondSports, Settled: false, MaxUpMM: 5.0}
	m.condIdx = 1
	m.applyRecompute()
	if m.freeSway.currentRec.Valid || m.freeSway.prevRec.Condition != physics.CondNone {
		t.Fatalf("expected unsettled record discarded, cur=%+v prev=%+v", m.freeSway.currentRec, m.freeSway.prevRec)
	}
}

func TestCompareNonAblationLensesUseStandardPartsAfterFreeSway(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		q    string
		lens render.LensMode
	}{
		{name: "fps", q: "30fpsと比べて", lens: render.LensFPS},
		{name: "garment", q: "着衣比較して", lens: render.LensGarment},
		{name: "physbone", q: "PhysBone見せて", lens: render.LensPhysBone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
			m.parts.Strap = physics.StrapOff
			m.applyRecompute()

			m.applyLabCommand(ai.ParseLabCommandFallback(tc.q))
			if m.mode != modeCompare || m.ActiveLens() != tc.lens {
				t.Fatalf("expected modeCompare + lens=%s, got mode=%d lens=%s", tc.lens, m.mode, m.ActiveLens())
			}
			snap := m.buildLabSnapshot()
			if snap.Parts != physics.DefaultParts() || snap.Evidence != physics.EvidenceFEM {
				t.Fatalf("expected DefaultParts + EvidenceFEM for %s, got parts=%+v ev=%s", tc.name, snap.Parts, snap.Evidence)
			}
			evText, _ := m.evidenceStatusText(false)
			if !strings.Contains(evText, "FEM") {
				t.Fatalf("expected FEM evidence text for %s, got %q", tc.name, evText)
			}
			hdr, _ := m.buildHeaderBar(120)
			if strings.Contains(hdr, "部品を変更中") {
				t.Fatalf("unexpected modified badge on %s header: %q", tc.name, hdr)
			}
			m.pinBaseline()
			if m.pinned == nil || !m.pinned.HasFEM || !strings.Contains(m.pinned.Label, "片方向") {
				t.Fatalf("expected pin to use standard FEM ref for %s, got %+v", tc.name, m.pinned)
			}
		})
	}
}

func TestFreeSwayInterpDoubtConsistencyAndPartsF1(t *testing.T) {
	t.Parallel()
	m := newFreeSwayTestModel(t, 500, physics.CondSports, config.LangEN)
	wideEv, _ := m.freeSwayEvidenceStatusText(false)
	narrowEv, _ := m.freeSwayEvidenceStatusText(true)
	if wideEv != "[INTERP/DOUBT] (400–534.21mL)" || narrowEv != "[INTERP/DOUBT]" {
		t.Fatalf("unexpected Free Sway interp-doubt header text: wide=%q narrow=%q", wideEv, narrowEv)
	}
	if got := m.volumeBadgeSuffix(false); got != " [INTERP/DOUBT]" {
		t.Fatalf("unexpected settings volume badge suffix in Free Sway: %q", got)
	}
	if snap := m.buildFreeSwaySnapshot(); snap.FEMQuality != femQualityDoubtful {
		t.Fatalf("expected snapshot FEMQuality=doubtful, got %+v", snap)
	}

	mF1 := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	if math.Abs(mF1.freeSway.f1Hz-2.74) >= 0.05 {
		t.Fatalf("expected default f1 ~= 2.74 Hz, got %.3f", mF1.freeSway.f1Hz)
	}
	mF1.parts.Strap = physics.StrapOff
	mF1.applyRecompute()
	if math.Abs(mF1.freeSway.f1Hz-2.03) >= 0.05 {
		t.Fatalf("expected strap=OFF f1 ~= 2.03 Hz, got %.3f", mF1.freeSway.f1Hz)
	}
	hdr, _ := mF1.buildHeaderBar(120)
	if !strings.Contains(hdr, "f₁=2.03 Hz") && !strings.Contains(hdr, "f₁=2.02 Hz") && !strings.Contains(hdr, "f₁=2.04 Hz") {
		t.Fatalf("expected updated f1 in Free Sway header: %q", hdr)
	}
}

func TestManualModeSwitchCancelsInFlightAIButChatSwitchContinues(t *testing.T) {
	t.Parallel()
	started := make(chan struct{}, 2)
	canceled := make(chan struct{}, 2)
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == testHealthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		started <- struct{}{}
		select {
		case <-r.Context().Done():
			canceled <- struct{}{}
		case <-done:
		}
	}))
	defer srv.Close()
	defer close(done)

	m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer m.Cleanup()
	cmd := m.submitQuery("long explanation")
	oldReqID := m.aiReqID
	var wg sync.WaitGroup
	wg.Go(func() { _ = cmd() })
	waitSignal(t, started, "in-flight AI started")

	m.enterFreeSway()
	waitSignal(t, canceled, "manual enterFreeSway canceled AI")
	if m.aiLoading || m.aiReqID <= oldReqID {
		t.Fatalf("expected AI invalidated on manual mode switch: loading=%t reqID=%d old=%d", m.aiLoading, m.aiReqID, oldReqID)
	}
	_, _ = m.Update(labExplainDoneMsg{reqID: oldReqID, res: ai.LabExplainResult{Text: "stale overlay"}})
	if m.aiPanelOpen || strings.Contains(m.aiText, "stale overlay") {
		t.Fatal("stale explain response overwrote panel after manual mode switch")
	}
	wg.Wait()

	// AI-chat mode switch + explain must NOT cancel its own request ID.
	m.enterFreeSway()
	m.llm = nil
	m.aiReqID = 10
	m.aiLoading = true
	explainCmd := m.handleCmdResolved(labCmdResolvedMsg{
		reqID: 10,
		query: "比較モードに戻して違いを教えて",
		res:   ai.LabCommandResult{Command: ai.ParseLabCommandFallback("比較モードに戻して違いを教えて")},
	})
	if m.mode != modeCompare || explainCmd == nil || m.aiReqID != 10 {
		t.Fatalf("expected AI mode switch to preserve reqID=10 and return explainCmd, mode=%d reqID=%d cmd=%v", m.mode, m.aiReqID, explainCmd)
	}
	_, _ = m.Update(explainCmd())
	if !m.aiPanelOpen || m.aiLoading {
		t.Fatalf("expected Stage 2 explain to finish, open=%t loading=%t", m.aiPanelOpen, m.aiLoading)
	}
}

func TestFreeSway3DSettleImpulseStepsAndFastDrag(t *testing.T) {
	t.Parallel()
	// Pure lateral impulse on Front Mesh must NOT settle at 0.40 s while |X| >= 1.0 mm.
	mLat := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	mLat.toggleFreeSwayView()
	mLat.triggerFreeSwayImpulse([3]float64{1, 0, 0})
	for range freeSwayImpulseSteps {
		_ = mLat.freeSway.stepPhysicsOnce()
	}
	if mLat.freeSway.impulseActive {
		t.Fatal("expected horizontal impulse finished after exactly 6 steps")
	}
	for range freeSwaySettleWin {
		_ = mLat.freeSway.stepPhysicsOnce()
	}
	d := mLat.freeSway.curDispMM[physics.TipIndex]
	norm3 := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
	if norm3 >= freeSwaySettleMM && mLat.freeSway.currentRec.Settled {
		t.Fatalf("horizontal sway settled prematurely while 3D norm=%.2f mm >= 1.0 mm", norm3)
	}
	// Synthetic decay settles cleanly and records elapsed - settleWin.
	mLat.freeSway.currentRec = freeReleaseRecord{Valid: true}
	for range 10 {
		mLat.freeSway.updateReleaseRecord(physics.Vec3{2.0, 0, 0}, false)
	}
	for range freeSwaySettleWin {
		mLat.freeSway.updateReleaseRecord(physics.Vec3{0.2, 0, 0}, false)
	}
	if !mLat.freeSway.currentRec.Settled || math.Abs(mLat.freeSway.currentRec.SettleSec-10*freeSwayDT) > 1e-6 {
		t.Fatalf("unexpected synthetic settle result: %+v", mLat.freeSway.currentRec)
	}

	// Fast drag (Down -> Motion -> Release) while playing steps physics once immediately.
	mFast := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	_, _ = mFast.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = mFast.Update(tea.MouseMotionMsg{X: 20, Y: 5, Button: tea.MouseLeft})
	_, _ = mFast.Update(tea.MouseReleaseMsg{X: 20, Y: 5, Button: tea.MouseLeft})
	if mFast.freeSway.simTime < freeSwayDT*0.5 || !mFast.freeSway.currentRec.Valid {
		t.Fatalf("expected fast drag while playing to step physics and record release: t=%g rec=%+v",
			mFast.freeSway.simTime, mFast.freeSway.currentRec)
	}

	// Fast drag while paused must NOT create an empty 0 mm release record.
	mPaused := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	mPaused.playing = false
	_, _ = mPaused.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = mPaused.Update(tea.MouseMotionMsg{X: 20, Y: 5, Button: tea.MouseLeft})
	_, _ = mPaused.Update(tea.MouseReleaseMsg{X: 20, Y: 5, Button: tea.MouseLeft})
	if mPaused.freeSway.currentRec.Valid || mPaused.freeSway.simTime != 0 {
		t.Fatalf("expected paused unstepped fast drag to skip empty record, t=%g rec=%+v",
			mPaused.freeSway.simTime, mPaused.freeSway.currentRec)
	}
}

func TestFreeSwayMouseValidationAndAllMotionMode(t *testing.T) {
	t.Parallel()
	m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion when idle, got %v", m.View().MouseMode)
	}
	_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	if m.View().MouseMode != tea.MouseModeAllMotion {
		t.Fatalf("expected MouseModeAllMotion while dragging, got %v", m.View().MouseMode)
	}
	// Right-button release during left drag must be ignored.
	_, _ = m.Update(tea.MouseReleaseMsg{X: 20, Y: 12, Button: tea.MouseRight})
	if !m.freeSway.dragActive {
		t.Fatal("right-button release wrongly ended left drag")
	}
	// Motion with MouseNone releases without firing click impulse.
	_, _ = m.Update(tea.MouseMotionMsg{X: 20, Y: 12, Button: tea.MouseNone})
	if m.freeSway.dragActive || m.freeSway.impulseActive {
		t.Fatalf("MouseNone motion should release without impulse: drag=%t impulse=%t", m.freeSway.dragActive, m.freeSway.impulseActive)
	}
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatalf("expected MouseModeCellMotion restored after drag end, got %v", m.View().MouseMode)
	}

	// Left release outside canvas without dragMoved must NOT fire click impulse.
	_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseReleaseMsg{X: 100, Y: 1, Button: tea.MouseLeft})
	if m.freeSway.impulseActive {
		t.Fatal("left release outside canvas wrongly fired click impulse")
	}
}

func TestFreeSwayNarrowENDragFormatWaveformAndArrowClamp(t *testing.T) {
	t.Parallel()
	// Wide labels used at 120x34 even though leftW < 110.
	mWideJA := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	assertContainsAll(t, mWideJA.View().Content, "先端の上下", "最大張力 —")
	if snap := mWideJA.buildFreeSwaySnapshot(); len(snap.TopStraps) != 0 {
		t.Fatalf("expected empty TopStraps when idle, got %v", snap.TopStraps)
	}

	// Narrow EN drag format must never leak %!f / %!(EXTRA.
	mEN := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangEN)
	_, _ = mEN.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, _ = mEN.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = mEN.Update(tea.MouseMotionMsg{X: 26, Y: 8, Button: tea.MouseLeft})
	for range 5 {
		_ = mEN.freeSway.stepPhysicsOnce()
	}
	vEN := mEN.View()
	assertFitsSize(t, vEN, 80, 24)
	assertNoJapaneseText(t, "FreeSway narrow EN drag", vEN.Content)
	if strings.Contains(vEN.Content, "%!") {
		t.Fatalf("format bug leaked into narrow EN drag:\n%s", vEN.Content)
	}

	// Waveform tension bar uses only the selected topStrapIdx history, not global max across straps.
	mWave := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	mWave.freeSway.strapHistory[freeSwayRingCap-1][4] = 10.0 // S05
	mWave.freeSway.strapHistory[0][0] = 2.0                  // S01 (different strap)
	mWave.freeSway.topStrapIdx = 4
	mWave.freeSway.topStrapPeak = 10.0
	wave := mWave.renderFreeSwayWaveform(79, true)
	if !strings.Contains(wave[3], "S05") {
		t.Fatalf("expected S05 label, got %q", wave[3])
	}
	if strings.Contains(wave[3][:25], ":") || strings.Contains(wave[3][:25], "=") || strings.Contains(wave[3][:25], "#") {
		t.Fatalf("tension strip leaked another strap's value at index 0: %q", wave[3])
	}

	// Extreme strap=OFF max downward pull keeps amber arrow visible inside canvas.
	mClamp := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	mClamp.parts.Strap = physics.StrapOff
	mClamp.applyRecompute()
	mClamp.freeSway.dragActive = true
	mClamp.freeSway.dragMoved = true
	mClamp.freeSway.targetForce = [3]float64{0, -freeSwayMaxAccelMS2, 0}
	mClamp.useColor = true
	rows, _ := mClamp.renderFreeSwayCanvas(40, 12)
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "38;5;214m") {
		t.Fatalf("expected amber force arrow visible inside canvas under extreme downward pull")
	}
}

func TestGarmentLensConditionTransitionsAndNoHighlight(t *testing.T) {
	t.Parallel()
	newGarment := func() *LabModel {
		m, err := NewLabModelWithOptions(LabOptions{
			VolumeML:  physics.ReferenceVolumeML,
			Condition: physics.CondNone,
			Motion:    physics.MotionRunFitted,
			View:      render.DefaultView(),
			Lang:      config.LangJA,
		})
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		m.lensIdx = 1
		m.applyRecompute()
		return m
	}

	// Row 1 control bar must not highlight any single garment during LensGarment.
	mBar := newGarment()
	bar, _ := mBar.buildControlBar(120)
	for _, tok := range []string{"[ノーブラ]", "[ブラ]", "[ビキニ]", "[スポブラ]"} {
		if strings.Contains(bar, tok) {
			t.Fatalf("LensGarment bar should not highlight %s: %q", tok, bar)
		}
	}

	// Settings modal condition change exits LensGarment.
	mSet := newGarment()
	_ = mSet.openSettings(settingCondition)
	mSet.adjustSetting(1)
	if mSet.ActiveLens() != render.LensAblation || mSet.statusMsg == "" {
		t.Fatalf("settings condition change did not leave LensGarment: lens=%s status=%q", mSet.ActiveLens(), mSet.statusMsg)
	}

	// Canvas 'c' exits LensGarment.
	mKey := newGarment()
	_ = mKey.setFocus(focusCanvas)
	_, _ = mKey.Update(keyMsg("c"))
	if mKey.ActiveLens() != render.LensAblation || mKey.statusMsg == "" {
		t.Fatalf("canvas 'c' did not leave LensGarment: lens=%s status=%q", mKey.ActiveLens(), mKey.statusMsg)
	}

	// AI single-condition command exits LensGarment.
	mAI := newGarment()
	mAI.applyLabCommand(ai.ParseLabCommandFallback("スポーツブラにして"))
	if mAI.ActiveLens() != render.LensAblation || physics.Conditions[mAI.condIdx] != physics.CondSports || mAI.statusMsg == "" {
		t.Fatalf("AI single condition did not leave LensGarment: lens=%s cond=%s status=%q",
			mAI.ActiveLens(), physics.Conditions[mAI.condIdx], mAI.statusMsg)
	}
}

func assertFreeSwayModeReturnKeys(t *testing.T, m *LabModel) {
	t.Helper()
	for _, k := range []string{"l", "m"} {
		m.enterFreeSway()
		_, _ = m.Update(keyMsg(k))
		if m.mode != modeCompare {
			t.Fatalf("%q in Free Sway did not switch to Compare", k)
		}
	}
}

func TestFreeSwayFocusAndShortcutConsistency(t *testing.T) {
	t.Parallel()
	// Empty input -> canvas click moves focusCanvas; empty left/right fires horizontal impulse without pausing.
	m := newFreeSwayTestModel(t, physics.ReferenceVolumeML, physics.CondNone, config.LangJA)
	_, _ = m.Update(tea.MouseClickMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	_, _ = m.Update(tea.MouseReleaseMsg{X: 20, Y: 12, Button: tea.MouseLeft})
	if m.focus != focusCanvas {
		t.Fatalf("expected empty-draft click to focus canvas, got %d", m.focus)
	}
	_ = m.setFocus(focusInput)
	m.playing = true
	_, _ = m.Update(keyMsg("right"))
	if !m.playing || !m.freeSway.impulseActive || m.freeSway.impulseDir[2] <= 0.5 {
		t.Fatalf("expected empty Right arrow impulse without pausing, playing=%t active=%t dir=%v",
			m.playing, m.freeSway.impulseActive, m.freeSway.impulseDir)
	}

	// Canvas ',' and '.' step 1 physics tick and pause; 'h' does not touch compare cursor.
	_ = m.setFocus(focusCanvas)
	cmpCur := m.cursor
	_, _ = m.Update(keyMsg("h"))
	if m.cursor != cmpCur {
		t.Fatal("'h' in Free Sway wrongly stepped Compare cursor")
	}
	t0 := m.freeSway.simTime
	_, _ = m.Update(keyMsg("."))
	if m.playing || math.Abs((m.freeSway.simTime-t0)-freeSwayDT) > 1e-9 {
		t.Fatalf("'.' in Free Sway should pause and advance 1 step, playing=%t dt=%g", m.playing, m.freeSway.simTime-t0)
	}

	// 'g' notifies compare-only; '1' with non-zero lensIdx does NOT show Compare-switch status.
	m.clearStatus()
	_, _ = m.Update(keyMsg("g"))
	if !strings.Contains(m.statusMsg, "比較モード専用") {
		t.Fatalf("expected compare-only status for 'g', got %q", m.statusMsg)
	}
	m.lensIdx = 1
	m.clearStatus()
	_, _ = m.Update(keyMsg("1"))
	if strings.Contains(m.statusMsg, "モデル比較に切り替え") {
		t.Fatalf("unexpected Compare lens status inside Free Sway: %q", m.statusMsg)
	}

	assertFreeSwayModeReturnKeys(t, m)

	mF, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  635.07,
		Condition: physics.CondBikini,
		Motion:    physics.MotionDance,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	mF.enterFreeSway()
	_ = mF.setFocus(focusCanvas)
	_, _ = mF.Update(keyMsg("f"))
	if mF.mode != modeCompare || mF.volumeML != 635.07 || labMotions[mF.motionIdx] != physics.MotionDance {
		t.Fatalf("expected 'f' from Free Sway to keep 635.07/bikini/dance FEM, got mode=%d vol=%g motion=%s",
			mF.mode, mF.volumeML, labMotions[mF.motionIdx])
	}
}

func TestModalsFocusRestoreSettingsScrollCloseAndNarrowBtn(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	typeText(m, "keep me")

	// Open settings via control bar from focusInput, verify [×] and outside-click restore focusInput & draft.
	_, hits := m.buildControlBar(120)
	clickBarHit(t, m, 1, hits, barActOpenSettings, "")
	if m.focus != focusSettings {
		t.Fatalf("expected focusSettings, got %d", m.focus)
	}
	_, _, bounds := m.settingsModalLayout(120, 20)
	_, _ = m.Update(tea.MouseClickMsg{X: bounds.closeX0, Y: bounds.closeY, Button: tea.MouseLeft})
	assertInputDraftPreserved(t, m, "keep me")

	// Re-open settings, scroll with mouse wheel, repeatedly click › on a visible row without scroll drift.
	clickBarHit(t, m, 1, hits, barActOpenSettings, "")
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	scrolled := m.settingsScroll
	if scrolled <= 0 {
		t.Fatalf("expected mouse wheel down to increment settingsScroll, got %d", scrolled)
	}
	_, sHits, bounds := m.settingsModalLayout(120, 20)
	if len(sHits) == 0 {
		t.Fatal("expected visible settings hits at 120x20")
	}
	target := sHits[len(sHits)-1]
	for range 3 {
		_, _ = m.Update(tea.MouseClickMsg{X: target.nextX0, Y: target.y, Button: tea.MouseLeft})
		if m.settingsScroll != scrolled {
			t.Fatalf("clicking › shifted settingsScroll from %d to %d", scrolled, m.settingsScroll)
		}
	}
	// Click outside modal closes and restores focusInput.
	_, _ = m.Update(tea.MouseClickMsg{X: 1, Y: 5, Button: tea.MouseLeft})
	assertInputDraftPreserved(t, m, "keep me")

	// Help modal [×] and outside-click restore focus.
	_ = m.openHelp()
	_, hBounds := m.helpModalLayout(120, 20)
	_, _ = m.Update(tea.MouseClickMsg{X: hBounds.closeX0, Y: hBounds.closeY, Button: tea.MouseLeft})
	assertInputDraftPreserved(t, m, "keep me")

	// Narrow 80x24 control bar includes 設定› / Set› and fits strictly within 80 cols.
	for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
		mn, err := NewLabModelWithOptions(LabOptions{
			VolumeML:  physics.ReferenceVolumeML,
			Condition: physics.CondNone,
			Motion:    physics.MotionRunFitted,
			View:      render.DefaultView(),
			Lang:      lang,
		})
		if err != nil {
			t.Fatal(err)
		}
		mn.useColor = false
		_, _ = mn.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		wantBtn := mn.tr("設定›", "Set›")
		bar, nHits := mn.buildControlBar(80)
		if lipgloss.Width(bar) > 80 || !strings.Contains(bar, wantBtn) {
			t.Fatalf("lang=%s narrow bar width=%d missing %q: %q", lang, lipgloss.Width(bar), wantBtn, bar)
		}
		clickBarHit(t, mn, 1, nHits, barActOpenSettings, "")
		if mn.focus != focusSettings {
			t.Fatalf("lang=%s narrow settings button did not open settings", lang)
		}
	}
}

func TestNarrowControlBarAllMotionsModesAndWideLabels(t *testing.T) {
	t.Parallel()
	for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
		for _, mode := range []labMode{modeCompare, modeFreeSway} {
			for _, motion := range labMotions {
				for viewIdx := range labViews {
					m, err := NewLabModelWithOptions(LabOptions{
						VolumeML:  physics.ReferenceVolumeML,
						Condition: physics.CondSports,
						Motion:    motion,
						View:      labViews[viewIdx],
						Lang:      lang,
					})
					if err != nil {
						t.Fatal(err)
					}
					m.useColor = false
					_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
					if mode == modeFreeSway {
						m.enterFreeSway()
						if viewIdx%2 == 1 {
							m.toggleFreeSwayView()
						}
					}
					wantBtn := m.tr("設定›", "Set›")
					bar, hits := m.buildControlBar(80)
					if lipgloss.Width(bar) > 80 {
						t.Fatalf("lang=%s mode=%d motion=%s view=%d: bar width=%d > 80: %q", lang, mode, motion, viewIdx, lipgloss.Width(bar), bar)
					}
					if !strings.Contains(bar, wantBtn) {
						t.Fatalf("lang=%s mode=%d motion=%s view=%d: missing %q in %q", lang, mode, motion, viewIdx, wantBtn, bar)
					}
					clickBarHit(t, m, 1, hits, barActOpenSettings, "")
					if m.focus != focusSettings {
						t.Fatalf("lang=%s mode=%d motion=%s view=%d: settings click did not open settings", lang, mode, motion, viewIdx)
					}
				}
			}
		}
	}

	// Wide 120x34 JA keeps full motion labels.
	for _, tc := range []struct {
		motion physics.MotionPreset
		want   string
	}{
		{motion: physics.MotionRunFitted, want: "走行(学習)"},
		{motion: physics.MotionRunUnseen, want: "走行(未学習)"},
	} {
		mw, err := NewLabModelWithOptions(LabOptions{
			VolumeML:  physics.ReferenceVolumeML,
			Condition: physics.CondNone,
			Motion:    tc.motion,
			View:      render.DefaultView(),
			Lang:      config.LangJA,
		})
		if err != nil {
			t.Fatal(err)
		}
		mw.useColor = false
		bar, _ := mw.buildControlBar(120)
		if !strings.Contains(bar, tc.want) {
			t.Fatalf("wide bar missing %q: %q", tc.want, bar)
		}
	}
}

func TestSettingsModalFixedRightArrowXAcrossVolumeChanges(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  300,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 20})
	_ = m.openSettings(settingVolume)

	findVolHit := func() settingsRowHit {
		_, hits, _ := m.settingsModalLayout(120, 20)
		for _, rh := range hits {
			if rh.item == settingVolume {
				return rh
			}
		}
		t.Fatal("settingVolume row not visible at 120x20")
		return settingsRowHit{}
	}

	initial := findVolHit()
	clickX, clickY := initial.nextX0, initial.y
	wantVols := []float64{400, 534.21, 635.07}
	for i, wantVol := range wantVols {
		_, _ = m.Update(tea.MouseClickMsg{X: clickX, Y: clickY, Button: tea.MouseLeft})
		if math.Abs(m.volumeML-wantVol) > 1e-6 {
			t.Fatalf("click %d at (%d,%d): volumeML=%g, want %g", i+1, clickX, clickY, m.volumeML, wantVol)
		}
		after := findVolHit()
		if after.nextX0 != initial.nextX0 || after.nextX1 != initial.nextX1 || after.prevX0 != initial.prevX0 || after.prevX1 != initial.prevX1 {
			t.Fatalf("click %d shifted arrow hitboxes: got %+v, want %+v", i+1, after, initial)
		}
	}
}

func assertAIPanelCleared(t *testing.T, m *LabModel, label string) {
	t.Helper()
	if m.aiPanelOpen || m.aiTitle != "" || m.aiText != "" || m.aiScroll != 0 {
		t.Fatalf("%s did not clear completed AI panel: open=%t title=%q text=%q scroll=%d",
			label, m.aiPanelOpen, m.aiTitle, m.aiText, m.aiScroll)
	}
}

func TestManualModeSwitchClearsCompletedAIPanelAndChatPreserves(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	m.aiPanelOpen = true
	m.aiTitle = "AI / 生き字引 (LLM)"
	m.aiText = "[確定値] 743.54 mL [FEM] 旧回答テキスト"
	m.aiScroll = 2

	// Manual switch Compare -> Free Sway clears completed panel completely.
	m.enterFreeSway()
	assertAIPanelCleared(t, m, "manual enterFreeSway")
	if strings.Contains(m.View().Content, "旧回答テキスト") {
		t.Fatal("stale FEM AI text remained visible in Free Sway view")
	}

	// Manual switch Free Sway -> Compare clears completed panel as well.
	m.aiPanelOpen = true
	m.aiTitle = "AI / 生き字引 (LLM)"
	m.aiText = "自由揺れの旧回答"
	m.aiScroll = 1
	m.enterCompare()
	assertAIPanelCleared(t, m, "manual enterCompare")

	// Chat-initiated mode switch preserves request and displays explanation.
	m.llm = nil
	m.aiReqID = 42
	m.aiLoading = true
	explainCmd := m.handleCmdResolved(labCmdResolvedMsg{
		reqID: 42,
		query: "自由揺れでスポブラにして違いを教えて",
		res:   ai.LabCommandResult{Command: ai.ParseLabCommandFallback("自由揺れでスポブラにして違いを教えて")},
	})
	if m.mode != modeFreeSway || explainCmd == nil || m.aiReqID != 42 {
		t.Fatalf("expected chat switch to Free Sway and keep reqID=42: mode=%d reqID=%d cmd=%v", m.mode, m.aiReqID, explainCmd)
	}
	_, _ = m.Update(explainCmd())
	if !m.aiPanelOpen || m.aiText == "" {
		t.Fatalf("expected chat switch explanation to remain open: open=%t text=%q", m.aiPanelOpen, m.aiText)
	}
}

func assertFreeSwayAtRest(t *testing.T, m *LabModel) {
	t.Helper()
	if m.freeSway.simTime != 0 || m.freeSway.impulseActive || m.freeSway.currentRec.Valid || len(m.freeSway.tipTrail) != 0 {
		t.Fatalf("r reset did not clear dynamics: t=%g impulse=%t recValid=%t trail=%d",
			m.freeSway.simTime, m.freeSway.impulseActive, m.freeSway.currentRec.Valid, len(m.freeSway.tipTrail))
	}
	for i, y := range m.freeSway.tipY {
		if y != 0 {
			t.Fatalf("expected tipY[%d]==0 after reset, got %g", i, y)
		}
	}
	for p, d := range m.freeSway.curDispMM {
		if d != (physics.Vec3{}) {
			t.Fatalf("expected curDispMM[%d]==0 after reset, got %v", p, d)
		}
	}
}

func TestFreeSwayResetKeyR(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		lang    config.Lang
		playing bool
		wantMsg string
	}{
		{name: "playing_ja", lang: config.LangJA, playing: true, wantMsg: "静止状態にリセットしました"},
		{name: "paused_en", lang: config.LangEN, playing: false, wantMsg: "Reset to rest"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := newFreeSwayTestModel(t, 500, physics.CondSports, tc.lang)
			m.parts.Strap = physics.StrapLinear
			m.applyRecompute()
			m.playing = tc.playing
			m.triggerFreeSwayImpulse([3]float64{0, 1, 0})
			for range 4 {
				_ = m.freeSway.stepPhysicsOnce()
			}
			if m.freeSway.simTime == 0 || !m.freeSway.currentRec.Valid || len(m.freeSway.tipTrail) == 0 {
				t.Fatal("expected non-rest state before pressing r")
			}

			// In focusInput, 'r' types into input without resetting Free Sway.
			_ = m.setFocus(focusInput)
			_, _ = m.Update(keyMsg("r"))
			if m.input.Value() != "r" || m.freeSway.simTime == 0 {
				t.Fatalf("pressing r in focusInput should type 'r' without reset: input=%q t=%g", m.input.Value(), m.freeSway.simTime)
			}

			// In focusCanvas, 'r' resets dynamics while preserving volume, garment, parts, mode, and playing.
			_ = m.setFocus(focusCanvas)
			_, _ = m.Update(keyMsg("r"))
			if m.mode != modeFreeSway || m.volumeML != 500 || physics.Conditions[m.condIdx] != physics.CondSports || m.parts.Strap != physics.StrapLinear || m.playing != tc.playing {
				t.Fatalf("r reset altered preserved state: mode=%d vol=%g cond=%s strap=%s playing=%t",
					m.mode, m.volumeML, physics.Conditions[m.condIdx], m.parts.Strap, m.playing)
			}
			assertFreeSwayAtRest(t, m)
			if m.statusMsg != tc.wantMsg {
				t.Fatalf("statusMsg=%q, want %q", m.statusMsg, tc.wantMsg)
			}
		})
	}
}

func TestLabModelHallucinatedVolumeClearedAndEnglishKnowledgeRouting(t *testing.T) {
	t.Parallel()
	// Mock LLM returns volume_ml=300 for "30fpsと比べて" on a 743.54 mL FEM lab state.
	srvFPS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == testHealthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"intent\":\"both\",\"volume_ml\":300,\"condition\":\"\",\"motion\":\"\",\"view\":\"\",\"strap\":\"\",\"seek\":\"\",\"lens\":\"fps\"}"}}]}`)
	}))
	defer srvFPS.Close()

	m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(srvFPS.URL))
	if err != nil {
		t.Fatal(err)
	}
	res := m.llm.ResolveLabCommand(t.Context(), "30fpsと比べて")
	m.applyLabCommand(res.Command)
	if m.volumeML != physics.ReferenceVolumeML || m.ActiveLens() != render.LensFPS || m.active.Evidence != physics.EvidenceFEM {
		t.Fatalf("expected 743.54 mL [FEM] preserved on FPS compare, got vol=%g lens=%s ev=%s",
			m.volumeML, m.ActiveLens(), m.active.Evidence)
	}

	// English "What is NatuPy?" routes to encyclopedia (offline and online) with no Japanese text or live frame prefix.
	mEN, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  physics.ReferenceVolumeML,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangEN,
	})
	if err != nil {
		t.Fatal(err)
	}
	mEN.useColor = false
	mEN.aiReqID = 1
	eCmd := mEN.handleCmdResolved(labCmdResolvedMsg{
		reqID: 1,
		query: "What is NatuPy?",
		res:   ai.LabCommandResult{Command: ai.LabCommand{Intent: ai.IntentExplain}},
	})
	if eCmd == nil {
		t.Fatal("expected explain cmd for What is NatuPy?")
	}
	_, _ = mEN.Update(eCmd())
	if strings.Contains(mEN.aiText, "Model estimate:") || !strings.Contains(mEN.aiText, "NatuPy v0.1.0") {
		t.Fatalf("expected EN encyclopedia answer without Model estimate prefix, got:\n%s", mEN.aiText)
	}
	assertNoJapaneseText(t, "EN offline What is NatuPy?", mEN.aiText)

	// Online EN "What is NatuPy?" uses EncyclopediaSystemPromptEN rather than LabExplainSystemPromptEN.
	var mu sync.Mutex
	var sawEncyclopediaPrompt bool
	srvKnow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == testHealthPath {
			w.WriteHeader(http.StatusOK)
			return
		}
		var body struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		if len(body.Messages) > 0 && body.Messages[0].Content == ai.EncyclopediaSystemPromptEN {
			sawEncyclopediaPrompt = true
		}
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"content":"NatuPy v0.1.0 is a distilled 5-DOF model."}}]}`)
	}))
	defer srvKnow.Close()
	mEN.llm = ai.NewClient(srvKnow.URL)
	mEN.aiReqID = 2
	eCmdOn := mEN.handleCmdResolved(labCmdResolvedMsg{
		reqID: 2,
		query: "What is NatuPy?",
		res:   ai.LabCommandResult{Command: ai.LabCommand{Intent: ai.IntentExplain}},
	})
	_, _ = mEN.Update(eCmdOn())
	mu.Lock()
	gotEnc := sawEncyclopediaPrompt
	mu.Unlock()
	if !gotEnc {
		t.Fatal("expected online EN 'What is NatuPy?' to route to EncyclopediaSystemPromptEN")
	}
}
