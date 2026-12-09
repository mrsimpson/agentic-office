package contract

// Contract tests of the voice (bb-voice) through if-audio-out. The voice runs inside
// "office meeting join --speak" as a real process. The speech program is a fake that
// OFFICE_SPEAK_COMMAND names: it records the text that it gets on stdin. The tests look only at
// that record, at the local log and at the output of the command.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// recorder returns the environment for a fake speech program and a function that reads what it
// recorded: one line per spoken text. The program takes "speaking" seconds after it recorded the
// text, so that a text counts as being spoken for that long and the next ones wait in the queue.
// It writes "done" only if the voice did not cut it.
func recorder(t *testing.T, speaking string) ([]string, func() []string) {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "spoken.txt")
	cmd := `IFS= read -r line; printf 'say %s\n' "$line" >> '` + rec + `'; sleep ` + speaking +
		`; printf 'done %s\n' "$line" >> '` + rec + `'`
	return []string{"OFFICE_SPEAK_COMMAND=" + cmd, "OFFICE_SPEAK_VOICE="}, func() []string {
		b, err := os.ReadFile(rec)
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
}

func waitSpoken(t *testing.T, spoken func() []string, want ...string) {
	t.Helper()
	waitUntil(t, patience, "spoken "+strings.Join(want, " | "), func() bool {
		got := spoken()
		if len(got) < len(want) {
			return false
		}
		for i, w := range want {
			if got[i] != w {
				t.Fatalf("spoken: got %q, want %q", got, want)
			}
		}
		return true
	})
}

// joinSpeaking starts "office meeting join --speak" in the foreground as u and returns when the
// join is done: events after this point are not history.
func joinSpeaking(t *testing.T, u *officeUser, sid string, env []string) {
	t.Helper()
	e := append(append([]string(nil), u.env...), env...)
	view := contracttest.Start(t, "office", e, "meeting", "join", sid, "--foreground", "--speak", "--json")
	if _, err := view.Stdout.ReadString('\n'); err != nil {
		t.Fatalf("join --speak: %v\n%s", err, view.Stderr())
	}
}

func TestVoiceSpeaksAgentsOnly(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	bot.join(sid)
	bot.ok("say", "history is not spoken")
	env, spoken := recorder(t, "3")
	joinSpeaking(t, ada, sid, env)

	bot.ok("say", "first agent sentence")
	waitSpoken(t, spoken, "say first agent sentence", "done first agent sentence")
	// The human does not cut anything here: nothing is spoken. A human sentence is never spoken.
	ada.ok("say", "a human sentence")
	// The blocker is spoken while the secret waits behind it; the secret goes off the record
	// before its turn comes.
	bot.ok("say", "blocker")
	waitSpoken(t, spoken, "say first agent sentence", "done first agent sentence", "say blocker")
	_, secret := eventOf(t, bot.ok("say", "an agent secret"))
	bot.ok("utterance", "off-the-record", strconv.Itoa(int(secret.GetId())))
	bot.ok("say", "last agent sentence")
	// The order proves the rest: no history before, no human, and no sentence off the record.
	waitSpoken(t, spoken, "say first agent sentence", "done first agent sentence", "say blocker", "done blocker",
		"say last agent sentence", "done last agent sentence")
}

func TestVoiceHumanCutsTheSpeech(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	bot.join(sid)
	env, spoken := recorder(t, "20")
	joinSpeaking(t, ada, sid, env)

	bot.ok("say", "long one")
	waitSpoken(t, spoken, "say long one")
	bot.ok("say", "queued two") // waits behind the first
	ada.ok("say", "excuse me")  // a human speaks: the speech is cut and the queue is dropped
	bot.ok("say", "after the cut")
	waitSpoken(t, spoken, "say long one", "say after the cut")
	if got := spoken(); len(got) != 2 {
		t.Fatalf("a cut speech never ends and a dropped sentence is never spoken: %q", got)
	}
}

func TestVoiceNeedsASpeechProgram(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	u := *ada
	u.env = append(append([]string(nil), ada.env...), "PATH="+t.TempDir(), "OFFICE_SPEAK_COMMAND=")
	v, code := u.call("meeting", "join", sid, "--speak")
	e, _ := v["error"].(map[string]any)
	if code != 1 || e == nil || !strings.Contains(e["message"].(string), "no speech program") {
		t.Fatalf("want exit 1 and no speech program, got exit %d: %v", code, v)
	}
	// The failed join did not join.
	ada.fails(1, "no_session", "say", "hello")
	ada.fails(2, "usage", "meeting", "join", sid, "--voice", "Anna")
}
