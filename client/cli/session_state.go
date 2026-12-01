package cli

import (
	"path"
	"slices"
	"strings"
	"time"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"

	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// sessionState is what the session view knows about one session: the same facts as the stage
// shows, without the content of the artifacts. It is built from the local log (apply), from the
// activities and the waiting room of the hub (setActivity) and, with the ears, from the own
// sentences that are not in the log yet (local). It is not safe for concurrent use.
type sessionState struct {
	me string
	// joinEventID is the participant.joined event of the current join. An own participant.left
	// before it is history.
	joinEventID uint32

	parts  []*partState // in the order of their first join
	byID   map[string]*partState
	hands  []handState // in the order they were raised
	utts   []*uttState // in log order
	byEv   map[uint32]*uttState
	arts   []string // the artifacts that the log names, in the order they first appeared
	focus  string   // the artifact in focus; empty: the minutes
	artLog []artLogState
	// pending are the own sentences that the ears still transcribe or have not sent yet.
	pending []*pendingState
	waiting []waitingState
	started time.Time // the time of the first event
	ended   bool
	left    bool
	// rev grows with every change of the transcript, so that the view knows when to lay it out again.
	rev int
}

type partState struct {
	id, name         string
	agent, guest     bool
	admittedBy       string
	imported         bool
	captured, paused bool
	left             bool
	activity         *coreapi.Activity
	hand             int // the place in the queue of raised hands, 0 if the hand is down
}

type handState struct {
	who   *partState
	topic string
}

type uttState struct {
	id           uint32
	who          *partState
	text         string
	at           time.Time
	corrected    bool
	correctedBy  *partState
	offTheRecord bool
}

type pendingState struct {
	cmdID, text string
	final       bool
}

type artLogState struct {
	at   time.Time
	who  *partState
	verb string // "created", "changed" or "focused"
	path string
}

type waitingState struct{ id, name string }

// minutesArtifact is the artifact ID of the running minutes, the first artifact of every session.
const minutesArtifact = "minutes"

func newSessionState(me string, joinEventID uint32) *sessionState {
	return &sessionState{me: me, joinEventID: joinEventID, byID: map[string]*partState{}, byEv: map[uint32]*uttState{}}
}

// part returns the participant with this ID and adds a placeholder for an unknown one.
func (s *sessionState) part(id string) *partState {
	if p := s.byID[id]; p != nil {
		return p
	}
	p := &partState{id: id, name: id}
	s.byID[id] = p
	s.parts = append(s.parts, p)
	return p
}

// self returns the own participant.
func (s *sessionState) self() *partState { return s.part(s.me) }

func (s *sessionState) lowerHand(id string) {
	s.hands = slices.DeleteFunc(s.hands, func(h handState) bool { return h.who.id == id })
	s.numberHands()
}

func (s *sessionState) numberHands() {
	for _, p := range s.parts {
		p.hand = 0
	}
	for i, h := range s.hands {
		h.who.hand = i + 1
	}
}

func (s *sessionState) artifact(p string) {
	if p != minutesArtifact && !slices.Contains(s.arts, p) {
		s.arts = append(s.arts, p)
	}
}

func (s *sessionState) logArtifact(ev *sessionstreamv1.Event, verb, p string) {
	s.artLog = append(s.artLog, artLogState{at: ev.GetTime().AsTime(), who: s.part(ev.GetActorParticipantId()), verb: verb, path: p})
}

// apply takes one event of the local log.
func (s *sessionState) apply(ev *sessionstreamv1.Event) {
	if s.started.IsZero() && ev.GetTime() != nil {
		s.started = ev.GetTime().AsTime()
	}
	switch p := ev.GetPayload().(type) {
	case *sessionstreamv1.Event_ParticipantJoined:
		j := p.ParticipantJoined
		pt := s.part(j.GetParticipantId())
		if j.GetDisplayName() != "" {
			pt.name = j.GetDisplayName()
		}
		pt.agent = j.GetKind() == sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT
		pt.imported = j.GetImported()
		pt.guest, pt.admittedBy = j.GetGuest(), j.GetAdmittedBy()
		pt.captured, pt.paused, pt.left = j.GetCaptured(), false, false
		s.rev++ // a name can change the transcript
	case *sessionstreamv1.Event_ParticipantLeft:
		id := p.ParticipantLeft.GetParticipantId()
		s.part(id).left = true
		s.lowerHand(id)
		if id == s.me && ev.GetId() > s.joinEventID {
			s.left = true
		}
	case *sessionstreamv1.Event_ParticipantPaused:
		s.part(p.ParticipantPaused.GetParticipantId()).paused = true
	case *sessionstreamv1.Event_ParticipantResumed:
		s.part(p.ParticipantResumed.GetParticipantId()).paused = false
	case *sessionstreamv1.Event_UtteranceFinal:
		u := &uttState{id: ev.GetId(), who: s.part(p.UtteranceFinal.GetParticipantId()), text: p.UtteranceFinal.GetText(),
			offTheRecord: p.UtteranceFinal.GetOffTheRecord(), at: ev.GetTime().AsTime()}
		if t := p.UtteranceFinal.GetOriginalTime(); t != nil {
			u.at = t.AsTime()
		}
		s.utts = append(s.utts, u)
		s.byEv[u.id] = u
		// A raised hand is lowered when its participant speaks: they had the floor.
		s.lowerHand(u.who.id)
		if id := ev.GetCommandId(); id != "" {
			s.pending = slices.DeleteFunc(s.pending, func(p *pendingState) bool { return p.cmdID == id })
		}
		s.rev++
	case *sessionstreamv1.Event_UtteranceOffTheRecord:
		if u := s.byEv[p.UtteranceOffTheRecord.GetUtteranceEventId()]; u != nil {
			u.offTheRecord, u.text, u.corrected, u.correctedBy = true, "", false, nil
			s.rev++
		}
	case *sessionstreamv1.Event_UtteranceCorrected:
		if u := s.byEv[p.UtteranceCorrected.GetUtteranceEventId()]; u != nil && !u.offTheRecord && !p.UtteranceCorrected.GetOffTheRecord() {
			u.text, u.corrected, u.correctedBy = p.UtteranceCorrected.GetText(), true, s.part(ev.GetActorParticipantId())
			s.rev++
		}
	case *sessionstreamv1.Event_HandRaised:
		pt := s.part(p.HandRaised.GetParticipantId())
		s.lowerHand(pt.id)
		s.hands = append(s.hands, handState{who: pt, topic: p.HandRaised.GetTopic()})
		s.numberHands()
	case *sessionstreamv1.Event_MinutesUpdated:
		s.logArtifact(ev, "changed", minutesArtifact)
	case *sessionstreamv1.Event_ArtifactFocused:
		id := p.ArtifactFocused.GetArtifactId()
		s.focus = id
		if id == minutesArtifact {
			s.focus = ""
		}
		s.artifact(id)
		s.logArtifact(ev, "focused", id)
	case *sessionstreamv1.Event_ArtifactCreated:
		s.artifact(p.ArtifactCreated.GetPath())
		s.logArtifact(ev, "created", p.ArtifactCreated.GetPath())
	case *sessionstreamv1.Event_ArtifactChanged:
		s.artifact(p.ArtifactChanged.GetPath())
		s.logArtifact(ev, "changed", p.ArtifactChanged.GetPath())
	case *sessionstreamv1.Event_SessionEnded:
		s.ended = true
		s.hands = nil
		s.numberHands()
	}
}

// setActivity replaces the activities of the participants and the waiting room.
func (s *sessionState) setActivity(a coreapi.SessionActivity) {
	for _, p := range s.parts {
		p.activity = nil
	}
	for i := range a.Activities {
		s.part(a.Activities[i].ParticipantID).activity = &a.Activities[i]
	}
	s.waiting = nil
	for _, g := range a.WaitingGuests {
		s.waiting = append(s.waiting, waitingState{id: g.GetGuestId(), name: g.GetDisplayName()})
	}
}

// local records an own sentence that the ears have not sent yet.
func (s *sessionState) local(l localStatus) {
	if l.status == coreapi.StatusSent || l.status == coreapi.StatusOffTheRecord {
		return
	}
	s.rev++
	for _, p := range s.pending {
		if p.cmdID == l.cmdID {
			p.text, p.final = l.text, l.status == coreapi.StatusFinal
			return
		}
	}
	s.pending = append(s.pending, &pendingState{cmdID: l.cmdID, text: l.text, final: l.status == coreapi.StatusFinal})
}

// lastSent returns the newest own sentence that is in the log and not off the record, or nil. It
// is the sentence that the off-the-record key marks.
func (s *sessionState) lastSent() *uttState {
	for i := len(s.utts) - 1; i >= 0; i-- {
		if u := s.utts[i]; u.who.id == s.me && !u.offTheRecord {
			return u
		}
	}
	return nil
}

// attention returns what needs the attention of the members, as the stage lists it: raised hands,
// replies of agents that nobody heard, and waiting guests.
func (s *sessionState) attention() []string {
	var out []string
	for i, h := range s.hands {
		l := "hand " + itoa(i+1) + ": " + h.who.name
		if h.topic != "" {
			l += " – " + h.topic
		}
		out = append(out, l)
	}
	for _, p := range s.parts {
		if a := p.activity; a != nil && !p.left && !a.Working && a.UnspokenReply {
			out = append(out, p.name+" answered only in its own chat")
		}
	}
	if !s.ended {
		for _, w := range s.waiting {
			out = append(out, w.name+" waits to join (a)")
		}
	}
	return out
}

// present counts the participants who are in the session.
func (s *sessionState) present() int {
	n := 0
	for _, p := range s.parts {
		if !p.left && !p.imported {
			n++
		}
	}
	return n
}

// artifactLabel is the name of an artifact as the stage names its tabs.
func artifactLabel(p string) string {
	switch {
	case p == minutesArtifact:
		return "Minutes"
	case strings.HasPrefix(p, "documents/"):
		return path.Base(p)
	}
	return p
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
