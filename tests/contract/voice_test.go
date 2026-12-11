package contract

// Contract tests of the voice (bb-voice) through if-audio-out. The voice runs inside
// "office meeting join --speak" as a real process. The speech program is a fake that
// speak.command of the user file names: it records the text that it gets on stdin. The tests look only at
// that record, at the local log and at the output of the command.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// speakConfig writes a user file with the section speak into a new configuration folder and
// returns the environment that points the client to it. command is the list that speak.command
// gets; an empty voice leaves out speak.voice. JSON is YAML, so the text needs no quoting.
func speakConfig(t *testing.T, voice string, command ...string) []string {
	t.Helper()
	speak := map[string]any{}
	if voice != "" {
		speak["voice"] = voice
	}
	if len(command) > 0 {
		speak["command"] = command
	}
	b, err := json.Marshal(map[string]any{"speak": speak})
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dir := filepath.Join(home, "agentic-office", "client")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"XDG_CONFIG_HOME=" + home}
}

// recorder returns the environment for a fake speech program and a function that reads what it
// recorded: one line per spoken text. The program takes "speaking" seconds after it recorded the
// text, so that a text counts as being spoken for that long and the next ones wait in the queue.
// It writes "done" only if the voice did not cut it.
func recorder(t *testing.T, speaking string) ([]string, func() []string) {
	t.Helper()
	rec := filepath.Join(t.TempDir(), "spoken.txt")
	cmd := `IFS= read -r line; printf 'say %s\n' "$line" >> '` + rec + `'; sleep ` + speaking +
		`; printf 'done %s\n' "$line" >> '` + rec + `'`
	return speakConfig(t, "", "sh", "-c", cmd), func() []string {
		b, err := os.ReadFile(rec)
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	}
}

// readLines returns the lines of a file, or nil while the file does not exist or is empty.
func readLines(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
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
	u.env = append(append([]string(nil), ada.env...), "PATH="+t.TempDir())
	v, code := u.call("meeting", "join", sid, "--speak")
	e, _ := v["error"].(map[string]any)
	if code != 1 || e == nil || !strings.Contains(e["message"].(string), "no speech program") {
		t.Fatalf("want exit 1 and no speech program, got exit %d: %v", code, v)
	}
	// The failed join did not join.
	ada.fails(1, "no_session", "say", "hello")
	ada.fails(2, "usage", "meeting", "join", sid, "--voice", "Anna")
}

// A speech command that does not exist stops the join at once and names the program.
func TestVoiceCommandNotFound(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	u := *ada
	u.env = append(append([]string(nil), ada.env...), speakConfig(t, "", "/no/such/speak-program")...)
	v, code := u.call("meeting", "join", sid, "--speak")
	e, _ := v["error"].(map[string]any)
	if code != 1 || e == nil || !strings.Contains(e["message"].(string), "/no/such/speak-program") {
		t.Fatalf("want exit 1 and the name of the program, got exit %d: %v", code, v)
	}
	ada.fails(1, "no_session", "say", "hello")
}

// The voice of the file goes to the command in OFFICE_SPEAK_VOICE, and --voice wins over the file.
func TestVoiceNameReachesTheCommand(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	bot.join(sid)
	rec := filepath.Join(t.TempDir(), "voices.txt")
	script := `IFS= read -r line; printf '%s: %s\n' "$OFFICE_SPEAK_VOICE" "$line" >> '` + rec + `'`
	spoken := func() []string { return readLines(rec) }

	joinSpeaking(t, ada, sid, speakConfig(t, "FromFile", "sh", "-c", script))
	bot.ok("say", "one")
	waitSpoken(t, spoken, "FromFile: one")
}

func TestVoiceFlagWinsOverFile(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	bot.join(sid)
	rec := filepath.Join(t.TempDir(), "voices.txt")
	script := `IFS= read -r line; printf '%s: %s\n' "$OFFICE_SPEAK_VOICE" "$line" >> '` + rec + `'`
	spoken := func() []string { return readLines(rec) }
	e := append(append([]string(nil), ada.env...), speakConfig(t, "FromFile", "sh", "-c", script)...)
	view := contracttest.Start(t, "office", e, "meeting", "join", sid, "--foreground", "--speak", "--voice", "FromFlag", "--json")
	if _, err := view.Stdout.ReadString('\n'); err != nil {
		t.Fatalf("join --speak: %v\n%s", err, view.Stderr())
	}
	bot.ok("say", "two")
	waitSpoken(t, spoken, "FromFlag: two")
}

// The speech command starts a program, so a project file may not set it, and an unknown key in
// the section is an error that names the file and the key.
func TestVoiceConfigIsChecked(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	cases := []struct{ name, file, want string }{
		{"command in the project file", "speak:\n  command: [sh]\n", "not allowed in a project file"},
		{"unknown key", "speak:\n  volume: 3\n", "unknown key speak.volume"},
		{"empty command", "speak:\n  command: []\n", "speak.command"},
	}
	for _, c := range cases {
		start := t.TempDir()
		if err := os.MkdirAll(filepath.Join(start, ".office"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(start, ".office", "config.yaml"), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		_, errOut, code := contracttest.RunIn(t, start, "office", ada.env, nil, "meeting", "join", sid, "--speak")
		if code != 2 || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: exit %d, want 2 and %q in %q", c.name, code, c.want, errOut)
		}
	}
	// Without --speak, the section is not read: a plain join is not affected by a bad file.
}

// A speech command that fails, for example with a voice that it does not know, does not leave the
// user in silence: the voice says so, and the speech program of the system speaks that text and
// the later ones. The command is not tried again for each sentence.
func TestVoiceFallsBackToTheSystem(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	bot := m.user("bot", "Bot", "agent")
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	bot.join(sid)

	// The speech programs of the system are fakes that record what they get.
	bin, rec := t.TempDir(), filepath.Join(t.TempDir(), "fallback.txt")
	fake := "#!/bin/sh\nprintf '%s %s\\n' \"$*\" \"$(cat)\" >> '" + rec + "'\n"
	for _, name := range []string{"say", "spd-say", "espeak-ng"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	tries := filepath.Join(t.TempDir(), "tries.txt")
	failing := `cat >/dev/null; echo try >> '` + tries + `'; echo "unknown voice" >&2; exit 1`
	env := append(speakConfig(t, "NoSuchVoice", "sh", "-c", failing),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	joinSpeaking(t, ada, sid, env)

	bot.ok("say", "first sentence")
	bot.ok("say", "second sentence")
	waitUntil(t, patience, "both sentences from the system", func() bool {
		return strings.Contains(strings.Join(readLines(rec), "\n"), "first sentence") &&
			strings.Contains(strings.Join(readLines(rec), "\n"), "second sentence")
	})
	if got := readLines(tries); len(got) != 1 {
		t.Fatalf("the failing command is tried once, then the system speaks: %d tries", len(got))
	}
}
