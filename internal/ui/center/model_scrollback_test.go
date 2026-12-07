package center

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestWheelUpSyncsScrollbackFromTmuxOnEnterOnly(t *testing.T) {
	m := newTestModelWithAgentTab(t)
	tab := m.getTabs()[m.getActiveTabIdx()]
	tab.SessionName = "medusa-test-1"
	// Mirror a live tmux attach: client is in alt screen with AllowAltScreenScrollback=false,
	// so vterm accumulates no synthetic scrollback while live.
	tab.Terminal.Write([]byte("\x1b[?1049hscreen-line-0\r\nscreen-line-1"))
	if len(tab.Terminal.Scrollback) != 0 {
		t.Fatalf("expected empty vterm scrollback before scrolling, got %d", len(tab.Terminal.Scrollback))
	}

	var calls int
	history := "hist-00\nhist-01\nhist-02\nhist-03\nhist-04\nhist-05\n"
	m.capturePaneFn = func(session string) ([]byte, error) {
		if session != "medusa-test-1" {
			t.Errorf("capturePane session = %q, want medusa-test-1", session)
		}
		calls++
		return []byte(history), nil
	}

	// First wheel-up transitions ViewOffset 0 -> >0 and pulls from tmux.
	m.updateMouseWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if calls != 1 {
		t.Fatalf("capturePane calls after first wheel-up = %d, want 1", calls)
	}
	if tab.Terminal.ViewOffset == 0 {
		t.Fatal("expected ViewOffset > 0 after wheel-up")
	}
	if got := len(tab.Terminal.Scrollback); got != 6 {
		t.Fatalf("scrollback len = %d, want 6", got)
	}

	// Further wheel-up while already scrolled must not re-query tmux.
	m.updateMouseWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if calls != 1 {
		t.Fatalf("capturePane calls while already scrolled = %d, want 1", calls)
	}

	// Return to live view, rewrite history (as agy does via CSI 3 J), and scroll up again.
	tab.Terminal.ScrollViewToBottom()
	history = "fresh-00\nfresh-01\nfresh-02\nfresh-03\n"
	m.updateMouseWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if calls != 2 {
		t.Fatalf("capturePane calls after re-entering scrollback = %d, want 2", calls)
	}
	if got := len(tab.Terminal.Scrollback); got != 4 {
		t.Fatalf("replaced scrollback len = %d, want 4", got)
	}
	if got := tab.Terminal.GetTextRange(0, 0, 10, 0); got != "fresh-00" {
		t.Fatalf("scrollback row 0 = %q, want fresh-00", got)
	}
}

func TestDragUpFromLiveViewShiftsSelectionAnchorAfterTmuxSync(t *testing.T) {
	m := newTestModelWithAgentTab(t)
	tab := m.getTabs()[m.getActiveTabIdx()]
	tab.SessionName = "medusa-sel-1"
	tab.Terminal.Write([]byte("\x1b[?1049h"))
	for i := 0; i < 5; i++ {
		tab.Terminal.Write([]byte(fmt.Sprintf("live-%02d\r\n", i)))
	}

	var hist strings.Builder
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&hist, "hist-%02d\n", i)
	}
	m.capturePaneFn = func(string) ([]byte, error) {
		return []byte(hist.String()), nil
	}

	// Start selection on live row 2 ("live-02") while scrollback is empty (absLine=2).
	tab.Selection = SelectionState{
		Active:    true,
		StartX:    0,
		StartLine: 2,
		EndX:      0,
		EndLine:   2,
	}

	// Drag above top of terminal viewport (screenY = 0 -> termY < 0).
	m.updateMouseMotion(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 5, Y: 0})

	// After syncing 10 history rows, original live row 2 must now be absLine 12.
	if tab.Selection.StartLine != 12 {
		t.Fatalf("Selection.StartLine = %d, want 12 (shifted by +10 history rows)", tab.Selection.StartLine)
	}
	if tab.Terminal.ViewOffset != 1 {
		t.Fatalf("ViewOffset = %d, want 1", tab.Terminal.ViewOffset)
	}
}

func TestEmptyTmuxHistorySyncIsRateLimited(t *testing.T) {
	m := newTestModelWithAgentTab(t)
	tab := m.getTabs()[m.getActiveTabIdx()]
	tab.SessionName = "medusa-empty-1"
	tab.Terminal.Write([]byte("\x1b[?1049hhello"))

	calls := 0
	m.capturePaneFn = func(string) ([]byte, error) {
		calls++
		return nil, nil
	}

	for i := 0; i < 5; i++ {
		m.updateMouseWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	}
	if calls != 1 {
		t.Fatalf("capturePane calls on repeated wheel-up with empty history = %d, want 1", calls)
	}
}
