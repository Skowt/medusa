package hooks

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

// This file reads the Antigravity CLI's terminal status reports, the second of
// the two channels a Gemini tab's activity arrives on.
//
// agy's hooks cover a turn starting, its tools, its questions and its end. They
// do not cover two moments that matter: a permission prompt (PreToolUse fires
// before agy decides to ask, and nothing fires while the prompt is up), and a
// turn the user cancels or an approval they decline (no Stop fires at all). Both
// are reported on agy's terminal status stream, OSC 7501:
//
//	ESC ] 7501 ; state=blocked:kind=permission:app=antigravity:msg=<base64> BEL
//
// tmux drops OSC sequences it does not know, so the stream never reaches
// Medusa's vterm. A Gemini pane therefore pipes its own output
// (tmux pipe-pane) into `medusa-hook-emit -osc7501`, which feeds it to a
// StatusScanner and forwards the states that matter over the hooks socket.

// osc7501Prefix opens a status report.
var osc7501Prefix = []byte("\x1b]7501;")

// maxStatusReport bounds one report. Reports are short (state, kind, app and a
// brief message); anything longer is not one and is skipped, so a stray prefix
// cannot make the scanner buffer the rest of the pane's output.
const maxStatusReport = 4096

// TerminalStatus is one decoded OSC 7501 report.
type TerminalStatus struct {
	State   string // working, blocked, idle, done, failed
	Kind    string // what a blocked state is waiting on: permission, question, auth
	Message string // decoded msg field, if any
}

// StatusScanner extracts OSC 7501 reports from a terminal byte stream. Reports
// may be split across reads, so it keeps the unfinished tail between calls.
type StatusScanner struct {
	pending []byte
}

// Feed consumes the next chunk of the stream and returns every complete report
// it finished.
func (s *StatusScanner) Feed(chunk []byte) []TerminalStatus {
	s.pending = append(s.pending, chunk...)
	var out []TerminalStatus
	for {
		start := bytes.Index(s.pending, osc7501Prefix)
		if start < 0 {
			s.keepPossiblePrefix()
			return out
		}
		body := s.pending[start+len(osc7501Prefix):]
		end, termLen := statusTerminator(body)
		if end < 0 {
			if len(body) > maxStatusReport {
				s.pending = s.pending[start+len(osc7501Prefix):] // not a report; skip its prefix
				continue
			}
			s.pending = s.pending[start:]
			return out
		}
		if status, ok := parseTerminalStatus(string(body[:end])); ok {
			out = append(out, status)
		}
		s.pending = body[end+termLen:]
	}
}

// keepPossiblePrefix drops everything but a tail that could still grow into
// the report prefix, so the buffer stays a few bytes long between reports.
func (s *StatusScanner) keepPossiblePrefix() {
	keep := len(osc7501Prefix) - 1
	if len(s.pending) <= keep {
		return
	}
	tail := s.pending[len(s.pending)-keep:]
	if i := bytes.IndexByte(tail, 0x1b); i >= 0 {
		s.pending = append(s.pending[:0], tail[i:]...)
		return
	}
	s.pending = s.pending[:0]
}

// statusTerminator finds the end of an OSC body: BEL, or ST (ESC \).
func statusTerminator(body []byte) (int, int) {
	for i, b := range body {
		switch b {
		case 0x07:
			return i, 1
		case 0x1b:
			if i+1 < len(body) && body[i+1] == '\\' {
				return i, 2
			}
			if i+1 >= len(body) {
				return -1, 0 // ESC may be the first half of an ST still to come
			}
		}
	}
	return -1, 0
}

// parseTerminalStatus reads a report body: colon-separated key=value fields.
// msg is base64, which is what lets it carry colons.
func parseTerminalStatus(body string) (TerminalStatus, bool) {
	var st TerminalStatus
	for _, field := range strings.Split(body, ":") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			continue
		}
		switch key {
		case "state":
			st.State = value
		case "kind":
			st.Kind = value
		case "msg":
			if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
				st.Message = string(decoded)
			}
		}
	}
	return st, st.State != ""
}

// StatusEvent maps a terminal status onto the hook event it stands for, or
// reports false when it should not be forwarded.
//
//   - blocked on a permission or a question is the needs-input signal agy's
//     hooks cannot give for an approval. It is sent as PermissionRequest, which
//     the state machine reads as "the user was asked" for any tab whose
//     approvals are not auto-reviewed. Other blocked kinds are not forwarded:
//     agy reports blocked:auth for a moment at every launch, before it has
//     checked the sign-in, and pinging for that would be noise.
//   - idle and done mean the agent is waiting for the next prompt. They are
//     sent as Stop, so a cancelled turn or a declined approval — neither of
//     which runs a Stop hook — still clears the tab. agy reports working, not
//     done, while background work is pending, so this never cuts short a
//     SubagentWait.
//   - failed is a turn that ended on an error.
//   - working is not forwarded: the hooks already report it, and a busy event
//     that arrived late could revive a spinner after the turn's Stop.
func StatusEvent(st TerminalStatus) (EventType, bool) {
	switch st.State {
	case "blocked":
		if st.Kind == "permission" || st.Kind == "question" {
			return EventPermissionRequest, true
		}
	case "idle", "done":
		return EventStop, true
	case "failed":
		return EventStopFailure, true
	}
	return "", false
}

// BuildStatusLine converts a terminal status into the socket line for a
// session, or nil when the status is not forwarded. It carries no outstanding
// count: a status says nothing about background work, so the state machine
// keeps whatever the last Stop hook reported.
func BuildStatusLine(st TerminalStatus, session string, now time.Time) []byte {
	event, ok := StatusEvent(st)
	if !ok || session == "" {
		return nil
	}
	line := eventLine{
		Event:   string(event),
		TS:      now.UnixNano(),
		Session: session,
	}
	buf, err := json.Marshal(line)
	if err != nil {
		return nil
	}
	return append(buf, '\n')
}
