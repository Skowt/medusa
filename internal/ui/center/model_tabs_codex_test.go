package center

import (
	"testing"

	"github.com/Skowt/medusa/internal/data"
	appPty "github.com/Skowt/medusa/internal/pty"
)

func allSetOptions() agentTabOptions {
	return agentTabOptions{Isolated: true, AllowUnsandboxedCommands: true, PermissionMode: "plan", CodexSandbox: appPty.CodexSandboxReadOnly, CodexAuto: true, GeminiMode: appPty.GeminiModePlan}
}

func TestOptionsForCodexDropClaudeSettings(t *testing.T) {
	got := allSetOptions().forAssistant("codex")
	if got.PermissionMode != "" || got.Isolated || got.AllowUnsandboxedCommands {
		t.Errorf("Claude settings survived: %+v", got)
	}
	if got.CodexSandbox != appPty.CodexSandboxReadOnly || !got.CodexAuto {
		t.Errorf("Codex settings were lost: %+v", got)
	}
}

func TestAllAssistantsAreFullscreenAndScriptsRemainInline(t *testing.T) {
	for _, assistant := range []string{"claude", "codex", "gemini"} {
		if !isFullscreenAssistant(assistant) {
			t.Errorf("assistant %q must run in fullscreen/alt-screen mode", assistant)
		}
	}
	for _, nonAgent := range []string{"script", "vim", "viewer", ""} {
		if isFullscreenAssistant(nonAgent) {
			t.Errorf("non-agent %q must stay inline and use Medusa scrollback", nonAgent)
		}
	}
}

func TestOptionsForClaudeDropCodexSettings(t *testing.T) {
	got := allSetOptions().forAssistant("claude")
	if got.CodexSandbox != "" || got.CodexAuto || got.GeminiMode != "" {
		t.Errorf("Codex or Gemini settings survived: %+v", got)
	}
	if got.PermissionMode != "plan" || !got.Isolated {
		t.Errorf("Claude settings were lost: %+v", got)
	}
}

func TestOptionsRoundTripThroughTab(t *testing.T) {
	got := agentTabOptionsFromTab(&Tab{Assistant: "codex", CodexSandbox: appPty.CodexSandboxFullAccess, CodexAuto: true})
	if got.CodexSandbox != appPty.CodexSandboxFullAccess || !got.CodexAuto {
		t.Errorf("restart would relaunch with %+v", got)
	}
}

func TestOptionsRoundTripThroughTabInfo(t *testing.T) {
	got := agentTabOptionsFromTabInfo(data.TabInfo{Assistant: "codex", CodexSandbox: appPty.CodexSandboxReadOnly, CodexAuto: true})
	if got.CodexSandbox != appPty.CodexSandboxReadOnly || !got.CodexAuto {
		t.Errorf("restore would relaunch with %+v", got)
	}
}

func TestAgentOptionsCarriesCodexPolicies(t *testing.T) {
	got := allSetOptions().forAssistant("codex").agentOptions()
	if got.CodexSandbox != appPty.CodexSandboxReadOnly || !got.CodexAuto {
		t.Errorf("agentOptions dropped Codex policies: %+v", got)
	}
}
