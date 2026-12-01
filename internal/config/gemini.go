package config

import (
	"fmt"
	"os"
	"path/filepath"

	hookspkg "github.com/Skowt/medusa/internal/hooks"
)

// GeminiHomeSubdir is the per-profile directory a Gemini tab's Antigravity CLI
// (agy) treats as its ~/.gemini, via the --gemini_dir flag. agy keeps its
// settings, worktree trust, hooks, plugins, MCP config and conversations under
// that one directory, so giving each profile its own is what makes a Gemini
// tab profile-scoped the way CLAUDE_CONFIG_DIR makes a Claude tab.
//
// The sign-in only stays inside it because every launch forces agy's file
// token storage (see pty.geminiEnv): by default agy keeps its token in one
// macOS keychain item that no directory can scope.
const GeminiHomeSubdir = "gemini"

// geminiHookName is the top-level key Medusa owns in hooks.json. agy's
// hooks.json is a map of named hooks, each holding its own events, so owning
// one name is enough to replace Medusa's rules wholesale without touching any
// the user wrote.
const geminiHookName = "medusa"

// geminiHookShimName is the launcher every Gemini hook rule points at.
const geminiHookShimName = "medusa-hook.sh"

// geminiHookTimeoutSec bounds one hook invocation, in seconds. agy treats a
// PreToolUse hook that times out as a failure and blocks the tool call, so the
// shim returns at once and this is only a backstop (see writeGeminiHookShim).
const geminiHookTimeoutSec = 10

// GeminiHomeDir returns the directory a profile's Gemini tabs pass to
// --gemini_dir.
func GeminiHomeDir(profilesRoot, profile string) string {
	if profile == "" {
		return ""
	}
	return filepath.Join(profilesRoot, profile, GeminiHomeSubdir)
}

// EnsureGeminiHome creates a profile's Gemini home. Nothing is copied from the
// user's ~/.gemini: a fresh home is what keeps one profile's rules, plugins and
// MCP servers out of another's. agy runs its own first-run setup (colour
// scheme, terms of service) the first time a profile opens a Gemini tab.
func EnsureGeminiHome(geminiHome string) error {
	if geminiHome == "" {
		return fmt.Errorf("gemini home is required")
	}
	return os.MkdirAll(geminiHome, 0700)
}

// geminiSettingsPath is agy's own settings file inside a Gemini home.
func geminiSettingsPath(geminiHome string) string {
	return filepath.Join(geminiHome, "antigravity-cli", "settings.json")
}

// geminiHooksPath is where agy reads user-level hooks inside a Gemini home.
func geminiHooksPath(geminiHome string) string {
	return filepath.Join(geminiHome, "config", "hooks.json")
}

// GeminiConversationExists reports whether a Gemini home holds the saved
// conversation id, which agy stores as antigravity-cli/conversations/<id>.db.
func GeminiConversationExists(geminiHome, conversationID string) bool {
	if geminiHome == "" || conversationID == "" || filepath.Base(conversationID) != conversationID {
		return false
	}
	info, err := os.Stat(filepath.Join(geminiHome, "antigravity-cli", "conversations", conversationID+".db"))
	return err == nil && info.Mode().IsRegular()
}

// InjectGeminiTrustedDirectory pre-trusts a worktree for agy. agy asks "Do you
// trust the contents of this project?" before it does anything in a folder it
// has not seen, which for Medusa is every fresh worktree; the answer is stored
// as trustedWorkspaces in antigravity-cli/settings.json. agy writes that file
// too (the colour scheme lands there), so it is read and merged, never
// replaced, and a root already present is left alone.
func InjectGeminiTrustedDirectory(geminiHome, root string) error {
	if geminiHome == "" || root == "" {
		return fmt.Errorf("gemini home and workspace root are required")
	}
	return readModifyWriteJSON(geminiSettingsPath(geminiHome), func(settings map[string]any) {
		existing, _ := settings["trustedWorkspaces"].([]any)
		for _, v := range existing {
			if s, ok := v.(string); ok && s == root {
				return
			}
		}
		settings["trustedWorkspaces"] = append(existing, root)
	})
}

// geminiHookEvents maps the agy lifecycle events Medusa listens to onto the
// Medusa event each one is reported as. agy's events are its own (it has no
// UserPromptSubmit, Notification or PermissionRequest), so the mapping is where
// they are translated into the vocabulary the activity state machine speaks:
//
//   - PreInvocation runs before every model call, the first of which is the
//     turn starting, so it is the busy signal UserPromptSubmit is for Claude.
//   - PreToolUse carries the question tool (ask_question) as well as real
//     work; hooks.IsQuestionTool tells them apart.
//   - Stop carries fullyIdle, which medusa-hook-emit turns into the
//     outstanding-work count.
//
// PostInvocation is left out: it fires just before Stop and says nothing Stop
// does not. Approvals and interrupts reach Medusa through the terminal status
// stream instead (see pty.geminiStatusWatch), since agy runs no hook while a
// permission prompt is on screen and none when a turn is cancelled.
var geminiHookEvents = []struct {
	agy, medusa string
	tool        bool // a tool event, which agy groups under a matcher
}{
	{agy: "SessionStart", medusa: "SessionStart"},
	{agy: "PreInvocation", medusa: "UserPromptSubmit"},
	{agy: "PreToolUse", medusa: "PreToolUse", tool: true},
	{agy: "PostToolUse", medusa: "PostToolUse", tool: true},
	{agy: "Stop", medusa: "Stop"},
}

// geminiHookShimPath returns where the launcher lives in a Gemini home.
func geminiHookShimPath(geminiHome string) string {
	return filepath.Join(geminiHome, geminiHookShimName)
}

// writeGeminiHookShim writes the launcher every Gemini hook rule invokes and
// returns its path, or "" when there is no emit binary to launch.
//
// Two properties of agy make this shim different from Codex's:
//
//  1. Anything on stdout is a decision. A PreToolUse hook that prints even {}
//     is read as an empty decision, and agy *denies* the tool call. The emitter
//     never writes stdout, and the shim sends everything it runs to /dev/null.
//  2. A hook that fails or times out blocks the tool call it was asked about.
//     So the shim does not wait for the socket at all: it hands stdin to the
//     emitter in the background and exits 0 at once. fd 3 carries stdin across
//     the "&", because sh gives an asynchronous command /dev/null otherwise.
func writeGeminiHookShim(geminiHome, sock, emitBin string) string {
	if geminiHome == "" || emitBin == "" {
		return ""
	}
	script := "#!/bin/sh\n" +
		"# Managed by Medusa — rewritten on every launch. Edits will be lost.\n" +
		"# agy reads any stdout as a decision and blocks a tool call whose hook\n" +
		"# fails or times out, so this prints nothing and returns at once.\n" +
		"[ -n \"$MEDUSA_SESSION_NAME\" ] || exit 0\n" +
		"BIN=" + shellQuote(emitBin) + "\n" +
		"SOCK=" + shellQuote(sock) + "\n" +
		"[ -x \"$BIN\" ] || exit 0\n" +
		"exec 3<&0\n" +
		"\"$BIN\" -socket \"$SOCK\" \"$@\" <&3 >/dev/null 2>&1 3<&- &\n" +
		"exit 0\n"
	path := geminiHookShimPath(geminiHome)
	if err := atomicWriteFile(path, []byte(script), 0700); err != nil {
		return ""
	}
	return path
}

// InjectGeminiHooks writes Medusa's activity hooks into a Gemini home's
// config/hooks.json under the one name Medusa owns, replacing whatever an
// earlier launch put there. agy runs user-level hooks without asking for trust
// first, so unlike Codex there is no one-time gesture.
//
// Hooks run with the hooks.json directory as their cwd and inherit the agent's
// environment, so MEDUSA_SESSION_NAME reaches the shim the same way it does for
// the other assistants.
func InjectGeminiHooks(geminiHome, hooksDir, emitBin string) error {
	if geminiHome == "" {
		return fmt.Errorf("gemini home is required")
	}
	sock := hookspkg.SocketPath(hooksDir)
	builder := hookCommandBuilder{sock: sock, emitBin: emitBin}
	shim := writeGeminiHookShim(geminiHome, sock, emitBin)

	// Without an emit binary the rules fall back to the legacy shell pipeline,
	// which writes nothing to stdout and bounds itself with nc -w 2.
	command := func(event string) string {
		if shim == "" {
			return builder.command(event)
		}
		return shellQuote(shim) + " -event " + event
	}

	spec := map[string]any{}
	for _, e := range geminiHookEvents {
		handler := map[string]any{
			"type":    "command",
			"command": command(e.medusa),
			"timeout": geminiHookTimeoutSec,
		}
		if e.tool {
			spec[e.agy] = []any{map[string]any{"matcher": "*", "hooks": []any{handler}}}
		} else {
			spec[e.agy] = []any{handler}
		}
	}
	return readModifyWriteJSON(geminiHooksPath(geminiHome), func(root map[string]any) {
		root[geminiHookName] = spec
	})
}
