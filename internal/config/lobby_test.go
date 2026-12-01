package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareLobbyDirWritesInstructionsForBothAssistants(t *testing.T) {
	root := t.TempDir()
	dir, err := PrepareLobbyDir(root, "Work", "/opt/bin/medusa")
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(root, "Work", "lobby") {
		t.Fatalf("Lobby dir = %q", dir)
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text := string(body)
		for _, want := range []string{
			"/opt/bin/medusa workspace new",
			"/opt/bin/medusa project list",
			"--profile 'Work'",
			"cannot see this conversation",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not contain %q", name, want)
			}
		}
	}
}

// The Lobby agent may be asked to work in some other directory and should be
// free to: the instructions describe the Lobby, they do not fence it in.
func TestLobbyInstructionsDoNotForbidWritingCode(t *testing.T) {
	text := strings.ToLower(LobbyInstructions("Work", "medusa"))
	for _, banned := range []string{"do not edit", "don't edit", "never edit", "do not write code"} {
		if strings.Contains(text, banned) {
			t.Errorf("Lobby instructions forbid work: found %q", banned)
		}
	}
}

func TestLobbyInstructionsQuoteAPathWithSpaces(t *testing.T) {
	text := LobbyInstructions("Work", "/Applications/My Tools/medusa")
	if !strings.Contains(text, "'/Applications/My Tools/medusa' workspace new") {
		t.Fatalf("a binary path with a space is not quoted:\n%s", text)
	}
}

func TestLobbySettingsDefaultOnAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	fresh := loadUISettings(path)
	if !fresh.LobbyEnabled || !fresh.LobbyInMonitor {
		t.Fatal("a fresh config does not show the Lobby")
	}
	fresh.LobbyEnabled = false
	fresh.LobbyInMonitor = false
	if err := saveUISettings(path, fresh); err != nil {
		t.Fatal(err)
	}
	again := loadUISettings(path)
	if again.LobbyEnabled || again.LobbyInMonitor {
		t.Fatal("a stored false did not survive a reload")
	}
}

// A bare ticket key says nothing about the work, and the user runs several
// workspaces at once, so the Lobby names them with a slug after the key.
func TestLobbyInstructionsNameWorkspacesAfterTheTicket(t *testing.T) {
	text := LobbyInstructions("Work", "medusa")
	for _, want := range []string{"ticket key and a short kebab-case slug", "`PE-1234-settings-architecture`"} {
		if !strings.Contains(strings.Join(strings.Fields(text), " "), want) {
			t.Errorf("Lobby instructions do not say %q", want)
		}
	}
}
