package vterm

// trimScrollback keeps scrollback under MaxScrollback
func (v *VTerm) trimScrollback() {
	if len(v.Scrollback) > MaxScrollback {
		if v.syncActive {
			v.syncDeferTrim = true
			return
		}
		trimmed := len(v.Scrollback) - MaxScrollback
		v.Scrollback = v.Scrollback[len(v.Scrollback)-MaxScrollback:]
		v.shiftSelectionAfterTrim(trimmed)
	}
	// Clamp ViewOffset after trim to prevent stale offsets
	if v.ViewOffset > len(v.Scrollback) {
		v.ViewOffset = len(v.Scrollback)
	}
}

// ScreenYToAbsoluteLine converts a screen Y coordinate (0 to Height-1) to an absolute line number.
// Absolute line 0 is the first line in scrollback.
func (v *VTerm) ScreenYToAbsoluteLine(screenY int) int {
	// Total lines = scrollback + screen (respect sync snapshot if active)
	screen, scrollbackLen := v.RenderBuffers()
	screenLen := len(screen)
	totalLines := scrollbackLen + screenLen

	// The visible window starts at this absolute line
	startLine := totalLines - v.Height - v.ViewOffset
	if startLine < 0 {
		startLine = 0
	}

	return startLine + screenY
}

// AbsoluteLineToScreenY converts an absolute line number to a screen Y coordinate.
// Returns -1 if the line is not currently visible.
func (v *VTerm) AbsoluteLineToScreenY(absLine int) int {
	screen, scrollbackLen := v.RenderBuffers()
	screenLen := len(screen)
	totalLines := scrollbackLen + screenLen

	// The visible window starts at this absolute line
	startLine := totalLines - v.Height - v.ViewOffset
	if startLine < 0 {
		startLine = 0
	}

	screenY := absLine - startLine
	if screenY < 0 || screenY >= v.Height {
		return -1
	}
	return screenY
}

// ScrollView scrolls the view by delta lines (positive = up into history)
func (v *VTerm) ScrollView(delta int) {
	oldOffset := v.ViewOffset
	v.ViewOffset += delta
	maxOffset := len(v.Scrollback)
	if v.ViewOffset > maxOffset {
		v.ViewOffset = maxOffset
	}
	if v.ViewOffset < 0 {
		v.ViewOffset = 0
	}
	if v.ViewOffset != oldOffset {
		v.bumpVersion()
	}
}

// ScrollViewTo sets absolute scroll position
func (v *VTerm) ScrollViewTo(offset int) {
	oldOffset := v.ViewOffset
	v.ViewOffset = offset
	maxOffset := len(v.Scrollback)
	if v.ViewOffset > maxOffset {
		v.ViewOffset = maxOffset
	}
	if v.ViewOffset < 0 {
		v.ViewOffset = 0
	}
	if v.ViewOffset != oldOffset {
		v.bumpVersion()
	}
}

// ScrollViewToTop scrolls to oldest content
func (v *VTerm) ScrollViewToTop() {
	oldOffset := v.ViewOffset
	v.ViewOffset = len(v.Scrollback)
	if v.ViewOffset != oldOffset {
		v.bumpVersion()
	}
}

// ScrollViewToBottom returns to live view
func (v *VTerm) ScrollViewToBottom() {
	oldOffset := v.ViewOffset
	v.ViewOffset = 0
	if v.ViewOffset != oldOffset {
		v.bumpVersion()
	}
}

// IsScrolled returns true if viewing scrollback
func (v *VTerm) IsScrolled() bool {
	return v.ViewOffset > 0
}

// GetScrollInfo returns (current offset, max offset)
func (v *VTerm) GetScrollInfo() (int, int) {
	return v.ViewOffset, len(v.Scrollback)
}

// PrependScrollback parses captured scrollback content (with ANSI escapes) and
// prepends the resulting lines to the scrollback buffer. This is used to
// populate scrollback history when attaching to an existing tmux session.
// It is a no-op if data is empty.
func (v *VTerm) PrependScrollback(data []byte) {
	if len(data) == 0 {
		return
	}
	tmp := parseCaptureWithSize(data, v.Width, v.Height)
	if tmp == nil {
		return
	}
	lines := captureLines(data, tmp)
	if len(lines) == 0 {
		return
	}
	v.remapCapturedLinks(tmp, lines)
	newScrollback := make([][]Cell, 0, len(lines)+len(v.Scrollback))
	newScrollback = append(newScrollback, lines...)
	newScrollback = append(newScrollback, v.Scrollback...)
	v.Scrollback = newScrollback
	v.trimScrollback()
}

// SetScrollback replaces the scrollback buffer with parsed tmux capture-pane
// history (empty data clears scrollback) and returns the change in scrollback
// line count (newLen - oldLen) so callers tracking absolute line numbers can
// shift their anchors to stay on the same visible rows.
func (v *VTerm) SetScrollback(data []byte) int {
	oldLen := len(v.Scrollback)
	var lines [][]Cell
	if len(data) > 0 {
		if tmp := parseCaptureWithSize(data, v.Width, v.Height); tmp != nil {
			lines = captureLines(data, tmp)
			v.remapCapturedLinks(tmp, lines)
		}
	}
	if len(lines) > MaxScrollback {
		lines = lines[len(lines)-MaxScrollback:]
	}
	if lines == nil {
		v.Scrollback = v.Scrollback[:0]
	} else {
		v.Scrollback = lines
	}
	if v.ViewOffset > len(v.Scrollback) {
		v.ViewOffset = len(v.Scrollback)
	}
	if v.syncActive {
		v.syncScrollbackLen = len(v.Scrollback)
	}
	delta := len(v.Scrollback) - oldLen
	if delta != 0 {
		if v.selActive {
			v.selStartLine += delta
			v.selEndLine += delta
			if v.selStartLine < 0 && v.selEndLine < 0 {
				v.selActive = false
				v.selRect = false
			} else {
				if v.selStartLine < 0 {
					v.selStartLine = 0
					v.selStartX = 0
				}
				if v.selEndLine < 0 {
					v.selEndLine = 0
					v.selEndX = 0
				}
			}
		}
		v.renderDirtyAll = true
		v.bumpVersion()
	} else if len(data) > 0 {
		v.renderDirtyAll = true
		v.bumpVersion()
	}
	return delta
}

// isBlankLine returns true if every cell in the line is the default blank cell.
func isBlankLine(line []Cell) bool {
	for _, c := range line {
		if c.Rune != ' ' && c.Rune != 0 {
			return false
		}
	}
	return true
}
