package contract

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/merkle"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// leave lets an actor leave a session and returns the answer.
func leave(t *testing.T, a *contracttest.Actor, sid, cmd string) *sessioncommandsv1.LeaveResponse {
	t.Helper()
	res, err := a.Commands.Leave(testCtx(t), &sessioncommandsv1.LeaveRequest{SessionId: sid, CommandId: cmd, ParticipantId: a.ParticipantID})
	if err != nil {
		t.Fatalf("leave of %s: %v", a.ParticipantID, err)
	}
	return res
}

// logTypes returns the types of the events of a session, as the actor reads them.
func logTypes(t *testing.T, a *contracttest.Actor, sid string) string {
	t.Helper()
	var types []string
	for _, ev := range guestLog(t, a, sid) {
		types = append(types, ev.GetType())
	}
	return strings.Join(types, " ")
}

// A session ends when its last human member leaves (dec-end-with-last-member): the hub ends it
// itself, as the end command does. It stores the minutes, and the grace period of the release
// starts. An agent that stays does not keep the session open.
func TestSessionEndsWhenTheLastHumanMemberLeaves(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bob := srv.Participant(t, "bob", "Bob", human)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, bob.Clients, sid)
	join(t, bot.Clients, sid)
	if _, err := bot.Commands.UpdateMinutes(ctx, &sessioncommandsv1.UpdateMinutesRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "bot", Text: "# Weekly\n\nWe met."}); err != nil {
		t.Fatal(err)
	}

	// The stream of the agent ends with session.ended, whoever ends the session.
	botStream := make(chan error, 1)
	go func() { botStream <- streamErr(t, bot.Clients, sid, nil) }()

	// A human member leaves while another one is in the session: the session goes on.
	if res := leave(t, bob, sid, coreapi.NewCommandID()); res.GetSessionEnded() {
		t.Fatalf("leave of bob: %v, want a session that goes on", res)
	}
	if _, err := bot.Commands.SubmitUtterance(ctx, &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "bot", Text: "still here", Modality: sessionstreamv1.Modality_MODALITY_TEXT}); err != nil {
		t.Fatalf("utterance after the leave of bob: %v", err)
	}

	// The last human member leaves: the session ends in the same step.
	cmd := coreapi.NewCommandID()
	res := leave(t, ada, sid, cmd)
	if !res.GetSessionEnded() || res.GetResult().GetEvent().GetParticipantLeft().GetParticipantId() != "ada" {
		t.Fatalf("leave of ada: %v, want participant.left and the end of the session", res)
	}
	if again := leave(t, ada, sid, cmd); !again.GetSessionEnded() || !again.GetResult().GetDuplicate() {
		t.Fatalf("repeated leave of ada: %v, want the same answer", again)
	}
	if err := <-botStream; err != nil {
		t.Fatalf("stream of the agent: %v, want a clean end after session.ended", err)
	}

	log := guestLog(t, ada, sid)
	want := "participant.joined participant.joined participant.joined minutes.updated participant.left utterance.final participant.left session.ended"
	if got := logTypes(t, ada, sid); got != want {
		t.Fatalf("log:\n got %s\nwant %s", got, want)
	}
	// session.ended is an event of the hub: no actor, no command. It follows the leave directly
	// and carries the signed head of the log before it.
	left, ended := log[len(log)-2], log[len(log)-1]
	if left.GetId() != res.GetResult().GetEvent().GetId() || ended.GetId() != left.GetId()+1 ||
		ended.GetActorParticipantId() != "" || ended.GetCommandId() != "" {
		t.Errorf("end of the log: %v, %v", left, ended)
	}
	head := ended.GetSessionEnded().GetTreeHead()
	if head.GetTreeSize() != ended.GetId()-1 {
		t.Errorf("tree head of session.ended: size %d, want %d", head.GetTreeSize(), ended.GetId()-1)
	}
	if err := merkle.VerifyEvents(log[:len(log)-1], head, hubKey(t, ada.Commands)); err != nil {
		t.Errorf("tree head of session.ended: %v", err)
	}

	// The minutes are stored as the end command stores them.
	m, err := ada.Minutes.GetMinutes(ctx, &minutesv1.GetMinutesRequest{SessionId: sid})
	if err != nil || m.GetMinutes().GetText() != "# Weekly\n\nWe met." || m.GetMinutes().GetAuthorParticipantId() != "bot" {
		t.Errorf("minutes after the end: %v, %v", m, err)
	}
	// No release in the same step: the grace period runs.
	rel, err := ada.Commands.GetRelease(ctx, &sessioncommandsv1.GetReleaseRequest{SessionId: sid})
	if err != nil || rel.GetStatus().GetState() != sessioncommandsv1.ReleaseState_RELEASE_STATE_WAITING || rel.GetStatus().GetDeadline() == nil {
		t.Errorf("release after the end: %v, %v, want waiting with a deadline", rel, err)
	}

	// The session has ended for everyone, and it is never opened again.
	_, err = bot.Commands.SubmitUtterance(ctx, &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "bot", Text: "anyone?", Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	wantCode(t, "utterance of the agent after the end", err, connect.CodeFailedPrecondition)
	_, err = ada.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID()})
	wantCode(t, "join after the end", err, connect.CodeFailedPrecondition)
	_, err = ada.Commands.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), ParticipantId: "ada"})
	wantCode(t, "end of an ended session", err, connect.CodeFailedPrecondition)
	// A human member who took part still releases.
	if _, err := bob.Commands.ReleaseSession(ctx, &sessioncommandsv1.ReleaseSessionRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), ParticipantId: "bob"}); err != nil {
		t.Errorf("release by a member who left earlier: %v", err)
	}
}

// Guests and agents never count for the end: the session ends when the last human member leaves,
// whatever they do, and the hub refuses the guest afterwards.
func TestSessionWithAGuestEndsWithTheLastMember(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bob := srv.Participant(t, "bob", "Bob", human)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, bob.Clients, sid)
	join(t, bot.Clients, sid)
	g := admittedGuest(t, srv, ada, sid, "Grace")
	other := admittedGuest(t, srv, bob, sid, "Heidi")

	// A guest and an agent leave: the session goes on.
	if _, err := other.Guest.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	if res := leave(t, bot, sid, coreapi.NewCommandID()); res.GetSessionEnded() {
		t.Fatalf("leave of the agent: %v, want a session that goes on", res)
	}
	if res := leave(t, bob, sid, coreapi.NewCommandID()); res.GetSessionEnded() {
		t.Fatalf("leave of bob: %v, want a session that goes on", res)
	}
	if _, err := g.say("I am still here"); err != nil {
		t.Fatalf("utterance of the guest while a member is in the session: %v", err)
	}

	// The last human member leaves: the guest does not stay alone.
	if res := leave(t, ada, sid, coreapi.NewCommandID()); !res.GetSessionEnded() {
		t.Fatalf("leave of the last member: %v, want the end of the session", res)
	}
	g.state(guestEnded)
	g.closed()
	_, err := g.say("hello?")
	wantCode(t, "utterance of the guest after the end", err, connect.CodeFailedPrecondition)
	_, err = g.Guest.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: coreapi.NewCommandID()})
	wantCode(t, "leave of the guest after the end", err, connect.CodeFailedPrecondition)
	_, err = g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	wantCode(t, "stage link of the guest after the end", err, connect.CodeFailedPrecondition)
	if got := logTypes(t, ada, sid); !strings.HasSuffix(got, "utterance.final participant.left session.ended") {
		t.Errorf("log: %s, want the leave of ada and the end last", got)
	}
}

// A session in which no human member ever leaves does not end by this rule: a session of agents
// only stays open.
func TestSessionOfAgentsStaysOpen(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	one := srv.Participant(t, "one", "One", agent)
	two := srv.Participant(t, "two", "Two", agent)
	ctx := testCtx(t)
	const sid = "nightly"
	join(t, one.Clients, sid)
	join(t, two.Clients, sid)
	if res := leave(t, one, sid, coreapi.NewCommandID()); res.GetSessionEnded() {
		t.Fatalf("leave of an agent: %v", res)
	}
	if res := leave(t, two, sid, coreapi.NewCommandID()); res.GetSessionEnded() {
		t.Fatalf("leave of the last agent: %v, want an open session", res)
	}
	// The session is open: an agent joins again and speaks.
	join(t, one.Clients, sid)
	if _, err := one.Commands.SubmitUtterance(ctx, &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "one", Text: "back", Modality: sessionstreamv1.Modality_MODALITY_TEXT}); err != nil {
		t.Fatalf("utterance in a session of agents: %v", err)
	}
	if got := logTypes(t, one, sid); strings.Contains(got, "session.ended") {
		t.Errorf("log: %s, want no end", got)
	}
}
