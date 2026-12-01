package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// UISettings stores user-facing display preferences.
type UISettings struct {
	ShowKeymapHints              bool
	HideSidebar                  bool
	HideTerminal                 bool
	AutoStartAgent               bool
	LastProfile                  string            // Most recently selected profile name
	LastWorkspace                string            // ID of the workspace active when medusa last exited
	LastIsolated                 bool              // Last state of "run isolated" checkbox for new workspaces
	LastAllowUnsandboxedCommands bool              // Last state of "allow unsandboxed commands" checkbox
	LastPermissionMode           string            // Last selected starting mode (default "auto")
	LastFullscreen               bool              // Last state of "Fullscreen TUI" checkbox (default on)
	LastCreateWorktree           bool              // Last state of "Create a git worktree" checkbox in New Workspace (default on)
	LastAssistant                string            // Assistant the New Tab dialog opens on (claude, codex, gemini); fallback for profiles with no entry below
	LastAssistantByProfile       map[string]string // Assistant last launched under each profile, keyed by profile name
	LastCodexSandbox             string            // Last codex --sandbox policy
	LastCodexStartingMode        string            // Last Codex starting mode (default, auto)
	LastGeminiMode               string            // Last agy --mode for Gemini tabs (auto, accept-edits, plan)
	LastReviewScope              string            // Scope the review page opens on (working, branch)
	LastReviewAutoSend           bool              // Last state of the review page's "Send as I comment" toggle
	LastReviewSplit              bool              // Review page shows diffs side by side rather than unified
	LastReviewTheme              string            // Review page theme: "light", "dark", or "" to follow the OS
	Theme                        string            // Theme ID, defaults to "gruvbox"
	TmuxServer                   string
	TmuxConfigPath               string
	TmuxSyncInterval             string
	TmuxPersistence              bool
	NotificationSound            string          // Sound name from /System/Library/Sounds (empty = none)
	IDE                          string          // Remembered IDE install launch path (.app bundle on macOS, binary on Linux)
	IDEAlwaysOpen                bool            // Open the remembered IDE straight away instead of showing the picker
	CollapsedGroups              map[string]bool // Dashboard group collapse state, keyed by group label ("" = Ungrouped)
	GroupOrder                   []string        // Dashboard group display order, keyed by group label ("" = Ungrouped); labels absent from it fall back to alphabetical
	LobbyEnabled                 bool            // Show a Lobby agent for each profile (default on)
	LobbyInMonitor               bool            // Show Lobby agents as tiles in the monitor grid (default on)
}

func defaultUISettings() UISettings {
	return UISettings{
		ShowKeymapHints:       false,
		HideTerminal:          true,
		AutoStartAgent:        true,
		LastPermissionMode:    "auto",
		LastFullscreen:        true,
		LastCreateWorktree:    true,
		LastAssistant:         "claude",
		LastCodexSandbox:      "workspace-write",
		LastCodexStartingMode: "auto",
		LastGeminiMode:        "auto",
		LastReviewScope:       "working",
		Theme:                 "gruvbox",
		TmuxServer:            "",
		TmuxConfigPath:        "",
		TmuxSyncInterval:      "",
		TmuxPersistence:       true,
		NotificationSound:     "",
		CollapsedGroups:       nil,
		GroupOrder:            nil,
		LobbyEnabled:          true,
		LobbyInMonitor:        true,
	}
}

func loadUISettings(path string) UISettings {
	settings := defaultUISettings()
	data, err := os.ReadFile(path)
	if err != nil {
		return settings
	}

	var raw struct {
		UI struct {
			ShowKeymapHints              *bool             `json:"show_keymap_hints"`
			HideSidebar                  *bool             `json:"hide_sidebar"`
			HideTerminal                 *bool             `json:"hide_terminal"`
			AutoStartAgent               *bool             `json:"auto_start_agent"`
			LastProfile                  *string           `json:"last_profile"`
			LastWorkspace                *string           `json:"last_workspace"`
			LastIsolated                 *bool             `json:"last_isolated"`
			LastSkipPermissions          *bool             `json:"last_skip_permissions"` // legacy → coalesced into LastPermissionMode
			LastAllowUnsandboxedCommands *bool             `json:"last_allow_unsandboxed_commands"`
			LastPermissionMode           *string           `json:"last_permission_mode"`
			LastFullscreen               *bool             `json:"last_fullscreen"`
			LastCreateWorktree           *bool             `json:"last_create_worktree"`
			LastAssistant                *string           `json:"last_assistant"`
			LastAssistantByProfile       map[string]string `json:"last_assistant_by_profile"`
			LastCodexSandbox             *string           `json:"last_codex_sandbox"`
			LastCodexStartingMode        *string           `json:"last_codex_starting_mode"`
			LastGeminiMode               *string           `json:"last_gemini_mode"`
			LastReviewScope              *string           `json:"last_review_scope"`
			LastReviewAutoSend           *bool             `json:"last_review_autosend"`
			LastReviewSplit              *bool             `json:"last_review_split"`
			LastReviewTheme              *string           `json:"last_review_theme"`
			Theme                        *string           `json:"theme"`
			TmuxServer                   *string           `json:"tmux_server"`
			TmuxConfigPath               *string           `json:"tmux_config"`
			TmuxSyncInterval             *string           `json:"tmux_sync_interval"`
			TmuxPersistence              *bool             `json:"tmux_persistence"`
			NotificationSound            *string           `json:"notification_sound"`
			IDE                          *string           `json:"ide"`
			IDEAlwaysOpen                *bool             `json:"ide_always_open"`
			CollapsedGroups              map[string]bool   `json:"collapsed_groups"`
			GroupOrder                   []string          `json:"group_order"`
			LobbyEnabled                 *bool             `json:"lobby_enabled"`
			LobbyInMonitor               *bool             `json:"lobby_in_monitor"`
		} `json:"ui"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return settings
	}
	if raw.UI.ShowKeymapHints != nil {
		settings.ShowKeymapHints = *raw.UI.ShowKeymapHints
	}
	if raw.UI.HideSidebar != nil {
		settings.HideSidebar = *raw.UI.HideSidebar
	}
	if raw.UI.HideTerminal != nil {
		settings.HideTerminal = *raw.UI.HideTerminal
	}
	if raw.UI.AutoStartAgent != nil {
		settings.AutoStartAgent = *raw.UI.AutoStartAgent
	}
	if raw.UI.LastProfile != nil {
		settings.LastProfile = *raw.UI.LastProfile
	}
	if raw.UI.LastWorkspace != nil {
		settings.LastWorkspace = *raw.UI.LastWorkspace
	}
	if raw.UI.LastIsolated != nil {
		settings.LastIsolated = *raw.UI.LastIsolated
	}
	if raw.UI.LastAllowUnsandboxedCommands != nil {
		settings.LastAllowUnsandboxedCommands = *raw.UI.LastAllowUnsandboxedCommands
	}
	if raw.UI.LastPermissionMode != nil && *raw.UI.LastPermissionMode != "" {
		settings.LastPermissionMode = *raw.UI.LastPermissionMode
	} else if raw.UI.LastSkipPermissions != nil && *raw.UI.LastSkipPermissions {
		// Legacy: skip_permissions=true mapped to bypassPermissions.
		settings.LastPermissionMode = "bypassPermissions"
	}
	if raw.UI.LastFullscreen != nil {
		settings.LastFullscreen = *raw.UI.LastFullscreen
	}
	if raw.UI.LastCreateWorktree != nil {
		settings.LastCreateWorktree = *raw.UI.LastCreateWorktree
	}
	if raw.UI.LastAssistant != nil && *raw.UI.LastAssistant != "" {
		settings.LastAssistant = *raw.UI.LastAssistant
	}
	if raw.UI.LastAssistantByProfile != nil {
		settings.LastAssistantByProfile = raw.UI.LastAssistantByProfile
	}
	if raw.UI.LastCodexSandbox != nil && *raw.UI.LastCodexSandbox != "" {
		settings.LastCodexSandbox = *raw.UI.LastCodexSandbox
	}
	if raw.UI.LastCodexStartingMode != nil && *raw.UI.LastCodexStartingMode != "" {
		settings.LastCodexStartingMode = *raw.UI.LastCodexStartingMode
	}
	if raw.UI.LastGeminiMode != nil && *raw.UI.LastGeminiMode != "" {
		settings.LastGeminiMode = *raw.UI.LastGeminiMode
	}
	if raw.UI.LastReviewScope != nil && *raw.UI.LastReviewScope != "" {
		settings.LastReviewScope = *raw.UI.LastReviewScope
	}
	if raw.UI.LastReviewAutoSend != nil {
		settings.LastReviewAutoSend = *raw.UI.LastReviewAutoSend
	}
	if raw.UI.LastReviewSplit != nil {
		settings.LastReviewSplit = *raw.UI.LastReviewSplit
	}
	// No `!= ""` guard here, unlike the other strings: empty is a real value for
	// this one and means "follow the OS", which is what a fresh config wants.
	if raw.UI.LastReviewTheme != nil {
		settings.LastReviewTheme = *raw.UI.LastReviewTheme
	}
	if raw.UI.Theme != nil {
		settings.Theme = *raw.UI.Theme
	}
	if raw.UI.TmuxServer != nil {
		settings.TmuxServer = *raw.UI.TmuxServer
	}
	if raw.UI.TmuxConfigPath != nil {
		settings.TmuxConfigPath = *raw.UI.TmuxConfigPath
	}
	if raw.UI.TmuxSyncInterval != nil {
		settings.TmuxSyncInterval = *raw.UI.TmuxSyncInterval
	}
	if raw.UI.TmuxPersistence != nil {
		settings.TmuxPersistence = *raw.UI.TmuxPersistence
	}
	if raw.UI.NotificationSound != nil {
		settings.NotificationSound = *raw.UI.NotificationSound
	}
	if raw.UI.IDE != nil {
		settings.IDE = *raw.UI.IDE
	}
	if raw.UI.IDEAlwaysOpen != nil {
		settings.IDEAlwaysOpen = *raw.UI.IDEAlwaysOpen
	}
	if raw.UI.CollapsedGroups != nil {
		settings.CollapsedGroups = raw.UI.CollapsedGroups
	}
	if raw.UI.GroupOrder != nil {
		settings.GroupOrder = raw.UI.GroupOrder
	}
	if raw.UI.LobbyEnabled != nil {
		settings.LobbyEnabled = *raw.UI.LobbyEnabled
	}
	if raw.UI.LobbyInMonitor != nil {
		settings.LobbyInMonitor = *raw.UI.LobbyInMonitor
	}
	return settings
}

func saveUISettings(path string, settings UISettings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	payload := map[string]any{}
	if existing, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(existing, &payload)
	}

	ui, ok := payload["ui"].(map[string]any)
	if !ok || ui == nil {
		ui = map[string]any{}
	}
	ui["show_keymap_hints"] = settings.ShowKeymapHints
	ui["hide_sidebar"] = settings.HideSidebar
	ui["hide_terminal"] = settings.HideTerminal
	ui["auto_start_agent"] = settings.AutoStartAgent
	delete(ui, "sync_profile_plugins") // legacy field, removed with shared profile plugins/skills
	delete(ui, "global_permissions")
	delete(ui, "auto_add_permissions")
	ui["last_profile"] = settings.LastProfile
	ui["last_workspace"] = settings.LastWorkspace
	delete(ui, "last_allow_edits")      // legacy field, removed in favor of per-tab settings
	delete(ui, "last_skip_permissions") // legacy field, replaced by last_permission_mode
	ui["last_isolated"] = settings.LastIsolated
	ui["last_allow_unsandboxed_commands"] = settings.LastAllowUnsandboxedCommands
	ui["last_permission_mode"] = settings.LastPermissionMode
	ui["last_fullscreen"] = settings.LastFullscreen
	ui["last_create_worktree"] = settings.LastCreateWorktree
	ui["last_assistant"] = settings.LastAssistant
	ui["last_assistant_by_profile"] = settings.LastAssistantByProfile
	ui["last_codex_sandbox"] = settings.LastCodexSandbox
	delete(ui, "last_codex_approval")
	delete(ui, "last_codex_search")
	ui["last_codex_starting_mode"] = settings.LastCodexStartingMode
	ui["last_gemini_mode"] = settings.LastGeminiMode
	ui["last_review_scope"] = settings.LastReviewScope
	ui["last_review_autosend"] = settings.LastReviewAutoSend
	ui["last_review_split"] = settings.LastReviewSplit
	ui["last_review_theme"] = settings.LastReviewTheme
	ui["theme"] = settings.Theme
	ui["tmux_server"] = settings.TmuxServer
	ui["tmux_config"] = settings.TmuxConfigPath
	ui["tmux_sync_interval"] = settings.TmuxSyncInterval
	ui["tmux_persistence"] = settings.TmuxPersistence
	ui["notification_sound"] = settings.NotificationSound
	ui["ide"] = settings.IDE
	ui["ide_always_open"] = settings.IDEAlwaysOpen
	delete(ui, "compound_approve")
	ui["collapsed_groups"] = settings.CollapsedGroups
	ui["group_order"] = settings.GroupOrder
	ui["lobby_enabled"] = settings.LobbyEnabled
	ui["lobby_in_monitor"] = settings.LobbyInMonitor
	payload["ui"] = ui

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// SaveUISettings persists UI settings to the config file.
func (c *Config) SaveUISettings() error {
	if c == nil || c.Paths == nil {
		return nil
	}
	return saveUISettings(c.Paths.ConfigPath, c.UI)
}
