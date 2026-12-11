package voice

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mrsimpson/agentic-office/client/replicator/locallog"
	"github.com/mrsimpson/agentic-office/client/voice/audio"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
)

// DefaultQueueLimit is the number of utterances that wait for the speech.
const DefaultQueueLimit = 5

// Config tells the voice what to speak.
type Config struct {
	// Log is the path of the local session log.
	Log string
	// Self is the participant ID of the owner.
	Self string
	// JoinEventID is the ID of the join event of the owner. Utterances up to it are history.
	JoinEventID uint32
	// Engine is the speech program.
	Engine audio.Engine
	// Fallback is the speech program of the system. When Engine fails, the voice reports it and
	// speaks the rest of the join with Fallback. Its Command may be empty: there is no fallback.
	Fallback audio.Engine
	// QueueLimit is the most utterances that wait; 0 means DefaultQueueLimit.
	QueueLimit int
	// Speaking is set to true while the speech program runs, else false. The owner of the pointer
	// mutes the ears with it. May be nil.
	Speaking *atomic.Bool
	// Report tells the user about a problem of the speech. May be nil.
	Report func(text string)
}

type item struct {
	id   uint32
	text string
}

// Voice speaks the agent utterances of a session.
type Voice struct {
	Config

	mu      sync.Mutex
	queue   []item
	current uint32 // event ID of the utterance that is spoken, or 0
	cut     context.CancelFunc
	// fellBack is true once Engine failed. Only speakLoop reads and writes it.
	fellBack bool
	wake     chan struct{}
	kinds    map[string]sessionstreamv1.ParticipantKind
}

// Run follows the log and speaks until ctx ends, the session ends or the owner leaves.
func (v *Voice) Run(ctx context.Context) error {
	if v.QueueLimit <= 0 {
		v.QueueLimit = DefaultQueueLimit
	}
	v.wake = make(chan struct{}, 1)
	v.kinds = map[string]sessionstreamv1.ParticipantKind{}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		v.speakLoop(ctx)
	}()
	err := locallog.Follow(ctx, v.Log, true, func(ev *sessionstreamv1.Event) error {
		if v.apply(ev) {
			return locallog.ErrStop
		}
		return nil
	})
	stop()
	<-done
	return err
}

// apply takes one event of the log. It returns true when the voice must end.
func (v *Voice) apply(ev *sessionstreamv1.Event) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	live := ev.GetId() > v.JoinEventID
	switch ev.GetType() {
	case events.ParticipantJoined:
		j := ev.GetParticipantJoined()
		v.kinds[j.GetParticipantId()] = j.GetKind()
	case events.UtteranceFinal:
		u := ev.GetUtteranceFinal()
		if !live || u.GetOffTheRecord() {
			return false
		}
		switch v.kinds[u.GetParticipantId()] {
		case sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN:
			v.silence()
		case sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT:
			if u.GetParticipantId() != v.Self {
				v.enqueue(item{ev.GetId(), clean(u.GetText())})
			}
		}
	case events.UtteranceCorrected:
		c := ev.GetUtteranceCorrected()
		if c.GetOffTheRecord() || c.GetText() == "" {
			return false
		}
		for i := range v.queue {
			if v.queue[i].id == c.GetUtteranceEventId() {
				v.queue[i].text = clean(c.GetText())
			}
		}
	case events.UtteranceOffTheRecord:
		id := ev.GetUtteranceOffTheRecord().GetUtteranceEventId()
		for i := range v.queue {
			if v.queue[i].id == id {
				v.queue = append(v.queue[:i:i], v.queue[i+1:]...)
				break
			}
		}
		if v.current == id && v.cut != nil {
			v.cut()
		}
	case events.ParticipantPaused:
		if live && ev.GetParticipantPaused().GetParticipantId() == v.Self {
			v.silence()
		}
	case events.ParticipantLeft:
		if live && ev.GetParticipantLeft().GetParticipantId() == v.Self {
			v.silence()
			return true
		}
	case events.SessionEnded:
		if live {
			v.silence()
			return true
		}
	}
	return false
}

// silence cuts the speech and drops the queue. v.mu is held.
func (v *Voice) silence() {
	v.queue = nil
	if v.cut != nil {
		v.cut()
	}
}

// enqueue adds an utterance; the oldest fall out beyond the limit. v.mu is held.
func (v *Voice) enqueue(it item) {
	if it.text == "" {
		return
	}
	v.queue = append(v.queue, it)
	if over := len(v.queue) - v.QueueLimit; over > 0 {
		v.queue = v.queue[over:]
		v.report(fmt.Sprintf("%d agent utterance(s) were not spoken: the speech is behind", over))
	}
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

func (v *Voice) report(text string) {
	if v.Report != nil {
		v.Report(text)
	}
}

// speakLoop speaks the queue one utterance after the other.
func (v *Voice) speakLoop(ctx context.Context) {
	for {
		v.mu.Lock()
		if ctx.Err() != nil {
			v.mu.Unlock()
			return
		}
		if len(v.queue) == 0 {
			v.mu.Unlock()
			select {
			case <-v.wake:
				continue
			case <-ctx.Done():
				return
			}
		}
		it := v.queue[0]
		v.queue = v.queue[1:]
		sctx, cut := context.WithCancel(ctx)
		v.current, v.cut = it.id, cut
		// The ears are muted before the first sound, under the lock that a cut needs.
		if v.Speaking != nil {
			v.Speaking.Store(true)
		}
		v.mu.Unlock()

		err := v.speak(sctx, it.text)

		v.mu.Lock()
		cut()
		v.current, v.cut = 0, nil
		if v.Speaking != nil {
			v.Speaking.Store(false)
		}
		v.mu.Unlock()
		if err != nil && ctx.Err() == nil {
			v.report(err.Error())
		}
	}
}

// speak speaks one text with the speech program. If the program fails and there is a fallback,
// the user hears the text from the fallback, and so does every later text of this join: a wrong
// voice name or a broken script is a setting to fix, so the voice does not try it again for
// each sentence.
func (v *Voice) speak(ctx context.Context, text string) error {
	if v.fellBack {
		return v.Fallback.Speak(ctx, text)
	}
	err := v.Engine.Speak(ctx, text)
	if err == nil || ctx.Err() != nil || len(v.Fallback.Command) == 0 {
		return err
	}
	v.fellBack = true
	v.report(fmt.Sprintf("%s; speaking with %s instead", err, v.Fallback.Label))
	return v.Fallback.Speak(ctx, text)
}

// clean makes the text of an utterance fit for a speech program: no control characters, one line.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
