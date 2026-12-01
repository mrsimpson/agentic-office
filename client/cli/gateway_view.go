package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mrsimpson/agentic-office/client/cli/commands"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	"github.com/mrsimpson/agentic-office/client/replicator/locallog"

	"golang.org/x/term"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// The gateway view (dec-gateway-cli) is a filtered view of the local log: the participant's own
// utterances with their status, and whether it is paused. It prints one line per change, so it
// works in a terminal and in a pipe. Keys (single key presses in a terminal, else bytes on
// stdin): m mutes or unmutes, o marks the last sent sentence off the record, q quits. A person at
// a terminal gets the session view instead (tui.go).

// localStatus is the status of an utterance that the ears have not sent yet.
type localStatus struct {
	cmdID, text string
	status      coreapi.Status
}

type gatewayView struct {
	e             *env
	c             coreapi.Client
	sid, pid, log string
	// joinEventID is the participant.joined event of this join: an own leave before it is history.
	joinEventID uint32
	// guest is set for a guest (dec-guest-access). A guest has no local log: the view shows the
	// events of the own commands of the guest (coreapi.Guest.Events), and the keys act through the
	// guest commands.
	guest coreapi.Guest
	// local carries the status from the ears (#8). Nil without ears.
	local  <-chan localStatus
	paused atomic.Bool
	nl     string
	errMu  sync.Mutex
}

func (g *gatewayView) run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	g.nl = "\n"
	var keys io.Reader = g.e.stdin
	if f, ok := g.e.stdin.(*os.File); ok && realTerminal(f) {
		if !inForeground(f) {
			// A job in the background of a shell must not read the terminal.
			keys = nil
		} else if old, err := term.MakeRaw(int(f.Fd())); err == nil {
			defer term.Restore(int(f.Fd()), old)
			g.nl = "\r\n"
		}
	}
	fmt.Fprintf(g.e.stderr, "gateway: session %s as %s; keys: m mute/unmute, o mark the last sentence off the record, q quit%s", g.sid, g.pid, g.nl)

	evs := make(chan *sessionstreamv1.Event, 64)
	logErr := make(chan error, 1)
	if g.guest != nil {
		go func() {
			for {
				select {
				case ev := <-g.guest.Events():
					select {
					case evs <- ev:
					case <-ctx.Done():
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}()
	} else {
		go func() {
			logErr <- locallog.Follow(ctx, g.log, true, func(ev *sessionstreamv1.Event) error {
				select {
				case evs <- ev:
					return nil
				case <-ctx.Done():
					return locallog.ErrStop
				}
			})
		}()
	}
	keyCh := make(chan byte, 16)
	if keys != nil {
		go func() {
			buf := make([]byte, 1)
			for {
				if _, err := keys.Read(buf); err != nil {
					return // no more keys; the view keeps running
				}
				select {
				case keyCh <- buf[0]:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	state := coreapi.NewGateway(g.pid)
	state.JoinEventID = g.joinEventID
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-logErr:
			if err != nil {
				return fmt.Errorf("read %s: %w", g.log, err)
			}
			return nil
		case l := <-g.local:
			g.show(state.Local(l.cmdID, l.text, l.status))
		case ev := <-evs:
			for _, ch := range state.Apply(ev) {
				g.show(ch)
			}
			g.paused.Store(state.Paused)
			if state.Ended || state.Left {
				return nil
			}
		case k := <-keyCh:
			switch k {
			case 'q', 'Q', 3, 4: // q, Ctrl-C, Ctrl-D
				return nil
			case 'm', 'M':
				var err error
				switch {
				case g.guest != nil && state.Paused:
					_, err = g.guest.Resume(ctx)
				case g.guest != nil:
					_, err = g.guest.Pause(ctx)
				case state.Paused:
					_, err = g.c.Resume(ctx, g.sid)
				default:
					_, err = g.c.Pause(ctx, g.sid)
				}
				g.report(err)
			case 'o', 'O':
				u := state.LastSent()
				if u == nil {
					g.report(errors.New("no sent sentence to mark off the record"))
					continue
				}
				var err error
				if g.guest != nil {
					_, err = g.guest.MarkOffTheRecord(ctx, u.EventID)
				} else {
					_, err = g.c.MarkOffTheRecord(ctx, g.sid, u.EventID)
				}
				g.report(err)
			}
		}
	}
}

// show prints one change: a JSON line with --json, else a short text line.
func (g *gatewayView) show(ch coreapi.Change) {
	if g.e.json {
		g.e.printJSON(ch)
		return
	}
	var s string
	switch {
	case ch.Utterance != nil:
		id := "-"
		if ch.Utterance.EventID != 0 {
			id = fmt.Sprint(ch.Utterance.EventID)
		}
		s = fmt.Sprintf("#%-5s %-9s %s", id, ch.Utterance.Status, ch.Utterance.Text)
	case ch.Paused != nil && *ch.Paused:
		s = "-- muted: nothing is transcribed (m unmutes)"
	case ch.Paused != nil:
		s = "-- unmuted"
	case ch.Left:
		s = "-- you left the session"
	case ch.Ended:
		s = "-- the session ended"
	}
	fmt.Fprint(g.e.stdout, strings.ReplaceAll(s, "\n", " ")+g.nl)
}

// earsReport prints progress and measurements of the ears on stderr: {"ears":{…}} with --json,
// else "ears: <text>". Stdout stays reserved for the changes of the view.
func (g *gatewayView) earsReport(text string, fields any) {
	g.errMu.Lock()
	defer g.errMu.Unlock()
	if g.e.json {
		b, err := json.Marshal(map[string]any{"ears": fields})
		if err == nil {
			fmt.Fprintf(g.e.stderr, "%s\n", b)
		}
		return
	}
	nl := g.nl
	if nl == "" {
		nl = "\n"
	}
	fmt.Fprintf(g.e.stderr, "ears: %s%s", strings.ReplaceAll(text, "\n", " "), nl)
}

// report prints an error of a key action and keeps the view running.
func (g *gatewayView) report(err error) {
	if err == nil {
		return
	}
	if g.e.json {
		g.e.printJSON(commands.ErrorJSON(errorCode(err), err.Error(), nil))
		return
	}
	fmt.Fprintf(g.e.stderr, "office: %v%s", err, g.nl)
}
