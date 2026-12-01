package app

import (
	"os"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Skowt/medusa/internal/config"
	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/logging"
	"github.com/Skowt/medusa/internal/messages"
	"github.com/Skowt/medusa/internal/tmux"
	"github.com/Skowt/medusa/internal/ui/center"
	"github.com/Skowt/medusa/internal/ui/common"
)

// lobbyPlan is what loadWorkspaces needs to build the Lobbies, captured on the
// UI thread before its command runs: config.UI belongs to the UI thread, and
// the load runs on a goroutine of its own.
type lobbyPlan struct {
	enabled      bool
	profilesRoot string
	profiles     []string
	medusaBin    string
}

// lobbyPlan captures which Lobbies the next load should build. Every profile
// gets one; a fresh install with no profile yet gets one for the profile its
// first workspace would use.
func (a *App) lobbyPlan() lobbyPlan {
	if a.config == nil || !a.config.UI.LobbyEnabled || a.config.Paths.ProfilesRoot == "" {
		return lobbyPlan{}
	}
	profiles := a.listProfiles()
	if len(profiles) == 0 {
		profiles = []string{"Default"}
	}
	sort.Strings(profiles)
	bin, err := os.Executable()
	if err != nil {
		bin = ""
	}
	return lobbyPlan{
		enabled:      true,
		profilesRoot: a.config.Paths.ProfilesRoot,
		profiles:     profiles,
		medusaBin:    bin,
	}
}

// loadLobbies builds one Lobby per profile in the plan. A Lobby is never in the
// registry: it is rebuilt here on every load, and only its open tabs and
// activity are read back from the store, under an ID derived from the profile.
func loadLobbies(store *data.WorkspaceStore, plan lobbyPlan) []*data.Workspace {
	if !plan.enabled {
		return nil
	}
	lobbies := make([]*data.Workspace, 0, len(plan.profiles))
	for _, profile := range plan.profiles {
		dir, err := config.PrepareLobbyDir(plan.profilesRoot, profile, plan.medusaBin)
		if err != nil {
			logging.Warn("Lobby: failed to prepare %s: %v", dir, err)
			if dir == "" {
				continue
			}
		}
		var stored *data.Workspace
		if store != nil {
			if ws, err := store.Load(data.LobbyID(profile)); err == nil {
				stored = ws
			} else if !os.IsNotExist(err) {
				logging.Warn("Lobby: failed to read saved state for %s: %v", profile, err)
			}
		}
		lobbies = append(lobbies, data.NewLobbyWorkspace(profile, dir, stored))
	}
	return lobbies
}

// isLobbyRoot reports whether root is the directory a Lobby runs in. Callers
// that only have a path -- the git status fetch -- use it to leave the Lobby
// alone: it is not a repo, so asking git about it only produces an error.
func (a *App) isLobbyRoot(root string) bool {
	if root == "" {
		return false
	}
	for _, ws := range a.allWorkspaces {
		if ws != nil && ws.IsLobby() && ws.Root() == root {
			return true
		}
	}
	return false
}

// lobbies returns the loaded Lobbies in dashboard order.
func (a *App) lobbies() []*data.Workspace {
	var out []*data.Workspace
	for _, ws := range a.allWorkspaces {
		if ws != nil && ws.IsLobby() {
			out = append(out, ws)
		}
	}
	return out
}

// currentLobby is the Lobby the hotkey opens: the one for the profile of the
// workspace in front of the user, then the profile last picked, then the first.
func (a *App) currentLobby() *data.Workspace {
	lobbies := a.lobbies()
	if len(lobbies) == 0 {
		return nil
	}
	want := ""
	if a.activeWorkspace != nil {
		want = a.activeWorkspace.Profile
	}
	if want == "" && a.config != nil {
		want = a.config.UI.LastProfile
	}
	for _, ws := range lobbies {
		if ws.Profile == want {
			return ws
		}
	}
	return lobbies[0]
}

// handleToggleLobby opens the current profile's Lobby, remembering where the
// user was; pressed again from the Lobby, it goes back there.
func (a *App) handleToggleLobby() tea.Cmd {
	if a.activeWorkspace != nil && a.activeWorkspace.IsLobby() {
		back := a.findWorkspaceByID(a.lobbyReturnID)
		a.lobbyReturnID = ""
		if back == nil || back.IsLobby() || back.Archived() || back.IsOrphaned() {
			a.goHome()
			return nil
		}
		return func() tea.Msg { return messages.WorkspaceActivated{Workspace: back} }
	}
	lobby := a.currentLobby()
	if lobby == nil {
		if a.config != nil && !a.config.UI.LobbyEnabled {
			return a.toast.ShowInfo("The Lobby is turned off in Settings")
		}
		return nil
	}
	a.lobbyReturnID = ""
	if a.activeWorkspace != nil {
		a.lobbyReturnID = string(a.activeWorkspace.ID())
	}
	return func() tea.Msg { return messages.WorkspaceActivated{Workspace: lobby} }
}

// handleLobbyNewConversation ends a Lobby's agent and starts a fresh one in its
// place. The Lobby must be the workspace on screen, since the button that sends
// this lives in its info bar.
func (a *App) handleLobbyNewConversation(msg messages.LobbyNewConversation) tea.Cmd {
	ws := a.activeWorkspace
	if ws == nil || !ws.IsLobby() || string(ws.ID()) != msg.WorkspaceID {
		return nil
	}
	if !a.tmuxAvailable {
		return a.toast.ShowError("tmux required to create tabs. " + a.tmuxInstallHint)
	}
	closeCmd := a.center.CloseAgentTabs(msg.WorkspaceID)
	launch := a.lastUsedLaunch(ws, a.stickyAssistant(ws))
	return a.safeBatch(closeCmd, func() tea.Msg { return launch }, a.persistWorkspaceTabs(msg.WorkspaceID))
}

// lobbyRefusal names what a message would do to a Lobby that a Lobby cannot
// have done to it, or "" when the message is fine. A Lobby is built by medusa
// and owns no repo, so everything that renames, regroups, archives, deletes,
// reviews or re-profiles a workspace is refused before any handler sees it --
// the dashboard offers none of these on a Lobby row, but a keyboard shortcut
// or the info tab can still target the active workspace.
func lobbyRefusal(msg tea.Msg) (*data.Workspace, string) {
	switch m := msg.(type) {
	case messages.ShowArchiveWorkspaceDialog:
		return m.Workspace, "archived"
	case messages.ArchiveWorkspace:
		return m.Workspace, "archived"
	case messages.ShowDeleteWorkspaceDialog:
		return m.Workspace, "deleted"
	case messages.DeleteWorkspace:
		return m.Workspace, "deleted"
	case messages.ShowRenameWorkspaceDialog:
		return m.Workspace, "renamed"
	case messages.RenameWorkspace:
		return m.Workspace, "renamed"
	case messages.ShowSetWorkspaceGroupDialog:
		return m.Workspace, "grouped"
	case messages.SetWorkspaceGroup:
		return m.Workspace, "grouped"
	case messages.ShowSetWorkspaceProfileDialog:
		return m.Workspace, "moved to another profile"
	case messages.SetWorkspaceProfile:
		return m.Workspace, "moved to another profile"
	case messages.DuplicateWorkspace:
		return m.Workspace, "duplicated"
	case messages.SetWorkspaceStatus:
		return m.Workspace, "given a status"
	case messages.ShowSetWorkspaceNoteDialog:
		return m.Workspace, "given a note"
	case messages.SetWorkspaceNote:
		return m.Workspace, "given a note"
	}
	return nil, ""
}

// routeLobbyMsg handles the Lobby's own messages and refuses workspace actions
// aimed at a Lobby. handled is false for every other message.
func (a *App) routeLobbyMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case messages.ToggleLobby:
		return a.handleToggleLobby(), true
	case messages.LobbyNewConversation:
		return a.handleLobbyNewConversation(msg), true
	}
	return a.refuseLobbyAction(msg)
}

// refuseLobbyAction stops a message that would treat a Lobby like a
// workspace, reporting why. handled is false for every other message.
func (a *App) refuseLobbyAction(msg tea.Msg) (tea.Cmd, bool) {
	if review, ok := msg.(messages.OpenGitReview); ok {
		if data.IsLobbyID(data.WorkspaceID(review.WorkspaceID)) {
			return a.toast.ShowInfo("The Lobby is not a repo, so it has no changes to review"), true
		}
		return nil, false
	}
	ws, verb := lobbyRefusal(msg)
	if ws == nil || !ws.IsLobby() {
		return nil, false
	}
	return a.toast.ShowInfo("The Lobby can't be " + verb), true
}

// killLobbySessions ends every tmux session a Lobby owns. Turning the Lobby off
// in Settings uses it: a reload then drops the Lobby's tabs, but dropping a tab
// only detaches from its session, which would leave an agent running that
// nothing shows.
func (a *App) killLobbySessions(lobbies []*data.Workspace) tea.Cmd {
	if len(lobbies) == 0 || !a.tmuxAvailable {
		return nil
	}
	ids := make([]string, 0, len(lobbies))
	for _, ws := range lobbies {
		ids = append(ids, string(ws.ID()))
	}
	opts := a.tmuxOptions
	return func() tea.Msg {
		for _, id := range ids {
			if _, err := tmux.KillSessionsMatchingTags(map[string]string{"@medusa": "1", "@medusa_workspace": id}, opts); err != nil {
				logging.Warn("Lobby: failed to end sessions for %s: %v", id, err)
			}
		}
		return nil
	}
}

// applyLobbySettings applies the Lobby checkboxes from Settings. Turning the
// Lobby off ends its agents before the reload drops its rows, so nothing keeps
// running that the dashboard no longer shows; turning it on reloads to build
// the rows. The agent itself starts when a Lobby is first opened, not here.
func (a *App) applyLobbySettings(enabled, inMonitor bool) []tea.Cmd {
	a.config.UI.LobbyInMonitor = inMonitor
	if a.config.UI.LobbyEnabled == enabled {
		return nil
	}
	a.config.UI.LobbyEnabled = enabled
	var cmds []tea.Cmd
	if !enabled {
		// The tabs go first, on this thread: a tab that saw its session die
		// would try to bring it back, and in the Lobby that means a new agent.
		lobbies := a.lobbies()
		for _, ws := range lobbies {
			cmds = append(cmds, a.dropWorkspaceTabs(ws, lobbies...)...)
		}
		cmds = append(cmds, a.killLobbySessions(lobbies))
	}
	return append(cmds, a.loadWorkspaces())
}

// monitorTabs is the set of tabs the monitor grid may show: every tab, less the
// Lobby's when Settings keeps Lobby agents out of the grid. Everything that
// reads the grid goes through here, so its layout, navigation and tmux polling
// agree on what is in it.
func (a *App) monitorTabs() []center.MonitorTab {
	tabs := a.center.MonitorTabs()
	if a.config == nil || a.config.UI.LobbyInMonitor {
		return tabs
	}
	kept := tabs[:0:0]
	for _, tab := range tabs {
		if tab.Workspace != nil && tab.Workspace.IsLobby() {
			continue
		}
		kept = append(kept, tab)
	}
	return kept
}

// renderLobbyInfo is what the center pane shows for a Lobby with no agent
// running, and on its Info tab. A workspace's info page is mostly settings, and
// a Lobby has none of them, so this says what the Lobby is for instead.
func renderLobbyInfo(ws *data.Workspace) string {
	title := lipgloss.NewStyle().Foreground(common.ColorPrimary).Bold(true)
	muted := lipgloss.NewStyle().Foreground(common.ColorMuted)
	key := lipgloss.NewStyle().Foreground(common.ColorPrimary)

	dir := ws.Root()
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(dir, home) {
		dir = "~" + dir[len(home):]
	}

	var b strings.Builder
	b.WriteString(title.Render(common.Icons.Lobby+" Lobby") + muted.Render(" · "+ws.Profile) + "\n\n")
	b.WriteString("An agent for general questions, and for starting work in new workspaces.\n")
	b.WriteString(muted.Render("It runs in "+dir+", which is not a repo.") + "\n\n")
	b.WriteString(key.Render("Enter") + muted.Render(" on the Lobby row starts its agent.") + "\n")
	b.WriteString(key.Render("Ctrl-a `") + muted.Render(" opens the Lobby from anywhere, and goes back again.") + "\n")
	b.WriteString(key.Render("[New conversation]") + muted.Render(" in the bar above starts its agent over.") + "\n")
	return b.String()
}
