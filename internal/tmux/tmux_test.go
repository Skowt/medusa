package tmux

import (
	"strings"
	"testing"

	"github.com/Skowt/medusa/internal/shellutil"
)

func TestSessionName(t *testing.T) {
	tests := []struct {
		name     string
		parts    []string
		expected string
	}{
		{
			name:     "empty parts",
			parts:    []string{},
			expected: "medusa",
		},
		{
			name:     "single part",
			parts:    []string{"medusa"},
			expected: "medusa",
		},
		{
			name:     "multiple parts",
			parts:    []string{"medusa", "ws-123", "tab-456"},
			expected: "medusa-ws-123-tab-456",
		},
		{
			name:     "parts with spaces are trimmed",
			parts:    []string{"  medusa  ", "  ws  "},
			expected: "medusa-ws",
		},
		{
			name:     "empty parts are skipped",
			parts:    []string{"medusa", "", "ws"},
			expected: "medusa-ws",
		},
		{
			name:     "special characters are sanitized",
			parts:    []string{"medusa", "my/workspace", "tab:1"},
			expected: "medusa-my-workspace-tab-1",
		},
		{
			name:     "uppercase is lowercased",
			parts:    []string{"MEDUSA", "WS"},
			expected: "medusa-ws",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := SessionName(tt.parts...)
			if result != tt.expected {
				t.Errorf("SessionName(%v) = %q, want %q", tt.parts, result, tt.expected)
			}
		})
	}
}

func TestNextUniqueSessionNameFromList(t *testing.T) {
	tests := []struct {
		name          string
		workspaceName string
		sessions      []string
		expected      string
	}{
		{
			name:          "no existing sessions",
			workspaceName: "my-project",
			sessions:      nil,
			expected:      "medusa-my-project-1",
		},
		{
			name:          "first slot taken",
			workspaceName: "my-project",
			sessions:      []string{"medusa-my-project-1"},
			expected:      "medusa-my-project-2",
		},
		{
			name:          "multiple slots taken",
			workspaceName: "my-project",
			sessions:      []string{"medusa-my-project-1", "medusa-my-project-2", "medusa-my-project-3"},
			expected:      "medusa-my-project-4",
		},
		{
			name:          "gap in numbering picks first available",
			workspaceName: "my-project",
			sessions:      []string{"medusa-my-project-1", "medusa-my-project-3"},
			expected:      "medusa-my-project-2",
		},
		{
			name:          "unrelated sessions ignored",
			workspaceName: "my-project",
			sessions:      []string{"medusa-other-project-1", "medusa-other-project-2"},
			expected:      "medusa-my-project-1",
		},
		{
			name:          "workspace name with special chars",
			workspaceName: "My Project/Main",
			sessions:      []string{"medusa-my-project-main-1"},
			expected:      "medusa-my-project-main-2",
		},
		{
			name:          "workspace name with uppercase",
			workspaceName: "MyProject",
			sessions:      []string{"medusa-myproject-1"},
			expected:      "medusa-myproject-2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := nextUniqueSessionNameFromList(tt.workspaceName, tt.sessions)
			if result != tt.expected {
				t.Errorf("nextUniqueSessionNameFromList(%q, %v) = %q, want %q",
					tt.workspaceName, tt.sessions, result, tt.expected)
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"hello", "hello"},
		{"HELLO", "hello"},
		{"hello-world", "hello-world"},
		{"hello_world", "hello_world"},
		{"hello/world", "hello-world"},
		{"hello:world", "hello-world"},
		{"hello world", "hello-world"},
		{"---hello---", "hello"},
		{"123", "123"},
		{"a1b2c3", "a1b2c3"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := sanitize(tt.input)
			if result != tt.expected {
				t.Errorf("sanitize(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"", "''"},
		{"hello", "'hello'"},
		{"hello world", "'hello world'"},
		{"it's", "'it'\\''s'"},
		{"path/to/file", "'path/to/file'"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := shellutil.Quote(tt.input)
			if result != tt.expected {
				t.Errorf("shellutil.Quote(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDefaultOptions(t *testing.T) {
	opts := DefaultOptions()

	if opts.ServerName == "" {
		t.Error("ServerName should not be empty")
	}
	if opts.ConfigPath == "" {
		t.Error("ConfigPath should not be empty")
	}
	if opts.DefaultTerminal != "xterm-256color" {
		t.Errorf("DefaultTerminal = %q, want %q", opts.DefaultTerminal, "xterm-256color")
	}
	if !opts.HideStatus {
		t.Error("HideStatus should be true")
	}
	if !opts.DisableMouse {
		t.Error("DisableMouse should be true")
	}
}

func TestClientCommandWithOptions(t *testing.T) {
	opts := Options{
		ServerName:      "test-server",
		ConfigPath:      "/dev/null",
		HideStatus:      true,
		DisableMouse:    true,
		DefaultTerminal: "xterm-256color",
	}

	cmd := ClientCommandWithOptions("test-session", "/tmp/work", "echo hello", opts)

	// Should use atomic new-session -Ad
	if !strings.Contains(cmd, "new-session -Ads") {
		t.Error("Command should use atomic new-session -Ads")
	}

	// Should disable prefix per-session (not globally)
	if !strings.Contains(cmd, "set-option -t 'test-session' prefix None") {
		t.Error("Command should disable prefix for session")
	}
	if !strings.Contains(cmd, "set-option -t 'test-session' prefix2 None") {
		t.Error("Command should disable prefix2 for session")
	}

	// Should use attach -d (detach other clients)
	if !strings.Contains(cmd, "attach -dt") {
		t.Error("Command should use attach -dt to detach other clients")
	}

	// Should use && not ; for chaining
	if !strings.Contains(cmd, " && ") {
		t.Error("Command should chain with && not ;")
	}

	// Should include server name
	if !strings.Contains(cmd, "-L 'test-server'") {
		t.Error("Command should include server name")
	}
}

func TestClientCommandWithTags(t *testing.T) {
	opts := Options{
		ServerName:      "test-server",
		ConfigPath:      "/dev/null",
		HideStatus:      true,
		DisableMouse:    true,
		DefaultTerminal: "xterm-256color",
	}
	tags := SessionTags{
		WorkspaceID: "ws-1",
		TabID:       "tab-2",
		Type:        "agent",
		Assistant:   "claude",
		CreatedAt:   123,
	}

	cmd := ClientCommandWithTags("test-session", "/tmp/work", "echo hello", opts, tags)

	if !strings.Contains(cmd, "@medusa 1") {
		t.Error("Command should set @medusa tag")
	}
	if !strings.Contains(cmd, "@medusa_workspace 'ws-1'") {
		t.Error("Command should set @medusa_workspace tag")
	}
	if !strings.Contains(cmd, "@medusa_tab 'tab-2'") {
		t.Error("Command should set @medusa_tab tag")
	}
	if !strings.Contains(cmd, "@medusa_type 'agent'") {
		t.Error("Command should set @medusa_type tag")
	}
	if !strings.Contains(cmd, "@medusa_assistant 'claude'") {
		t.Error("Command should set @medusa_assistant tag")
	}
	if !strings.Contains(cmd, "@medusa_created_at '123'") {
		t.Error("Command should set @medusa_created_at tag")
	}
}

func TestClientCommandFullscreenSession(t *testing.T) {
	opts := Options{ServerName: "s", ConfigPath: "/dev/null", HideStatus: true, DisableMouse: true, DefaultTerminal: "xterm-256color"}
	fs := ClientCommandWithTags("sess", "/tmp", "claude", opts, SessionTags{WorkspaceID: "ws", TabID: "t", Type: "agent", Assistant: "claude", Fullscreen: true})
	if !strings.Contains(fs, "mouse on") {
		t.Errorf("fullscreen session must enable mouse: %s", fs)
	}
	if strings.Contains(fs, "mouse off") {
		t.Errorf("fullscreen session must not disable mouse: %s", fs)
	}
	if !strings.Contains(fs, "@medusa_fullscreen 1") {
		t.Errorf("fullscreen session must set @medusa_fullscreen tag: %s", fs)
	}

	classic := ClientCommandWithTags("sess", "/tmp", "claude", opts, SessionTags{WorkspaceID: "ws", TabID: "t", Type: "agent", Assistant: "claude", Fullscreen: false})
	if !strings.Contains(classic, "mouse off") {
		t.Errorf("classic session must disable mouse: %s", classic)
	}
	if strings.Contains(classic, "@medusa_fullscreen") {
		t.Errorf("classic session must not set fullscreen tag: %s", classic)
	}
}

func TestClientCommandCodexLeavesTmuxMouseDisabled(t *testing.T) {
	opts := Options{ServerName: "s", ConfigPath: "/dev/null", HideStatus: true, DisableMouse: true, DefaultTerminal: "xterm-256color"}
	cmd := ClientCommandWithTags("sess", "/tmp", "codex", opts, SessionTags{Assistant: "codex"})
	if strings.Contains(cmd, "mouse on") || !strings.Contains(cmd, "mouse off") {
		t.Errorf("Codex must not let tmux turn wheel events into copy mode: %s", cmd)
	}
	if strings.Contains(cmd, "@medusa_fullscreen") {
		t.Errorf("mouse capability must not mark a Codex session as Claude fullscreen: %s", cmd)
	}
}

func TestTmuxBase(t *testing.T) {
	tests := []struct {
		name     string
		opts     Options
		contains []string
	}{
		{
			name: "with server name",
			opts: Options{ServerName: "myserver"},
			contains: []string{
				"tmux",
				"-L 'myserver'",
			},
		},
		{
			name: "with config path",
			opts: Options{ConfigPath: "/path/to/config"},
			contains: []string{
				"tmux",
				"-f '/path/to/config'",
			},
		},
		{
			name: "with both",
			opts: Options{ServerName: "myserver", ConfigPath: "/path/to/config"},
			contains: []string{
				"tmux",
				"-L 'myserver'",
				"-f '/path/to/config'",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tmuxBase(tt.opts)
			for _, want := range tt.contains {
				if !strings.Contains(result, want) {
					t.Errorf("tmuxBase() = %q, want to contain %q", result, want)
				}
			}
		})
	}
}

func TestTmuxArgs(t *testing.T) {
	opts := Options{
		ServerName: "myserver",
		ConfigPath: "/dev/null",
	}

	args := tmuxArgs(opts, "list-sessions", "-F", "#{session_name}")

	expected := []string{"-L", "myserver", "-f", "/dev/null", "list-sessions", "-F", "#{session_name}"}
	if len(args) != len(expected) {
		t.Errorf("tmuxArgs() length = %d, want %d", len(args), len(expected))
		return
	}

	for i, arg := range args {
		if arg != expected[i] {
			t.Errorf("tmuxArgs()[%d] = %q, want %q", i, arg, expected[i])
		}
	}
}

func TestInstallHint(t *testing.T) {
	hint := InstallHint()
	if hint == "" {
		t.Error("InstallHint should not be empty")
	}
}

func TestCapturePaneEmptySession(t *testing.T) {
	data, err := CapturePane("", DefaultOptions())
	if err != nil {
		t.Errorf("CapturePane with empty session should not error, got %v", err)
	}
	if data != nil {
		t.Errorf("CapturePane with empty session should return nil, got %v", data)
	}
}

func TestCapturePaneNonexistentSession(t *testing.T) {
	opts := Options{
		ServerName:     "medusa-test-nonexistent",
		ConfigPath:     "/dev/null",
		CommandTimeout: 5_000_000_000, // 5s
	}
	_, err := CapturePane("no-such-session-ever", opts)
	// Should return an error (session doesn't exist)
	if err == nil {
		t.Error("CapturePane with nonexistent session should return an error")
	}
}

func TestParseHistoryCapture(t *testing.T) {
	if got := parseHistoryCapture([]byte("0\n\n")); got != nil {
		t.Errorf("history_size=0 should return nil, got %q", got)
	}
	if got := parseHistoryCapture([]byte("1\n\n")); string(got) != "\n" {
		t.Errorf("history_size=1 blank line = %q, want %q", got, "\n")
	}
	if got := parseHistoryCapture([]byte("2\nfoo\nbar\n")); string(got) != "foo\nbar\n" {
		t.Errorf("history_size=2 = %q, want %q", got, "foo\nbar\n")
	}
	if got := parseHistoryCapture(nil); got != nil {
		t.Errorf("nil input = %q, want nil", got)
	}
}

func TestClientCommandSetsHistoryLimitBeforeNewSession(t *testing.T) {
	cmd := ClientCommandWithOptions("s", "/tmp", "echo hi", DefaultOptions())
	hIdx := strings.Index(cmd, "history-limit 10000")
	nIdx := strings.Index(cmd, "new-session -Ads")
	if hIdx < 0 || nIdx < 0 || hIdx > nIdx {
		t.Fatalf("history-limit 10000 must precede new-session -Ads, got:\n%s", cmd)
	}
}
