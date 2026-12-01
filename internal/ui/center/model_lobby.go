package center

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Skowt/medusa/internal/ui/common"
)

// lobbyNewConversationLabel is the Lobby's one action. It sits where a
// workspace has [Review Changes]: a Lobby has no repo and so nothing to
// review, and starting over is the thing a Lobby is most often wanted for.
const lobbyNewConversationLabel = "[New conversation]"

// renderLobbyInfoBar is the info bar of a Lobby: which profile it belongs to,
// where it runs, and the button that starts its agent over. There is no branch
// to show, and no review to open.
func (m *Model) renderLobbyInfoBar(width int) string {
	ws := m.workspace
	accent := lipgloss.NewStyle().Foreground(common.ColorPrimary)
	muted := lipgloss.NewStyle().Foreground(common.ColorMuted)
	separator := lipgloss.NewStyle().Foreground(common.ColorSurface2).Render(" │ ")

	title := accent.Bold(true).Render(common.Icons.Lobby+" Lobby") + muted.Render(" · "+ws.Profile)
	ideBtn := accent.Render("[IDE]")
	button := accent.Bold(true).Render(lobbyNewConversationLabel)
	buttonWidth := lipgloss.Width(button)

	reserved := lipgloss.Width(title) + lipgloss.Width(separator) + 1 + lipgloss.Width(ideBtn) + buttonWidth + 1
	pathInfo := shortenPath(ws.Root(), max(10, width-reserved))
	pathWidth := max(lipgloss.Width(pathInfo), copyBadgeMinWidth)
	pathInfo = m.copyLabel(copyTargetWorkdir, pathInfo, pathWidth)

	pathX := lipgloss.Width(title + separator)
	m.actionBarHits = append(m.actionBarHits,
		actionBarButton{
			kind:   actionBarCopyDir,
			label:  "Path",
			region: common.HitRegion{X: pathX, Y: 0, Width: pathWidth, Height: 1},
		},
		actionBarButton{
			kind:   actionBarOpenIDE,
			label:  "IDE",
			region: common.HitRegion{X: pathX + lipgloss.Width(pathInfo) + 1, Y: 0, Width: lipgloss.Width(ideBtn), Height: 1},
		},
	)

	left := title + separator + muted.Render(pathInfo) + " " + ideBtn
	room := max(0, width-buttonWidth-1)
	left = lipgloss.NewStyle().MaxWidth(room).Render(left)
	gap := max(1, room-lipgloss.Width(left)+1)
	mainLine := left + strings.Repeat(" ", gap) + button

	m.actionBarHits = append(m.actionBarHits, actionBarButton{
		kind:   actionBarLobbyNewConversation,
		label:  "New conversation",
		region: common.HitRegion{X: lipgloss.Width(mainLine) - buttonWidth, Y: 0, Width: buttonWidth, Height: 1},
	})

	separatorLine := lipgloss.NewStyle().Foreground(common.ColorSurface2).Render(strings.Repeat("─", width))
	return mainLine + "\n" + separatorLine
}

// CloseAgentTabs closes the agent tabs of the workspace on screen and ends
// their tmux sessions, leaving shell and script tabs alone. It acts only on the
// workspace being shown, because closing a tab is indexed against that one.
func (m *Model) CloseAgentTabs(wsID string) tea.Cmd {
	if wsID == "" || wsID != m.workspaceID() {
		return nil
	}
	tabs := m.tabsByWorkspace[wsID]
	var cmds []tea.Cmd
	for i := len(tabs) - 1; i >= 0; i-- {
		if tabs[i] != nil && isAgentAssistant(tabs[i].Assistant) {
			if cmd := m.closeTabAt(i); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}
	return common.SafeBatch(cmds...)
}
