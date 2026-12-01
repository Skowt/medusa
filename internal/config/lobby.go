package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// lobbyDirName is the directory inside a profile that its Lobby agent runs in.
const lobbyDirName = "lobby"

// LobbyDir is where a profile's Lobby agent runs: a scratch directory the
// profile owns. It sits outside the workspaces root, so the orphan scan never
// mistakes it for a worktree, and it is not a repo, so an agent opened there
// is not dropped into one by accident.
func LobbyDir(profilesRoot, profile string) string {
	return filepath.Join(profilesRoot, profile, lobbyDirName)
}

// lobbyInstructionFiles are the files each assistant reads from its working
// directory: CLAUDE.md for Claude Code, AGENTS.md for Codex and for Gemini's
// agy, which reads GEMINI.md or AGENTS.md and so needs no file of its own.
var lobbyInstructionFiles = []string{"CLAUDE.md", "AGENTS.md"}

// PrepareLobbyDir creates a profile's Lobby directory and writes the
// instructions its agent reads. They are rewritten every time, so the command
// they name always matches the medusa binary that is running, in the same way
// the Codex hook shim is.
//
// medusaBin is the medusa binary the agent should run. It is written as an
// absolute path because the agent's shell may not have medusa on its PATH: a
// `make run` build, for one, never does.
func PrepareLobbyDir(profilesRoot, profile, medusaBin string) (string, error) {
	dir := LobbyDir(profilesRoot, profile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	body := LobbyInstructions(profile, medusaBin)
	for _, name := range lobbyInstructionFiles {
		if err := writeFileIfChanged(filepath.Join(dir, name), body); err != nil {
			return dir, err
		}
	}
	return dir, nil
}

// LobbyInstructions is the text a Lobby agent reads on start. It says what the
// Lobby is for and how to hand work to a new workspace. It deliberately does
// not forbid editing code elsewhere: the user may well ask the Lobby agent to
// work in some other directory, and it should be free to.
func LobbyInstructions(profile, medusaBin string) string {
	bin := medusaBin
	if bin == "" {
		bin = "medusa"
	}
	if strings.ContainsAny(bin, " \t'\"") {
		bin = "'" + strings.ReplaceAll(bin, "'", `'\''`) + "'"
	}
	q := "'" + strings.ReplaceAll(profile, "'", `'\''`) + "'"
	var b strings.Builder
	fmt.Fprintf(&b, "# Lobby (%s profile)\n\n", profile)
	b.WriteString("Medusa writes this file and rewrites it every time it starts, so edits here do not last.\n\n")
	fmt.Fprintf(&b, "You are the Lobby agent for the %s profile in Medusa. The user comes here for\n", profile)
	b.WriteString("general questions, for planning, and to start work somewhere else. This directory\n")
	b.WriteString("is scratch space, not a repo.\n\n")
	b.WriteString("When a task belongs in a repo, you can work there directly if the user asks you\n")
	b.WriteString("to. When it is a larger piece of work, offer to hand it to a new Medusa workspace\n")
	b.WriteString("instead: that gives it its own git worktree, branch, agent and tab.\n\n")
	b.WriteString("## Medusa commands\n\n")
	b.WriteString("```sh\n")
	fmt.Fprintf(&b, "%s project list                      # repos the user works in\n", bin)
	fmt.Fprintf(&b, "%s workspace list --profile %s        # existing workspaces\n", bin, q)
	fmt.Fprintf(&b, "%s workspace new <name> --repo <path> --profile %s --prompt \"<task>\"\n", bin, q)
	fmt.Fprintf(&b, "%s workspace delete <name>             # only when the user asks\n", bin)
	b.WriteString("```\n\n")
	b.WriteString("`workspace new` creates a worktree and a branch named <name> and starts an agent\n")
	b.WriteString("in it. It appears in Medusa straight away. Name it after the ticket: the ticket\n")
	b.WriteString("key and a short kebab-case slug, e.g. `PE-1234-settings-architecture`, so the\n")
	b.WriteString("user can tell workspaces apart. With no ticket, use a short kebab-case name.\n\n")
	b.WriteString("Write the prompt so it stands alone: the new agent cannot see this conversation.\n")
	b.WriteString("For a long prompt, pipe it in with `--prompt-file -`.\n\n")
	b.WriteString("Ask before creating a workspace, unless the user has already asked for one.\n")
	b.WriteString("Run `workspace new --help` for the other options.\n")
	return b.String()
}

// writeFileIfChanged writes body to path unless the file already holds it, so a
// restart does not touch a file an agent may be reading.
func writeFileIfChanged(path, body string) error {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == body {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(body), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
