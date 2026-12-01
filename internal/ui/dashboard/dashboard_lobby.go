package dashboard

import (
	"sort"

	"charm.land/lipgloss/v2"

	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/hooks"
	"github.com/Skowt/medusa/internal/ui/common"
)

// scratchboxTitle heads the Lobby rows, in the same style as "Workspaces".
const scratchboxTitle = "Scratchbox"

// lobbyRows returns the pinned "Scratchbox" section: its title, then one Lobby
// row per profile in profile order, then a spacer. With no Lobby (turned off in
// Settings) there are no rows at all, so the dashboard looks exactly as it did
// before Lobbies.
func (m *Model) lobbyRows() []Row {
	var lobbies []*data.Workspace
	for _, ws := range m.workspaces {
		if ws != nil && ws.IsLobby() {
			lobbies = append(lobbies, ws)
		}
	}
	if len(lobbies) == 0 {
		return nil
	}
	sort.SliceStable(lobbies, func(i, j int) bool { return lobbies[i].Profile < lobbies[j].Profile })
	rows := make([]Row, 0, len(lobbies)+2)
	rows = append(rows, Row{Type: RowHome, Label: scratchboxTitle})
	for _, ws := range lobbies {
		rows = append(rows, Row{Type: RowLobby, Workspace: ws})
	}
	return append(rows, Row{Type: RowSpacer})
}

// lobbyLabel names a Lobby row: the section title already says what it is, so
// the row is just its profile.
func lobbyLabel(ws *data.Workspace) string {
	if ws.Profile != "" {
		return ws.Profile
	}
	return ws.Name
}

// renderLobbyRow renders a Lobby as a single line. Its glyph is the activity
// indicator, as a workspace row's dot is: a spinner while its agent works, "!"
// when it needs input, and the warning color when it finished unseen.
func (m *Model) renderLobbyRow(row Row, selected bool) string {
	ws := row.Workspace
	if ws == nil {
		return ""
	}
	contentWidth := max(1, m.width-3)
	wsID := string(ws.ID())

	indicator := common.Icons.Lobby
	indicatorFg := common.ColorPrimary
	if state, ok := m.hookStates[wsID]; ok {
		switch {
		case hooks.IsActiveEvent(hooks.EventType(state)):
			indicator = common.SpinnerFrame(m.spinnerFrame)
			indicatorFg = common.ColorSuccess
		case state == "NotificationElicitation":
			indicator = "!"
			indicatorFg = common.ColorWarning
		}
	}
	unread := m.unreadWorkspaces[wsID] && wsID != m.activeID
	if unread {
		indicatorFg = common.ColorWarning
	}

	nameStyle := lipgloss.NewStyle().Foreground(common.ColorForeground)
	if unread {
		nameStyle = nameStyle.Foreground(common.ColorWarning)
	}
	iconStyle := lipgloss.NewStyle().Foreground(indicatorFg)
	space := lipgloss.NewStyle()
	if selected {
		bg := common.ColorSelection
		nameStyle = nameStyle.Bold(true).Background(bg)
		iconStyle = iconStyle.Bold(true).Background(bg)
		space = space.Background(bg)
	}

	name := truncateRunes([]rune(lobbyLabel(ws)), max(1, contentWidth-nameIndent))
	line := space.Render(" ") + iconStyle.Render(indicator) + space.Render(" ") + nameStyle.Render(name)
	if selected {
		return padWithBg(line, contentWidth, lipgloss.NewStyle().Background(common.ColorSelection))
	}
	return line
}
