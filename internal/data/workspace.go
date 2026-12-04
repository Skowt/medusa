package data

import (
	"crypto/sha1"
	"encoding/hex"
	"path/filepath"
	"time"
)

// Runtime constants for workspace execution backends
const (
	RuntimeLocalWorktree = "local-worktree"
	// RuntimeLocalCheckout marks a workspace that works directly in the source
	// repo's own checkout instead of a worktree of its own. Nothing was created
	// on disk for it, so nothing may be deleted for it either.
	RuntimeLocalCheckout = "local-checkout"
	// RuntimeLobby marks a profile's Lobby: an agent session with no repo,
	// built by medusa itself rather than created by the user. See lobby.go.
	RuntimeLobby = "lobby"
)

// OrphanType identifies why a workspace is orphaned.
type OrphanType int

const (
	OrphanNone      OrphanType = iota // Not orphaned
	OrphanMetadata                    // Registry/metadata exists but worktree directory is missing
	OrphanDirectory                   // Directory exists under workspaces root but no metadata references it
)

// WorkspaceStatus represents the lifecycle status of a workspace
type WorkspaceStatus string

const (
	StatusNone     WorkspaceStatus = "" // default/no status set
	StatusStarted  WorkspaceStatus = "started"
	StatusBlocked  WorkspaceStatus = "blocked"
	StatusReview   WorkspaceStatus = "review"
	StatusMerged   WorkspaceStatus = "merged"
	StatusArchived WorkspaceStatus = "archived"
)

// NextStatus returns the status the manual status toggle moves to from the
// given one. Review comes before Blocked: a workspace normally reaches review
// on its way to merged, and blocked is the exception, so the common path is
// the shorter one. Both the dashboard and the center info tab cycle through
// here so the two can never disagree on the order.
func NextStatus(current WorkspaceStatus) WorkspaceStatus {
	switch current {
	case StatusNone, StatusStarted:
		return StatusReview
	case StatusReview:
		return StatusBlocked
	case StatusBlocked:
		return StatusMerged
	case StatusMerged, StatusArchived:
		return StatusNone
	default:
		return StatusStarted
	}
}

// RepoRef identifies a source git repository
type RepoRef struct {
	Path string `json:"path"` // Absolute path to the source repo
	Name string `json:"name"` // Basename
}

// WorktreeRef identifies a worktree created from a repo
type WorktreeRef struct {
	Branch string `json:"branch"`
	Base   string `json:"base"`
	Root   string `json:"root"` // Worktree directory on disk
}

// TabInfo stores information about an open tab
type TabInfo struct {
	Assistant   string `json:"assistant"`
	Name        string `json:"name"`
	SessionName string `json:"session_name,omitempty"`
	// LaunchSessionName is the MEDUSA_SESSION_NAME the tab's agent was started
	// with, recorded when a workspace rename moves SessionName away from it.
	// The running agent cannot learn the new name, so its hooks keep sending
	// this one until it is relaunched.
	LaunchSessionName        string `json:"launch_session_name,omitempty"`
	Status                   string `json:"status,omitempty"`
	ActivityState            string `json:"activity_state,omitempty"`
	ClaudeSessionID          string `json:"claude_session_id,omitempty"`
	Isolated                 bool   `json:"isolated,omitempty"`
	AllowUnsandboxedCommands bool   `json:"allow_unsandboxed_commands,omitempty"`
	PermissionMode           string `json:"permission_mode,omitempty"`
	Fullscreen               bool   `json:"fullscreen,omitempty"` // Claude launched in fullscreen TUI mode.
	CodexSandbox             string `json:"codex_sandbox,omitempty"`
	CodexAuto                bool   `json:"codex_auto,omitempty"`
	// GeminiMode is agy's --mode (auto, accept-edits, plan) for a Gemini tab.
	GeminiMode string `json:"gemini_mode,omitempty"`
	// ScriptFullCmd is the env-prefixed shell command for script tabs,
	// persisted so Restart can rerun the same command after a medusa restart.
	ScriptFullCmd string `json:"script_full_cmd,omitempty"`
}

// ScriptsConfig holds the setup/run/archive script commands
type ScriptsConfig struct {
	Setup   string `json:"setup"`
	Run     string `json:"run"`
	Archive string `json:"archive"`
}

// Workspace represents a unified workspace with one or more repos
type Workspace struct {
	// Identity
	Name    string    `json:"name"`
	Created time.Time `json:"created"`
	storeID WorkspaceID

	// StableID is the workspace's identity outright, minted once when the
	// workspace is created and never recomputed. Deriving the ID from repo
	// path plus root instead — which is still the fallback below, for every
	// workspace written before this field existed — cannot tell two workspaces
	// apart when they share a root, and a workspace that owns no worktree has
	// the source repo as its root. Two of those over one repo hashed to the
	// same ID and the second overwrote the first in the store.
	StableID WorkspaceID `json:"id,omitempty"`

	// Repos and worktrees (parallel slices, same length)
	Repos     []RepoRef     `json:"repos"`
	Worktrees []WorktreeRef `json:"worktrees"`

	// Execution
	Runtime string `json:"runtime"` // local-worktree, local-checkout, cloud-sandbox

	// Agent config
	Assistant string `json:"assistant"` // claude, codex, gemini
	Profile   string `json:"profile"`   // Named profile (stored directly)

	// Scripts
	Scripts    ScriptsConfig `json:"scripts"`
	ScriptMode string        `json:"script_mode"`

	// Environment
	Env map[string]string `json:"env"`
	// Port is the WORKSPACE_PORT base allocated to this workspace, persisted so
	// it survives medusa restarts: services started on it (a per-workspace DB
	// container) and the agent's WORKSPACE_PORT must keep agreeing. 0 = not yet
	// allocated.
	Port int `json:"port,omitempty"`

	// UI state
	OpenTabs       []TabInfo `json:"open_tabs,omitempty"`
	ActiveTabIndex int       `json:"active_tab_index"`

	// Note
	Note  string `json:"note,omitempty"`
	Group string `json:"group,omitempty"` // User-assigned group label; empty = ungrouped

	// SortKey is the manual position of this workspace within its group, as set
	// by drag-and-drop in the dashboard. Zero means "never placed by hand": the
	// dashboard sorts keyed workspaces first, in key order, then unkeyed ones by
	// Created, so a fresh registry orders exactly as it did before manual
	// ordering existed and a newly created workspace lands at the bottom of its
	// group instead of jumping to the top.
	SortKey int `json:"sort_key,omitempty"`

	// Lifecycle
	Status        WorkspaceStatus `json:"status"`
	StatusChanged time.Time       `json:"status_changed,omitempty"`
	ArchivedAt    time.Time       `json:"archived_at,omitempty"`

	// Isolation
	Isolated                 bool   `json:"isolated,omitempty"`                   // Enable Claude sandbox via --settings
	AllowUnsandboxedCommands bool   `json:"allow_unsandboxed_commands,omitempty"` // sandbox.allowUnsandboxedCommands when Isolated
	PermissionMode           string `json:"permission_mode,omitempty"`            // claude --permission-mode value

	// Worktree setup
	CopyIgnored bool `json:"copy_ignored,omitempty"` // Copy gitignored files from source repo

	// Activity state (persisted so indicators like '!' survive restarts)
	ActivityState string `json:"activity_state,omitempty"`

	// Orphan detection (runtime only, not persisted)
	Orphan     OrphanType `json:"-"` // Whether this workspace is orphaned and why
	OrphanPath string     `json:"-"` // For directory orphans: the path on disk
}

// IsOrphaned returns true if the workspace is orphaned (metadata or directory).
func (w Workspace) IsOrphaned() bool {
	return w.Orphan != OrphanNone
}

// WorkspaceID is a unique identifier based on repo+root hash
type WorkspaceID string

// ID returns the workspace's unique identifier: the minted StableID when it
// has one, and otherwise the old hash of primary repo path plus root, so a
// workspace stored before StableID existed keeps the ID everything already
// refers to.
func (w Workspace) ID() WorkspaceID {
	if w.StableID != "" {
		return w.StableID
	}
	if len(w.Repos) == 0 || len(w.Worktrees) == 0 {
		return workspaceIDFromIdentity(w.Name)
	}
	return workspaceIDFromIdentity(workspaceIdentity(w.Repos[0].Path, w.Root()))
}

// Root returns the workspace root directory.
// For single-repo workspaces the worktree IS the root (flat layout).
// For multi-repo workspaces it returns the parent of all worktrees.
func (w Workspace) Root() string {
	if len(w.Worktrees) == 0 {
		return ""
	}
	if len(w.Repos) <= 1 {
		return w.Worktrees[0].Root
	}
	return filepath.Dir(w.Worktrees[0].Root)
}

// PrimaryWorktreeRoot returns the first worktree's root directory.
// Use this for git operations (status, diff) and terminal CWD, since Root() is not a git repo.
func (w Workspace) PrimaryWorktreeRoot() string {
	if len(w.Worktrees) == 0 {
		return ""
	}
	return w.Worktrees[0].Root
}

// PrimaryRepo returns the first repo reference
func (w Workspace) PrimaryRepo() RepoRef {
	if len(w.Repos) == 0 {
		return RepoRef{}
	}
	return w.Repos[0]
}

// IsMultiRepo returns true if this workspace spans multiple repos
func (w Workspace) IsMultiRepo() bool {
	return len(w.Repos) > 1
}

// SecondaryRoots returns non-primary worktree root paths (for sandbox git-dir whitelisting)
func (w Workspace) SecondaryRoots() []string {
	if len(w.Worktrees) <= 1 {
		return nil
	}
	roots := make([]string, len(w.Worktrees)-1)
	for i := 1; i < len(w.Worktrees); i++ {
		roots[i-1] = w.Worktrees[i].Root
	}
	return roots
}

// AllRoots returns all worktree root paths
func (w Workspace) AllRoots() []string {
	roots := make([]string, len(w.Worktrees))
	for i, wt := range w.Worktrees {
		roots[i] = wt.Root
	}
	return roots
}

// Branch returns the primary worktree branch
func (w Workspace) Branch() string {
	if len(w.Worktrees) == 0 {
		return ""
	}
	return w.Worktrees[0].Branch
}

// Base returns the primary worktree base ref
func (w Workspace) Base() string {
	if len(w.Worktrees) == 0 {
		return ""
	}
	return w.Worktrees[0].Base
}

// Archived returns true if the workspace has archived status
func (w Workspace) Archived() bool {
	return w.Status == StatusArchived
}

// IsPrimaryCheckout returns true if this is the primary checkout (root == repo
// path). The comparison goes through NormalizePath rather than comparing the
// strings, because this is what gates deleting the root directory: a trailing
// separator or a symlinked path on one side and not the other would answer
// "this is a worktree" about the user's own repo.
func (w Workspace) IsPrimaryCheckout() bool {
	if len(w.Repos) == 0 || len(w.Worktrees) == 0 {
		return false
	}
	return NormalizePath(w.Worktrees[0].Root) == NormalizePath(w.Repos[0].Path)
}

// UsesWorktree reports whether this workspace has a git worktree of its own,
// as opposed to pointing straight at the source repo's checkout. The paths are
// the truth here rather than Runtime, so a workspace written before the
// runtime tag existed still answers correctly. A Lobby is the one exception:
// it has no repo to compare against, and the directory it runs in belongs to
// the profile, so nothing may ever treat it as a worktree medusa can remove.
func (w Workspace) UsesWorktree() bool {
	if w.IsLobby() {
		return false
	}
	return len(w.Worktrees) > 0 && !w.IsPrimaryCheckout()
}

// IsMainBranch returns true if this workspace is on main or master branch
func (w Workspace) IsMainBranch() bool {
	branch := w.Branch()
	return branch == "main" || branch == "master"
}

// NewWorkspace creates a new single-repo Workspace with the current timestamp and defaults
func NewWorkspace(name, branch, base, repo, root string) *Workspace {
	return &Workspace{
		Name:     name,
		StableID: mintWorkspaceID(repo, root, name),
		Repos: []RepoRef{
			{Path: repo, Name: filepath.Base(repo)},
		},
		Worktrees: []WorktreeRef{
			{Branch: branch, Base: base, Root: root},
		},
		Created:    time.Now(),
		Runtime:    RuntimeLocalWorktree,
		Assistant:  "claude",
		ScriptMode: "nonconcurrent",
		Env:        make(map[string]string),
	}
}

// NewCheckoutWorkspace creates a workspace that works in the source repo's own
// checkout. Its root IS the repo, so it owns no directory and no branch of its
// own — see deleteWorkspace, which must not remove either.
func NewCheckoutWorkspace(name, branch, repo string) *Workspace {
	ws := NewWorkspace(name, branch, "", repo, repo)
	ws.Runtime = RuntimeLocalCheckout
	return ws
}

// NewMultiRepoWorkspace creates a multi-repo Workspace
func NewMultiRepoWorkspace(name string, repos []RepoRef, worktrees []WorktreeRef) *Workspace {
	ws := &Workspace{
		Name:       name,
		Repos:      repos,
		Worktrees:  worktrees,
		Created:    time.Now(),
		Runtime:    RuntimeLocalWorktree,
		Assistant:  "claude",
		ScriptMode: "nonconcurrent",
		Env:        make(map[string]string),
	}
	if len(repos) > 0 {
		ws.StableID = mintWorkspaceID(repos[0].Path, ws.Root(), name)
	}
	return ws
}

func workspaceIDFromIdentity(identity string) WorkspaceID {
	hash := sha1.Sum([]byte(identity))
	return WorkspaceID(hex.EncodeToString(hash[:8]))
}

// mintWorkspaceID produces the identity a newly created workspace is stamped
// with. It folds the name in on top of repo and root, because a workspace that
// owns no worktree has the source repo as its root and those two alone are
// therefore identical for every such workspace over one repo.
//
// The value is deliberately a pure function of its inputs rather than a random
// one: the dashboard builds a placeholder workspace to render while creation is
// in flight, and the placeholder has to carry the same ID as the workspace that
// eventually replaces it. Uniqueness still holds, because two live workspaces
// may not share a name.
//
// It is stored in StableID at creation and never recomputed, so a later rename
// does not move it — which matters because PTY reader goroutines capture the ID
// when they start and stamp it on every message they emit.
func mintWorkspaceID(repo, root, name string) WorkspaceID {
	return workspaceIDFromIdentity("minted\n" + workspaceIdentity(repo, root) + "\n" + name)
}
