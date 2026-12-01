package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s is not valid JSON: %v", path, err)
	}
	return out
}

func geminiTrusted(t *testing.T, home string) []any {
	t.Helper()
	got, _ := readJSONFile(t, geminiSettingsPath(home))["trustedWorkspaces"].([]any)
	return got
}

func TestGeminiHomeDir(t *testing.T) {
	if got := GeminiHomeDir("/p", "Work"); got != filepath.Join("/p", "Work", "gemini") {
		t.Errorf("GeminiHomeDir = %q", got)
	}
	if got := GeminiHomeDir("/p", ""); got != "" {
		t.Errorf("GeminiHomeDir without a profile = %q, want empty", got)
	}
}

// agy asks whether to trust every folder it has not seen, which is every fresh
// worktree. The answer lives in antigravity-cli/settings.json, beside settings
// agy writes itself, which must survive the merge.
func TestInjectGeminiTrustedDirectoryKeepsAgysSettings(t *testing.T) {
	home := t.TempDir()
	path := geminiSettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"colorScheme":"tokyo night","trustedWorkspaces":["/earlier"]}`), 0600); err != nil {
		t.Fatal(err)
	}

	if err := InjectGeminiTrustedDirectory(home, "/ws/root"); err != nil {
		t.Fatal(err)
	}
	settings := readJSONFile(t, path)
	if settings["colorScheme"] != "tokyo night" {
		t.Errorf("colorScheme lost: %v", settings)
	}
	got := geminiTrusted(t, home)
	if len(got) != 2 || got[0] != "/earlier" || got[1] != "/ws/root" {
		t.Errorf("trustedWorkspaces = %v, want [/earlier /ws/root]", got)
	}
}

func TestInjectGeminiTrustedDirectoryIsIdempotent(t *testing.T) {
	home := t.TempDir()
	for i := 0; i < 3; i++ {
		if err := InjectGeminiTrustedDirectory(home, "/ws/root"); err != nil {
			t.Fatal(err)
		}
	}
	if got := geminiTrusted(t, home); len(got) != 1 {
		t.Errorf("trustedWorkspaces = %v, want one entry", got)
	}
}

func readGeminiHooks(t *testing.T, home string) map[string]any {
	t.Helper()
	return readJSONFile(t, geminiHooksPath(home))
}

// handlerCommands lists the commands a hooks.json event entry runs, for either
// of agy's two shapes: a flat list of handlers, or matcher groups.
func handlerCommands(t *testing.T, entry any) []string {
	t.Helper()
	var out []string
	list, _ := entry.([]any)
	for _, item := range list {
		m, _ := item.(map[string]any)
		if inner, ok := m["hooks"].([]any); ok {
			if m["matcher"] != "*" {
				t.Errorf("tool hook matcher = %v, want *", m["matcher"])
			}
			for _, h := range inner {
				hm, _ := h.(map[string]any)
				cmd, _ := hm["command"].(string)
				out = append(out, cmd)
			}
			continue
		}
		cmd, _ := m["command"].(string)
		out = append(out, cmd)
	}
	return out
}

// Every agy event the state machine depends on must be wired, under the Medusa
// event name it stands for, and in the shape agy expects for that event: tool
// events grouped under a matcher, the rest flat.
func TestInjectGeminiHooksMapsEveryEvent(t *testing.T) {
	home := t.TempDir()
	if err := InjectGeminiHooks(home, t.TempDir(), "/usr/local/bin/medusa-hook-emit"); err != nil {
		t.Fatal(err)
	}
	spec, ok := readGeminiHooks(t, home)[geminiHookName].(map[string]any)
	if !ok {
		t.Fatalf("no %q hook in hooks.json", geminiHookName)
	}
	want := map[string]string{
		"SessionStart":  "SessionStart",
		"PreInvocation": "UserPromptSubmit",
		"PreToolUse":    "PreToolUse",
		"PostToolUse":   "PostToolUse",
		"Stop":          "Stop",
	}
	for agyEvent, medusaEvent := range want {
		cmds := handlerCommands(t, spec[agyEvent])
		if len(cmds) != 1 || !strings.HasSuffix(cmds[0], " -event "+medusaEvent) {
			t.Errorf("%s runs %v, want one command ending -event %s", agyEvent, cmds, medusaEvent)
		}
		if !strings.Contains(cmds[0], geminiHookShimName) {
			t.Errorf("%s does not go through the shim: %q", agyEvent, cmds[0])
		}
	}
	if len(spec) != len(want) {
		t.Errorf("medusa hook has %d events, want %d: %v", len(spec), len(want), spec)
	}
}

// hooks.json is a map of named hooks, and Medusa owns one name. Re-injecting
// replaces that entry and leaves the user's own hooks alone.
func TestInjectGeminiHooksKeepsUserHooks(t *testing.T) {
	home := t.TempDir()
	path := geminiHooksPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	user := `{"lint":{"PostToolUse":[{"matcher":"run_command","hooks":[{"command":"./lint.sh"}]}]},` +
		`"medusa":{"Stop":[{"command":"stale"}]}}`
	if err := os.WriteFile(path, []byte(user), 0644); err != nil {
		t.Fatal(err)
	}

	if err := InjectGeminiHooks(home, t.TempDir(), "/bin/emit"); err != nil {
		t.Fatal(err)
	}
	root := readGeminiHooks(t, home)
	if _, ok := root["lint"]; !ok {
		t.Error("the user's own hook was removed")
	}
	spec, _ := root[geminiHookName].(map[string]any)
	if cmds := handlerCommands(t, spec["Stop"]); len(cmds) != 1 || cmds[0] == "stale" {
		t.Errorf("Medusa's stale rule survived: %v", cmds)
	}
}

// agy treats any stdout from a PreToolUse hook as a decision — even {} denies
// the tool call — and blocks the call when the hook fails or times out. So the
// shim must print nothing, return at once whatever the emitter does, and still
// hand the emitter the payload.
func TestGeminiHookShimIsSilentAndDoesNotWait(t *testing.T) {
	home := t.TempDir()
	out := filepath.Join(t.TempDir(), "payload")
	// A stand-in emitter that is slow, noisy and failing — everything the
	// shim has to hide from agy — and records the stdin it was given.
	emit := filepath.Join(t.TempDir(), "emit")
	script := "#!/bin/sh\nsleep 1\ncat > '" + out + "'\necho '{}'\necho boom >&2\nexit 2\n"
	if err := os.WriteFile(emit, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	shim := writeGeminiHookShim(home, "/tmp/sock", emit)
	if shim == "" {
		t.Fatal("no shim written")
	}

	cmd := exec.Command(shim, "-event", "PreToolUse")
	cmd.Env = append(os.Environ(), "MEDUSA_SESSION_NAME=ws-1")
	cmd.Stdin = strings.NewReader(`{"hookEventName":"PreToolUse"}`)
	start := time.Now()
	stdout, err := cmd.Output()
	if err != nil {
		t.Fatalf("shim failed: %v", err)
	}
	if len(stdout) != 0 {
		t.Errorf("shim wrote %q to stdout; agy would read it as a decision", stdout)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("shim took %v; it must not wait for the emitter", elapsed)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(out)
		if err == nil && string(got) == `{"hookEventName":"PreToolUse"}` {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("emitter never received the payload (got %q, %v)", got, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A hook inherited by a process outside Medusa has no session name and must do
// nothing at all.
func TestGeminiHookShimIgnoresNonMedusaSessions(t *testing.T) {
	home := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	emit := filepath.Join(t.TempDir(), "emit")
	if err := os.WriteFile(emit, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	shim := writeGeminiHookShim(home, "/tmp/sock", emit)
	cmd := exec.Command(shim, "-event", "Stop")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("the emitter ran without MEDUSA_SESSION_NAME")
	}
}

func TestGeminiConversationExists(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "antigravity-cli", "conversations")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	id := "414d61bb-e570-4938-8057-44dedc97d6d9"
	if err := os.WriteFile(filepath.Join(dir, id+".db"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if !GeminiConversationExists(home, id) {
		t.Error("an existing conversation was not found")
	}
	for _, missing := range []string{"", "00000000-0000-4000-8000-000000000000", "../" + id} {
		if GeminiConversationExists(home, missing) {
			t.Errorf("GeminiConversationExists(%q) = true", missing)
		}
	}
}

// A fresh home is the isolation boundary: nothing from the user's ~/.gemini
// (rules, plugins, MCP servers) is copied in.
func TestEnsureGeminiHomeStartsEmpty(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Work", "gemini")
	if err := EnsureGeminiHome(home); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("new Gemini home is not empty: %v", entries)
	}
	if err := EnsureGeminiHome(""); err == nil {
		t.Error("EnsureGeminiHome accepted an empty path")
	}
}

// The Gemini starting mode is sticky like the other New Tab choices, and a
// fresh config opens on agy's own default.
func TestGeminiModeRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	fresh := loadUISettings(path)
	if fresh.LastGeminiMode != "auto" {
		t.Errorf("a fresh config opens Gemini tabs in %q, want auto", fresh.LastGeminiMode)
	}
	fresh.LastGeminiMode = "plan"
	if err := saveUISettings(path, fresh); err != nil {
		t.Fatal(err)
	}
	if loaded := loadUISettings(path); loaded.LastGeminiMode != "plan" {
		t.Errorf("Gemini mode did not survive: %q", loaded.LastGeminiMode)
	}
}
