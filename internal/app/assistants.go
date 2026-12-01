package app

import (
	appPty "github.com/Skowt/medusa/internal/pty"
	"github.com/Skowt/medusa/internal/ui/common"
	"github.com/Skowt/medusa/internal/workspaceops"
)

// Assistants the New Tab dialog can launch. The values are what ride in
// data.TabInfo.Assistant and pty.AgentType, so they must not change.
const (
	assistantClaude = workspaceops.AssistantClaude
	assistantCodex  = workspaceops.AssistantCodex
	assistantGemini = workspaceops.AssistantGemini
)

// assistantOptions returns the "Assistant" cycler's choices. Cycling it
// rebuilds the dialog around the chosen assistant, since the fields below it
// belong to that assistant and to no other.
func assistantOptions() []common.SelectOption {
	return []common.SelectOption{
		{
			Value:       assistantClaude,
			Label:       "Claude Code",
			Description: "Anthropic's Claude Code, scoped to this workspace's profile.",
		},
		{
			Value:       assistantCodex,
			Label:       "Codex",
			Description: "OpenAI's Codex CLI. Its first tab in a profile asks you to trust Medusa's activity hooks once.",
		},
		{
			Value:       assistantGemini,
			Label:       "Gemini",
			Description: "Google's Antigravity CLI (agy). Its first tab in a profile runs agy's one-time setup and Google sign-in; each profile signs in separately.",
		},
	}
}

// geminiModeOptions returns the Gemini "Starting Mode" choices, the values
// agy --mode accepts. Descriptions are paraphrased from agy's own.
func geminiModeOptions() []common.SelectOption {
	return []common.SelectOption{
		{
			Value:       appPty.GeminiModeAuto,
			Label:       "Auto",
			Description: "agy's default. Edits and commands it judges safe run without asking; anything riskier asks first.",
		},
		{
			Value:       appPty.GeminiModeAcceptEdits,
			Label:       "Accept Edits",
			Description: "File edits are approved automatically; every command asks first.",
		},
		{
			Value:       appPty.GeminiModePlan,
			Label:       "Plan",
			Description: "Read-only planning. agy explores and proposes a plan without changing anything.",
		},
	}
}

// codexSandboxOptions returns the "Sandbox" cycler's choices, the policies
// codex --sandbox accepts. Descriptions are paraphrased from Codex's own
// sandbox documentation.
func codexSandboxOptions() []common.SelectOption {
	return []common.SelectOption{
		{
			Value:       appPty.CodexSandboxWorkspace,
			Label:       "Workspace Write",
			Description: "Codex may read anywhere and write inside the worktree. Network access still needs approval.",
		},
		{
			Value:       appPty.CodexSandboxReadOnly,
			Label:       "Read Only",
			Description: "Read-only exploration. Codex can inspect the worktree but cannot change it.",
		},
		{
			Value:       appPty.CodexSandboxFullAccess,
			Label:       "Full Access",
			Description: "No sandbox at all. Combined with approvals off, nothing stands between Codex and the machine.",
		},
	}
}

func codexStartingModeOptions() []common.SelectOption {
	return []common.SelectOption{
		{
			Value:       "default",
			Label:       "Default",
			Description: "Codex uses its own approval settings and asks when needed.",
		},
		{
			Value:       "auto",
			Label:       "Auto",
			Description: "Codex automatically reviews approvals and uses its required workspace-write sandbox. The Sandbox setting below applies to Default mode.",
		},
	}
}
