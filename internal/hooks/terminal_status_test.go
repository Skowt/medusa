package hooks

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func report(body string) string { return "\x1b]7501;" + body + "\x07" }

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// The reports below are the ones agy 1.5.20 actually wrote while a turn asked a
// question, hit a permission prompt, was declined, and then completed.
func TestStatusScannerReadsAgyReports(t *testing.T) {
	stream := "\x1b[?25l" + report("state=blocked:kind=auth:app=antigravity:msg="+b64("Sign in required")) +
		"text" + report("state=idle:app=antigravity") +
		report("state=working:app=antigravity") +
		"\x1b]7501;state=blocked:kind=permission:app=antigravity:msg=" + b64("Approve Bash") + "\x1b\\" +
		report("state=done:app=antigravity:msg="+b64("Task complete"))

	var s StatusScanner
	got := s.Feed([]byte(stream))
	want := []TerminalStatus{
		{State: "blocked", Kind: "auth", Message: "Sign in required"},
		{State: "idle"},
		{State: "working"},
		{State: "blocked", Kind: "permission", Message: "Approve Bash"},
		{State: "done", Message: "Task complete"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d reports %+v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("report %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// pipe-pane delivers the stream in arbitrary chunks, so a report split at any
// byte — inside the prefix, the body, or between ESC and \ of the terminator —
// must still come out whole, exactly once.
func TestStatusScannerHandlesEverySplit(t *testing.T) {
	stream := "abc\x1b[0m" + "\x1b]7501;state=blocked:kind=question:app=antigravity\x1b\\" + "tail"
	for cut := 0; cut <= len(stream); cut++ {
		var s StatusScanner
		got := append(s.Feed([]byte(stream[:cut])), s.Feed([]byte(stream[cut:]))...)
		if len(got) != 1 || got[0].State != "blocked" || got[0].Kind != "question" {
			t.Fatalf("split at %d: got %+v", cut, got)
		}
	}
}

// Between reports the scanner keeps only what could still become a prefix, so
// a long-running pane never grows its buffer.
func TestStatusScannerDoesNotAccumulateOutput(t *testing.T) {
	var s StatusScanner
	chunk := []byte(strings.Repeat("ordinary output \x1b[31mred\x1b[0m\n", 1000))
	for i := 0; i < 50; i++ {
		if got := s.Feed(chunk); len(got) != 0 {
			t.Fatalf("found reports in plain output: %+v", got)
		}
	}
	if len(s.pending) >= len(osc7501Prefix) {
		t.Errorf("scanner kept %d bytes of plain output", len(s.pending))
	}
}

// An unterminated prefix must not swallow the rest of the stream.
func TestStatusScannerSkipsAnUnterminatedPrefix(t *testing.T) {
	var s StatusScanner
	s.Feed([]byte("\x1b]7501;" + strings.Repeat("x", maxStatusReport+10)))
	got := s.Feed([]byte(report("state=done:app=antigravity")))
	if len(got) != 1 || got[0].State != "done" {
		t.Errorf("report after an unterminated prefix: %+v", got)
	}
}

func TestStatusEvent(t *testing.T) {
	cases := []struct {
		st   TerminalStatus
		want EventType
		ok   bool
	}{
		{TerminalStatus{State: "blocked", Kind: "permission"}, EventPermissionRequest, true},
		{TerminalStatus{State: "blocked", Kind: "question"}, EventPermissionRequest, true},
		// agy reports blocked:auth for a moment at every launch.
		{TerminalStatus{State: "blocked", Kind: "auth"}, "", false},
		{TerminalStatus{State: "idle"}, EventStop, true},
		{TerminalStatus{State: "done"}, EventStop, true},
		{TerminalStatus{State: "failed"}, EventStopFailure, true},
		// Busy is the hooks' job; a late one could revive a cleared spinner.
		{TerminalStatus{State: "working"}, "", false},
		{TerminalStatus{State: "mystery"}, "", false},
	}
	for _, c := range cases {
		got, ok := StatusEvent(c.st)
		if got != c.want || ok != c.ok {
			t.Errorf("StatusEvent(%+v) = %q, %v; want %q, %v", c.st, got, ok, c.want, c.ok)
		}
	}
}

// A status line goes through the same server parse as a hook's, and carries no
// outstanding count: a status says nothing about background work.
func TestBuildStatusLine(t *testing.T) {
	now := time.Unix(1_700_000_000, 5)
	line := BuildStatusLine(TerminalStatus{State: "blocked", Kind: "permission", Message: "Approve Bash"}, "ws-1", now)
	got := decodeLine(t, line)
	if ts, _ := num(t, got, "ts"); got["event"] != "PermissionRequest" || got["session"] != "ws-1" || ts != now.UnixNano() {
		t.Errorf("line = %v", got)
	}
	if _, ok := got["outstanding"]; ok {
		t.Errorf("status line carries an outstanding count: %v", got)
	}
	if BuildStatusLine(TerminalStatus{State: "working"}, "ws-1", now) != nil {
		t.Error("working was forwarded")
	}
	if BuildStatusLine(TerminalStatus{State: "done"}, "", now) != nil {
		t.Error("a status with no session was forwarded")
	}
}
