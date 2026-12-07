package tmux

import (
	"fmt"
	"strings"

	"github.com/Skowt/medusa/internal/shellutil"
)

// ClientTerm is the TERM medusa's tmux client attaches with; it must match the
// TERM set in internal/pty.NewWithSize, since terminal-features below is keyed
// by terminal name.
const ClientTerm = "xterm-256color"

// DefaultHistoryLimit is the scrollback depth configured on tmux sessions
// created by medusa, matching vterm.MaxScrollback so tmux retains the full
// history medusa can display.
const DefaultHistoryLimit = 10000

func ClientCommand(sessionName, workDir, command string) string {
	return ClientCommandWithOptions(sessionName, workDir, command, DefaultOptions())
}

func ClientCommandWithOptions(sessionName, workDir, command string, opts Options) string {
	return clientCommand(sessionName, workDir, command, opts, SessionTags{})
}

func ClientCommandWithTags(sessionName, workDir, command string, opts Options, tags SessionTags) string {
	return clientCommand(sessionName, workDir, command, opts, tags)
}

func clientCommand(sessionName, workDir, command string, opts Options, tags SessionTags) string {
	base := tmuxBase(opts)
	session := shellutil.Quote(sessionName)
	dir := shellutil.Quote(workDir)
	cmd := shellutil.Quote(command)

	// Set history-limit globally before creating the session so the new pane
	// inherits it at creation time, then atomically create-or-attach.
	create := fmt.Sprintf("%s set-option -g history-limit %d \\; new-session -Ads %s -c %s sh -lc %s",
		base, DefaultHistoryLimit, session, dir, cmd)

	settings := sessionSettings(base, session, opts, tags)

	// Use attach -d to detach other clients (handles multi-instance gracefully)
	attach := fmt.Sprintf("%s attach -dt %s", base, session)

	return fmt.Sprintf("%s && %s%s", create, settings, attach)
}

// sessionSettings returns the batched tmux set-option command that makes a
// session behave as a medusa tab, terminated by "; ". Running all options in
// a single tmux invocation avoids spawning a dozen processes on every attach,
// and it is shared with StartDetachedSession so CLI-started sessions match
// TUI-started ones.
func sessionSettings(base, session string, opts Options, tags SessionTags) string {
	cmds := []string{
		// Disable tmux prefix for this session only (not global) to make it transparent.
		fmt.Sprintf("set-option -t %s prefix None", session),
		fmt.Sprintf("set-option -t %s prefix2 None", session),
	}
	if opts.HideStatus {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s status off", session))
	}
	if tags.Fullscreen {
		// Fullscreen/alt-screen agents own the mouse; tmux must forward events to them.
		cmds = append(cmds, fmt.Sprintf("set-option -t %s mouse on", session))
	} else if opts.DisableMouse {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s mouse off", session))
	}
	if opts.DefaultTerminal != "" {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s default-terminal %s", session, shellutil.Quote(opts.DefaultTerminal)))
	}
	// Ensure activity timestamps update for window_activity-based tracking.
	cmds = append(cmds, fmt.Sprintf("set-option -t %s -w monitor-activity on", session))
	// Server options use -q so an older tmux that lacks an option does not
	// abort the rest of the chain.
	cmds = append(cmds,
		"set-option -sq focus-events on",
		fmt.Sprintf("set-option -sq %s %s",
			shellutil.Quote(fmt.Sprintf("terminal-features[%d]", clientFeaturesIndex)),
			shellutil.Quote(clientFeatures)),
	)
	cmds = appendSessionTagCmds(cmds, session, tags)

	return fmt.Sprintf("%s %s 2>/dev/null; ", base, strings.Join(cmds, ` \; `))
}

// clientFeatures is what medusa's vterm -- the terminal this client really
// is -- can draw, declared to tmux so it forwards each one instead of dropping
// or downgrading it:
//
//   - hyperlinks: OSC 8. Without it tmux strips the URI and passes on only the
//     link text, leaving the outer terminal to guess a URL from that text (an
//     MR link like services/protos!1638 became http://services/protos!1638).
//   - RGB: 24-bit color. Without it tmux quantises truecolor to the 256-color
//     cube; tmux grants it only when the client's own environment happens to
//     carry COLORTERM=truecolor.
//   - usstyle: curly, dotted, dashed and double underlines.
//   - strikethrough.
//
// tmux keys these by terminal name and learns nothing about medusa's vterm
// from terminfo: TERM is xterm-256color (ClientTerm), whose entry says nothing
// about any of them, and whatever tmux did find came from the outer terminal's
// terminfo through an inherited TERMINFO_DIRS -- iTerm2's, say, which describes
// iTerm2 rather than the vterm actually parsing the bytes.
const clientFeatures = ClientTerm + ":hyperlinks:RGB:usstyle:strikethrough"

// clientFeaturesIndex is the terminal-features slot medusa owns. Writing a
// fixed slot is idempotent, which an append is not: this runs on every attach
// against a server-wide array, and a check-then-append raced when several tabs
// attached at once, leaving duplicate entries behind.
const clientFeaturesIndex = 77

func appendSessionTagCmds(cmds []string, session string, tags SessionTags) []string {
	if tags.WorkspaceID == "" && tags.TabID == "" && tags.Type == "" && tags.Assistant == "" && tags.CreatedAt == 0 && !tags.Fullscreen {
		return cmds
	}
	cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa 1", session))
	if tags.WorkspaceID != "" {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_workspace %s", session, shellutil.Quote(tags.WorkspaceID)))
	}
	if tags.TabID != "" {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_tab %s", session, shellutil.Quote(tags.TabID)))
	}
	if tags.Type != "" {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_type %s", session, shellutil.Quote(tags.Type)))
	}
	if tags.Assistant != "" {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_assistant %s", session, shellutil.Quote(tags.Assistant)))
	}
	if tags.CreatedAt != 0 {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_created_at %s", session, shellutil.Quote(fmt.Sprintf("%d", tags.CreatedAt))))
	}
	if tags.Fullscreen {
		cmds = append(cmds, fmt.Sprintf("set-option -t %s @medusa_fullscreen 1", session))
	}
	return cmds
}

func tmuxBase(opts Options) string {
	base := "tmux"
	if opts.ServerName != "" {
		base = fmt.Sprintf("%s -L %s", base, shellutil.Quote(opts.ServerName))
	}
	if opts.ConfigPath != "" {
		base = fmt.Sprintf("%s -f %s", base, shellutil.Quote(opts.ConfigPath))
	}
	return base
}
