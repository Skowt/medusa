package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Skowt/medusa/internal/config"
	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/messages"
	appPty "github.com/Skowt/medusa/internal/pty"
	"github.com/Skowt/medusa/internal/ui/center"
	"github.com/Skowt/medusa/internal/ui/common"
	"github.com/Skowt/medusa/internal/ui/dashboard"
	"github.com/Skowt/medusa/internal/ui/layout"
	"github.com/Skowt/medusa/internal/ui/sidebar"
)

// newLobbyTestApp builds an App over a temp medusa home with the given profile
// directories, Lobbies turned on.
func newLobbyTestApp(t *testing.T, profiles ...string) (*App, *config.Config) {
	t.Helper()
	tmp := t.TempDir()
	cfg := &config.Config{
		Paths: &config.Paths{
			RegistryPath: filepath.Join(tmp, "workspaces.json"),
			MetadataRoot: filepath.Join(tmp, "meta"),
			ProfilesRoot: filepath.Join(tmp, "profiles"),
		},
		Assistants: map[string]config.AssistantConfig{"claude": {Command: "claude"}},
	}
	cfg.UI.LobbyEnabled = true
	cfg.UI.LobbyInMonitor = true
	for _, p := range append(profiles, "shared") {
		if err := os.MkdirAll(filepath.Join(cfg.Paths.ProfilesRoot, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{
		config:     cfg,
		registry:   data.NewRegistry(cfg.Paths.RegistryPath),
		workspaces: data.NewWorkspaceStore(cfg.Paths.MetadataRoot),
		toast:      common.NewToastModel(),
	}
	return a, cfg
}

func loadAll(t *testing.T, a *App) []*data.Workspace {
	t.Helper()
	msg, ok := a.loadWorkspaces()().(messages.WorkspacesLoaded)
	if !ok || msg.Err != nil {
		t.Fatalf("load failed: %#v", msg)
	}
	return msg.Workspaces
}

func TestLoadWorkspaces_BuildsOneLobbyPerProfile(t *testing.T) {
	a, cfg := newLobbyTestApp(t, "Work", "Default")

	loaded := loadAll(t, a)

	if len(loaded) != 2 {
		t.Fatalf("got %d workspaces, want a Lobby for each of the 2 profiles", len(loaded))
	}
	for i, want := range []string{"Default", "Work"} {
		ws := loaded[i]
		if !ws.IsLobby() || ws.Profile != want {
			t.Fatalf("workspace %d = %q (lobby %v, profile %q), want the %s Lobby", i, ws.Name, ws.IsLobby(), ws.Profile, want)
		}
		if ws.IsOrphaned() {
			t.Fatalf("the %s Lobby was flagged as an orphan", want)
		}
		if ws.Root() != config.LobbyDir(cfg.Paths.ProfilesRoot, want) {
			t.Fatalf("the %s Lobby runs in %q", want, ws.Root())
		}
		for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
			if _, err := os.Stat(filepath.Join(ws.Root(), name)); err != nil {
				t.Fatalf("the %s Lobby has no %s: %v", want, name, err)
			}
		}
	}
	if has, _ := a.registry.Has(string(data.LobbyID("Work"))); has {
		t.Fatal("loading put a Lobby in the registry, where scripts and the CLI would see it")
	}
}

func TestLoadWorkspaces_NoLobbyWhenTurnedOff(t *testing.T) {
	a, cfg := newLobbyTestApp(t, "Default")
	cfg.UI.LobbyEnabled = false

	if loaded := loadAll(t, a); len(loaded) != 0 {
		t.Fatalf("got %d workspaces with the Lobby turned off, want none", len(loaded))
	}
	if _, err := os.Stat(config.LobbyDir(cfg.Paths.ProfilesRoot, "Default")); !os.IsNotExist(err) {
		t.Fatalf("a Lobby directory was made while the Lobby is off (err %v)", err)
	}
}

func TestLoadWorkspaces_LobbyKeepsItsTabsAcrossRestarts(t *testing.T) {
	a, _ := newLobbyTestApp(t, "Work")
	first := loadAll(t, a)[0]
	first.OpenTabs = []data.TabInfo{{Assistant: "claude", Name: "claude", SessionName: "medusa-lobby-work-1"}}
	// The persistence path refuses workspaces the registry does not list; a
	// Lobby never is, and must still be saved.
	if !persistSnapshotAllowed(a.registry, first.ID()) {
		t.Fatal("persistence refuses to save a Lobby")
	}
	if err := a.workspaces.Save(data.SnapshotWorkspaceForSave(first)); err != nil {
		t.Fatal(err)
	}

	again := loadAll(t, a)[0]
	if len(again.OpenTabs) != 1 || again.OpenTabs[0].SessionName != "medusa-lobby-work-1" {
		t.Fatalf("the Lobby's tab did not survive a reload: %+v", again.OpenTabs)
	}
	if !again.IsLobby() || again.UsesWorktree() {
		t.Fatal("the reloaded Lobby is no longer a Lobby")
	}
}

func TestLobbyRefusesWorkspaceActions(t *testing.T) {
	a, _ := newLobbyTestApp(t, "Work")
	lobby := loadAll(t, a)[0]
	regular := data.NewWorkspace("feature", "feature", "main", "/tmp/repo", "/tmp/feature")

	actions := func(ws *data.Workspace) []tea.Msg {
		return []tea.Msg{
			messages.ShowArchiveWorkspaceDialog{Workspace: ws},
			messages.ArchiveWorkspace{Workspace: ws},
			messages.ShowDeleteWorkspaceDialog{Workspace: ws},
			messages.DeleteWorkspace{Workspace: ws},
			messages.ShowRenameWorkspaceDialog{Workspace: ws},
			messages.RenameWorkspace{Workspace: ws, NewName: "x"},
			messages.ShowSetWorkspaceGroupDialog{Workspace: ws},
			messages.SetWorkspaceGroup{Workspace: ws, Label: "g"},
			messages.ShowSetWorkspaceProfileDialog{Workspace: ws},
			messages.SetWorkspaceProfile{Workspace: ws, Profile: "Default"},
			messages.DuplicateWorkspace{Workspace: ws},
			messages.SetWorkspaceStatus{Workspace: ws, Status: data.StatusReview},
			messages.ShowSetWorkspaceNoteDialog{Workspace: ws},
			messages.OpenGitReview{WorkspaceID: string(ws.ID())},
		}
	}
	for _, msg := range actions(lobby) {
		if _, refused := a.refuseLobbyAction(msg); !refused {
			t.Errorf("%T reached a Lobby", msg)
		}
	}
	for _, msg := range actions(regular) {
		if _, refused := a.refuseLobbyAction(msg); refused {
			t.Errorf("%T was refused for an ordinary workspace", msg)
		}
	}
}

func TestGitStatusIsNeverAskedOfALobby(t *testing.T) {
	a, _ := newLobbyTestApp(t, "Work")
	a.allWorkspaces = loadAll(t, a)

	if cmd := a.requestGitStatus(a.allWorkspaces[0].Root()); cmd != nil {
		t.Fatal("git status was requested for the Lobby, which is not a repo")
	}
}

func TestLobbyHotkeyGoesThereAndBack(t *testing.T) {
	a, _ := newLobbyTestApp(t, "Default", "Work")
	ws := data.NewWorkspace("feature", "feature", "main", "/tmp/repo", "/tmp/feature")
	ws.Profile = "Work"
	a.allWorkspaces = append([]*data.Workspace{ws}, loadAll(t, a)...)
	a.activeWorkspace = ws

	there, ok := a.handleToggleLobby()().(messages.WorkspaceActivated)
	if !ok || there.Workspace == nil || !there.Workspace.IsLobby() {
		t.Fatalf("the hotkey did not open a Lobby: %#v", there)
	}
	if there.Workspace.Profile != "Work" {
		t.Fatalf("opened the %s Lobby from a Work workspace", there.Workspace.Profile)
	}

	a.activeWorkspace = there.Workspace
	back, ok := a.handleToggleLobby()().(messages.WorkspaceActivated)
	if !ok || back.Workspace != ws {
		t.Fatalf("pressed again, the hotkey did not go back to the workspace: %#v", back)
	}
}

func TestMonitorLeavesOutLobbiesWhenAsked(t *testing.T) {
	a, cfg := newLobbyTestApp(t, "Work")
	a.center = center.New(cfg)
	lobby := loadAll(t, a)[0]
	lobby.OpenTabs = []data.TabInfo{{Assistant: "claude", Name: "claude", SessionName: "medusa-lobby-work-1", Status: "stopped"}}
	_ = a.center.RestoreTabsFromWorkspace(lobby)
	if len(a.center.MonitorTabs()) == 0 {
		t.Skip("fixture: a stopped tab is not a monitor tab")
	}

	if got := len(a.monitorTabs()); got != 1 {
		t.Fatalf("monitor shows %d Lobby tiles with the setting on, want 1", got)
	}
	cfg.UI.LobbyInMonitor = false
	if got := len(a.monitorTabs()); got != 0 {
		t.Fatalf("monitor shows %d Lobby tiles with the setting off", got)
	}
}

func TestLobbyInfoSaysWhatItIs(t *testing.T) {
	ws := data.NewLobbyWorkspace("Work", "/tmp/lobby", nil)
	info := renderLobbyInfo(ws)
	for _, want := range []string{"Lobby", "Work", "not a repo", "Ctrl-a `"} {
		if !strings.Contains(info, want) {
			t.Errorf("the Lobby's info page does not mention %q", want)
		}
	}
}

// A Lobby starts its agent the first time it is opened, whatever the "auto
// start agent" setting says: that setting is about new worktrees, and opening a
// Lobby is only ever done to talk to its agent.
// lobbyLaunch opens the first Lobby and returns the agent launch it starts.
func lobbyLaunch(t *testing.T, a *App, cfg *config.Config) (*data.Workspace, messages.LaunchAgent) {
	t.Helper()
	cfg.UI.AutoStartAgent = false
	lm := layout.NewManager()
	lm.SetSidebarHidden(true)
	a.layout = lm
	a.center = center.New(cfg)
	a.dashboard = dashboard.New()
	a.sidebar = sidebar.NewTabbedSidebar()
	a.sidebarTerminal = sidebar.NewTerminalModel()
	a.dirtyWorkspaces = map[string]bool{}
	a.allWorkspaces = loadAll(t, a)
	lobby := a.allWorkspaces[0]

	cmds := a.handleWorkspaceActivated(messages.WorkspaceActivated{Workspace: lobby})

	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		if launch, ok := cmd().(messages.LaunchAgent); ok {
			return lobby, launch
		}
	}
	t.Fatal("opening the Lobby did not start its agent")
	return nil, messages.LaunchAgent{}
}

func TestOpeningALobbyStartsItsAgent(t *testing.T) {
	a, cfg := newLobbyTestApp(t, "Work")
	lobby, launch := lobbyLaunch(t, a, cfg)
	if launch.Workspace != lobby {
		t.Fatalf("launched an agent for %v, not the Lobby", launch.Workspace)
	}
}

// A Lobby runs whatever its profile last launched, so a profile on Gemini gets
// an agy Lobby in the remembered mode, and the profile on the workspace is what
// scopes agy to that profile's own sign-in.
func TestALobbyStartsTheProfilesGeminiAgent(t *testing.T) {
	a, cfg := newLobbyTestApp(t, "Work")
	cfg.UI.LastAssistant = "claude"
	cfg.UI.RememberAssistant("Work", assistantGemini)
	cfg.UI.LastGeminiMode = appPty.GeminiModePlan
	lobby, launch := lobbyLaunch(t, a, cfg)
	if launch.Assistant != assistantGemini || launch.GeminiMode != appPty.GeminiModePlan {
		t.Errorf("Lobby launch = %s in %q, want gemini in plan", launch.Assistant, launch.GeminiMode)
	}
	if launch.Workspace.Profile != "Work" || launch.Workspace != lobby {
		t.Errorf("Lobby launch is not scoped to the Work Lobby: %+v", launch.Workspace)
	}
}
