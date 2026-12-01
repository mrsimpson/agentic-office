package contract

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// escapes matches the escape sequences of a terminal: CSI, OSC and two-character sequences.
var escapes = regexp.MustCompile("\x1b\\[[0-9:;<=>?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)|\x1b[@-Z\\\\^_]")

// sessionView is a running session view of "office meeting join" (dec-gateway-cli). The test is
// its terminal: it reads what the view draws, without the escape sequences, and presses keys.
type sessionView struct {
	t  *testing.T
	p  *contracttest.Process
	mu sync.Mutex
	// drawn is everything the view has drawn. The view moves the cursor over cells that stay as
	// they are, so only single words are sure to appear in one piece.
	drawn strings.Builder
}

// viewDesktop is a directory with stand-ins for the programs of the desktop that the view starts:
// the opener of the browser and the clipboard. They write what they get into files.
type viewDesktop struct{ dir string }

func newViewDesktop(t *testing.T) viewDesktop {
	t.Helper()
	d := viewDesktop{dir: t.TempDir()}
	open := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> '" + filepath.Join(d.dir, "opened") + "'\n"
	clip := "#!/bin/sh\ncat > '" + filepath.Join(d.dir, "clip.tmp") + "' && mv '" + filepath.Join(d.dir, "clip.tmp") + "' '" + filepath.Join(d.dir, "clip") + "'\n"
	for name, script := range map[string]string{"xdg-open": open, "open": open, "xclip": clip, "pbcopy": clip} {
		if err := contracttest.WriteExecutable(filepath.Join(d.dir, name), []byte(script)); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func (d viewDesktop) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(d.dir, name))
	return strings.TrimSpace(string(b))
}

// startSessionView joins sid at a terminal of the given size. It runs the build with the stand-in
// for the terminal, because a test has none.
func (u *officeUser) startSessionView(d viewDesktop, sid string, columns, lines string) *sessionView {
	u.m.t.Helper()
	env := append(append([]string{}, u.env...), "OFFICE_FAKE_TERMINAL=1", "OFFICE_NO_UPDATE_CHECK=1", "WAYLAND_DISPLAY=",
		"COLUMNS="+columns, "LINES="+lines, "PATH="+d.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	v := &sessionView{t: u.m.t, p: contracttest.Start(u.m.t, "office-fakerelease", env, "meeting", "join", sid)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := v.p.Stdout.Read(buf)
			v.mu.Lock()
			v.drawn.Write(buf[:n])
			v.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return v
}

func (v *sessionView) text() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return escapes.ReplaceAllString(v.drawn.String(), "")
}

// waitFor waits until the view has drawn word.
func (v *sessionView) waitFor(word string) {
	v.t.Helper()
	deadline := time.Now().Add(patience)
	for !strings.Contains(v.text(), word) {
		select {
		case <-v.p.Done():
			v.t.Fatalf("the session view ended before it showed %q:\n%s", word, v.p.Stderr())
		default:
		}
		if time.Now().After(deadline) {
			v.t.Fatalf("the session view did not show %q:\n%s\n%s", word, v.text(), v.p.Stderr())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (v *sessionView) press(keys string) {
	v.t.Helper()
	if _, err := v.p.Stdin.Write([]byte(keys)); err != nil {
		v.t.Fatal(err)
	}
}

// ended waits until the view has ended and returns what it wrote to stderr.
func (v *sessionView) ended() string {
	v.t.Helper()
	select {
	case <-v.p.Done():
	case <-time.After(patience):
		v.t.Fatalf("the session view did not end:\n%s", v.text())
	}
	if c := v.p.Cmd.ProcessState.ExitCode(); c != 0 {
		v.t.Fatalf("join exit %d: %s", c, v.p.Stderr())
	}
	return v.p.Stderr()
}

// hasEvent reports whether the local log holds an event of typ about the participant pid.
func hasEvent(t *testing.T, path, typ, pid string, n int) func() bool {
	return func() bool {
		got := 0
		for _, l := range readLog(t, path) {
			if l.ev.GetType() == typ && strings.Contains(l.raw, `"`+pid+`"`) {
				got++
			}
		}
		return got >= n
	}
}

// TestCLISessionView: at a terminal, join shows the session and takes the keys of the member.
func TestCLISessionView(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	bob := m.user("bob", "Bobby", "human")
	sid := newSession()
	bj := bob.join(sid)
	bob.ok("say", "xylophone")
	desk := newViewDesktop(t)

	v := ada.startSessionView(desk, sid, "120", "40")
	// The view shows the people, the transcript and the artifacts of the session.
	for _, w := range []string{"Bobby", "xylophone", "PEOPLE", "ARTIFACTS", "Minutes"} {
		v.waitFor(w)
	}
	bob.ok("say", "glockenspiel")
	v.waitFor("glockenspiel")
	bob.ok("hand", "raise", "--topic", "zeppelin")
	v.waitFor("zeppelin")

	// m mutes and unmutes.
	v.press("m")
	waitUntil(t, patience, "participant.paused of ada", hasEvent(t, bj.LogPath, events.ParticipantPaused, "ada", 1))
	v.waitFor("MUTED")
	v.press("m")
	waitUntil(t, patience, "participant.resumed of ada", hasEvent(t, bj.LogPath, events.ParticipantResumed, "ada", 1))

	// j copies the join command, g an invitation link for a guest.
	v.press("j")
	waitUntil(t, patience, "the join command in the clipboard", func() bool {
		return desk.read("clip") == "office meeting join "+sid+" --tenant "+contracttest.DefaultTenant
	})
	v.press("g")
	waitUntil(t, patience, "an invitation link in the clipboard", func() bool {
		return strings.Contains(desk.read("clip"), "/guest/"+sid+"?code=")
	})
	if strings.Contains(v.text(), "?code=") {
		t.Error("the view shows the invitation link")
	}
	// p opens the portal. Join opened no stage by itself.
	v.press("p")
	waitUntil(t, patience, "the portal in the browser", func() bool { return strings.Contains(desk.read("opened"), "/portal") })
	if strings.Contains(desk.read("opened"), "/stage/") {
		t.Errorf("join opened the stage: %s", desk.read("opened"))
	}

	// q asks first: n stays, y quits the view. Ada is still in the session.
	v.press("q")
	v.waitFor("Quit")
	v.press("n")
	v.press("q")
	v.press("y")
	if errOut := v.ended(); !strings.Contains(errOut, "still in "+sid) {
		t.Fatalf("after q: %q", errOut)
	}
	if hasEvent(t, bj.LogPath, events.ParticipantLeft, "ada", 1)() {
		t.Fatal("q left the session")
	}

	// Joining again brings the view back. l asks first and leaves the session.
	v = ada.startSessionView(desk, sid, "120", "40")
	v.waitFor("glockenspiel")
	v.press("l")
	v.waitFor("Leave")
	v.press("y")
	if errOut := v.ended(); !strings.Contains(errOut, "You left "+sid) {
		t.Fatalf("after l: %q", errOut)
	}
	waitUntil(t, patience, "participant.left of ada", hasEvent(t, bj.LogPath, events.ParticipantLeft, "ada", 1))

	// After the leave, a new join stays: the old leave is history. On a small terminal the view
	// shows only the transcript, and tab swaps it for the panel.
	v = ada.startSessionView(desk, sid, "60", "16")
	v.waitFor("glockenspiel")
	if strings.Contains(v.text(), "PEOPLE") {
		t.Fatalf("the small view shows the panel:\n%s", v.text())
	}
	v.press("\t")
	v.waitFor("PEOPLE")
	v.press("m")
	waitUntil(t, patience, "participant.paused of ada after the second join", hasEvent(t, bj.LogPath, events.ParticipantPaused, "ada", 2))

	// The view ends with the session.
	bob.ok("meeting", "end")
	if errOut := v.ended(); !strings.Contains(errOut, "has ended") {
		t.Fatalf("after the end: %q", errOut)
	}
}

// TestCLINoSessionViewForAgents: an agent gets no session view, also when its harness gives it a
// terminal, and a human gets none with --no-view. Join then returns at once with the path of the log.
func TestCLINoSessionViewForAgents(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	bot := m.user("bot", "Bot", "agent")
	sid := newSession()
	for _, c := range []struct {
		who  *officeUser
		args []string
	}{{bot, nil}, {ada, []string{"--no-view"}}} {
		env := append(append([]string{}, c.who.env...), "OFFICE_FAKE_TERMINAL=1", "OFFICE_NO_UPDATE_CHECK=1")
		p := contracttest.Start(t, "office-fakerelease", env, append([]string{"meeting", "join", sid}, c.args...)...)
		select {
		case <-p.Done():
		case <-time.After(patience):
			t.Fatalf("join %v did not return: it shows a view", c.args)
		}
		out, _ := p.Stdout.ReadString('\n')
		if !strings.HasSuffix(strings.TrimSpace(out), ".jsonl") || p.Cmd.ProcessState.ExitCode() != 0 {
			t.Fatalf("join %v: stdout %q, stderr %q", c.args, out, p.Stderr())
		}
	}
	c := m.user("cleo", "Cleo", "human")
	c.join(sid)
	c.ok("meeting", "end") // stops the detached replicators
}
