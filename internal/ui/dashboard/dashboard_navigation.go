package dashboard

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/messages"
)

// isSelectable returns whether a row can be selected. Group headers are
// selectable because user-defined groups support Enter-to-toggle-collapse,
// D-to-delete, and r-to-rename; built-in section headers (archived / orphans)
// remain non-selectable.
func isSelectable(r Row) bool {
	switch r.Type {
	case RowSpacer, RowHome:
		return false
	case RowNewGroup:
		// A drop target, not a button: it only exists mid-drag, and `g` already
		// covers grouping a workspace from the keyboard.
		return false
	case RowSectionHeader:
		return r.IsUserGroup
	default:
		return true
	}
}

// findSelectableRow finds a selectable row starting from 'from' in direction 'dir'.
func (m *Model) findSelectableRow(from, dir int) int {
	if dir == 0 {
		dir = 1
	}
	for i := from; i >= 0 && i < len(m.rows); i += dir {
		if isSelectable(m.rows[i]) {
			return i
		}
	}
	return -1
}

// NextVisibleWorkspace picks the workspace to land on when the one with the
// given ID goes away: the nearest live row below it, else the nearest above.
// Only rows on screen count, so a member of a collapsed group is never chosen.
// When the workspace has no row of its own (its group is collapsed), the first
// visible live workspace is used. nil means nothing visible is left.
// alsoGone names workspaces leaving at the same time, which are skipped too.
func (m *Model) NextVisibleWorkspace(id string, alsoGone ...string) *data.Workspace {
	gone := map[string]bool{id: true}
	for _, other := range alsoGone {
		gone[other] = true
	}
	eligible := func(row Row) bool {
		ws := row.Workspace
		if row.Type != RowWorkspace || ws == nil || gone[string(ws.ID())] {
			return false
		}
		if ws.Archived() || ws.IsOrphaned() {
			return false
		}
		_, creating := m.creatingWorkspaces[string(ws.ID())]
		return !creating && !m.deletingWorkspaces[string(ws.ID())]
	}

	origin := -1
	for i, row := range m.rows {
		if row.Type == RowWorkspace && row.Workspace != nil && string(row.Workspace.ID()) == id {
			origin = i
			break
		}
	}

	for i := origin + 1; i < len(m.rows); i++ {
		if eligible(m.rows[i]) {
			return m.rows[i].Workspace
		}
	}
	for i := origin - 1; i >= 0; i-- {
		if eligible(m.rows[i]) {
			return m.rows[i].Workspace
		}
	}
	return nil
}

// moveCursor moves the cursor by delta, skipping non-selectable rows
func (m *Model) moveCursor(delta int) {
	if len(m.rows) == 0 {
		return
	}

	steps := delta
	if steps < 0 {
		steps = -steps
	}
	direction := 1
	if delta < 0 {
		direction = -1
	}

	for step := 0; step < steps; step++ {
		next := m.findSelectableRow(m.cursor+direction, direction)
		if next == -1 {
			break
		}
		m.cursor = next
	}
}

// rowLineCount returns how many display lines a row takes
func (m *Model) rowLineCount(idx int) int {
	if idx < 0 || idx >= len(m.rows) {
		return 1
	}
	switch m.rows[idx].Type {
	case RowWorkspace:
		ws := m.rows[idx].Workspace
		if ws == nil {
			return 2
		}
		if ws.Archived() {
			return 1
		}
		if ws.IsOrphaned() {
			return 2
		}
		return m.activeRowLineCount(ws, idx == m.cursor)
	case RowSectionHeader:
		if m.rows[idx].Label == "archived" || m.rows[idx].Label == "archived-footer" {
			return 2
		}
		return 1
	case RowHome:
		return 2 // title + separator line
	default:
		return 1
	}
}

// activeRowLineCount returns the display-line count of an active workspace row.
// It mirrors renderWorkspaceRow exactly by reusing nameChunks and the same
// selection conditions, so scroll math and hit-testing never disagree.
func (m *Model) activeRowLineCount(ws *data.Workspace, selected bool) int {
	contentWidth := m.width - 3
	if contentWidth < 1 {
		contentWidth = 1
	}
	lines := len(m.nameChunks(ws, selected, contentWidth)) // name (1 if unselected)
	lines++                                                // metadata
	if selected && len(ws.Repos) >= 2 {
		lines++ // repo list
	}
	if selected {
		lines++ // footer
	}
	return lines
}

// rowAreaHeight returns the height of the scrollable row region in content
// coordinates. Hit-testing and drag auto-scroll both need it, and they have to
// agree: a drag that auto-scrolls on a different edge than the one hit-testing
// stops at would carry a row into a band where nothing is droppable.
func (m *Model) rowAreaHeight() (int, bool) {
	innerHeight := m.height - 2
	if innerHeight <= 0 {
		return 0, false
	}
	height := innerHeight - m.toolbarHeight() - m.helpLineCount()
	if height < 1 {
		height = 1
	}
	return height, true
}

// rowAreaHit converts screen coordinates into the row area's content Y, along
// with the area's height, or reports false for a point outside it. Row
// hit-testing and the group drag share it so they cannot disagree on where the
// droppable region ends.
func (m *Model) rowAreaHit(screenX, screenY int) (int, int, bool) {
	borderTop := 1
	borderLeft := 1
	borderRight := 1
	paddingLeft := 0
	paddingRight := 1

	contentX := screenX - borderLeft - paddingLeft
	contentY := screenY - borderTop

	contentWidth := m.width - (borderLeft + borderRight + paddingLeft + paddingRight)
	rowAreaHeight, ok := m.rowAreaHeight()
	if contentWidth <= 0 || !ok {
		return 0, 0, false
	}
	if contentX < 0 || contentX >= contentWidth {
		return 0, 0, false
	}
	if contentY < 0 || contentY >= rowAreaHeight {
		return 0, 0, false
	}
	return contentY, rowAreaHeight, true
}

func (m *Model) rowIndexAt(screenX, screenY int) (int, int, bool) {
	rowY, rowAreaHeight, ok := m.rowAreaHit(screenX, screenY)
	if !ok {
		return -1, 0, false
	}

	archivedStart := m.archivedSectionStart()
	archivedLines := m.archivedSectionLineCount()
	mainRowEnd := len(m.rows)
	if archivedStart >= 0 {
		mainRowEnd = archivedStart
	}

	// Check main (scrollable) rows
	line := 0
	mainVisibleHeight := rowAreaHeight - archivedLines
	if mainVisibleHeight < 1 {
		mainVisibleHeight = 1
	}
	for i := 0; i < mainRowEnd; i++ {
		rowLines := m.rowLineCount(i)
		if line+rowLines <= m.scrollOffset {
			line += rowLines
			continue
		}
		visLine := line - m.scrollOffset
		if visLine >= mainVisibleHeight {
			break
		}
		if rowY >= visLine && rowY < visLine+rowLines {
			return i, rowY - visLine, true
		}
		line += rowLines
	}

	// Check archived rows (pinned to bottom)
	if archivedStart >= 0 {
		archivedY := rowAreaHeight - archivedLines
		aLine := archivedY
		for i := archivedStart; i < len(m.rows); i++ {
			rowLines := m.rowLineCount(i)
			if rowY >= aLine && rowY < aLine+rowLines {
				return i, rowY - aLine, true
			}
			aLine += rowLines
		}
	}

	return -1, 0, false
}

// previewCurrentRow returns a command to preview the currently selected row.
func (m *Model) previewCurrentRow() tea.Cmd {
	if m.toolbarFocused {
		return func() tea.Msg { return messages.ShowWelcome{} }
	}

	if m.cursor >= len(m.rows) {
		return nil
	}

	row := m.rows[m.cursor]
	switch row.Type {
	case RowHome:
		return func() tea.Msg { return messages.ShowWelcome{} }
	case RowWorkspace:
		if row.Workspace != nil && row.Workspace.IsOrphaned() {
			return func() tea.Msg { return messages.ShowWelcome{} }
		}
		return func() tea.Msg {
			return messages.WorkspacePreviewed{
				Workspace: row.Workspace,
			}
		}
	case RowLobby:
		ws := row.Workspace
		return func() tea.Msg { return messages.WorkspacePreviewed{Workspace: ws} }
	case RowCreate:
		return func() tea.Msg { return messages.ShowWelcome{} }
	}

	return nil
}

// handleEnter handles the enter key
func (m *Model) handleEnter() tea.Cmd {
	return m.activateRow(false)
}

// handleClick handles a mouse click on a row
func (m *Model) handleClick() tea.Cmd {
	return m.activateRow(true)
}

// activateRow activates the row at the cursor. viaClick indicates whether
// the activation was triggered by a mouse click (affects focus behavior).
func (m *Model) activateRow(viaClick bool) tea.Cmd {
	if m.cursor >= len(m.rows) {
		return nil
	}

	row := m.rows[m.cursor]
	switch row.Type {
	case RowHome:
		return func() tea.Msg { return messages.ShowWelcome{} }
	case RowWorkspace:
		if row.Workspace != nil && row.Workspace.IsOrphaned() {
			ws := row.Workspace
			return func() tea.Msg {
				return messages.ShowDeleteWorkspaceDialog{Workspace: ws}
			}
		}
		if row.Workspace != nil && row.Workspace.Archived() {
			ws := row.Workspace
			return func() tea.Msg {
				return messages.ShowArchivedWorkspaceDialog{Workspace: ws}
			}
		}
		ws := row.Workspace
		return func() tea.Msg {
			return messages.WorkspaceActivated{
				Workspace: ws,
				ViaClick:  viaClick,
			}
		}
	case RowLobby:
		ws := row.Workspace
		return func() tea.Msg {
			return messages.WorkspaceActivated{Workspace: ws, ViaClick: viaClick}
		}
	case RowCreate:
		return func() tea.Msg {
			return messages.ShowCreateWorkspaceDialog{}
		}
	case RowSectionHeader:
		if row.IsUserGroup {
			label := labelToKey(row.Label)
			return func() tea.Msg {
				return messages.ToggleGroupCollapse{Label: label}
			}
		}
	}

	return nil
}

// handleDelete handles the delete key
func (m *Model) handleDelete() tea.Cmd {
	if m.cursor >= len(m.rows) {
		return nil
	}

	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil {
		ws := row.Workspace
		// Archived or orphaned workspaces get permanently deleted
		if ws.Archived() || ws.IsOrphaned() {
			return func() tea.Msg {
				return messages.ShowDeleteWorkspaceDialog{Workspace: ws}
			}
		}
		// Active workspaces get archived first
		return func() tea.Msg {
			return messages.ShowArchiveWorkspaceDialog{Workspace: ws}
		}
	}

	if row.Type == RowSectionHeader && row.IsUserGroup {
		if row.Label == ungroupedLabel {
			return nil // Can't delete the Ungrouped pseudo-group.
		}
		return func() tea.Msg {
			return messages.ShowDeleteGroupDialog{Label: row.Label}
		}
	}

	return nil
}

// handleSetProfile opens the profile dialog for the current workspace
func (m *Model) handleSetProfile() tea.Cmd {
	if m.cursor >= len(m.rows) {
		return nil
	}

	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil {
		// Check if workspace has an active session
		wsID := string(row.Workspace.ID())
		if m.activeWorkspaceIDs[wsID] {
			return func() tea.Msg {
				return messages.Toast{
					Message: "Cannot change profile while workspace has active sessions",
					Level:   messages.ToastError,
				}
			}
		}
		ws := row.Workspace
		return func() tea.Msg {
			return messages.ShowSetWorkspaceProfileDialog{Workspace: ws}
		}
	}
	return nil
}

// handleToggleStatus cycles the status of the currently selected workspace.
func (m *Model) handleToggleStatus() tea.Cmd {
	if m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil {
		ws := row.Workspace
		next := data.NextStatus(ws.Status)
		return func() tea.Msg {
			return messages.SetWorkspaceStatus{Workspace: ws, Status: next}
		}
	}
	return nil
}

// handleRename requests renaming the currently selected workspace.
func (m *Model) handleRename() tea.Cmd {
	if m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil {
		return func() tea.Msg {
			return messages.ShowRenameWorkspaceDialog{
				Workspace: row.Workspace,
			}
		}
	}
	if row.Type == RowSectionHeader && row.IsUserGroup {
		if row.Label == ungroupedLabel {
			return nil // Ungrouped is not a real label; renaming means tagging workspaces individually.
		}
		return func() tea.Msg {
			return messages.ShowRenameGroupDialog{Label: row.Label}
		}
	}
	return nil
}

// handleSetGroup opens the group-label input dialog for the current workspace.
func (m *Model) handleSetGroup() tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil {
		ws := row.Workspace
		return func() tea.Msg {
			return messages.ShowSetWorkspaceGroupDialog{Workspace: ws}
		}
	}
	return nil
}

// handleDuplicate triggers duplication of the currently selected workspace.
func (m *Model) handleDuplicate() tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.Type == RowWorkspace && row.Workspace != nil && !row.Workspace.Archived() && !row.Workspace.IsOrphaned() {
		ws := row.Workspace
		return func() tea.Msg {
			return messages.DuplicateWorkspace{Workspace: ws}
		}
	}
	return nil
}

// handleToggleCollapse toggles collapse state for the group header at the cursor.
func (m *Model) handleToggleCollapse() tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	row := m.rows[m.cursor]
	if row.Type == RowSectionHeader && row.IsUserGroup {
		label := labelToKey(row.Label)
		return func() tea.Msg {
			return messages.ToggleGroupCollapse{Label: label}
		}
	}
	return nil
}
