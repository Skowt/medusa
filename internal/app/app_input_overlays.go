package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Skowt/medusa/internal/ui/common"
)

// routeOverlayInput sends msg to any visible overlay and returns handled=true
// if the overlay consumed the message (blocking further processing).
// Accumulated commands are appended to *cmds.
func (a *App) routeOverlayInput(msg tea.Msg, cmds *[]tea.Cmd) bool {
	// Handle toast updates
	if _, ok := msg.(common.ToastDismissed); ok {
		newToast, cmd := a.toast.Update(msg)
		a.toast = newToast
		*cmds = append(*cmds, cmd)
	}

	// Block input while creation overlay is visible
	if a.creationOverlay != nil && a.creationOverlay.Visible() {
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle dialog input if visible
	if a.dialog != nil && a.dialog.Visible() {
		newDialog, cmd := a.dialog.Update(msg)
		a.dialog = newDialog
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.PasteMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle file picker if visible
	if a.filePicker != nil && a.filePicker.Visible() {
		newPicker, cmd := a.filePicker.Update(msg)
		a.filePicker = newPicker
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.PasteMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle settings dialog if visible
	if a.settingsDialog != nil && a.settingsDialog.Visible() {
		newSettings, cmd := a.settingsDialog.Update(msg)
		a.settingsDialog = newSettings
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle theme dialog if visible
	if a.themeDialog != nil && a.themeDialog.Visible() {
		newTheme, cmd := a.themeDialog.Update(msg)
		a.themeDialog = newTheme
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle sound picker if visible
	if a.soundPicker != nil && a.soundPicker.Visible() {
		newPicker, cmd := a.soundPicker.Update(msg)
		a.soundPicker = newPicker
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle IDE picker if visible
	if a.idePicker != nil && a.idePicker.Visible() {
		newPicker, cmd := a.idePicker.Update(msg)
		a.idePicker = newPicker
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	// Handle profile manager if visible
	if a.profileManager != nil && a.profileManager.Visible() {
		newManager, cmd := a.profileManager.Update(msg)
		a.profileManager = newManager
		if cmd != nil {
			*cmds = append(*cmds, cmd)
		}
		if _, ok := msg.(tea.KeyPressMsg); ok {
			return true
		}
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return true
		}
	}

	return false
}

// routeHelpOverlayInput gives the help overlay the input it owns while it is
// showing: keys, the wheel, and left clicks (a click outside it closes it).
// handled is false for anything else, which carries on through normal routing.
func (a *App) routeHelpOverlayInput(msg tea.Msg) (tea.Cmd, bool) {
	if !a.helpOverlay.Visible() {
		return nil, false
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		var cmd tea.Cmd
		a.helpOverlay, _, cmd = a.helpOverlay.Update(msg)
		return cmd, true
	case tea.MouseWheelMsg:
		a.helpOverlay, _, _ = a.helpOverlay.Update(msg)
		return nil, true
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return nil, false
		}
		// First check if clicking on a link inside the dialog
		var cmd tea.Cmd
		a.helpOverlay, _, cmd = a.helpOverlay.Update(msg)
		if cmd != nil {
			return cmd, true
		}
		if !a.helpOverlay.ContainsClick(msg.X, msg.Y) {
			a.helpOverlay.Hide()
		}
		return nil, true
	}
	return nil, false
}
