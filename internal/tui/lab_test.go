package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
	"golang.org/x/text/unicode/norm"
)

func keyMsg(s string) tea.KeyPressMsg {
	switch s {
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case keyEsc:
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	default:
		r := []rune(s)
		if len(r) == 1 {
			return tea.KeyPressMsg{Code: r[0], Text: s}
		}
		return tea.KeyPressMsg{Code: tea.KeyExtended, Text: s}
	}
}

func typeText(m *LabModel, s string) {
	for _, r := range s {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func countBrailleRows(content string) int {
	count := 0
	for line := range strings.SplitSeq(content, "\n") {
		for _, r := range line {
			if r >= 0x2800 && r <= 0x28ff {
				count++
				break
			}
		}
	}
	return count
}

func assertContainsAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
}

func TestLabModelDefaultFocusAndViewCycle(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	if m.focus != focusInput {
		t.Fatalf("expected startup focus=focusInput, got %d", m.focus)
	}

	// Switch to canvas focus with Tab.
	_, _ = m.Update(keyMsg("tab"))
	if m.focus != focusCanvas {
		t.Fatalf("expected focusCanvas after Tab, got %d", m.focus)
	}

	wantOrder := []string{
		"側面断面 (Z-Y)",
		"正面格子 (X-Y)",
		"正面軌道 (X-Y)",
		"側面軌道 (Z-Y)",
		"位相図 (Y-Vy)",
	}
	for i, want := range wantOrder {
		out := m.View().Content
		if !strings.Contains(out, want) {
			t.Fatalf("step %d: View() missing label %q:\n%s", i, want, out)
		}
		_, _ = m.Update(keyMsg("w"))
	}
	if got := m.ActiveView().ShortLabel(); got != "SIDE PROFILE (Z-Y)" {
		t.Fatalf("after wrap: ActiveView = %q, want SIDE PROFILE (Z-Y)", got)
	}
}

func TestLabModelCanvasControls(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	_, _ = m.Update(keyMsg("tab"))

	_, _ = m.Update(tickMsg(time.Now()))
	if m.cursor == 0 {
		t.Fatal("expected tickMsg to advance cursor while playing")
	}

	_, _ = m.Update(keyMsg(" "))
	if m.playing {
		t.Fatal("expected Space to pause")
	}
	cur := m.cursor
	_, _ = m.Update(keyMsg("."))
	if m.cursor == cur {
		t.Fatal("expected '.' to step forward")
	}
	_, _ = m.Update(keyMsg(","))
	if m.cursor != cur {
		t.Fatal("expected ',' to step backward")
	}

	_, _ = m.Update(keyMsg("]"))
	_, _ = m.Update(keyMsg("["))
	_, _ = m.Update(keyMsg("g"))
	if !strings.Contains(m.View().Content, "19-POINT SURFACE MAP") {
		t.Fatal("expected 19-point map after pressing g")
	}

	_, _ = m.Update(keyMsg("p"))
	if !strings.Contains(m.View().Content, "ピン留めしました") {
		t.Fatal("expected pin confirmation status after pressing p")
	}
	_, _ = m.Update(keyMsg("1"))
	if m.parts.Strap != physics.StrapLinear {
		t.Fatalf("expected strap LINEAR after pressing 1, got %s", m.parts.Strap)
	}
	afterPinMod := m.View().Content
	if !strings.Contains(afterPinMod, "PIN Δ上=") {
		t.Fatalf("expected PIN delta line after modifying state:\n%s", afterPinMod)
	}
	if !strings.Contains(afterPinMod, "部品を変更中") {
		t.Fatal("expected 部品を変更中 badge when parts are modified")
	}
	_, _ = m.Update(keyMsg("2"))
	_, _ = m.Update(keyMsg("3"))
	_, _ = m.Update(keyMsg("4"))
	_, _ = m.Update(keyMsg("5"))
	_, _ = m.Update(keyMsg("0"))
	if m.parts != physics.DefaultParts() {
		t.Fatalf("expected reset to DefaultParts, got %+v", m.parts)
	}
	_, _ = m.Update(keyMsg("P"))
	if m.pinned != nil {
		t.Fatal("expected P to clear pinned snapshot")
	}

	_, _ = m.Update(keyMsg("v"))
	_, _ = m.Update(keyMsg("V"))
	_, _ = m.Update(keyMsg("c"))
	_, _ = m.Update(keyMsg("m"))
}

func TestLabModelLensCycle(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(keyMsg("tab"))
	for _, want := range []struct {
		lens render.LensMode
		text string
	}{
		{render.LensGarment, "スポーツブラ"},
		{render.LensFPS, "30 fps"},
		{render.LensPhysBone, "位相一致"},
		{render.LensAblation, "標準モデル"},
	} {
		_, _ = m.Update(keyMsg("l"))
		if m.ActiveLens() != want.lens || !strings.Contains(m.View().Content, want.text) {
			t.Fatalf("after [l]: lens=%s (want %s), missing %q", m.ActiveLens(), want.lens, want.text)
		}
	}
}

func assertQuitCmd(t *testing.T, cmd tea.Cmd, label string) {
	t.Helper()
	if cmd == nil {
		t.Fatalf("expected quit cmd for %s", label)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg for %s", label)
	}
}

func assertNotQuitCmd(t *testing.T, cmd tea.Cmd, label string) {
	t.Helper()
	if cmd == nil {
		return
	}
	if _, isQuit := cmd().(tea.QuitMsg); isQuit {
		t.Fatalf("%s unexpectedly returned tea.QuitMsg", label)
	}
}

func assertEmptyInputPlayback(t *testing.T, m *LabModel) {
	t.Helper()
	_, _ = m.Update(keyMsg(" "))
	if m.playing {
		t.Fatal("expected Space on empty input to pause playback")
	}
	cur := m.cursor
	_, _ = m.Update(keyMsg("right"))
	if m.cursor == cur {
		t.Fatal("expected Right arrow on empty input to step forward")
	}
	_, _ = m.Update(keyMsg("left"))
	if m.cursor != cur {
		t.Fatal("expected Left arrow on empty input to step backward")
	}
}

func TestLabModelFocusInputSafeTypingAndHandoff(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	assertEmptyInputPlayback(t, m)

	// Typing 'q' (e.g. "question") in focusInput must NEVER quit.
	for _, r := range "question" {
		_, cmd := m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		assertNotQuitCmd(t, cmd, string(r))
	}
	if got := m.input.Value(); got != "question" {
		t.Fatalf("input value = %q, want %q", got, "question")
	}

	// Esc while not loading switches to focusCanvas and never quits.
	_, cmd := m.Update(keyMsg("esc"))
	assertNotQuitCmd(t, cmd, "Esc in focusInput")
	if m.focus != focusCanvas || m.input.Value() != "question" {
		t.Fatalf("expected focusCanvas with preserved draft, got focus=%d val=%q", m.focus, m.input.Value())
	}

	// Non-ASCII Japanese text typed during focusCanvas auto-switches to focusInput without dropping it.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyExtended, Text: "テスト"})
	if m.focus != focusInput || !strings.Contains(m.input.Value(), "テスト") {
		t.Fatalf("expected Japanese auto-handoff to focusInput, got focus=%d val=%q", m.focus, m.input.Value())
	}

	// Esc in focusCanvas also never quits; only q in focusCanvas or Ctrl+C quits.
	_, _ = m.Update(keyMsg("tab"))
	_, cmd = m.Update(keyMsg("esc"))
	assertNotQuitCmd(t, cmd, "Esc in focusCanvas")
	_, cmd = m.Update(keyMsg("q"))
	assertQuitCmd(t, cmd, "q in focusCanvas")

	// Ctrl+C quits even while in focusInput.
	_, _ = m.Update(keyMsg("tab"))
	_, cmd = m.Update(keyMsg("ctrl+c"))
	assertQuitCmd(t, cmd, "Ctrl+C in focusInput")
}

func assertHistoryCycle(t *testing.T, m *LabModel, first string) {
	t.Helper()
	typeText(m, "second")
	_, _ = m.Update(keyMsg("enter"))
	typeText(m, "draft")

	steps := []struct {
		key  string
		want string
	}{
		{"up", "second"},
		{"up", first},
		{"down", "second"},
		{"down", "draft"},
	}
	for _, st := range steps {
		_, _ = m.Update(keyMsg(st.key))
		if got := m.input.Value(); got != st.want {
			t.Fatalf("after %s got %q, want %q", st.key, got, st.want)
		}
	}
}

func assertNilCursorInOtherModes(t *testing.T, m *LabModel) {
	t.Helper()
	for _, seq := range [][]string{{keyTab}, {"s"}, {keyEsc, "?"}} {
		for _, k := range seq {
			_, _ = m.Update(keyMsg(k))
		}
		if m.View().Cursor != nil {
			t.Fatalf("expected nil cursor after %v (focus=%d)", seq, m.focus)
		}
	}
}

func TestLabModelInputPasteHistoryAndRealCursor(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	v := m.View()
	if v.Cursor == nil || !v.AltScreen || v.Cursor.Y != 32 || v.Cursor.X != inputPromptWidth {
		t.Fatalf("unexpected initial view/cursor: alt=%t cur=%+v (want X=%d Y=32)", v.AltScreen, v.Cursor, inputPromptWidth)
	}

	// NFD paste + newlines must normalize to NFC single-line text.
	nfd := norm.NFD.String("がぎぐげご\nスポーツブラ\r\n比較")
	_, _ = m.Update(tea.PasteMsg{Content: nfd})
	wantPasted := "がぎぐげご スポーツブラ 比較"
	if got := m.input.Value(); got != wantPasted {
		t.Fatalf("after paste got %q, want %q", got, wantPasted)
	}
	vAfterPaste := m.View()
	if vAfterPaste.Cursor == nil || vAfterPaste.Cursor.X != inputPromptWidth+lipgloss.Width(wantPasted) {
		t.Fatalf("unexpected cursor X after Japanese paste: %+v (want %d)", vAfterPaste.Cursor, inputPromptWidth+lipgloss.Width(wantPasted))
	}

	// Submit keeps focus on input; Esc while loading cancels and stays in focusInput.
	_, cmd := m.Update(keyMsg(keyEnter))
	if cmd == nil || m.focus != focusInput || !m.aiLoading {
		t.Fatalf("expected async command, focusInput, and aiLoading after Enter")
	}
	_, _ = m.Update(keyMsg(keyEsc))
	if m.aiLoading || m.focus != focusInput {
		t.Fatalf("expected Esc during loading to cancel and stay in focusInput")
	}

	assertHistoryCycle(t, m, wantPasted)
	assertNilCursorInOtherModes(t, m)
}

func TestLabModelCanvasHeightInvariantOnAI(t *testing.T) {
	t.Parallel()
	sizes := []struct {
		w, h       int
		minBraille int
	}{
		{w: 80, h: 24, minBraille: 9},
		{w: 120, h: 34, minBraille: 18},
		{w: 120, h: 44, minBraille: 28}, // exceeds legacy 16-row cap
	}
	longAnswer := "片方向ストラップは下方向の沈み込みに対して引き伸ばされて高い復元力を生みます。一方、上方向へ動く際は弛緩して大きな変位を許すため上下非対称性が生じます。線形ばねに置き換えるとこの片方向ヒンジが失われます。"

	for _, sz := range sizes {
		m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})

		beforeV := m.View()
		assertFitsSize(t, beforeV, sz.w, sz.h)
		beforeRows := countBrailleRows(beforeV.Content)
		if beforeRows < sz.minBraille {
			t.Fatalf("%dx%d: expected >= %d braille rows, got %d", sz.w, sz.h, sz.minBraille, beforeRows)
		}

		m.aiLoading = true
		m.aiStatus = "AI: 解説を生成中…"
		loadingRows := countBrailleRows(m.View().Content)
		if loadingRows != beforeRows {
			t.Fatalf("%dx%d: canvas height changed while loading: before=%d loading=%d", sz.w, sz.h, beforeRows, loadingRows)
		}

		m.aiLoading = false
		m.aiPanelOpen = true
		m.aiTitle = "AI / 生き字引 (OFFLINE RAG)"
		m.aiText = longAnswer
		afterV := m.View()
		assertFitsSize(t, afterV, sz.w, sz.h)
		afterRows := countBrailleRows(afterV.Content)
		if afterRows != beforeRows {
			t.Fatalf("%dx%d: canvas height changed after AI response: before=%d after=%d", sz.w, sz.h, beforeRows, afterRows)
		}
		if sz.w < wideThreshold {
			assertContainsAll(t, afterV.Content, "AI の回答  Esc 閉じる  PgUp/PgDn 続き")
		}
	}
}

func TestLabModelNoFEMTwoColumnsAndNoConfusingAI(t *testing.T) {
	t.Parallel()
	for _, sz := range []struct{ w, h int }{{120, 34}, {80, 24}} {
		m, err := NewLabModelWithLLM(300, physics.CondBikini, physics.MotionRunFitted, render.DefaultView(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		v := m.View()
		assertFitsSize(t, v, sz.w, sz.h)
		out := v.Content

		if strings.Contains(out, "FEM (n/a") {
			t.Fatalf("%dx%d: unexpected empty FEM (n/a column:\n%s", sz.w, sz.h, out)
		}
		if strings.Contains(out, "AI +") || strings.Contains(out, "AI -") {
			t.Fatalf("%dx%d: confusing AI +/- metric still present:\n%s", sz.w, sz.h, out)
		}
		assertContainsAll(t, out, "標準モデル", "直線ばね版", "非対称度", "いまの図の読みかた")
		if sz.w >= wideThreshold {
			var rightJoined strings.Builder
			for line := range strings.SplitSeq(out, "\n") {
				if _, right, ok := strings.CutLast(line, " │ "); ok {
					rightJoined.WriteString(strings.TrimSpace(right))
				}
			}
			if !strings.Contains(rightJoined.String(), noFEMNote) {
				t.Fatalf("%dx%d: right pane missing %q:\n%s", sz.w, sz.h, noFEMNote, out)
			}
			assertContainsAll(t, out, "試せる質問")
		}
	}
}

func TestLabModelSettingsAndHelpModals80x24(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, _ = m.Update(keyMsg("tab"))

	// Open settings with 's'.
	_, _ = m.Update(keyMsg("s"))
	if m.focus != focusSettings || m.settingsCursor != settingLens {
		t.Fatalf("expected settings modal at lens, got focus=%d cursor=%d", m.focus, m.settingsCursor)
	}
	assertFits80x24(t, m.View())
	assertContainsAll(t, m.View().Content, "比べかた", "図の種類", "体積", "衣服", "動き", "再生速度", "モデルの部品")

	// Move down to volume and change it.
	_, _ = m.Update(keyMsg("down"))
	_, _ = m.Update(keyMsg("down"))
	prevVol := physics.VolumesML[m.volIdx]
	_, _ = m.Update(keyMsg("right"))
	if physics.VolumesML[m.volIdx] == prevVol {
		t.Fatal("expected right arrow in settings to change volume")
	}
	_, _ = m.Update(keyMsg("esc"))
	if m.focus != focusCanvas {
		t.Fatalf("expected Esc to close settings back to focusCanvas, got %d", m.focus)
	}

	// Open directly to model parts with 'a'.
	_, _ = m.Update(keyMsg("a"))
	if m.focus != focusSettings || m.settingsCursor != settingStrap {
		t.Fatalf("expected 'a' to open settings at settingStrap, got focus=%d cursor=%d", m.focus, m.settingsCursor)
	}
	_, _ = m.Update(keyMsg("right"))
	if m.parts.Strap == physics.StrapFull {
		t.Fatal("expected right arrow on strap setting to toggle strap mode")
	}
	_, _ = m.Update(keyMsg("0"))
	if m.parts != physics.DefaultParts() {
		t.Fatal("expected '0' in settings to reset model parts")
	}
	_, _ = m.Update(keyMsg("esc"))

	// Open help modal with '?'.
	_, _ = m.Update(keyMsg("?"))
	if m.focus != focusHelp {
		t.Fatalf("expected '?' to open help modal, got focus=%d", m.focus)
	}
	assertFits80x24(t, m.View())
	assertContainsAll(t, m.View().Content, "yure lab ヘルプ", "近道キー", "Ctrl+C")
	_, _ = m.Update(keyMsg("?"))
	if m.focus != focusCanvas {
		t.Fatalf("expected '?' to close help modal back to focusCanvas, got %d", m.focus)
	}
}

func TestWrapJapaneseAndAIScroll(t *testing.T) {
	t.Parallel()
	text := "これは長い日本語の文章です。NatuPyやOpenOPPAIなどの英単語を途中で切らずに折り返します、確認してください。"
	wrapped := wrapJapanese(text, 24)
	if len(wrapped) < 2 {
		t.Fatalf("expected multiple wrapped lines, got %v", wrapped)
	}
	for i, line := range wrapped {
		if w := lipgloss.Width(line); w > 24 {
			t.Fatalf("line %d width %d > 24: %q", i, w, line)
		}
		if r := []rune(line)[0]; r == '。' || r == '、' {
			t.Fatalf("line %d starts with forbidden punctuation %q: %q", i, r, line)
		}
	}
	joined := strings.Join(wrapped, "\n")
	if !strings.Contains(joined, "NatuPy") || !strings.Contains(joined, "OpenOPPAI") {
		t.Fatalf("expected English words kept intact:\n%s", joined)
	}

	m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.aiPanelOpen = true
	m.aiText = strings.Repeat("片方向ストラップによる非対称性の説明行です。\n", 10)
	_, _ = m.Update(keyMsg("pgdown"))
	if m.aiScroll <= 0 {
		t.Fatalf("expected PgDn to scroll AI answer, got aiScroll=%d", m.aiScroll)
	}
	_, _ = m.Update(keyMsg("pgup"))
	if m.aiScroll != 0 {
		t.Fatalf("expected PgUp to return to top, got aiScroll=%d", m.aiScroll)
	}
}

func newOnlineLabMockServer(t *testing.T) *httptest.Server {
	t.Helper()
	call := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			w.WriteHeader(http.StatusOK)
			return
		}
		call++
		content := `{"intent":"both","volume_ml":743.54,"condition":"none","motion":"run_fitted","view":"profile","strap":"linear","seek":"min"}`
		if call >= 2 {
			content = "線形バネでは片方向の張りがないため沈み込みが大きくなります。"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"finish_reason": "stop", "message": map[string]string{"content": content}},
			},
		})
	}))
}

func TestLabModelAsyncCommand_OnlineAndOffline(t *testing.T) {
	t.Parallel()
	srv := newOnlineLabMockServer(t)
	defer srv.Close()

	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})

	_, _ = m.Update(tea.PasteMsg{Content: "743.54mLの線形バネにして下死点で理由を教えて"})
	_, resolveCmd := m.Update(keyMsg("enter"))
	if resolveCmd == nil || !m.aiLoading || m.focus != focusInput {
		t.Fatal("expected async resolve command, aiLoading, and focus staying on input")
	}
	assertContainsAll(t, m.View().Content, "AI: 質問を読み取っています…")

	_, explainCmd := m.Update(resolveCmd())
	if explainCmd == nil || m.active.VolumeML != 743.54 || m.parts.Strap != physics.StrapLinear || m.playing {
		t.Fatal("expected stage 1 to apply state and schedule stage 2 explain")
	}
	_, _ = m.Update(labExplainDoneMsg{reqID: m.aiReqID - 1, res: ai.LabExplainResult{Text: "stale"}})
	if m.aiPanelOpen {
		t.Fatal("stale explain message should be ignored")
	}
	_, _ = m.Update(explainCmd())
	if m.aiLoading || !m.aiPanelOpen {
		t.Fatal("expected AI panel open after stage 2")
	}
	assertContainsAll(t, m.View().Content, "AI / 生き字引 (LLM)", "線形バネでは")

	// Offline fallback check.
	offSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer offSrv.Close()
	mOff, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(offSrv.URL))
	if err != nil {
		t.Fatal(err)
	}
	mOff.useColor = false
	_, _ = mOff.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	_, _ = mOff.Update(tea.PasteMsg{Content: "ストラップで非対称になる理由は？"})
	_, rCmd := mOff.Update(keyMsg("enter"))
	_, eCmd := mOff.Update(rCmd())
	_, _ = mOff.Update(eCmd())
	assertContainsAll(t, mOff.View().Content, "AI / 生き字引 (OFFLINE RAG)", "実測:")
}

func TestLabModelRefVolumeVelForceProtected(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = m.Update(keyMsg("tab"))
	_, _ = m.Update(keyMsg("3"))
	if !m.parts.Velocity || m.statusMsg == "" {
		t.Fatalf("expected key '3' on 743.54 mL to keep Velocity=true and report n/a")
	}
	m.statusMsg = ""
	_, _ = m.Update(keyMsg("4"))
	if !m.parts.Force || m.statusMsg == "" {
		t.Fatalf("expected key '4' on 743.54 mL to keep Force=true and report n/a")
	}
}

func TestLabModelContinuousSpeeds(t *testing.T) {
	t.Parallel()
	runAtSpeed := func(speedIdx int) int {
		m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
		if err != nil {
			t.Fatal(err)
		}
		m.speedIdx = speedIdx
		base := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
		m.lastTick = base
		for i := 1; i <= 10; i++ {
			_, _ = m.Update(tickMsg(base.Add(time.Duration(i) * 33 * time.Millisecond)))
		}
		return m.cursor
	}
	slow := runAtSpeed(0)
	mid := runAtSpeed(1)
	fast := runAtSpeed(3)
	if slow <= 0 || slow >= mid || mid >= fast {
		t.Fatalf("expected strictly increasing cursor progress: 0.10x=%d 0.25x=%d 1.00x=%d", slow, mid, fast)
	}
}

func TestLabModelLowHeightsInputAndFooterAlwaysVisible(t *testing.T) {
	t.Parallel()
	heights := []int{18, 20, 22, 24, 34}
	widths := []int{80, 120, 200}
	motions := []physics.MotionPreset{physics.MotionRunFitted, physics.MotionDance}

	for _, motion := range motions {
		for _, w := range widths {
			for _, h := range heights {
				m, err := NewLabModelWithLLM(635.07, physics.CondBikini, motion, render.DefaultView(), nil)
				if err != nil {
					t.Fatal(err)
				}
				m.useColor = false
				_, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})

				v := m.View()
				if strings.HasSuffix(v.Content, "\n") {
					t.Fatalf("%dx%d (%s): unexpected trailing newline", w, h, motion)
				}
				lines := assertFitsSize(t, v, w, h)
				if len(lines) != h {
					t.Fatalf("%dx%d (%s): len(lines)=%d, want %d", w, h, motion, len(lines), h)
				}
				if !strings.HasPrefix(lines[len(lines)-2], inputPromptPlain) {
					t.Fatalf("%dx%d (%s): second-to-last line = %q, want prefix %q", w, h, motion, lines[len(lines)-2], inputPromptPlain)
				}
				if v.Cursor == nil || v.Cursor.Y != h-2 {
					t.Fatalf("%dx%d (%s): cursor=%+v, want Y=%d", w, h, motion, v.Cursor, h-2)
				}
				if !strings.Contains(lines[len(lines)-1], "Enter 送信") {
					t.Fatalf("%dx%d (%s): footer = %q, want Enter 送信", w, h, motion, lines[len(lines)-1])
				}

				_, _ = m.Update(keyMsg("tab"))
				vc := m.View()
				clines := assertFitsSize(t, vc, w, h)
				if len(clines) != h {
					t.Fatalf("%dx%d (%s) canvas: len(lines)=%d, want %d", w, h, motion, len(clines), h)
				}
				if !strings.HasPrefix(clines[len(clines)-2], inputPromptPlain) {
					t.Fatalf("%dx%d (%s) canvas: second-to-last line = %q, want prefix %q", w, h, motion, clines[len(clines)-2], inputPromptPlain)
				}
				if !strings.Contains(clines[len(clines)-1], "Space 再生/停止") {
					t.Fatalf("%dx%d (%s) canvas: footer = %q, want Space 再生/停止", w, h, motion, clines[len(clines)-1])
				}
			}
		}
	}
}

func assertActiveFEMCase(t *testing.T, m *LabModel, step string, wantVol float64, wantCond string, wantMotion physics.MotionPreset) {
	t.Helper()
	if m.active.VolumeML != wantVol || m.active.Condition != wantCond || m.active.Motion != wantMotion || !m.hasActiveFEM() {
		t.Fatalf("%s: vol=%g cond=%s motion=%s hasFEM=%t", step, m.active.VolumeML, m.active.Condition, m.active.Motion, m.hasActiveFEM())
	}
}

func TestLabModelFKeyJumpAndToggle(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(635.07, physics.CondBikini, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	if m.hasActiveFEM() {
		t.Fatal("expected 635.07/bikini/run_fitted to have no FEM data")
	}

	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	wideOut := m.View().Content
	assertContainsAll(t, wideOut, "モデル比較中 ([f]でFEM照合へ)")
	var rightJoined strings.Builder
	for line := range strings.SplitSeq(wideOut, "\n") {
		if _, right, ok := strings.CutLast(line, " │ "); ok {
			rightJoined.WriteString(strings.TrimSpace(right))
		}
	}
	wantHint := "635.07mLは「ダンス」にFEM正解あり（[f]で切替）。走行のFEM正解は400/743.54mL。"
	if !strings.Contains(rightJoined.String(), wantHint) {
		t.Fatalf("right pane missing %q:\n%s", wantHint, rightJoined.String())
	}

	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	assertContainsAll(t, m.View().Content, "モデル比較([f]FEM)")

	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	_, _ = m.Update(keyMsg("tab"))

	// 1st [f]: 635.07 / bikini / dance (FEM)
	_, _ = m.Update(keyMsg("f"))
	assertActiveFEMCase(t, m, "after 1st [f]", 635.07, physics.CondBikini, physics.MotionDance)
	assertContainsAll(t, m.statusMsg, "FEM照合ありへ切替")

	// 2nd [f]: 743.54 / bikini / run_fitted (FEM)
	_, _ = m.Update(keyMsg("f"))
	assertActiveFEMCase(t, m, "after 2nd [f]", physics.ReferenceVolumeML, physics.CondBikini, physics.MotionRunFitted)

	// 3rd [f]: 743.54 / bikini / dance (FEM)
	_, _ = m.Update(keyMsg("f"))
	assertActiveFEMCase(t, m, "after 3rd [f]", physics.ReferenceVolumeML, physics.CondBikini, physics.MotionDance)

	_, _ = m.Update(keyMsg("?"))
	assertContainsAll(t, m.View().Content, "[f] FEM 正解データあり条件へ切替")
}

func TestLabModelAutoSummaryAndClarityLabels(t *testing.T) {
	t.Parallel()
	// No-FEM wide view (120x34): expanded labels, orientation hint, auto-summary, strips, legend.
	m, err := NewLabModelWithLLM(635.07, physics.CondBikini, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	out := m.View().Content
	assertContainsAll(t, out,
		"標準モデル（NatuPy・片方向ストラップ）",
		"直線ばね版（普通のバネ比較用）",
		"横から見た断面",
		"▶ いまの差:",
		"先端N3の上下",
		"バネ張力 S",
		"白縦線 = 現在時刻",
		"（赤＝強く引っ張って制動）",
	)

	// Narrow view keeps concise column labels.
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	narrowOut := m.View().Content
	assertContainsAll(t, narrowOut, "標準モデル", "直線ばね版")
	if strings.Contains(narrowOut, "標準モデル（NatuPy・片方向ストラップ）") || strings.Contains(narrowOut, "直線ばね版（普通のバネ比較用）") {
		t.Fatalf("narrow layout should use concise column labels:\n%s", narrowOut)
	}

	// Ultra-wide (200x34) FEM ablation shows full FEM description and auto-summary.
	mFEM, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	mFEM.useColor = false
	_, _ = mFEM.Update(tea.WindowSizeMsg{Width: 200, Height: 34})
	assertContainsAll(t, mFEM.View().Content, "FEM 参照（正解シミュレーション）", "▶ いまの差:")

	// Check Garment, FPS, PhysBone summaries on 120x34.
	_, _ = mFEM.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	_, _ = mFEM.Update(keyMsg("tab"))
	for _, want := range []string{
		"ノーブラ比 ブラ",
		"60fps",
		"振幅一致は遅れ",
	} {
		_, _ = mFEM.Update(keyMsg("l"))
		assertContainsAll(t, mFEM.View().Content, "▶ いまの差:", want)
	}

	// DOUBTFUL <= -30% sports run_unseen case triggers ▶ 注意:.
	mWarn, err := NewLabModelWithLLM(400, physics.CondSports, physics.MotionRunUnseen, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	mWarn.useColor = false
	_, _ = mWarn.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	assertContainsAll(t, mWarn.View().Content, "▶ 注意:", "DOUBTFUL")
}

func TestLabModelSettingsFEMBadge(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		vol       float64
		cond      string
		motion    physics.MotionPreset
		wantBadge bool
		wants     []string
	}{
		{
			name:      "no_fem",
			vol:       635.07,
			cond:      physics.CondBikini,
			motion:    physics.MotionRunFitted,
			wantBadge: false,
		},
		{
			name:      "dance_fem",
			vol:       635.07,
			cond:      physics.CondBikini,
			motion:    physics.MotionDance,
			wantBadge: true,
			wants:     []string{"635.07 mL ★FEM", "ダンス ★FEM"},
		},
		{
			name:      "run_fem",
			vol:       physics.ReferenceVolumeML,
			cond:      physics.CondBikini,
			motion:    physics.MotionRunFitted,
			wantBadge: true,
			wants:     []string{"743.54 mL ★FEM", "走行(学習) ★FEM"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := NewLabModelWithLLM(tc.vol, tc.cond, tc.motion, render.DefaultView(), nil)
			if err != nil {
				t.Fatal(err)
			}
			m.useColor = false
			_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			_, _ = m.Update(keyMsg("tab"))
			_, _ = m.Update(keyMsg("s"))
			out := m.View().Content
			if tc.wantBadge {
				assertContainsAll(t, out, tc.wants...)
			} else if strings.Contains(out, "★FEM") {
				t.Fatalf("unexpected ★FEM badge for %s:\n%s", tc.name, out)
			}
		})
	}
}

func TestRenderVisualSnapshots(t *testing.T) {
	t.Parallel()
	gate := newAgeGateModel(t, true, nil)
	gateV := gate.View()
	assertFits80x24(t, gateV)
	t.Logf("=== stageAgeGate (80x24, NO_COLOR=1) ===\n%s", gateV.Content)

	for _, sz := range []struct{ w, h int }{{120, 34}, {80, 24}} {
		m, err := NewLabModelWithLLM(300, physics.CondBikini, physics.MotionRunFitted, render.DefaultView(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		v := m.View()
		assertFitsSize(t, v, sz.w, sz.h)
		t.Logf("=== stageLab 300mL/bikini/run_fitted (%dx%d, NO_COLOR=1) ===\n%s", sz.w, sz.h, v.Content)
	}

	for _, sz := range []struct{ w, h int }{{120, 22}, {120, 34}} {
		m, err := NewLabModelWithLLM(635.07, physics.CondBikini, physics.MotionRunFitted, render.DefaultView(), nil)
		if err != nil {
			t.Fatal(err)
		}
		m.useColor = false
		_, _ = m.Update(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		vBefore := m.View()
		linesBefore := assertFitsSize(t, vBefore, sz.w, sz.h)
		if len(linesBefore) != sz.h || !strings.HasPrefix(linesBefore[sz.h-2], inputPromptPlain) || !strings.Contains(linesBefore[sz.h-1], "Enter 送信") {
			t.Fatalf("%dx%d before [f]: bad layout lines=%d tail=%q/%q", sz.w, sz.h, len(linesBefore), linesBefore[len(linesBefore)-2], linesBefore[len(linesBefore)-1])
		}
		t.Logf("=== stageLab 635.07mL/bikini/run_fitted NO_FEM (%dx%d) ===\n%s", sz.w, sz.h, vBefore.Content)

		_, _ = m.Update(keyMsg("tab"))
		_, _ = m.Update(keyMsg("f"))
		vAfter := m.View()
		linesAfter := assertFitsSize(t, vAfter, sz.w, sz.h)
		if len(linesAfter) != sz.h || !strings.HasPrefix(linesAfter[sz.h-2], inputPromptPlain) || !strings.Contains(linesAfter[sz.h-1], "Space 再生/停止") {
			t.Fatalf("%dx%d after [f]: bad layout lines=%d tail=%q/%q", sz.w, sz.h, len(linesAfter), linesAfter[len(linesAfter)-2], linesAfter[len(linesAfter)-1])
		}
		t.Logf("=== stageLab 635.07mL/bikini/dance FEM (%dx%d) ===\n%s", sz.w, sz.h, vAfter.Content)
	}
}
