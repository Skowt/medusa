package center

import (
	"testing"

	"github.com/Skowt/medusa/internal/data"
	appPty "github.com/Skowt/medusa/internal/pty"
)

// agy takes neither Claude's flags nor Codex's, and Fullscreen in particular
// would forward the mouse to an inline renderer that never asked for it.
func TestOptionsForGeminiKeepOnlyItsMode(t *testing.T) {
	opts := allSetOptions()
	opts.LaunchSessionName = "medusa-old"
	got := opts.forAssistant("gemini")
	want := agentTabOptions{GeminiMode: appPty.GeminiModePlan, LaunchSessionName: "medusa-old"}
	if got != want {
		t.Errorf("forAssistant(gemini) = %+v, want %+v", got, want)
	}
	if agentPaintsFrames("gemini", got.Fullscreen) {
		t.Error("inline Gemini must use medusa's scrollback")
	}
}

func TestOptionsForCodexDropGeminiMode(t *testing.T) {
	if got := allSetOptions().forAssistant("codex"); got.GeminiMode != "" {
		t.Errorf("Gemini mode survived on a Codex tab: %+v", got)
	}
}

// Restart and restore relaunch a Gemini tab the way it was started.
func TestGeminiModeRoundTrips(t *testing.T) {
	if got := agentTabOptionsFromTab(&Tab{Assistant: "gemini", GeminiMode: appPty.GeminiModeAcceptEdits}); got.GeminiMode != appPty.GeminiModeAcceptEdits {
		t.Errorf("restart would relaunch with %+v", got)
	}
	if got := agentTabOptionsFromTabInfo(data.TabInfo{Assistant: "gemini", GeminiMode: appPty.GeminiModePlan}); got.GeminiMode != appPty.GeminiModePlan {
		t.Errorf("restore would relaunch with %+v", got)
	}
	if got := allSetOptions().forAssistant("gemini").agentOptions(); got.GeminiMode != appPty.GeminiModePlan {
		t.Errorf("agentOptions dropped the Gemini mode: %+v", got)
	}
}
