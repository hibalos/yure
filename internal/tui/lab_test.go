package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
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
