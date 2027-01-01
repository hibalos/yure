package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/config"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func assertNoJapaneseText(t *testing.T, label, content string) {
	t.Helper()
	for i, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "言語 / Language") {
			continue
		}
		sanitized := strings.ReplaceAll(line, langBtnWideJAPlain, "")
		sanitized = strings.ReplaceAll(sanitized, langBtnWideENPlain, "")
		for _, r := range sanitized {
			if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) {
				t.Fatalf("%s line %d leaked Japanese rune %q: %q", label, i, r, line)
			}
		}
	}
}

func TestLabModelEnglishAndInterpolatedSnapshots(t *testing.T) {
	t.Parallel()
	for _, sz := range []struct{ w, h int }{{120, 34}, {80, 24}} {
		m, err := NewLabModelWithOptions(LabOptions{
			VolumeML:  500,
			Condition: physics.CondNone,
			Motion:    physics.MotionRunFitted,
			View:      render.DefaultView(),
			Lang:      config.LangEN,
		})
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})

		v := m.View()
		lines := assertFitsSize(t, v, sz.w, sz.h)
		if len(lines) != sz.h {
			t.Fatalf("%dx%d EN: len(lines)=%d, want %d", sz.w, sz.h, len(lines), sz.h)
		}
		assertNoJapaneseText(t, "EN lab 500mL", v.Content)
		assertContainsAll(t, v.Content,
			"[INTERPOLATED",
			"Standard (NatuPy",
			"Linear Spring",
			"Up / Down",
			"Range",
			"Asym",
			"Ask or control (e.g. switch to sports bra)",
			"Enter Send",
		)
		if sz.w >= wideThreshold {
			assertContainsAll(t, v.Content, "Tip N3 Y", "Strap S", "Reading this view", "Try asking", "AI Response")
		}
		t.Logf("=== stageLab EN 500mL/none/run_fitted (%dx%d, NO_COLOR=1) ===\n%s", sz.w, sz.h, v.Content)

		// Verify English canvas footer, settings modal, and help modal.
		_, _ = m.Update(keyMsg("tab"))
		vc := m.View()
		clines := assertFitsSize(t, vc, sz.w, sz.h)
		if len(clines) != sz.h {
			t.Fatalf("%dx%d EN canvas: len(lines)=%d, want %d", sz.w, sz.h, len(clines), sz.h)
		}
		assertContainsAll(t, vc.Content, "Space Play/Pause", "s Settings", "? Help", "q Quit")

		_, _ = m.Update(keyMsg("s"))
		vs := m.View()
		slines := assertFitsSize(t, vs, sz.w, sz.h)
		if len(slines) != sz.h {
			t.Fatalf("%dx%d EN settings: len(lines)=%d, want %d", sz.w, sz.h, len(slines), sz.h)
		}
		assertNoJapaneseText(t, "EN settings", vs.Content)
		assertContainsAll(t, vs.Content, "Settings (s / a)", "言語 / Language", "English", "[INTERPOLATED]")

		_, _ = m.Update(keyMsg("esc"))
		_, _ = m.Update(keyMsg("?"))
		vh := m.View()
		hlines := assertFitsSize(t, vh, sz.w, sz.h)
		if len(hlines) != sz.h {
			t.Fatalf("%dx%d EN help: len(lines)=%d, want %d", sz.w, sz.h, len(hlines), sz.h)
		}
		assertNoJapaneseText(t, "EN help", vh.Content)
		assertContainsAll(t, vh.Content, "yure lab Help & Shortcuts")
	}
}

func TestLabModelJapaneseInterpolatedAndToggleLangPersists(t *testing.T) {
	t.Parallel()
	cfgPath := filepath.Join(t.TempDir(), "yure", "config.toml")
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:   500,
		Condition:  physics.CondNone,
		Motion:     physics.MotionRunFitted,
		View:       render.DefaultView(),
		Lang:       config.LangJA,
		ConfigPath: cfgPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	outJA := m.View().Content
	assertContainsAll(t, outJA, "[補間 400–534.21mL]", "標準モデル", "直線ばね版")

	// Open settings and switch to settingLang row to toggle language.
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("s"))
	m.settingsCursor = settingLang
	_, _ = m.Update(keyMsg("right"))
	if m.lang != config.LangEN {
		t.Fatalf("expected LangEN after toggling language, got %q", m.lang)
	}
	assertContainsAll(t, m.View().Content, "Settings (s / a)", "English")

	saved, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if saved.Lang != "en" {
		t.Fatalf("saved config lang = %q, want %q", saved.Lang, "en")
	}

	// Adjust volume ±10 mL in Settings using + and -, then snap discretely with ->.
	m.settingsCursor = settingVolume
	_, _ = m.Update(keyMsg("+"))
	if m.volumeML != 510 {
		t.Fatalf("after '+': volumeML = %g, want 510", m.volumeML)
	}
	_, _ = m.Update(keyMsg("["))
	if m.volumeML != 500 {
		t.Fatalf("after '[': volumeML = %g, want 500", m.volumeML)
	}
	_, _ = m.Update(keyMsg("right"))
	if m.volumeML != 534.21 {
		t.Fatalf("after right arrow from 500 mL: volumeML = %g, want 534.21", m.volumeML)
	}

	// Toggle back to Japanese and verify persistence.
	m.settingsCursor = settingLang
	_, _ = m.Update(keyMsg("left"))
	if m.lang != config.LangJA {
		t.Fatalf("expected LangJA after toggling back, got %q", m.lang)
	}
	saved2, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved2.Lang != "ja" {
		t.Fatalf("saved2 config lang = %q, want %q", saved2.Lang, "ja")
	}
}

func TestLabModelInterpolatedFEMJumpAndAICommands(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  500,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.active.Evidence != physics.EvidenceInterpolated {
		t.Fatalf("expected EvidenceInterpolated at 500 mL, got %q", m.active.Evidence)
	}

	// AI input sets interpolated volume in both JA and EN.
	_, _ = m.Update(tea.PasteMsg{Content: "500mLにして"})
	_, rCmd := m.Update(keyMsg("enter"))
	_, _ = m.Update(rCmd())
	if m.volumeML != 500 {
		t.Fatalf("expected 500 mL after JA AI cmd, got %g", m.volumeML)
	}

	_, _ = m.Update(tea.PasteMsg{Content: "set volume to 680mL"})
	_, rCmd = m.Update(keyMsg("enter"))
	_, _ = m.Update(rCmd())
	if m.volumeML != 680 || m.active.Evidence != physics.EvidenceInterpolated {
		t.Fatalf("expected 680 mL interpolated after EN AI cmd, got vol=%g ev=%q", m.volumeML, m.active.Evidence)
	}

	// Pressing 'f' snaps from interpolated 680 mL to nearest discrete FEM case.
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("f"))
	if _, disc := physics.IsDiscreteVolume(m.volumeML); !disc || !m.hasActiveFEM() {
		t.Fatalf("expected discrete FEM case after [f], got vol=%g hasFEM=%t", m.volumeML, m.hasActiveFEM())
	}
}

func TestLabModelFKeyFrom401RunFittedKeepsMotion(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  401,
		Condition: physics.CondNone,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangJA,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("f"))
	if m.volumeML != 400 || labMotions[m.motionIdx] != physics.MotionRunFitted || !m.hasActiveFEM() {
		t.Fatalf("expected [f] from 401 run_fitted -> 400 run_fitted [FEM], got vol=%g motion=%s hasFEM=%t",
			m.volumeML, labMotions[m.motionIdx], m.hasActiveFEM())
	}
}

func TestLabModelToggleLangCorruptConfigAbortsAndShowsDanger(t *testing.T) {
	t.Parallel()
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	corrupt := "lang = \"fr\"\n# keep me intact\n"
	if err := os.WriteFile(cfgPath, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:   743.54,
		Condition:  physics.CondNone,
		Motion:     physics.MotionRunFitted,
		View:       render.DefaultView(),
		Lang:       config.LangJA,
		ConfigPath: cfgPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = true
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("s"))
	m.settingsCursor = settingLang
	_, _ = m.Update(keyMsg("right"))

	if m.lang != config.LangJA || !m.statusErr {
		t.Fatalf("expected lang unchanged and statusErr=true, got lang=%q statusErr=%t msg=%q", m.lang, m.statusErr, m.statusMsg)
	}
	raw, err := os.ReadFile(filepath.Clean(cfgPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != corrupt {
		t.Fatalf("corrupt config was overwritten: got %q", string(raw))
	}
	div := m.renderBottomDivider(80)
	if !strings.Contains(div, "196") {
		t.Fatalf("expected colorDanger (196) ANSI code in bottom divider, got %q", div)
	}
}

func TestLabModelLowHeightModalsKeepStatusAndFooter(t *testing.T) {
	t.Parallel()
	for _, h := range []int{18, 20, 22} {
		for _, cursor := range []settingItem{settingLens, settingLang, settingHistory} {
			m, err := NewLabModelWithOptions(LabOptions{
				VolumeML:  500,
				Condition: physics.CondSports,
				Motion:    physics.MotionRunFitted,
				View:      render.DefaultView(),
				Lang:      config.LangJA,
			})
			if err != nil {
				t.Fatal(err)
			}
			m.useColor = false
			_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: h})
			_, _ = m.Update(keyMsg("tab"))
			_, _ = m.Update(keyMsg("s"))
			m.settingsCursor = cursor
			m.setStatusError("テスト保存エラー")

			v := m.View()
			lines := assertFitsSize(t, v, 80, h)
			if len(lines) != h {
				t.Fatalf("settings h=%d cursor=%d: len(lines)=%d, want %d", h, cursor, len(lines), h)
			}
			if !strings.Contains(lines[h-2], "テスト保存エラー") {
				t.Fatalf("settings h=%d cursor=%d lost statusMsg: %q", h, cursor, lines[h-2])
			}
			if !strings.Contains(lines[h-1], "Esc/s 閉じる") {
				t.Fatalf("settings h=%d cursor=%d lost footer: %q", h, cursor, lines[h-1])
			}
			if !strings.Contains(v.Content, "▸ ") {
				t.Fatalf("settings h=%d cursor=%d hid active cursor row:\n%s", h, cursor, v.Content)
			}
		}

		mh, err := NewLabModelWithOptions(LabOptions{
			VolumeML:  743.54,
			Condition: physics.CondNone,
			Motion:    physics.MotionRunFitted,
			View:      render.DefaultView(),
			Lang:      config.LangEN,
		})
		if err != nil {
			t.Fatal(err)
		}
		mh.useColor = false
		_, _ = mh.Update(tea.WindowSizeMsg{Width: 80, Height: h})
		_, _ = mh.Update(keyMsg("tab"))
		_, _ = mh.Update(keyMsg("?"))
		mh.setStatus("help status marker")
		v := mh.View()
		lines := assertFitsSize(t, v, 80, h)
		if len(lines) != h || !strings.Contains(lines[h-2], "help status marker") || !strings.Contains(lines[h-1], "Esc / ? Close") {
			t.Fatalf("help h=%d lost status or footer: tail=%q / %q", h, lines[len(lines)-2], lines[len(lines)-1])
		}
	}
}

func TestLabModel500SportsInterpDoubtAndENSplash(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithOptions(LabOptions{
		VolumeML:  500,
		Condition: physics.CondSports,
		Motion:    physics.MotionRunFitted,
		View:      render.DefaultView(),
		Lang:      config.LangEN,
	})
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	assertContainsAll(t, m.View().Content, "[INTERP/DOUBT]")

	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("s"))
	assertContainsAll(t, m.View().Content, "[INTERP/DOUBT]")
	_, _ = m.Update(keyMsg("esc"))
	_, _ = m.Update(keyMsg("l")) // Garment lens
	assertContainsAll(t, m.View().Content, "[INTERP/DOUBT]")

	// English splash localization.
	ms, err := NewLabModelWithOptions(LabOptions{
		VolumeML:   743.54,
		Condition:  physics.CondNone,
		Motion:     physics.MotionRunFitted,
		View:       render.DefaultView(),
		Lang:       config.LangEN,
		ShowSplash: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ms.useColor = false
	ms.llmWarming = true
	_, _ = ms.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	enSplash := ms.View().Content
	assertNoJapaneseText(t, "EN splash", enSplash)
	assertContainsAll(t, enSplash, "LLM: warming up...", "[press any key to skip]", "[Ctrl+C quit]")
	ms.llmWarming = false
	ms.llmReady = true
	assertContainsAll(t, ms.View().Content, "LLM: ready")

	// English offline AI explain from LabModel.
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(tea.PasteMsg{Content: "zzzunrelatedquery999"})
	_, rCmd := m.Update(keyMsg("enter"))
	_, eCmd := m.Update(rCmd())
	_, _ = m.Update(eCmd())
	assertContainsAll(t, m.View().Content, "Interpolated estimate (400–534.21 mL", "No matching RAG card.")
}

func findHeaderLangHits(t *testing.T, m *LabModel, w int) (jaHit, enHit barHit) {
	t.Helper()
	_, hits := m.buildHeaderBar(w)
	for _, h := range hits {
		switch h.action.kind {
		case barActLangJA:
			jaHit = h
		case barActLangEN:
			enHit = h
		case barActNone, barActModeCompare, barActModeFreeSway, barActVolPrev, barActVolNext, barActCond, barActViewNext, barActMotionNext, barActSpeedNext, barActOpenSettings:
		}
	}
	if jaHit.x1 <= jaHit.x0 || enHit.x1 <= enHit.x0 {
		t.Fatalf("w=%d: missing lang hits in %+v", w, hits)
	}
	return jaHit, enHit
}

func TestLabModelHeaderLangButtonClickAndPersist(t *testing.T) {
	t.Parallel()
	for _, sz := range []struct {
		w, h  int
		btnJA string
		btnEN string
	}{
		{w: 120, h: 34, btnJA: langBtnWideJAPlain, btnEN: langBtnWideENPlain},
		{w: 80, h: 24, btnJA: langBtnNarrowJAPlain, btnEN: langBtnNarrowENPlain},
	} {
		cfgPath := filepath.Join(t.TempDir(), "yure", "config.toml")
		m, err := NewLabModelWithOptions(LabOptions{
			VolumeML:   physics.ReferenceVolumeML,
			Condition:  physics.CondNone,
			Motion:     physics.MotionRunFitted,
			View:       render.DefaultView(),
			Lang:       config.LangJA,
			ConfigPath: cfgPath,
		})
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})

		lines := assertFitsSize(t, m.View(), sz.w, sz.h)
		jaHit, enHit := findHeaderLangHits(t, m, sz.w)
		if !strings.HasSuffix(lines[0], sz.btnJA) {
			t.Fatalf("%dx%d header missing suffix %q: %q", sz.w, sz.h, sz.btnJA, lines[0])
		}
		if gotStart := lipgloss.Width(strings.TrimSuffix(lines[0], sz.btnJA)); gotStart != jaHit.x0 || enHit.x1 != sz.w {
			t.Fatalf("%dx%d button bounds mismatch: rendered [%d,%d), hits [%d,%d)", sz.w, sz.h, gotStart, sz.w, jaHit.x0, enHit.x1)
		}

		// Click outside button does not toggle.
		_, _ = m.Update(tea.MouseClickMsg{X: jaHit.x0 - 1, Y: 0, Button: tea.MouseLeft})
		if m.lang != config.LangJA {
			t.Fatalf("%dx%d: click outside button toggled lang to %q", sz.w, sz.h, m.lang)
		}

		// Click EN button switches ja -> en and saves config.toml.
		_, _ = m.Update(tea.MouseClickMsg{X: enHit.x0, Y: 0, Button: tea.MouseLeft})
		linesEN := assertFitsSize(t, m.View(), sz.w, sz.h)
		if m.lang != config.LangEN || !strings.HasSuffix(linesEN[0], sz.btnEN) {
			t.Fatalf("%dx%d EN switch mismatch: lang=%q header=%q", sz.w, sz.h, m.lang, linesEN[0])
		}
		savedEN, err := config.Load(cfgPath)
		if err != nil || savedEN.Lang != "en" {
			t.Fatalf("%dx%d: expected saved lang=en, got %+v err=%v", sz.w, sz.h, savedEN, err)
		}

		// Color mode highlights active language with colorAccent.
		m.useColor = true
		if styled, _ := m.buildHeaderBar(sz.w); !strings.Contains(styled, colorAccent) {
			t.Fatalf("%dx%d: expected active EN header to contain colorAccent (%s), got %q", sz.w, sz.h, colorAccent, styled)
		}
		m.useColor = false

		// Click JA button switches en -> ja and saves config.toml.
		_, _ = m.Update(tea.MouseClickMsg{X: jaHit.x0, Y: 0, Button: tea.MouseLeft})
		savedJA, err := config.Load(cfgPath)
		if m.lang != config.LangJA || err != nil || savedJA.Lang != "ja" {
			t.Fatalf("%dx%d: expected saved lang=ja, got lang=%q saved=%+v err=%v", sz.w, sz.h, m.lang, savedJA, err)
		}
	}
}

func TestLabModelHeaderSizesNoOverflow(t *testing.T) {
	t.Parallel()
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 20}, {120, 34}} {
		for _, lang := range []config.Lang{config.LangJA, config.LangEN} {
			m, err := NewLabModelWithOptions(LabOptions{
				VolumeML:  500,
				Condition: physics.CondSports,
				Motion:    physics.MotionRunFitted,
				View:      render.DefaultView(),
				Lang:      lang,
			})
			if err != nil {
				t.Fatal(err)
			}
			m.useColor = false
			m.parts.Strap = physics.StrapLinear
			m.applyRecompute()
			_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})

			for _, state := range []struct {
				name    string
				loading bool
				open    bool
			}{
				{name: "default"},
				{name: "loading", loading: true},
				{name: "open", open: true},
			} {
				m.aiLoading = state.loading
				m.aiPanelOpen = state.open
				m.aiText = "test response"
				v := m.View()
				lines := assertFitsSize(t, v, sz.w, sz.h)
				if len(lines) != sz.h {
					t.Fatalf("%dx%d lang=%s %s: len(lines)=%d, want %d", sz.w, sz.h, lang, state.name, len(lines), sz.h)
				}
				wantBtn := m.langButtonPlain(sz.w)
				if !strings.HasSuffix(lines[0], wantBtn) {
					t.Fatalf("%dx%d lang=%s %s: header missing %q: %q", sz.w, sz.h, lang, state.name, wantBtn, lines[0])
				}
			}
		}
	}
}
