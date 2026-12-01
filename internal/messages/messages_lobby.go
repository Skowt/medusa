package messages

// ToggleLobby jumps to the Lobby of the profile in use, or back to the
// workspace that was open before it when the Lobby is already showing.
type ToggleLobby struct{}

// LobbyNewConversation replaces a Lobby's agent with a fresh one: the running
// session is ended rather than resumed.
type LobbyNewConversation struct {
	WorkspaceID string
}
