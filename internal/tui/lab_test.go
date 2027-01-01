package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/hibalos/yure/internal/ai"
	"github.com/hibalos/yure/internal/physics"
	"github.com/hibalos/yure/internal/render"
)

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func TestLabModelDefaultAndTabCycle(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false

	wantOrder := []string{
		"SIDE PROFILE (Z-Y)",
		"FRONT MESH (X-Y)",
		"ORBIT FRONT (X-Y)",
		"ORBIT SIDE (Z-Y)",
		"PHASE (Y-Vy)",
	}
	for i, want := range wantOrder {
		if got := m.ActiveView().ShortLabel(); got != want {
			t.Fatalf("step %d: ActiveView = %q, want %q", i, got, want)
		}
		out := m.View()
		if !strings.Contains(out, want) {
			t.Fatalf("step %d: View() missing label %q:\n%s", i, want, out)
		}
		_, _ = m.Update(keyMsg("tab"))
	}
	if got := m.ActiveView().ShortLabel(); got != wantOrder[0] {
		t.Fatalf("after wrap: ActiveView = %q, want %q", got, wantOrder[0])
	}
}

func TestLabModelControls(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false

	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 34})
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
	if !strings.Contains(m.View(), "19-POINT SURFACE MAP") {
		t.Fatal("expected 19-point map after pressing g")
	}

	_, _ = m.Update(keyMsg("p"))
	if !strings.Contains(m.View(), "PIN") {
		t.Fatal("expected PIN line after pressing p")
	}
	_, _ = m.Update(keyMsg("1"))
	if m.parts.Strap != physics.StrapLinear {
		t.Fatalf("expected strap LINEAR after pressing 1, got %s", m.parts.Strap)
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
	for _, want := range []struct {
		lens render.LensMode
		text string
	}{
		{render.LensGarment, "GARMENT"},
		{render.LensFPS, "FPS"},
		{render.LensPhysBone, "PHYSBONE"},
		{render.LensAblation, "NATUPY (ACTIVE)"},
	} {
		_, _ = m.Update(keyMsg("l"))
		if m.ActiveLens() != want.lens || !strings.Contains(m.View(), want.text) {
			t.Fatalf("after [l]: lens=%s (want %s), missing %q", m.ActiveLens(), want.lens, want.text)
		}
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
	slow := runAtSpeed(0) // 0.10x
	mid := runAtSpeed(1)  // 0.25x
	fast := runAtSpeed(3) // 1.00x
	if slow <= 0 || slow >= mid || mid >= fast {
		t.Fatalf("expected strictly increasing cursor progress with speed: 0.10x=%d 0.25x=%d 1.00x=%d", slow, mid, fast)
	}
}

func TestLabModelRefVolumeVelForceProtected(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = m.Update(keyMsg("3"))
	if !m.parts.Velocity || m.statusMsg == "" {
		t.Fatalf("expected key '3' on 743.54 mL to keep Velocity=true and report n/a, got vel=%t msg=%q", m.parts.Velocity, m.statusMsg)
	}
	m.statusMsg = ""
	_, _ = m.Update(keyMsg("4"))
	if !m.parts.Force || m.statusMsg == "" {
		t.Fatalf("expected key '4' on 743.54 mL to keep Force=true and report n/a, got force=%t msg=%q", m.parts.Force, m.statusMsg)
	}
}

func TestLabModelFits80x24(t *testing.T) {
	t.Parallel()
	m, err := NewLabModel(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView())
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	_, _ = m.Update(keyMsg("p"))
	m.statusMsg = "exported sample snapshot"

	out := strings.TrimSuffix(m.View(), "\n")
	lines := strings.Split(out, "\n")
	if len(lines) > 24 {
		t.Fatalf("expected <= 24 lines for 80x24 terminal, got %d:\n%s", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "yure") {
		t.Fatalf("expected header title on line 0, got %q", lines[0])
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Fatalf("line %d exceeds width 80 (width=%d): %q", i, w, line)
		}
	}
}

func TestLabModelCommandInputMode(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false

	_, cmd := m.Update(keyMsg(":"))
	if cmd != nil || !m.cmdMode {
		t.Fatalf("expected ':' to enter command mode without quitting")
	}

	// Shortcuts must not trigger while typing inside command mode.
	for _, r := range "q1vcm" {
		if _, leaked := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}); leaked != nil {
			t.Fatalf("key %q unexpectedly returned tea.Cmd while in command mode", r)
		}
	}
	assertCmdModeStateUnchanged(t, m)

	_, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("日本語")})
	if got := string(m.cmdInput); got != "q1vcm 日本語" || !strings.Contains(m.View(), ": > q1vcm 日本語█") {
		t.Fatalf("unexpected cmdInput/view: %q", got)
	}

	// Backspace deletes a single rune, not a single UTF-8 byte.
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	if got := string(m.cmdInput); got != "q1vcm 日本" {
		t.Fatalf("after backspace cmdInput = %q, want %q", got, "q1vcm 日本")
	}

	// Esc cancels command mode without quitting.
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd != nil || m.cmdMode || len(m.cmdInput) != 0 {
		t.Fatalf("expected Esc to cancel command mode cleanly")
	}

	// Ctrl+C still quits even in command mode.
	_, _ = m.Update(keyMsg(":"))
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatalf("expected Ctrl+C to quit in command mode")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg from Ctrl+C")
	}
}

func assertCmdModeStateUnchanged(t *testing.T, m *LabModel) {
	t.Helper()
	if m.parts.Strap != physics.StrapFull || physics.VolumesML[m.volIdx] != 400 || m.condIdx != 0 || m.motionIdx != 0 {
		t.Fatalf("command mode leaked shortcuts to lab state")
	}
}

func TestLabModelApplyLabCommand(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(400, physics.CondBra, physics.MotionDance, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}

	applied := m.applyLabCommand(ai.LabCommand{
		Intent:    ai.IntentControl,
		VolumeML:  743.54,
		Condition: physics.CondNone,
		Motion:    string(physics.MotionRunFitted),
		View:      ai.LabViewProfile,
		Strap:     ai.LabStrapLinear,
		Seek:      ai.LabSeekMin,
	})
	if applied == "" || physics.VolumesML[m.volIdx] != 743.54 || m.active.VolumeML != 743.54 {
		t.Fatalf("unexpected volume/applied: applied=%q vol=%g", applied, m.active.VolumeML)
	}
	if m.active.Condition != physics.CondNone || m.active.Motion != physics.MotionRunFitted || m.parts.Strap != physics.StrapLinear {
		t.Fatalf("unexpected state: cond=%s motion=%s strap=%s", m.active.Condition, m.active.Motion, m.parts.Strap)
	}
	_, minIdx, ok := m.active.TipExtremes()
	if !ok || m.playing || m.cursor != minIdx || m.ActiveView().Mode != render.ViewProfile {
		t.Fatalf("expected paused at minIdx %d in profile view, got playing=%t cursor=%d view=%s", minIdx, m.playing, m.cursor, m.ActiveView().ShortLabel())
	}
}

func TestLabModelApplyLabCommand_LensesAnd80x24(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query    string
		wantLens render.LensMode
		wantText string
	}{
		{"30fpsと60fpsを比較して", render.LensFPS, "FPS"},
		{"PhysBoneの硬さを見せて", render.LensPhysBone, "PHYSBONE"},
		{"ブラあり・なし・スポブラを並べて", render.LensGarment, "GARMENT"},
		{"スポブラ走行の-39%を見せて", render.LensAblation, "-38.7%"},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			t.Parallel()
			m, err := NewLabModelWithLLM(743.54, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
			if err != nil {
				t.Fatal(err)
			}
			m.useColor = false
			_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			cmd := ai.ParseLabCommandFallback(tc.query)
			m.applyLabCommand(cmd)
			if m.ActiveLens() != tc.wantLens {
				t.Fatalf("query %q lens = %s, want %s (cmd=%+v)", tc.query, m.ActiveLens(), tc.wantLens, cmd)
			}
			out := strings.TrimSuffix(m.View(), "\n")
			if !strings.Contains(out, tc.wantText) {
				t.Fatalf("query %q output missing %q:\n%s", tc.query, tc.wantText, out)
			}
			lines := strings.Split(out, "\n")
			if len(lines) > 24 {
				t.Fatalf("query %q exceeded 24 lines (%d):\n%s", tc.query, len(lines), out)
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w > 80 {
					t.Fatalf("query %q line %d exceeded width 80 (%d): %q", tc.query, i, w, line)
				}
			}
		})
	}
}

func TestLabModelApplyLabCommand_SeekAndViews(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}

	m.applyLabCommand(ai.LabCommand{Intent: ai.IntentControl, View: ai.LabViewMesh, Strap: ai.LabStrapOff, Seek: ai.LabSeekMax})
	maxIdx, _, _ := m.active.TipExtremes()
	if m.ActiveView().Mode != render.ViewMesh || m.parts.Strap != physics.StrapOff || m.cursor != maxIdx || m.playing {
		t.Fatalf("unexpected state after mesh/off/max: view=%s strap=%s cursor=%d playing=%t", m.ActiveView().ShortLabel(), m.parts.Strap, m.cursor, m.playing)
	}
	m.applyLabCommand(ai.LabCommand{Intent: ai.IntentControl, View: ai.LabViewOrbitFront, Strap: ai.LabStrapOn, Seek: ai.LabSeekPlay})
	if m.ActiveView().ShortLabel() != "ORBIT FRONT (X-Y)" || m.parts.Strap != physics.StrapFull || !m.playing {
		t.Fatalf("unexpected state after orbit_front/on/play")
	}
	m.applyLabCommand(ai.LabCommand{Intent: ai.IntentControl, View: ai.LabViewOrbitSide, Seek: ai.LabSeekPause})
	if m.ActiveView().ShortLabel() != "ORBIT SIDE (Z-Y)" || m.playing {
		t.Fatalf("unexpected state after orbit_side/pause")
	}
	m.applyLabCommand(ai.LabCommand{Intent: ai.IntentControl, View: ai.LabViewPhase})
	if m.ActiveView().ShortLabel() != "PHASE (Y-Vy)" {
		t.Fatalf("unexpected state after phase")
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

func assertContainsAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
}

func TestLabModelAsyncCommand_Online(t *testing.T) {
	t.Parallel()
	srv := newOnlineLabMockServer(t)
	defer srv.Close()

	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false

	_, _ = m.Update(keyMsg(":"))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("743.54mLの線形バネにして下死点で理由を教えて")})
	_, resolveCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if resolveCmd == nil || !m.aiLoading {
		t.Fatalf("expected async resolve command and loading state")
	}
	assertContainsAll(t, m.View(), "AI: resolving command...")

	_, explainCmd := m.Update(resolveCmd())
	if explainCmd == nil || m.active.VolumeML != 743.54 || m.parts.Strap != physics.StrapLinear || m.playing {
		t.Fatalf("expected stage 1 to apply state and schedule stage 2 explain")
	}
	assertContainsAll(t, m.View(), "AI: generating explanation...")

	// Stale message must be ignored.
	_, _ = m.Update(labExplainDoneMsg{reqID: m.aiReqID - 1, res: ai.LabExplainResult{Text: "stale"}})
	if m.aiPanelOpen {
		t.Fatal("stale explain message should be ignored")
	}

	_, _ = m.Update(explainCmd())
	if m.aiLoading || !m.aiPanelOpen {
		t.Fatalf("expected AI panel open after stage 2")
	}
	assertContainsAll(t, m.View(), "AI / 生き字引 (LLM)", "線形バネでは")

	_, _ = m.Update(keyMsg("x"))
	if m.aiPanelOpen || strings.Contains(m.View(), "AI / 生き字引") {
		t.Fatalf("expected 'x' to close AI panel")
	}
}

func TestLabModelAsyncCommand_Offline(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	m, err := NewLabModelWithLLM(400, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), ai.NewClient(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false

	_, _ = m.Update(keyMsg(":"))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ストラップで非対称になる理由は？")})
	_, resolveCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	_, explainCmd := m.Update(resolveCmd())
	if explainCmd == nil {
		t.Fatal("expected explainCmd for offline explain query")
	}
	_, _ = m.Update(explainCmd())
	out := m.View()
	if !m.aiPanelOpen || !strings.Contains(out, "AI / 生き字引 (OFFLINE RAG)") || !strings.Contains(out, "実測:") {
		t.Fatalf("expected offline RAG panel in View():\n%s", out)
	}
}

func TestLabModelInitialStatusFits80x24(t *testing.T) {
	t.Parallel()
	m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.useColor = false
	_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.statusMsg = "auto-started local LLM (edama-yure-m20-v2.gguf) on http://127.0.0.1:18080"

	out := strings.TrimSuffix(m.View(), "\n")
	if !strings.Contains(out, "auto-started local LLM") {
		t.Fatalf("expected initial status message in View():\n%s", out)
	}
	lines := strings.Split(out, "\n")
	if len(lines) > 24 {
		t.Fatalf("expected <= 24 lines for 80x24 terminal, got %d:\n%s", len(lines), out)
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Fatalf("line %d exceeds width 80 (width=%d): %q", i, w, line)
		}
	}
}

func TestLabModelFits80x24WithCommandBarAndAIPanel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(*LabModel)
	}{
		{
			name: "command_mode_long_jp_input",
			setup: func(m *LabModel) {
				m.cmdMode = true
				m.cmdInput = []rune("これは非常に長い日本語の自然言語コマンド入力テストです743.54mLの線形バネに変えて側面表示にして下死点で止めて理由も詳しく解説してください")
			},
		},
		{
			name: "loading_mode",
			setup: func(m *LabModel) {
				m.aiLoading = true
				m.aiStatus = "AI: resolving command..."
			},
		},
		{
			name: "ai_panel_open",
			setup: func(m *LabModel) {
				m.aiPanelOpen = true
				m.aiTitle = "AI / 生き字引 (OFFLINE RAG)"
				m.aiText = "実測: 743.54mL/none/run_fitted [FEM] strap=ON N3y=+34.2/-12.1mm AI=+0.477 RMSE=0.85mm\n片方向ストラップは下方向の沈み込みに対して引き伸ばされて高い復元力を生みます。\n一方、上方向へ動く際は弛緩して大きな変位を許すため上下非対称性が生じます。\nさらに追加の長い解説行が続いても最大5行以内に収まります。"
			},
		},
		{
			name: "ai_panel_with_pin_and_status",
			setup: func(m *LabModel) {
				_, _ = m.Update(keyMsg("p"))
				m.statusMsg = "AI (fallback): vol=743.54 strap=linear seek=min"
				m.aiPanelOpen = true
				m.aiTitle = "AI / 生き字引 (LLM)"
				m.aiText = "線形バネに置き換えると片方向ヒンジが失われ、上下対称側へ近づいて FEM との誤差が大きく増加します。追加行も折り返し後に5行以内へ収まります。"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := NewLabModelWithLLM(physics.ReferenceVolumeML, physics.CondNone, physics.MotionRunFitted, render.DefaultView(), nil)
			if err != nil {
				t.Fatal(err)
			}
			m.useColor = false
			_, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			tc.setup(m)

			out := strings.TrimSuffix(m.View(), "\n")
			lines := strings.Split(out, "\n")
			if len(lines) > 24 {
				t.Fatalf("expected <= 24 lines for 80x24 terminal, got %d:\n%s", len(lines), out)
			}
			if !strings.HasPrefix(lines[0], "yure") {
				t.Fatalf("expected header title on line 0, got %q", lines[0])
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w > 80 {
					t.Fatalf("line %d exceeds width 80 (width=%d): %q", i, w, line)
				}
			}
		})
	}
}
