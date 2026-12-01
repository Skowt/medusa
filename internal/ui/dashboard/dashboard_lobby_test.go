package dashboard

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/messages"
)

func lobbyModel(profiles ...string) *Model {
	m := New()
	m.width = 40
	m.workspaces = []*data.Workspace{mkWS("feature", "", []string{"medusa"}, time.Unix(1, 0))}
	for _, p := range profiles {
		m.workspaces = append(m.workspaces, data.NewLobbyWorkspace(p, "/profiles/"+p+"/lobby", nil))
	}
	m.rebuildRows()
	return m
}

func lobbyRowIndexes(m *Model) []int {
	var out []int
	for i, r := range m.rows {
		if r.Type == RowLobby {
			out = append(out, i)
		}
	}
	return out
}

// Lobbies sit in their own "Scratchbox" section above the workspace list, in
// profile order, and never inside a group section, where they would sort and
// drag with the user's workspaces.
func TestLobbyRowsArePinnedAboveTheWorkspaces(t *testing.T) {
	m := lobbyModel("Work", "Default")

	if m.rows[0].Type != RowHome || m.rows[0].Label != scratchboxTitle {
		t.Fatalf("first row is %+v, want the Scratchbox title", m.rows[0])
	}
	idx := lobbyRowIndexes(m)
	if len(idx) != 2 || idx[0] != 1 || idx[1] != 2 {
		t.Fatalf("Lobby rows at %v, want rows 1 and 2, under the title", idx)
	}
	if m.rows[1].Workspace.Profile != "Default" || m.rows[2].Workspace.Profile != "Work" {
		t.Fatal("Lobby rows are not in profile order")
	}
	workspacesTitle := -1
	for i, r := range m.rows {
		if r.Type == RowHome && r.Label == "" {
			workspacesTitle = i
		}
		if r.Type == RowWorkspace && r.Workspace.IsLobby() {
			t.Fatal("a Lobby was listed among the workspaces")
		}
	}
	if workspacesTitle < idx[1] {
		t.Fatal("the Workspaces title is above the Lobby rows")
	}
	if isSelectable(m.rows[0]) {
		t.Fatal("the Scratchbox title can be selected")
	}
}

func TestNoScratchboxWithoutLobbies(t *testing.T) {
	m := lobbyModel()
	if len(lobbyRowIndexes(m)) != 0 || m.rows[0].Type != RowHome || m.rows[0].Label != "" {
		t.Fatal("the dashboard changed with no Lobby to show")
	}
}

// The section title says what the rows are, so each row is just its profile.
func TestScratchboxRowsShowOnlyTheProfile(t *testing.T) {
	for _, profiles := range [][]string{{"Work"}, {"Default", "Work"}} {
		m := lobbyModel(profiles...)
		for _, i := range lobbyRowIndexes(m) {
			ws := m.rows[i].Workspace
			line := ansi.Strip(m.renderLobbyRow(m.rows[i], false))
			if !strings.HasSuffix(line, ws.Profile) || strings.Contains(line, "Lobby") {
				t.Fatalf("with %d profiles, the %s row reads %q", len(profiles), ws.Profile, line)
			}
		}
		title := ansi.Strip(m.renderRow(m.rows[0], false))
		if !strings.HasPrefix(title, " Scratchbox\n") {
			t.Fatalf("section title reads %q", title)
		}
	}
}

func TestEnterOnALobbyOpensIt(t *testing.T) {
	m := lobbyModel("Work")
	m.cursor = lobbyRowIndexes(m)[0]
	got, ok := m.handleEnter()().(messages.WorkspaceActivated)
	if !ok || got.Workspace == nil || !got.Workspace.IsLobby() {
		t.Fatalf("Enter on the Lobby row sent %#v", got)
	}
}

// Every workspace action key is a no-op on a Lobby row: none of them applies.
func TestWorkspaceActionsDoNothingOnALobbyRow(t *testing.T) {
	m := lobbyModel("Work")
	m.cursor = lobbyRowIndexes(m)[0]
	for name, action := range map[string]func() tea.Cmd{
		"delete":    m.handleDelete,
		"rename":    m.handleRename,
		"group":     m.handleSetGroup,
		"duplicate": m.handleDuplicate,
		"profile":   m.handleSetProfile,
		"status":    m.handleToggleStatus,
	} {
		if action() != nil {
			t.Errorf("%s acted on a Lobby row", name)
		}
	}
}
