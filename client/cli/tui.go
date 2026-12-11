package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/client/replicator/control"
	"github.com/mrsimpson/agentic-office/client/replicator/locallog"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// The session view (dec-gateway-cli) is what "office meeting join" shows to a person at a
// terminal: the whole session as the stage shows it, without the content of the artifacts, and
// the keys of the member. It follows the local log and the activities of the hub.
//
// Keys: m mutes and unmutes, o marks the last own sentence off the record, j copies the join
// command, g copies an invitation link for a guest, a admits a waiting guest, p opens the portal,
// l leaves the session, q quits the view and stays in the session, tab shows the panel on a small
// terminal, ? shows the keys. l and q ask first.

// Messages of the session view.
type (
	tuiEventsMsg   []*sessionstreamv1.Event
	tuiActivityMsg coreapi.SessionActivity
	tuiLocalMsg    localStatus
	tuiEarsMsg     string
	tuiTickMsg     time.Time
	// tuiSignalMsg: the microphone delivers only silence (ok is false), or sound is back.
	tuiSignalMsg struct {
		ok     bool
		source string
	}
	// tuiStoppedMsg: the replicator stopped, so the local log gets no new events.
	tuiStoppedMsg struct{ err error }
	// tuiFatalMsg ends the view with an error, for example of the ears.
	tuiFatalMsg struct{ err error }
	// tuiActionMsg is the result of a key action.
	tuiActionMsg struct {
		banner string
		bad    bool
		// osc52 is a text that no clipboard program took: the terminal gets it.
		osc52 string
		// left is set after the member left the session; ended, when that ended the session.
		left, ended bool
	}
)

type tuiDialogKind int

const (
	dialogQuit tuiDialogKind = iota + 1
	dialogLeave
	dialogAdmit
)

type tuiDialog struct {
	kind  tuiDialogKind
	guest waitingState
}

// tuiResult is how the view ended.
type tuiResult struct {
	left         bool // the member left with l
	sessionEnded bool // the leave ended the session, or the session ended
	gone         bool // the member left or was removed from elsewhere
	err          error
}

type sessionTUI struct {
	ctx         context.Context
	c           coreapi.Client
	sid, tenant string
	st          *sessionState
	// paused tells the ears whether to transcribe.
	paused *atomic.Bool
	ears   bool

	w, h   int
	sty    tuiStyles
	now    time.Time
	frame  int
	scroll int // lines above the end of the transcript; 0 follows the session
	panel  bool
	help   bool
	dialog *tuiDialog

	banner      string
	bannerBad   bool
	bannerUntil time.Time
	earsNote    string
	noSignal    bool // the microphone delivers only silence
	stopped     bool // the replicator stopped
	busy        bool // a leave is on its way

	lines             []string // the laid out transcript
	linesRev, linesW  int
	res               tuiResult
	interruptedBefore bool
}

func newSessionTUI(ctx context.Context, c coreapi.Client, j *coreapi.Joined, tenant string, ears bool, w, h int) *sessionTUI {
	return &sessionTUI{ctx: ctx, c: c, sid: j.SessionID, tenant: tenant, ears: ears, w: w, h: h, linesRev: -1,
		st: newSessionState(j.ParticipantID, j.Result.GetEvent().GetId()), paused: new(atomic.Bool), sty: newTUIStyles(true), now: time.Now()}
}

func tuiTick() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg { return tuiTickMsg(t) })
}

func (m *sessionTUI) Init() tea.Cmd { return tea.Batch(tuiTick(), tea.RequestBackgroundColor) }

func (m *sessionTUI) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.sty = newTUIStyles(msg.IsDark())
		m.linesRev = -1
	case tuiTickMsg:
		m.now, m.frame = time.Time(msg), m.frame+1
		if m.banner != "" && m.now.After(m.bannerUntil) {
			m.banner = ""
		}
		return m, tuiTick()
	case tuiEventsMsg:
		for _, ev := range msg {
			m.st.apply(ev)
		}
		m.paused.Store(m.st.self().paused)
		switch {
		case m.busy:
			// The member is leaving: the answer of the hub ends the view and says how.
		case m.st.ended:
			m.res.sessionEnded = true
			return m, tea.Quit
		case m.st.left:
			m.res.gone = true
			return m, tea.Quit
		}
	case tuiActivityMsg:
		known := map[string]bool{}
		for _, g := range m.st.waiting {
			known[g.id] = true
		}
		m.st.setActivity(coreapi.SessionActivity(msg))
		for _, g := range m.st.waiting {
			if !known[g.id] {
				m.say(g.name+" waits to join as a guest: press a.", false)
			}
		}
	case tuiLocalMsg:
		m.st.local(localStatus(msg))
	case tuiEarsMsg:
		m.earsNote = string(msg)
	case tuiSignalMsg:
		m.noSignal = !msg.ok
		if msg.ok {
			m.say("Sound is back.", false)
		} else {
			m.say("No sound from "+msg.source+". Pick another input: --mic-device", true)
		}
	case tuiStoppedMsg:
		m.stopped = true
		if msg.err != nil {
			m.say("The local log stopped: "+msg.err.Error(), true)
		}
	case tuiFatalMsg:
		m.res.err = msg.err
		return m, tea.Quit
	case tuiActionMsg:
		m.busy = false
		if msg.banner != "" {
			m.say(msg.banner, msg.bad)
		}
		if msg.left {
			m.res.left, m.res.sessionEnded = true, msg.ended
			return m, tea.Quit
		}
		if msg.osc52 != "" {
			return m, tea.SetClipboard(msg.osc52)
		}
	case tea.InterruptMsg:
		return m, tea.Quit
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

// say shows a banner for a few seconds.
func (m *sessionTUI) say(text string, bad bool) {
	m.banner, m.bannerBad, m.bannerUntil = text, bad, m.now.Add(6*time.Second)
}

// key handles one key press.
func (m *sessionTUI) key(k string) tea.Cmd {
	if len(k) == 1 {
		k = strings.ToLower(k)
	}
	if k == "ctrl+c" {
		// Ctrl+C asks like q; a second Ctrl+C quits at once.
		if m.interruptedBefore {
			return tea.Quit
		}
		m.interruptedBefore = true
		k = "q"
	}
	if m.help {
		m.help = false
		return nil
	}
	if d := m.dialog; d != nil {
		switch k {
		case "y", "enter":
			m.dialog = nil
			switch d.kind {
			case dialogQuit:
				return tea.Quit
			case dialogLeave:
				m.busy = true
				return m.leave()
			case dialogAdmit:
				return m.admit(d.guest, true)
			}
		case "r":
			if d.kind == dialogAdmit {
				m.dialog = nil
				return m.admit(d.guest, false)
			}
		case "n", "esc", "q":
			m.dialog, m.interruptedBefore = nil, false
		}
		return nil
	}
	switch k {
	case "q":
		m.dialog = &tuiDialog{kind: dialogQuit}
	case "l":
		if !m.busy {
			m.dialog = &tuiDialog{kind: dialogLeave}
		}
	case "m":
		return m.mute()
	case "o":
		return m.offTheRecord()
	case "j":
		cmd := "office meeting join " + m.sid
		if m.tenant != "" {
			cmd += " --tenant " + m.tenant
		}
		return copyCmd(cmd, "Join command copied to the clipboard: "+cmd)
	case "g":
		return m.invite()
	case "a":
		if len(m.st.waiting) == 0 {
			m.say("Nobody waits to join.", false)
			return nil
		}
		m.dialog = &tuiDialog{kind: dialogAdmit, guest: m.st.waiting[0]}
	case "p":
		return m.portal()
	case "tab":
		m.panel = !m.panel
	case "?":
		m.help = true
	case "up":
		m.scroll++
	case "down":
		m.scroll--
	case "pgup":
		m.scroll += max(1, m.h-4)
	case "pgdown", "space":
		m.scroll -= max(1, m.h-4)
	case "home":
		m.scroll = 1 << 30
	case "end", "esc":
		m.scroll, m.panel = 0, false
	}
	m.scroll = max(0, m.scroll)
	return nil
}

func failed(what string, err error) tuiActionMsg {
	return tuiActionMsg{banner: what + ": " + err.Error(), bad: true}
}

func (m *sessionTUI) mute() tea.Cmd {
	muted := m.st.self().paused
	return func() tea.Msg {
		if muted {
			if _, err := m.c.Resume(m.ctx, m.sid); err != nil {
				return failed("Could not unmute", err)
			}
			return tuiActionMsg{banner: "Unmuted."}
		}
		if _, err := m.c.Pause(m.ctx, m.sid); err != nil {
			return failed("Could not mute", err)
		}
		return tuiActionMsg{banner: "Muted: nothing is transcribed until you press m again."}
	}
}

func (m *sessionTUI) offTheRecord() tea.Cmd {
	u := m.st.lastSent()
	if u == nil {
		m.say("You have no sentence in the log to mark off the record.", true)
		return nil
	}
	id := u.id
	return func() tea.Msg {
		if _, err := m.c.MarkOffTheRecord(m.ctx, m.sid, id); err != nil {
			return failed("Could not mark the sentence off the record", err)
		}
		return tuiActionMsg{banner: "Your last sentence is off the record."}
	}
}

func (m *sessionTUI) invite() tea.Cmd {
	return func() tea.Msg {
		res, err := m.c.InviteGuest(m.ctx, m.sid)
		if err != nil {
			return failed("Could not invite a guest", err)
		}
		return copyCmd(res.GetUrl(), "Invitation link copied to the clipboard. It works once, for one guest; admit the guest here with a.")()
	}
}

func (m *sessionTUI) portal() tea.Cmd {
	return func() tea.Msg {
		res, err := m.c.CreatePortalLink(m.ctx, m.tenant)
		if err != nil {
			return failed("Could not open the portal", err)
		}
		if err := openBrowser(res.GetUrl()); err != nil {
			// The link is unused: the member can still open it by hand.
			return copyCmd(res.GetUrl(), "No browser opened. The portal link is in the clipboard; it works once.")()
		}
		return tuiActionMsg{banner: "The portal opens in your browser."}
	}
}

func (m *sessionTUI) leave() tea.Cmd {
	return func() tea.Msg {
		res, err := m.c.Leave(m.ctx, m.sid)
		if err != nil {
			return failed("Could not leave", err)
		}
		return tuiActionMsg{left: true, ended: res.GetSessionEnded()}
	}
}

func (m *sessionTUI) admit(g waitingState, in bool) tea.Cmd {
	return func() tea.Msg {
		if in {
			if err := m.c.AdmitGuest(m.ctx, m.sid, g.id); err != nil {
				return failed("Could not admit "+g.name, err)
			}
			return tuiActionMsg{banner: g.name + " is in the meeting."}
		}
		if _, err := m.c.RemoveGuest(m.ctx, m.sid, g.id); err != nil {
			return failed("Could not send "+g.name+" away", err)
		}
		return tuiActionMsg{banner: g.name + " was sent away."}
	}
}

// copyCmd copies text to the clipboard and shows banner. Without a clipboard program the terminal
// gets the text (OSC 52), which also works through SSH.
func copyCmd(text, banner string) tea.Cmd {
	return func() tea.Msg {
		if err := copyToClipboard(text); err != nil {
			return tuiActionMsg{banner: banner, osc52: text}
		}
		return tuiActionMsg{banner: banner}
	}
}

// runSessionTUI runs the session view in the foreground until the member quits or leaves, or the
// session ends. With ears it also runs the ears. If the ears fail, join stops with their error.
func runSessionTUI(e *env, c coreapi.Client, j *coreapi.Joined, eo EarsOptions, ears bool, sp speakOptions, rep *replicatorProc) error {
	ctx, cancel := context.WithCancel(e.ctx)
	defer cancel()
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(e.stdin), tea.WithOutput(e.stdout)}
	w, h := 0, 0
	if f, ok := e.stdout.(*os.File); !ok || !realTerminal(f) {
		// No terminal to ask for its size.
		w, h = envSize("COLUMNS", 100), envSize("LINES", 30)
		opts = append(opts, tea.WithWindowSize(w, h))
	}
	m := newSessionTUI(ctx, c, j, e.cfg.Tenant, ears, w, h)
	p := tea.NewProgram(m, opts...)

	go func() {
		// Many events come at once when the view starts: hand them over in batches.
		evs := make(chan *sessionstreamv1.Event, 256)
		go func() {
			err := locallog.Follow(ctx, j.Paths.Log, true, func(ev *sessionstreamv1.Event) error {
				select {
				case evs <- ev:
					return nil
				case <-ctx.Done():
					return locallog.ErrStop
				}
			})
			if err != nil && ctx.Err() == nil {
				p.Send(tuiFatalMsg{fmt.Errorf("read %s: %w", j.Paths.Log, err)})
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-evs:
				batch := tuiEventsMsg{ev}
			more:
				for len(batch) < 256 {
					select {
					case ev := <-evs:
						batch = append(batch, ev)
					default:
						break more
					}
				}
				p.Send(batch)
			}
		}
	}()
	// Without the activities the view still shows the log.
	go func() {
		_ = c.WatchActivity(ctx, j.SessionID, func(a coreapi.SessionActivity) { p.Send(tuiActivityMsg(a)) })
	}()
	go func() {
		err := rep.wait(ctx)
		if ctx.Err() == nil {
			p.Send(tuiStoppedMsg{err})
		}
	}()
	earsPaused := startVoice(ctx, j, sp, func(text string) { p.Send(tuiEarsMsg("voice: " + text)) }, m.paused.Load)
	if ears {
		eo.Report = func(text string, _ any) { p.Send(tuiEarsMsg(text)) }
		eo.Signal = func(ok bool, source string) { p.Send(tuiSignalMsg{ok, source}) }
		eo.Names = followNames(ctx, j.Paths.Log)
		go func() {
			err := StartEars(ctx, c, j.SessionID, eo, func(cmdID, text string, s coreapi.Status) {
				p.Send(tuiLocalMsg{cmdID, text, s})
			}, earsPaused)
			if err != nil && ctx.Err() == nil {
				p.Send(tuiFatalMsg{fmt.Errorf("ears: %w", err)})
			}
		}()
	}

	_, err := p.Run()
	cancel()
	rep.stop()
	if m.res.left {
		// The replicator stops after it wrote participant.left. Wait for it, so that a join right
		// after this starts a new one.
		deadline := time.Now().Add(5 * time.Second)
		for control.Running(j.Paths.Log) && time.Now().Before(deadline) && e.ctx.Err() == nil {
			time.Sleep(20 * time.Millisecond)
		}
	}
	switch {
	case m.res.err != nil:
		return m.res.err
	case err != nil && !errors.Is(err, tea.ErrProgramKilled) && !errors.Is(err, tea.ErrInterrupted):
		return err
	}
	switch r := m.res; {
	case r.left && r.sessionEnded:
		fmt.Fprintf(e.stderr, "You left %s. You were the last human member: the session has ended.\n", j.SessionID)
	case r.left:
		fmt.Fprintf(e.stderr, "You left %s.\n", j.SessionID)
	case r.sessionEnded:
		fmt.Fprintf(e.stderr, "The session %s has ended.\n", j.SessionID)
	case r.gone:
		fmt.Fprintf(e.stderr, "You are no longer in %s.\n", j.SessionID)
	default:
		fmt.Fprintf(e.stderr, "You are still in %s. Come back with \"office meeting join %s\"; leave with \"office meeting leave\".\n",
			j.SessionID, j.SessionID)
	}
	return nil
}

func envSize(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return def
}
