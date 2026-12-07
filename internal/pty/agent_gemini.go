package pty

import (
	"github.com/Skowt/medusa/internal/config"
	hookspkg "github.com/Skowt/medusa/internal/hooks"
	"github.com/Skowt/medusa/internal/logging"
	"github.com/Skowt/medusa/internal/shellutil"
)

// Gemini tabs run Google's Antigravity CLI, agy. These are the values its
// --mode flag accepts.
const (
	GeminiModeAuto        = "auto"
	GeminiModeAcceptEdits = "accept-edits"
	GeminiModePlan        = "plan"
)

// geminiModes gates what reaches the command line. The value rides in from
// persisted settings, and an unknown --mode is a usage error that would drop
// the tab to a bare shell, so anything unrecognised is left off instead.
var geminiModes = map[string]bool{
	GeminiModeAuto:        true,
	GeminiModeAcceptEdits: true,
	GeminiModePlan:        true,
}

// IsGeminiMode reports whether agy accepts a --mode value.
func IsGeminiMode(mode string) bool {
	return geminiModes[mode]
}

// geminiEnv is set on every Gemini launch, a restart or resume included.
//
// AGY_CLI_FORCE_FILE_TOKEN_STORAGE is what keeps one profile's Google account
// out of another's. By default agy stores its sign-in in a single macOS
// keychain item (service "gemini", account "antigravity") and reads it first,
// whatever --gemini_dir says, so a Work tab silently ran as the personal
// account the Default tab had signed in with. Forced file storage skips the
// keychain on read and write alike ("Using file-based token storage because
// AGY_CLI_FORCE_FILE_TOKEN_STORAGE is set" in agy's log), so each profile
// signs in once and keeps its token in its own Gemini home. It must never be
// left off a launch: one launch without it reads the shared item again.
//
// AGY_CLI_OSC7501 turns on agy's OSC 7501 status reports, which Medusa reads
// for the approvals and cancellations its hooks never report (see
// hooks.StatusEvent). agy only reports to a terminal that answers its support
// query, and tmux answers none, so it is forced on. The brief form keeps the
// pending command and question text out of the stream: Medusa only needs the
// state.
const geminiEnv = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 AGY_CLI_OSC7501=on AGY_CLI_OSC7501_MESSAGES=brief"

// geminiAltScreenSettings forces agy into its alternate-screen TUI for the
// session without mutating the profile's settings.json. Inline mode leaves
// scrollback split between agy, tmux, and Medusa; alternate screen lets agy
// own its viewport and scrollback cleanly, matching Claude and Codex tabs.
const geminiAltScreenSettings = `{"altScreenMode":"always"}`

// geminiSessionArgs resumes the conversation a tab last reported, if agy still
// has it. agy mints its own conversation ids, so a tab learns its id from the
// SessionStart hook, which fires with the first prompt; before then, or after
// the conversation file is gone, there is nothing to resume and a fresh
// conversation is the only correct answer.
func geminiSessionArgs(geminiHome string, opts AgentOptions) string {
	if !opts.Resume || opts.ClaudeSessionID == "" {
		return ""
	}
	if !config.GeminiConversationExists(geminiHome, opts.ClaudeSessionID) {
		logging.Info("No Gemini conversation %s in %s; starting a fresh one", opts.ClaudeSessionID, geminiHome)
		return ""
	}
	return " --conversation " + shellutil.Quote(opts.ClaudeSessionID)
}

// geminiStatusWatch returns the command that pipes the pane's output into the
// status reader, run in the pane just before agy starts. It is part of the
// pane command rather than something the TUI sets up afterwards so that every
// way a Gemini tab starts — a new tab, a restart, a restore, a `medusa ws new`
// with no TUI running — gets it. -o makes it a no-op when the pane already has
// a pipe, and $TMUX_PANE names the pane from inside it. pipe-pane runs its
// command in the server's environment, so the session name travels as a flag.
//
// It returns "" without an emit binary, leaving the tab on hooks alone.
func geminiStatusWatch(emitBin, hooksDir, sessionName string) string {
	if emitBin == "" || hooksDir == "" {
		return ""
	}
	reader := shellutil.Quote(emitBin) + " -osc7501" +
		" -socket " + shellutil.Quote(hookspkg.SocketPath(hooksDir)) +
		" -session " + shellutil.Quote(sessionName)
	return `tmux pipe-pane -o -O -t "$TMUX_PANE" ` + shellutil.Quote(reader) + " >/dev/null 2>&1; "
}

// buildGeminiCommand assembles the shell command for a Gemini tab.
// --gemini_dir is what makes the tab profile-scoped: agy reads its settings,
// trust list, hooks, plugins and conversations from there, so it is passed on
// every launch, including a resume, whose id only exists in the home that
// recorded it. (agy also reads ANTIGRAVITY_GEMINI_DIR, but its subcommands do
// not honour it, so the flag is the dependable form.)
func buildGeminiCommand(command, sessionName, geminiHome, statusWatch string, opts AgentOptions) string {
	cmd := statusWatch + geminiEnv + " MEDUSA_SESSION_NAME=" + shellutil.Quote(sessionName) + " " + command
	if geminiHome != "" {
		cmd += " --gemini_dir=" + shellutil.Quote(geminiHome)
	}
	cmd += " --settings " + shellutil.Quote(geminiAltScreenSettings)
	if geminiModes[opts.GeminiMode] {
		cmd += " --mode " + opts.GeminiMode
	} else if opts.GeminiMode != "" {
		logging.Warn("Ignoring unknown Gemini mode %q", opts.GeminiMode)
	}
	cmd += geminiSessionArgs(geminiHome, opts)
	return cmd + geminiInitialPromptArg(opts)
}

// geminiInitialPromptArg passes a fresh tab's first prompt. agy has no
// positional prompt, so it goes to -i (--prompt-interactive), which runs it
// and keeps the session open, exactly as the positional prompt does for the
// other assistants.
func geminiInitialPromptArg(opts AgentOptions) string {
	if opts.InitialPromptFile == "" || opts.Resume {
		return ""
	}
	file := shellutil.Quote(opts.InitialPromptFile)
	return ` -i "$(cat ` + file + `; rm -f ` + file + `)"`
}

// prepareGeminiHome creates a profile's Gemini home, trusts the worktree and
// injects the activity hooks. Every step is best-effort: a Gemini tab that
// starts without them loses activity tracking or asks to trust its folder,
// which is a lesser failure than not starting at all.
func prepareGeminiHome(geminiHome, workspaceRoot, hooksDir, emitBin string) {
	if geminiHome == "" {
		return
	}
	if err := config.EnsureGeminiHome(geminiHome); err != nil {
		logging.Warn("Could not prepare Gemini home %s: %v", geminiHome, err)
		return
	}
	if err := config.InjectGeminiTrustedDirectory(geminiHome, workspaceRoot); err != nil {
		logging.Warn("Could not trust %s for Gemini: %v", workspaceRoot, err)
	}
	if err := config.InjectGeminiHooks(geminiHome, hooksDir, emitBin); err != nil {
		logging.Warn("Could not inject Gemini hooks into %s: %v", geminiHome, err)
	}
}
