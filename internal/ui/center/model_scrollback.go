package center

import (
	"time"

	"github.com/Skowt/medusa/internal/tmux"
)

// emptyScrollbackSyncCooldown avoids hammering tmux with capture-pane calls
// when the user spins the wheel upward on a pane that has no history yet.
const emptyScrollbackSyncCooldown = 150 * time.Millisecond

func (m *Model) capturePane(sessionName string) ([]byte, error) {
	if m.capturePaneFn != nil {
		return m.capturePaneFn(sessionName)
	}
	return tmux.CapturePane(sessionName, m.getTmuxOptions())
}

// syncScrollbackFromTmux refreshes tab.Terminal.Scrollback from tmux's pane
// history when entering scrollback from the live viewport (ViewOffset == 0).
//
// tmux is the single source of truth for scrollback on center tabs: its
// attached client runs in the alternate screen and repaints the viewport in
// place (notably under DEC 2026 synchronized output, CSI 3 J rewrites, and
// fast output bursts), so the client byte stream does not reliably reflect
// what scrolled off the pane. Pulling from tmux on scroll-enter gives exact
// history without maintaining a drifting copy in vterm.
//
// Callers MUST NOT hold tab.mu.
func (m *Model) syncScrollbackFromTmux(tab *Tab) {
	if tab == nil || tab.isClosed() {
		return
	}

	tab.mu.Lock()
	if tab.Terminal == nil || tab.Terminal.ViewOffset > 0 {
		tab.mu.Unlock()
		return
	}
	sessionName := tab.SessionName
	if sessionName == "" && tab.Agent != nil {
		sessionName = tab.Agent.Session
	}
	if sessionName == "" {
		tab.mu.Unlock()
		return
	}
	if len(tab.Terminal.Scrollback) == 0 && !tab.lastScrollbackSync.IsZero() &&
		time.Since(tab.lastScrollbackSync) < emptyScrollbackSyncCooldown {
		tab.mu.Unlock()
		return
	}
	tab.mu.Unlock()

	data, err := m.capturePane(sessionName)
	if err != nil {
		return
	}

	tab.mu.Lock()
	defer tab.mu.Unlock()
	if tab.Terminal == nil || tab.Terminal.ViewOffset > 0 {
		return
	}
	delta := tab.Terminal.SetScrollback(data)
	if delta != 0 {
		if tab.Selection.Active {
			tab.Selection.StartLine += delta
			tab.Selection.EndLine += delta
		}
		tab.lastClickLine += delta
	}
	tab.lastScrollbackSync = time.Now()
}
