package data

import (
	"strings"
	"time"
)

// lobbyIDPrefix starts every Lobby's workspace ID. Real workspace IDs are hex
// hashes, so the prefix cannot collide with one.
const lobbyIDPrefix = "lobby-"

// LobbyID is the workspace ID of a profile's Lobby. It is derived from the
// profile name alone, so the Lobby keeps its tabs across restarts without the
// registry ever having to know about it.
func LobbyID(profile string) WorkspaceID {
	return WorkspaceID(lobbyIDPrefix + profile)
}

// IsLobbyID reports whether id names a Lobby rather than a registered
// workspace.
func IsLobbyID(id WorkspaceID) bool {
	return strings.HasPrefix(string(id), lobbyIDPrefix)
}

// IsLobby reports whether this is a profile's Lobby: an agent session with no
// repo, used for general questions and for handing work off to new workspaces.
// A Lobby is built by medusa, never by the user, and is never in the registry,
// so it has no branch, no git status, no scripts, and cannot be renamed,
// grouped, archived or deleted.
func (w Workspace) IsLobby() bool {
	return w.Runtime == RuntimeLobby
}

// NewLobbyWorkspace builds the Lobby for profile, running in root. stored is
// the Lobby's previously saved state, if any: only what medusa persists for
// it (its open tabs and activity) is carried over, and everything that makes it
// a Lobby is set afresh, so a hand-edited or stale file cannot turn it into
// something else.
func NewLobbyWorkspace(profile, root string, stored *Workspace) *Workspace {
	ws := &Workspace{
		Name:       "Lobby " + profile,
		StableID:   LobbyID(profile),
		Worktrees:  []WorktreeRef{{Root: root}},
		Runtime:    RuntimeLobby,
		Profile:    profile,
		Assistant:  "claude",
		ScriptMode: "nonconcurrent",
		Env:        make(map[string]string),
		Created:    time.Now(),
	}
	if stored != nil {
		ws.storeID = stored.storeID
		ws.OpenTabs = stored.OpenTabs
		ws.ActiveTabIndex = stored.ActiveTabIndex
		ws.ActivityState = stored.ActivityState
		if !stored.Created.IsZero() {
			ws.Created = stored.Created
		}
	}
	return ws
}
