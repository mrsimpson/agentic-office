package contract

// Contract tests of the correction of an utterance (dec-utterance-correction) through
// if-session-commands and if-session-stream, and what the stage shows.

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
)

func (m *meeting) correct(pid string, id uint32, text string) (*sessioncommandsv1.CorrectUtteranceResponse, error) {
	return m.s(pid).CorrectUtterance(m.ctx(), &sessioncommandsv1.CorrectUtteranceRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: pid, UtteranceEventId: id, Text: text})
}

// Any participant of a running session corrects an utterance. The original stays in the log, the
// event names the author, and the command is idempotent.
func TestSessionCorrectUtterance(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	ada := m.join("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN)
	bot := m.join("Bot", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT)
	said := m.say(ada, "We move to Cuber Netties next week.")

	// Refusals.
	_, err := m.correct(bot, said.GetId(), "  ")
	wantCode(t, "empty text", err, connect.CodeInvalidArgument)
	_, err = m.correct(bot, 0, "x")
	wantCode(t, "no event ID", err, connect.CodeInvalidArgument)
	_, err = m.correct(bot, 1, "x")
	wantCode(t, "an event that is not an utterance", err, connect.CodeNotFound)
	_, err = m.correct(bot, 99, "x")
	wantCode(t, "an unknown event", err, connect.CodeNotFound)
	outsider := m.register("Outsider", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN)
	_, err = outsider.Commands.CorrectUtterance(m.ctx(), &sessioncommandsv1.CorrectUtteranceRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: participantID("Outsider"), UtteranceEventId: said.GetId(), Text: "x"})
	wantCode(t, "someone who did not join", err, connect.CodeNotFound)

	// An agent corrects the sentence of a human.
	cmd := coreapi.NewCommandID()
	req := &sessioncommandsv1.CorrectUtteranceRequest{SessionId: m.sid, CommandId: cmd, ParticipantId: bot,
		UtteranceEventId: said.GetId(), Text: "We move to Kubernetes next week."}
	res, err := m.s(bot).CorrectUtterance(m.ctx(), req)
	if err != nil {
		t.Fatal(err)
	}
	ev := res.GetResult().GetEvent()
	if ev.GetType() != events.UtteranceCorrected || ev.GetActorParticipantId() != bot ||
		ev.GetUtteranceCorrected().GetUtteranceEventId() != said.GetId() ||
		ev.GetUtteranceCorrected().GetText() != "We move to Kubernetes next week." || ev.GetUtteranceCorrected().GetOffTheRecord() {
		t.Fatalf("correction: %v", ev)
	}
	again, err := m.s(bot).CorrectUtterance(m.ctx(), req)
	if err != nil || !again.GetResult().GetDuplicate() || again.GetResult().GetEvent().GetId() != ev.GetId() {
		t.Fatalf("repeated correction: %v, %v", again, err)
	}

	// The last correction counts; the speaker may correct too. Every one is a new event.
	last, err := m.correct(ada, said.GetId(), "We move to Kubernetes next Monday.")
	if err != nil || last.GetResult().GetEvent().GetId() != ev.GetId()+1 {
		t.Fatalf("second correction: %v, %v", last, err)
	}

	// A new reader gets the original unchanged and both corrections.
	m.end(ada)
	log := m.readAll(0)
	checkLog(t, m.sid, log)
	if !proto.Equal(log[said.GetId()-1], said) {
		t.Errorf("the original changed: %v", log[said.GetId()-1])
	}
	if !proto.Equal(log[ev.GetId()-1], ev) || log[ev.GetId()].GetUtteranceCorrected().GetText() != "We move to Kubernetes next Monday." {
		t.Errorf("corrections in the log: %v, %v", log[ev.GetId()-1], log[ev.GetId()])
	}

	// After the end nobody corrects any more.
	_, err = m.correct(bot, said.GetId(), "late")
	wantCode(t, "correction after the end", err, connect.CodeFailedPrecondition)
}

// A sentence off the record cannot be corrected, and a mark after a correction puts the
// corrections off the record too: they become placeholders without text that keep their leaf hash.
func TestSessionCorrectionAndOffTheRecord(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	ada := m.join("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN)
	bot := m.join("Bot", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT)
	said := m.say(ada, "The budget is ten million.")
	first, err := m.correct(bot, said.GetId(), "The budget is ten million euros.")
	if err != nil {
		t.Fatal(err)
	}
	other := m.say(ada, "Another sentence.")
	kept, err := m.correct(bot, other.GetId(), "Another sentence, corrected.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.s(ada).MarkOffTheRecord(m.ctx(), &sessioncommandsv1.MarkOffTheRecordRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: ada, UtteranceEventId: said.GetId()}); err != nil {
		t.Fatal(err)
	}
	_, err = m.correct(bot, said.GetId(), "The budget is eleven million.")
	wantCode(t, "correction of a sentence off the record", err, connect.CodeFailedPrecondition)

	m.end(ada)
	log := m.readAll(0)
	checkLog(t, m.sid, log)
	for _, s := range log {
		if strings.Contains(s.String(), "ten million") {
			t.Errorf("event %d shows the sentence off the record: %v", s.GetId(), s)
		}
	}
	ph := log[first.GetResult().GetEvent().GetId()-1]
	c := ph.GetUtteranceCorrected()
	if c.GetText() != "" || !c.GetOffTheRecord() || c.GetUtteranceEventId() != said.GetId() || ph.GetActorParticipantId() != bot {
		t.Fatalf("placeholder of the correction: %v", ph)
	}
	want, err := merkle.EventLeafHash(first.GetResult().GetEvent())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := merkle.EventLeafHash(ph); err != nil || string(got) != string(want) {
		t.Errorf("leaf hash of the placeholder: %x, %v; want %x", got, err, want)
	}
	// The correction of another sentence stays.
	if got := log[kept.GetResult().GetEvent().GetId()-1].GetUtteranceCorrected().GetText(); got != "Another sentence, corrected." {
		t.Errorf("correction of a sentence on the record: %q", got)
	}
}

// The stage shows the corrected text and who corrected it, and drops it with the mark.
func TestStageShowsCorrection(t *testing.T) {
	t.Parallel()
	m := newStageMeeting(t)
	st := openStage(t, m.srv, m.link)
	ada := m.joinAs("Ada", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN, true)
	bot := m.joinAs("Minute Bot", sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_AGENT, false)
	said := m.say(ada, "We use Cuber Netties.")
	st.wait("utterances", "the heard text", func(n *html.Node) bool { return strings.Contains(text(n), "Cuber Netties") })
	if _, err := m.correct(bot, said.GetId(), "We use Kubernetes."); err != nil {
		t.Fatal(err)
	}
	st.wait("utterances", "the corrected text", func(n *html.Node) bool {
		return strings.Contains(text(n), "We use Kubernetes.") && strings.Contains(text(n), "corrected by Minute Bot") &&
			!strings.Contains(text(n), "Cuber Netties")
	})
	if _, err := m.s(ada).MarkOffTheRecord(m.ctx(), &sessioncommandsv1.MarkOffTheRecordRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: ada, UtteranceEventId: said.GetId()}); err != nil {
		t.Fatal(err)
	}
	st.wait("utterances", "nothing of the sentence", func(n *html.Node) bool { return !strings.Contains(text(n), "Kubernetes") })
	// A page that opens later never gets the text.
	late := openStage(t, m.srv, m.link)
	late.wait("participants", "the participants", func(n *html.Node) bool { return participantEl(n, ada) != nil })
	late.wait("utterances", "no text", func(n *html.Node) bool {
		return !strings.Contains(text(n), "Kubernetes") && !strings.Contains(text(n), "Cuber")
	})
}
