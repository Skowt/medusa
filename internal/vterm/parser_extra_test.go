package vterm

import "testing"

func TestParserLegacyAltScreen47(t *testing.T) {
	vt := New(80, 24)

	// Enable Alt Screen using CSI ? 47 h
	vt.Write([]byte("\x1b[?47h"))
	if !vt.AltScreen {
		t.Errorf("Expected AltScreen to be true after CSI ? 47 h")
	}

	// Disable Alt Screen using CSI ? 47 l
	vt.Write([]byte("\x1b[?47l"))
	if vt.AltScreen {
		t.Errorf("Expected AltScreen to be false after CSI ? 47 l")
	}
}

func TestParserLegacyAltScreen1047(t *testing.T) {
	vt := New(80, 24)

	// Enable Alt Screen using CSI ? 1047 h
	vt.Write([]byte("\x1b[?1047h"))
	if !vt.AltScreen {
		t.Errorf("Expected AltScreen to be true after CSI ? 1047 h")
	}

	// Disable Alt Screen using CSI ? 1047 l
	vt.Write([]byte("\x1b[?1047l"))
	if vt.AltScreen {
		t.Errorf("Expected AltScreen to be false after CSI ? 1047 l")
	}
}

func TestParserIgnoresKittyKeyboardAndModifyOtherKeys(t *testing.T) {
	vt := New(40, 6)
	vt.Write([]byte("row0\r\nrow1\r\nrow2\r\n"))
	// Kitty keyboard protocol CSI = 5 ; 1 u must not trigger CSI u (restoreCursor)
	// and xterm modifyOtherKeys CSI > 4 ; 2 m must not alter SGR style.
	vt.Write([]byte("\x1b[>4;2m\x1b[=5;1u\x1b[Jrow3"))

	if vt.CursorY != 3 {
		t.Fatalf("CursorY = %d, want 3 (CSI =5;1u corrupted cursor via restoreCursor)", vt.CursorY)
	}
	for y, want := range []string{"row0", "row1", "row2", "row3"} {
		if got := lineText(vt, y); got != want {
			t.Errorf("row %d = %q, want %q", y, got, want)
		}
	}
	cell := vt.Screen[3][0]
	if cell.Style.Underline != UnderlineNone || cell.Style.Dim {
		t.Errorf("CSI >4;2m leaked into SGR style: %+v", cell.Style)
	}
}
