package app

import (
	"testing"

	"github.com/Skowt/medusa/internal/data"
	"github.com/Skowt/medusa/internal/hooks"
	appPty "github.com/Skowt/medusa/internal/pty"
)

// A Gemini tab's activity arrives on two channels: agy's hooks (mapped to
// Medusa's event names in config.geminiHookEvents) and its OSC 7501 terminal
// status (mapped by hooks.StatusEvent). These sequences are the ones agy 1.5.20
// produced for real; each must end in the right state with one ping at most.

func geminiTool(tool string, n int) hookActivityEvent {
	return hookActivityEvent{Event: hooks.EventPreToolUse, Timestamp: stamp(n), Outstanding: hooks.OutstandingUnknown, Tool: tool}
}

// statusEvent is what the OSC reader sends for a terminal status.
func statusEvent(state, kind string, n int) hookActivityEvent {
	evt, ok := hooks.StatusEvent(hooks.TerminalStatus{State: state, Kind: kind})
	if !ok {
		panic("status " + state + " is not forwarded")
	}
	return hookActivityEvent{Event: evt, Timestamp: stamp(n), Outstanding: hooks.OutstandingUnknown}
}

func TestGeminiTurnPingsOnceWhenBothChannelsReportTheEnd(t *testing.T) {
	a := newHookTestApp()
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(0))) // PreInvocation
	applyEvent(a, "ws", geminiTool("run_command", 1))
	applyEvent(a, "ws", ev(hooks.EventPostToolUse, hooks.OutstandingUnknown, stamp(2)))
	if tr := applyEvent(a, "ws", ev(hooks.EventStop, 0, stamp(3))); tr != hookTransitionReady { // fullyIdle: true
		t.Fatalf("Stop transition = %v, want ready", tr)
	}
	if tr := applyEvent(a, "ws", statusEvent("done", "", 4)); tr != hookTransitionNone {
		t.Fatalf("the status report of the same end pinged again: %v", tr)
	}
}

// Nothing runs a hook while agy's permission prompt is up; only the status
// stream says so. Declining runs no Stop hook either, so the stream's idle is
// the only thing that clears the tab.
func TestGeminiDeclinedApprovalClearsFromTheStatusStream(t *testing.T) {
	a := newHookTestApp()
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(0)))
	applyEvent(a, "ws", geminiTool("run_command", 1))
	if tr := applyEvent(a, "ws", statusEvent("blocked", "permission", 2)); tr != hookTransitionNeedsInput {
		t.Fatalf("permission prompt transition = %v, want needsInput", tr)
	}
	if tr := applyEvent(a, "ws", statusEvent("idle", "", 3)); tr != hookTransitionNone {
		t.Fatalf("declining pinged: %v", tr)
	}
	if _, ok := a.hookWorkspaceStates["ws"]; ok {
		t.Fatalf("declined approval left state %q", a.hookWorkspaceStates["ws"])
	}
}

// Cancelling a turn with Esc runs no Stop hook either.
func TestGeminiCancelledTurnClearsFromTheStatusStream(t *testing.T) {
	a := newHookTestApp()
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(0)))
	applyEvent(a, "ws", geminiTool("view_file", 1))
	applyEvent(a, "ws", statusEvent("idle", "", 2))
	if a.hookActiveIDs()["ws"] {
		t.Fatal("a cancelled turn left the tab busy")
	}
}

// A question arrives on both channels: ask_question as a PreToolUse, and the
// status stream's blocked:question. One ping, and answering it resumes work.
func TestGeminiQuestionPingsOnce(t *testing.T) {
	a := newHookTestApp()
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(0)))
	if tr := applyEvent(a, "ws", geminiTool("ask_question", 1)); tr != hookTransitionNeedsInput {
		t.Fatalf("ask_question transition = %v, want needsInput", tr)
	}
	if tr := applyEvent(a, "ws", statusEvent("blocked", "question", 2)); tr != hookTransitionNone {
		t.Fatalf("the status report of the same question pinged again: %v", tr)
	}
	applyEvent(a, "ws", ev(hooks.EventPostToolUse, hooks.OutstandingUnknown, stamp(3)))
	if !a.hookActiveIDs()["ws"] {
		t.Fatal("answering the question did not resume work")
	}
}

// A Stop with fullyIdle false parks the tab as busy; agy wakes the agent when
// the background work ends and the second Stop is the real end of the turn.
func TestGeminiBackgroundWorkWaitsForTheSecondStop(t *testing.T) {
	a := newHookTestApp()
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(0)))
	if tr := applyEvent(a, "ws", ev(hooks.EventStop, 1, stamp(1))); tr != hookTransitionNone {
		t.Fatalf("Stop with background work pinged: %v", tr)
	}
	if !a.hookActiveIDs()["ws"] {
		t.Fatal("background work must read as busy")
	}
	applyEvent(a, "ws", ev(hooks.EventPostToolUse, hooks.OutstandingUnknown, stamp(2)))
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(3)))
	if tr := applyEvent(a, "ws", ev(hooks.EventStop, 0, stamp(4))); tr != hookTransitionReady {
		t.Fatalf("final Stop transition = %v, want ready", tr)
	}
}

// agy has no automatic approval reviewer, so a permission request always means
// the user was asked, whatever mode the tab runs in.
func TestGeminiApprovalsAreNeverAutoReviewed(t *testing.T) {
	for _, mode := range []string{appPty.GeminiModeAuto, appPty.GeminiModeAcceptEdits, appPty.GeminiModePlan} {
		if tabAutoReviewer(data.TabInfo{Assistant: assistantGemini, GeminiMode: mode, CodexAuto: true}) {
			t.Errorf("a Gemini tab in %s mode was treated as auto-reviewed", mode)
		}
	}
}

// agy reports idle at launch and again as each prompt is submitted, before the
// PreInvocation hook runs. Neither ends any work, so neither may ping.
func TestGeminiIdleWithNothingRunningIsSilent(t *testing.T) {
	a := newHookTestApp()
	if tr := applyEvent(a, "ws", statusEvent("idle", "", 0)); tr != hookTransitionNone {
		t.Fatalf("idle at launch pinged: %v", tr)
	}
	applyEvent(a, "ws", ev(hooks.EventUserPromptSubmit, hooks.OutstandingUnknown, stamp(2)))
	// The idle that preceded the prompt, delivered after it, is older than it.
	if tr := applyEvent(a, "ws", statusEvent("idle", "", 1)); tr != hookTransitionNone {
		t.Fatalf("a late idle pinged: %v", tr)
	}
	if !a.hookActiveIDs()["ws"] {
		t.Fatal("a late idle cleared the turn it preceded")
	}
}
