package dashboard

import (
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/hooks"
	"github.com/Skowt/medusa/internal/ui/common"
)

// ungroupedLabel is the display label for workspaces without a Group value.
// It maps to the empty-string key in the collapsedGroups map and in
// ToggleGroupCollapse/RenameGroup/DeleteGroup messages.
const ungroupedLabel = "Ungrouped"

// labelToKey converts a displayed group label back to its message-key form
// (empty string for Ungrouped, passthrough otherwise).
func labelToKey(label string) string {
	if label == ungroupedLabel {
		return ""
	}
	return label
}

// tickSpinner returns a command that ticks the spinner
func (m *Model) tickSpinner() tea.Cmd {
	return common.SafeTick(spinnerInterval, func(t time.Time) tea.Msg {
		return SpinnerTickMsg{}
	})
}

// startSpinnerIfNeeded starts spinner ticks if we have pending activity or running agents.
func (m *Model) startSpinnerIfNeeded() tea.Cmd {
	if m.spinnerActive {
		return nil
	}
	if len(m.creatingWorkspaces) == 0 && len(m.deletingWorkspaces) == 0 && !m.hasActiveAgents() {
		return nil
	}
	m.spinnerActive = true
	return m.tickSpinner()
}

// hasActiveAgents returns true if any workspace has an actively processing agent
// (detected via hook lifecycle events).
func (m *Model) hasActiveAgents() bool {
	for _, state := range m.hookStates {
		if hooks.IsActiveEvent(hooks.EventType(state)) {
			return true
		}
	}
	return false
}

// StartSpinnerIfNeeded is the public version for external callers.
func (m *Model) StartSpinnerIfNeeded() tea.Cmd {
	return m.startSpinnerIfNeeded()
}

// SetWorkspaceCreating marks a workspace as creating (or clears it).
func (m *Model) SetWorkspaceCreating(ws *data.Workspace, creating bool) tea.Cmd {
	if ws == nil {
		return nil
	}
	id := string(ws.ID())
	if creating {
		m.creatingWorkspaces[id] = ws
		m.rebuildRows()
		for i, row := range m.rows {
			if row.Type == RowWorkspace && row.Workspace != nil && string(row.Workspace.ID()) == id {
				m.cursor = i
				break
			}
		}
		return m.startSpinnerIfNeeded()
	}
	delete(m.creatingWorkspaces, id)
	m.rebuildRows()
	return nil
}

// SetWorkspaceDeleting marks a workspace as deleting (or clears it).
func (m *Model) SetWorkspaceDeleting(id string, deleting bool) tea.Cmd {
	if deleting {
		m.deletingWorkspaces[id] = true
		return m.startSpinnerIfNeeded()
	}
	delete(m.deletingWorkspaces, id)
	return nil
}

// rebuildRows rebuilds the row list from workspaces
func (m *Model) rebuildRows() {
	// Remember what the cursor was on so we can re-anchor after the rebuild.
	// Group headers are anchored too, not just workspaces: a section that moves
	// — because it was collapsed, renamed, or is being dragged — would otherwise
	// leave the cursor on whatever row took its index, and a cursor landing on a
	// workspace row makes that row taller, shifting every row below it.
	var prevCursorID, prevCursorGroup string
	hadGroupCursor := false
	if m.cursor >= 0 && m.cursor < len(m.rows) {
		switch row := m.rows[m.cursor]; {
		case (row.Type == RowWorkspace || row.Type == RowLobby) && row.Workspace != nil:
			prevCursorID = string(row.Workspace.ID())
		case row.Type == RowSectionHeader && row.IsUserGroup:
			prevCursorGroup = labelToKey(row.Label)
			hadGroupCursor = true
		}
	}

	// Lobbies are pinned above everything else, outside every group: they are
	// not the user's workspaces, so they neither sort, group nor drag with them.
	m.rows = m.lobbyRows()
	m.rows = append(m.rows, Row{Type: RowHome})

	// Separate orphaned and archived workspaces from normal ones
	var orphans []*data.Workspace
	var archived []*data.Workspace
	all := make([]*data.Workspace, 0, len(m.workspaces)+len(m.creatingWorkspaces))
	existingIDs := make(map[string]bool)
	for _, ws := range m.workspaces {
		if ws.IsLobby() {
			continue
		}
		if ws.Archived() {
			archived = append(archived, ws)
			continue
		}
		if ws.IsOrphaned() {
			orphans = append(orphans, ws)
			continue
		}
		existingIDs[string(ws.ID())] = true
		all = append(all, ws)
	}

	// Add creating workspaces that aren't in the list yet. Keyed by ID rather
	// than root: workspaces with no worktree of their own share the source
	// repo as their root, so a root key would hide the placeholder behind a
	// sibling that already exists.
	for _, ws := range m.creatingWorkspaces {
		if ws == nil || existingIDs[string(ws.ID())] {
			continue
		}
		all = append(all, ws)
	}

	// Sort by Created ascending (oldest first, newest at bottom)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Created.Equal(all[j].Created) {
			return all[i].Name < all[j].Name
		}
		return all[i].Created.Before(all[j].Created)
	})

	// Partition workspaces by user group. The empty key holds the Ungrouped
	// section, so named groups and Ungrouped flow through one emit loop.
	groupMembers := make(map[string][]*data.Workspace)
	for _, ws := range all {
		groupMembers[ws.Group] = append(groupMembers[ws.Group], ws)
	}
	for key := range groupMembers {
		sortWorkspacesForDisplay(groupMembers[key])
	}

	// The section keys are taken before the drag projection is applied: a
	// workspace dragged out of a single-member group has to leave that group's
	// header standing, or there would be nothing left to drop it back onto.
	keys := m.sectionOrder(groupMembers)
	newGroupMember := m.projectDraggedWorkspace(groupMembers)
	keys = m.projectDraggedGroup(keys)

	// The "New group" target sits at the bottom of the section list, above
	// Ungrouped, and exists only while a workspace is being dragged. It is shown
	// for the whole drag rather than only once the pointer nears it: a drop
	// target you cannot see until you are on it is one you cannot aim for.
	emitNewGroup := func() {
		if !m.showNewGroupRow() {
			return
		}
		m.rows = append(m.rows, Row{Type: RowNewGroup})
		if newGroupMember != nil {
			m.rows = append(m.rows, Row{Type: RowWorkspace, Workspace: newGroupMember})
		}
		m.rows = append(m.rows, Row{Type: RowSpacer})
	}
	emittedNewGroup := false

	for _, key := range keys {
		if key == "" && !emittedNewGroup {
			emitNewGroup()
			emittedNewGroup = true
		}
		members := groupMembers[key]
		label := key
		if key == "" {
			label = ungroupedLabel
		}
		collapsed := m.collapsedGroups[key]
		header := Row{
			Type:        RowSectionHeader,
			Label:       label,
			IsUserGroup: true,
			Collapsed:   collapsed,
			// A section being dragged is marked, but keeps its members and its
			// collapse state: withholding them made dragging a group look like
			// collapsing it, and it left the pointer resolving against a
			// one-line stand-in for a section many lines tall.
			DragLifted: m.isDragSourceGroup(key),
		}
		if collapsed {
			header.MemberCount = len(members)
		}
		m.rows = append(m.rows, header)
		if !collapsed {
			for _, ws := range members {
				m.rows = append(m.rows, Row{Type: RowWorkspace, Workspace: ws})
			}
		}
		m.rows = append(m.rows, Row{Type: RowSpacer})
	}
	if !emittedNewGroup {
		emitNewGroup()
	}

	// Orphans section
	if len(orphans) > 0 {
		m.rows = append(m.rows, Row{Type: RowSectionHeader, Label: "orphans"})
		for _, ws := range orphans {
			m.rows = append(m.rows, Row{
				Type:      RowWorkspace,
				Workspace: ws,
			})
		}
		m.rows = append(m.rows, Row{Type: RowSpacer})
	}

	m.rows = append(m.rows, Row{Type: RowCreate})

	// Archived section (below "+ New Workspace" with a divider)
	if len(archived) > 0 {
		// Sort by ArchivedAt descending (newest first)
		sort.Slice(archived, func(i, j int) bool {
			return archived[i].ArchivedAt.After(archived[j].ArchivedAt)
		})
		m.rows = append(m.rows, Row{Type: RowSectionHeader, Label: "archived"})
		for _, ws := range archived {
			m.rows = append(m.rows, Row{
				Type:      RowWorkspace,
				Workspace: ws,
			})
		}
		m.rows = append(m.rows, Row{Type: RowSectionHeader, Label: "archived-footer"})
	}

	// Try to re-anchor the cursor to the section header it was on.
	if hadGroupCursor {
		for i, row := range m.rows {
			if row.Type == RowSectionHeader && row.IsUserGroup && labelToKey(row.Label) == prevCursorGroup {
				m.cursor = i
				break
			}
		}
	}

	// Try to re-anchor cursor to the previously selected workspace.
	if prevCursorID != "" {
		found := false
		for i, row := range m.rows {
			if (row.Type == RowWorkspace || row.Type == RowLobby) && row.Workspace != nil && string(row.Workspace.ID()) == prevCursorID {
				m.cursor = i
				found = true
				break
			}
		}
		if !found {
			// Workspace was removed — clamp index so it lands on a neighbor.
			if m.cursor >= len(m.rows) {
				m.cursor = len(m.rows) - 1
			}
			if m.cursor < 0 {
				m.cursor = 0
			}
			if len(m.rows) > 0 && !isSelectable(m.rows[m.cursor]) {
				if next := m.findSelectableRow(m.cursor, -1); next != -1 {
					m.cursor = next
				} else if next := m.findSelectableRow(m.cursor, 1); next != -1 {
					m.cursor = next
				}
			}
		}
	} else {
		// No previous workspace — just clamp.
		if m.cursor >= len(m.rows) {
			m.cursor = len(m.rows) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		if len(m.rows) > 0 && !isSelectable(m.rows[m.cursor]) {
			if next := m.findSelectableRow(m.cursor, 1); next != -1 {
				m.cursor = next
			} else if prev := m.findSelectableRow(m.cursor, -1); prev != -1 {
				m.cursor = prev
			}
		}
	}

	m.clampScrollOffset()
}

// clampScrollOffset ensures scrollOffset stays within valid bounds.
// archivedSectionStart returns the row index where the archived section begins,
// or -1 if there is no archived section.
func (m *Model) archivedSectionStart() int {
	for i, row := range m.rows {
		if row.Type == RowSectionHeader && row.Label == "archived" {
			return i
		}
	}
	return -1
}

// archivedSectionLineCount returns total display lines for the archived section.
func (m *Model) archivedSectionLineCount() int {
	start := m.archivedSectionStart()
	if start < 0 {
		return 0
	}
	total := 0
	for i := start; i < len(m.rows); i++ {
		total += m.rowLineCount(i)
	}
	return total
}

func (m *Model) clampScrollOffset() {
	archivedStart := m.archivedSectionStart()
	mainRowEnd := len(m.rows)
	if archivedStart >= 0 {
		mainRowEnd = archivedStart
	}
	mainLines := 0
	for i := 0; i < mainRowEnd; i++ {
		mainLines += m.rowLineCount(i)
	}
	archivedLines := m.archivedSectionLineCount()
	scrollableHeight := m.visibleHeight() - archivedLines
	if scrollableHeight < 1 {
		scrollableHeight = 1
	}
	maxOffset := mainLines - scrollableHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.scrollOffset > maxOffset {
		m.scrollOffset = maxOffset
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}
