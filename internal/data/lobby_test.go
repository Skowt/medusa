package data

import "testing"

func TestLobbyIDIsDistinctFromWorkspaceIDs(t *testing.T) {
	if !IsLobbyID(LobbyID("Work")) {
		t.Fatal("a Lobby ID is not recognised as one")
	}
	ws := NewWorkspace("lobby-x", "b", "main", "/repo", "/wt")
	if IsLobbyID(ws.ID()) {
		t.Fatalf("a workspace ID %q reads as a Lobby ID", ws.ID())
	}
}

// Delete removes a workspace's root only when UsesWorktree says medusa made
// it. A Lobby's root belongs to its profile and must never qualify, even
// though it has no repo for the usual checkout comparison to match.
func TestLobbyIsNeverAWorktree(t *testing.T) {
	ws := NewLobbyWorkspace("Work", "/profiles/Work/lobby", nil)
	if !ws.IsLobby() {
		t.Fatal("NewLobbyWorkspace did not build a Lobby")
	}
	if ws.UsesWorktree() {
		t.Fatal("a Lobby claims a worktree, so deleting it would remove its directory")
	}
	if ws.Root() != "/profiles/Work/lobby" || ws.ID() != LobbyID("Work") || ws.Profile != "Work" {
		t.Fatalf("unexpected Lobby: root %q id %q profile %q", ws.Root(), ws.ID(), ws.Profile)
	}
}

// Only what medusa saves for a Lobby comes back from the store; everything that
// makes it a Lobby is set afresh, so a stale file cannot turn it into something
// else.
func TestNewLobbyWorkspaceKeepsOnlyTabsFromStoredState(t *testing.T) {
	stored := NewWorkspace("renamed", "b", "main", "/repo", "/elsewhere")
	stored.Group = "g"
	stored.Status = StatusArchived
	stored.OpenTabs = []TabInfo{{Assistant: "claude", SessionName: "s"}}
	stored.ActiveTabIndex = 0
	stored.ActivityState = "Stop"

	ws := NewLobbyWorkspace("Work", "/profiles/Work/lobby", stored)

	if len(ws.OpenTabs) != 1 || ws.ActivityState != "Stop" {
		t.Fatal("the Lobby lost its saved tabs or activity")
	}
	if ws.Root() != "/profiles/Work/lobby" || ws.Group != "" || ws.Archived() || len(ws.Repos) != 0 || !ws.IsLobby() {
		t.Fatalf("stored state leaked into the Lobby: %+v", ws)
	}
}
