//go:build e2e

package e2e

import (
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// waitEvent waits until the local log holds an event of the type and returns the types so far.
func (w *logWatch) waitEvent(t *testing.T, typ string) []string {
	t.Helper()
	deadline := time.Now().Add(patience)
	for {
		evs, _ := w.events()
		var types []string
		found := false
		for _, ev := range evs {
			types = append(types, ev.GetType())
			found = found || ev.GetType() == typ
		}
		if found {
			return types
		}
		if time.Now().After(deadline) {
			t.Fatalf("no %s in %s; the log holds %v", typ, w.path, types)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitGone waits until a process has ended.
func waitGone(t *testing.T, what string, pid int) {
	t.Helper()
	deadline := time.Now().Add(patience)
	for syscall.Kill(pid, 0) == nil && !zombie(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("%s (pid %d) still runs", what, pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestLastHumanLeaveEndsTheMeeting: a human and an agent meet with the office CLI. The human
// leaves without ending the meeting. The hub ends the session (dec-end-with-last-member): both
// local logs end with session.ended, both replicators stop, and the agent cannot go on alone.
func TestLastHumanLeaveEndsTheMeeting(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	ada := m.user("ada", "human", m.srv.URL)
	bot := m.user("bot", "agent", m.srv.URL)
	follow := func(env []string) (*logWatch, int) {
		v := m.office(env, "meeting", "join", m.sid)
		pid := int(v["replicatorPid"].(float64))
		t.Cleanup(func() { killPID(pid) })
		return watchLog(t, v["logPath"].(string)), pid
	}
	adaLog, adaRep := follow(ada)
	botLog, botRep := follow(bot)

	m.office(bot, "minutes", "update", "Ada and the bot met.", "--session", m.sid)
	left := m.office(ada, "meeting", "leave", "--session", m.sid)
	if left["sessionEnded"] != true {
		t.Fatalf("meeting leave of the last human member: %v, want sessionEnded", left)
	}
	for name, w := range map[string]*logWatch{"ada": adaLog, "bot": botLog} {
		types := w.waitEvent(t, events.SessionEnded)
		if n := len(types); n < 2 || types[n-1] != events.SessionEnded || types[n-2] != events.ParticipantLeft {
			t.Errorf("log of %s: %v, want the leave of ada and then the end", name, types)
		}
	}
	waitGone(t, "the replicator of ada", adaRep)
	waitGone(t, "the replicator of the agent", botRep)

	// The agent cannot go on in the ended session.
	_, errOut, code := contracttest.Run(t, "office", bot, "say", "Is anybody there?", "--session", m.sid)
	if code == 0 || !strings.Contains(errOut, "ended") {
		t.Errorf("say of the agent after the end: exit %d, %q, want a refusal that names the end", code, errOut)
	}
	// The minutes of the session are stored, as at an end by a participant.
	got := m.office(ada, "minutes", "show", m.sid)
	mins, _ := got["minutes"].(map[string]any)
	if text, _ := mins["text"].(string); !strings.Contains(text, "Ada and the bot met.") {
		t.Errorf("minutes after the end: %v", got)
	}
}
