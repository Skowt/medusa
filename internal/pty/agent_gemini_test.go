package pty

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Skowt/medusa/internal/config"
	"github.com/Skowt/medusa/internal/data"
)

const testGeminiConversation = "414d61bb-e570-4938-8057-44dedc97d6d9"

func writeGeminiConversation(t *testing.T, home, id string) {
	t.Helper()
	dir := filepath.Join(home, "antigravity-cli", "conversations")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
}

// --gemini_dir is the profile boundary, and the status env is what makes agy
// report approvals; both must be on every launch.
func TestBuildGeminiCommandScopesToTheProfile(t *testing.T) {
	cmd := buildGeminiCommand("agy", "medusa-ws-1", "/p/Work/gemini", "", AgentOptions{GeminiMode: GeminiModeAcceptEdits})
	for _, want := range []string{
		"AGY_CLI_OSC7501=on",
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1",
		"MEDUSA_SESSION_NAME='medusa-ws-1' agy",
		"--gemini_dir='/p/Work/gemini'",
		`--settings '{"altScreenMode":"always"}'`,
		"--mode accept-edits",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("command missing %q\n%s", want, cmd)
		}
	}
}

// An unknown --mode is a usage error that drops the tab to a shell, so a bad
// persisted value is left off rather than forwarded.
func TestBuildGeminiCommandDropsAnUnknownMode(t *testing.T) {
	cmd := buildGeminiCommand("agy", "s", "/h", "", AgentOptions{GeminiMode: "yolo"})
	if strings.Contains(cmd, "--mode") {
		t.Errorf("unknown mode forwarded: %s", cmd)
	}
}

// A restart resumes the conversation the SessionStart hook reported, but only
// while agy still has it.
func TestGeminiSessionArgs(t *testing.T) {
	home := t.TempDir()
	writeGeminiConversation(t, home, testGeminiConversation)

	got := geminiSessionArgs(home, AgentOptions{Resume: true, ClaudeSessionID: testGeminiConversation})
	if want := " --conversation '" + testGeminiConversation + "'"; got != want {
		t.Errorf("geminiSessionArgs = %q, want %q", got, want)
	}
	if got := geminiSessionArgs(home, AgentOptions{Resume: true, ClaudeSessionID: "00000000-0000-4000-8000-000000000000"}); got != "" {
		t.Errorf("resumed a conversation agy does not have: %q", got)
	}
	if got := geminiSessionArgs(home, AgentOptions{ClaudeSessionID: testGeminiConversation}); got != "" {
		t.Errorf("resumed without Resume: %q", got)
	}
}

// agy has no positional prompt; the first prompt goes to -i, which runs it and
// keeps the session open. A resume never replays it.
func TestGeminiInitialPrompt(t *testing.T) {
	cmd := buildGeminiCommand("agy", "s", "/h", "", AgentOptions{InitialPromptFile: "/tmp/p"})
	if !strings.HasSuffix(cmd, ` -i "$(cat '/tmp/p'; rm -f '/tmp/p')"`) {
		t.Errorf("initial prompt not passed with -i: %s", cmd)
	}
	if strings.Contains(cmd, " -- ") {
		t.Errorf("agy would read -- as the end of its flags: %s", cmd)
	}
	resumed := buildGeminiCommand("agy", "s", "/h", "", AgentOptions{InitialPromptFile: "/tmp/p", Resume: true})
	if strings.Contains(resumed, "/tmp/p") {
		t.Errorf("a resume replays the first prompt: %s", resumed)
	}
}

// The status pipe runs in the pane before agy and names the session itself,
// since pipe-pane runs its command in the tmux server's environment.
func TestGeminiStatusWatch(t *testing.T) {
	got := geminiStatusWatch("/opt/medusa/medusa-hook-emit", "/h/hooks", "ws 1")
	for _, want := range []string{
		`tmux pipe-pane -o -O -t "$TMUX_PANE" `,
		"-osc7501",
		"-session '\\''ws 1'\\''",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("status watch missing %q\n%s", want, got)
		}
	}
	if geminiStatusWatch("", "/h/hooks", "s") != "" {
		t.Error("a status watch without an emit binary")
	}
}

func TestPrepareAgentBuildsTheGeminiLaunch(t *testing.T) {
	cfg := prepareTestConfig(t)
	cfg.Assistants["gemini"] = config.AssistantConfig{Command: "agy"}
	root := t.TempDir()
	ws := data.NewCheckoutWorkspace("ws", "main", root)
	ws.Profile = "Work"

	p, err := PrepareAgent(cfg, ws, AgentGemini, "medusa-ws-1", AgentOptions{GeminiMode: GeminiModePlan})
	if err != nil {
		t.Fatalf("PrepareAgent: %v", err)
	}
	home := config.GeminiHomeDir(cfg.Paths.ProfilesRoot, "Work")
	if !strings.Contains(p.Command, "--gemini_dir='"+home+"'") ||
		!strings.Contains(p.Command, `--settings '{"altScreenMode":"always"}'`) ||
		!strings.Contains(p.Command, "--mode plan") {
		t.Errorf("command = %s", p.Command)
	}
	if !p.Fullscreen {
		t.Error("a Gemini tab must be marked fullscreen for altScreenMode=always")
	}
	// The worktree is pre-trusted and the hooks are in place before agy starts.
	settings, err := os.ReadFile(filepath.Join(home, "antigravity-cli", "settings.json"))
	if err != nil || !strings.Contains(string(settings), root) {
		t.Errorf("worktree not trusted: %s (%v)", settings, err)
	}
	if _, err := os.Stat(filepath.Join(home, "config", "hooks.json")); err != nil {
		t.Errorf("hooks not injected: %v", err)
	}
}

func TestPrepareAgentRequiresAProfileForGemini(t *testing.T) {
	cfg := prepareTestConfig(t)
	cfg.Assistants["gemini"] = config.AssistantConfig{Command: "agy"}
	if _, err := PrepareAgent(cfg, &data.Workspace{Name: "ws"}, AgentGemini, "s", AgentOptions{}); err == nil {
		t.Fatal("PrepareAgent started a Gemini agent with no profile")
	}
}

// Without forced file storage agy reads its sign-in from one keychain item
// that --gemini_dir cannot scope, and every profile runs as whichever Google
// account signed in last. Every launch shape must carry it, a resume included.
func TestEveryGeminiLaunchKeepsTheSignInPerProfile(t *testing.T) {
	home := t.TempDir()
	writeGeminiConversation(t, home, testGeminiConversation)
	for name, opts := range map[string]AgentOptions{
		"fresh":  {},
		"prompt": {InitialPromptFile: "/tmp/p"},
		"resume": {Resume: true, ClaudeSessionID: testGeminiConversation},
		"mode":   {GeminiMode: GeminiModePlan},
	} {
		cmd := buildGeminiCommand("agy", "s", home, "", opts)
		if !strings.Contains(cmd, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 ") {
			t.Errorf("%s launch reads the shared keychain sign-in: %s", name, cmd)
		}
		if !strings.Contains(cmd, `--settings '{"altScreenMode":"always"}'`) {
			t.Errorf("%s launch missing altScreenMode setting: %s", name, cmd)
		}
	}
}

// A Lobby owns no repo and runs in a scratch dir inside its profile. agy still
// needs that dir trusted and the profile's own --gemini_dir, or a Gemini Lobby
// opens on a trust prompt or under another profile's account.
func TestPrepareAgentBuildsAGeminiLobby(t *testing.T) {
	cfg := prepareTestConfig(t)
	cfg.Assistants["gemini"] = config.AssistantConfig{Command: "agy"}
	dir, err := config.PrepareLobbyDir(cfg.Paths.ProfilesRoot, "Work", "/opt/medusa")
	if err != nil {
		t.Fatal(err)
	}
	lobby := data.NewLobbyWorkspace("Work", dir, nil)

	p, err := PrepareAgent(cfg, lobby, AgentGemini, "medusa-lobby-1", AgentOptions{})
	if err != nil {
		t.Fatalf("PrepareAgent: %v", err)
	}
	home := config.GeminiHomeDir(cfg.Paths.ProfilesRoot, "Work")
	if !strings.Contains(p.Command, "--gemini_dir='"+home+"'") || !strings.Contains(p.Command, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1 ") {
		t.Errorf("Gemini Lobby not scoped to its profile: %s", p.Command)
	}
	settings, err := os.ReadFile(filepath.Join(home, "antigravity-cli", "settings.json"))
	if err != nil || !strings.Contains(string(settings), dir) {
		t.Errorf("Lobby dir not trusted: %s (%v)", settings, err)
	}
	// agy reads AGENTS.md from its working directory, as Codex does.
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Errorf("no AGENTS.md for agy to read: %v", err)
	}
}
