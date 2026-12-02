package contract

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	archivev1 "github.com/mrsimpson/agentic-office/hub/archive/api"
	changesv1 "github.com/mrsimpson/agentic-office/hub/archive/changes/api"
	documentv1 "github.com/mrsimpson/agentic-office/hub/documents/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	userv1 "github.com/mrsimpson/agentic-office/hub/identity/userapi"
	decisionv1 "github.com/mrsimpson/agentic-office/hub/records/decision/api"
	minutesv1 "github.com/mrsimpson/agentic-office/hub/records/minutes/api"
	notev1 "github.com/mrsimpson/agentic-office/hub/records/note/api"
	sessionactivityv1 "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionlistv1 "github.com/mrsimpson/agentic-office/hub/session/listapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	slidesv1 "github.com/mrsimpson/agentic-office/hub/slides/api"
	taskv1 "github.com/mrsimpson/agentic-office/hub/tasks/api"
	tenantv1 "github.com/mrsimpson/agentic-office/hub/tenant/api"
	wikiv1 "github.com/mrsimpson/agentic-office/hub/wiki/api"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// The guest access (dec-guest-access): Identity gives the code and the guest token, the meeting
// session keeps the waiting room and serves the guest commands.

const (
	guestWaiting  = guestcommandsv1.AdmissionState_ADMISSION_STATE_WAITING
	guestAdmitted = guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED
	guestSentAway = guestcommandsv1.AdmissionState_ADMISSION_STATE_SENT_AWAY
	guestRemoved  = guestcommandsv1.AdmissionState_ADMISSION_STATE_REMOVED
	guestEnded    = guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED
)

// guest is a guest of one session: the clients with the guest token, and the open wait for the
// admission.
type guest struct {
	t *testing.T
	contracttest.Clients
	sid, id, token string
	states         chan guestcommandsv1.AdmissionState
	errc           chan error
}

// inviteLink asks the member for an invitation link and returns its code.
func inviteLink(t *testing.T, srv *contracttest.Hub, member *contracttest.Actor, sid string) string {
	t.Helper()
	inv, err := member.Commands.InviteGuest(testCtx(t), &sessioncommandsv1.InviteGuestRequest{SessionId: sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: member.ParticipantID})
	if err != nil {
		t.Fatalf("invite a guest: %v", err)
	}
	want := srv.URL + "/guest/" + url.PathEscape(sid) + "?code="
	if !strings.HasPrefix(inv.GetUrl(), want) || !inv.GetExpiresAt().AsTime().After(time.Now()) {
		t.Fatalf("invitation %v, want %s<code> that has not expired", inv, want)
	}
	return strings.TrimPrefix(inv.GetUrl(), want)
}

// newGuest lets the member invite a guest, who swaps the code for a guest token under a name.
func newGuest(t *testing.T, srv *contracttest.Hub, member *contracttest.Actor, sid, name string) *guest {
	t.Helper()
	code := inviteLink(t, srv, member, sid)
	res, err := srv.Anonymous(t).Identity.ExchangeInvitation(testCtx(t), &identityv1.ExchangeInvitationRequest{Code: code, DisplayName: name})
	if err != nil {
		t.Fatalf("exchange the invitation: %v", err)
	}
	if !strings.HasPrefix(res.GetParticipantId(), "guest:") || res.GetSessionId() != sid || res.GetDisplayName() != name ||
		res.GetExpiresAt().AsTime().After(time.Now().Add(12*time.Hour+time.Minute)) {
		t.Fatalf("guest token %v, want a guest of %s that lives at most 12 hours", res, sid)
	}
	return &guest{t: t, Clients: srv.AsGuest(t, res.GetAccessToken()), sid: sid, id: res.GetParticipantId(), token: res.GetAccessToken()}
}

// wait opens the wait for the admission and waits for the first state.
func (g *guest) wait() *guest {
	g.t.Helper()
	g.states, g.errc = make(chan guestcommandsv1.AdmissionState, 8), make(chan error, 1)
	st, err := g.Guest.WaitForAdmission(testCtx(g.t), &guestcommandsv1.WaitForAdmissionRequest{SessionId: g.sid})
	if err != nil {
		g.t.Fatalf("wait for the admission: %v", err)
	}
	go func() {
		defer st.Close()
		for {
			res, err := st.Receive()
			if err != nil {
				g.errc <- err
				return
			}
			g.states <- res.GetState()
		}
	}()
	return g
}

// state waits for the next state of the admission and checks it.
func (g *guest) state(want guestcommandsv1.AdmissionState) {
	g.t.Helper()
	check := func(got guestcommandsv1.AdmissionState) {
		if got != want {
			g.t.Fatalf("admission of %s: state %v, want %v", g.id, got, want)
		}
	}
	select {
	case got := <-g.states:
		check(got)
	case err := <-g.errc:
		// A state that came before the end still counts: the reader sends it first.
		select {
		case got := <-g.states:
			g.errc <- err
			check(got)
		default:
			g.t.Fatalf("admission of %s: the stream ended with %v, want the state %v", g.id, err, want)
		}
	case <-time.After(patience):
		g.t.Fatalf("admission of %s: no state %v", g.id, want)
	}
}

// closed waits for the clean end of the wait for the admission.
func (g *guest) closed() {
	g.t.Helper()
	select {
	case err := <-g.errc:
		if !errors.Is(err, io.EOF) {
			g.t.Fatalf("admission of %s: the stream ended with %v, want a clean end", g.id, err)
		}
	case <-time.After(patience):
		g.t.Fatalf("admission of %s: the stream did not end", g.id)
	}
}

func (g *guest) join() *guestcommandsv1.JoinResponse {
	g.t.Helper()
	res, err := g.Guest.Join(testCtx(g.t), &guestcommandsv1.JoinRequest{SessionId: g.sid, CommandId: coreapi.NewCommandID()})
	if err != nil {
		g.t.Fatalf("join of the guest: %v", err)
	}
	return res
}

func (g *guest) say(text string) (*guestcommandsv1.SubmitUtteranceResponse, error) {
	return g.Guest.SubmitUtterance(testCtx(g.t), &guestcommandsv1.SubmitUtteranceRequest{SessionId: g.sid,
		CommandId: coreapi.NewCommandID(), Text: text, Modality: sessionstreamv1.Modality_MODALITY_TEXT})
}

// admit lets the member admit the guest.
func admit(t *testing.T, member *contracttest.Actor, g *guest) {
	t.Helper()
	if _, err := member.Commands.AdmitGuest(testCtx(t), &sessioncommandsv1.AdmitGuestRequest{SessionId: g.sid,
		ParticipantId: member.ParticipantID, GuestId: g.id}); err != nil {
		t.Fatalf("admit the guest: %v", err)
	}
}

// admittedGuest is a guest who was invited, waited, was admitted and joined.
func admittedGuest(t *testing.T, srv *contracttest.Hub, member *contracttest.Actor, sid, name string) *guest {
	t.Helper()
	g := newGuest(t, srv, member, sid, name).wait()
	g.state(guestWaiting)
	admit(t, member, g)
	g.state(guestAdmitted)
	g.join()
	return g
}

// waitingGuests returns the waiting room as a caller sees it now: the first answer of WatchActivity.
func waitingGuests(t *testing.T, c contracttest.Clients, sid string) []*sessionactivityv1.WaitingGuest {
	t.Helper()
	st, err := c.Activity.WatchActivity(testCtx(t), &sessionactivityv1.WatchActivityRequest{SessionId: sid})
	if err != nil {
		t.Fatalf("watch the activities: %v", err)
	}
	defer st.Close()
	res, err := st.Receive()
	if err != nil {
		t.Fatalf("watch the activities: %v", err)
	}
	return res.GetWaitingGuests()
}

// guestLog returns the whole log of a session as the actor reads it.
func guestLog(t *testing.T, a *contracttest.Actor, sid string) []*sessionstreamv1.Event {
	t.Helper()
	res, err := a.Stream.GetEvents(testCtx(t), &sessionstreamv1.GetEventsRequest{SessionId: sid, Limit: 1000})
	if err != nil {
		t.Fatalf("read the log: %v", err)
	}
	return res.GetEvents()
}

// Only a human member who is in the running session invites. The code of the link works once and
// gives a guest token under the name that the guest gives.
func TestGuestInvitation(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bob := srv.Participant(t, "bob", "Bob", human)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, bot.Clients, sid)

	invite := func(a *contracttest.Actor, cmd string) (*sessioncommandsv1.InviteGuestResponse, error) {
		return a.Commands.InviteGuest(ctx, &sessioncommandsv1.InviteGuestRequest{SessionId: sid, CommandId: cmd, ParticipantId: a.ParticipantID})
	}
	_, err := invite(bot, coreapi.NewCommandID())
	wantCode(t, "invitation by an agent", err, connect.CodePermissionDenied)
	_, err = invite(bob, coreapi.NewCommandID())
	wantCode(t, "invitation by a member who has not joined", err, connect.CodeNotFound)
	_, err = invite(ada, "")
	wantCode(t, "invitation without a command_id", err, connect.CodeInvalidArgument)
	_, err = ada.Commands.InviteGuest(ctx, &sessioncommandsv1.InviteGuestRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), ParticipantId: "bob"})
	wantCode(t, "invitation for another participant", err, connect.CodePermissionDenied)

	// A repeated command gives the same link; a new command a new one.
	cmd := coreapi.NewCommandID()
	first, err := invite(ada, cmd)
	if err != nil {
		t.Fatal(err)
	}
	again, err := invite(ada, cmd)
	if err != nil || again.GetUrl() != first.GetUrl() {
		t.Fatalf("repeated invitation: %v, %v, want %s", again, err, first.GetUrl())
	}
	code := inviteLink(t, srv, ada, sid)
	if strings.HasSuffix(first.GetUrl(), code) {
		t.Fatal("two invitations have the same code")
	}

	// The swap needs no token, a name, and works once.
	anon := srv.Anonymous(t).Identity
	_, err = anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{DisplayName: "Grace"})
	wantCode(t, "exchange without a code", err, connect.CodeInvalidArgument)
	for _, name := range []string{"", "  ", "a\nb", strings.Repeat("x", 65)} {
		_, err = anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: code, DisplayName: name})
		wantCode(t, "exchange with the name "+name, err, connect.CodeInvalidArgument)
	}
	_, err = anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: "oin_unknown", DisplayName: "Grace"})
	wantCode(t, "exchange of an unknown code", err, connect.CodeUnauthenticated)
	res, err := anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: code, DisplayName: " Grace "})
	if err != nil || res.GetDisplayName() != "Grace" || !strings.HasPrefix(res.GetParticipantId(), "guest:") || res.GetSessionId() != sid {
		t.Fatalf("exchange: %v, %v", res, err)
	}
	_, err = anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: code, DisplayName: "Grace"})
	wantCode(t, "second exchange of the code", err, connect.CodeUnauthenticated)

	// No invitation without a human member in the session, and none after the end.
	if _, err := ada.Commands.Leave(ctx, &sessioncommandsv1.LeaveRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), ParticipantId: "ada"}); err != nil {
		t.Fatal(err)
	}
	_, err = invite(ada, coreapi.NewCommandID())
	wantCode(t, "invitation by a member who left", err, connect.CodeFailedPrecondition)

	// The invitations left no trace in the log.
	for _, ev := range guestLog(t, ada, sid) {
		if strings.Contains(strings.ToLower(ev.String()), "guest") {
			t.Errorf("the log holds an event about a guest: %v", ev)
		}
	}
}

// A guest token opens the guest commands and nothing else: every other interface of the hub
// refuses it, the Git access too.
func TestGuestOpensOnlyTheGuestCommands(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, ada.Clients, "other")
	writeDoc(t, ada, "documents/plan.md", "# Plan\n")
	g := admittedGuest(t, srv, ada, sid, "Grace")
	said, err := g.say("hello from the guest")
	if err != nil {
		t.Fatal(err)
	}

	cmd := coreapi.NewCommandID
	// The same calls with and without the tenant header: a guest is a member of no tenant.
	for name, c := range map[string]contracttest.Clients{"without a tenant": g.Clients, "with the tenant": srv.WithToken(t, g.token)} {
		calls := map[string]func() error{
			"session join": func() error {
				_, err := c.Commands.Join(ctx, &sessioncommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
				return err
			},
			"session utterance": func() error {
				_, err := c.Commands.SubmitUtterance(ctx, &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(),
					ParticipantId: g.id, Text: "x", Modality: sessionstreamv1.Modality_MODALITY_TEXT})
				return err
			},
			"correct": func() error {
				_, err := c.Commands.CorrectUtterance(ctx, &sessioncommandsv1.CorrectUtteranceRequest{SessionId: sid, CommandId: cmd(),
					ParticipantId: g.id, UtteranceEventId: said.GetResult().GetEventId(), Text: "y"})
				return err
			},
			"focus": func() error {
				_, err := c.Commands.FocusArtifact(ctx, &sessioncommandsv1.FocusArtifactRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id, ArtifactId: "documents/plan.md"})
				return err
			},
			"minutes": func() error {
				_, err := c.Commands.UpdateMinutes(ctx, &sessioncommandsv1.UpdateMinutesRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id, Text: "x"})
				return err
			},
			"end": func() error {
				_, err := c.Commands.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id})
				return err
			},
			"release": func() error {
				_, err := c.Commands.ReleaseSession(ctx, &sessioncommandsv1.ReleaseSessionRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id})
				return err
			},
			"object": func() error {
				_, err := c.Commands.ObjectToRelease(ctx, &sessioncommandsv1.ObjectToReleaseRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id})
				return err
			},
			"get release": func() error {
				_, err := c.Commands.GetRelease(ctx, &sessioncommandsv1.GetReleaseRequest{SessionId: sid})
				return err
			},
			"tree head": func() error {
				_, err := c.Commands.GetTreeHead(ctx, &sessioncommandsv1.GetTreeHeadRequest{SessionId: sid})
				return err
			},
			"invite": func() error {
				_, err := c.Commands.InviteGuest(ctx, &sessioncommandsv1.InviteGuestRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id})
				return err
			},
			"admit": func() error {
				_, err := c.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: g.id, GuestId: g.id})
				return err
			},
			"subscribe": func() error { return streamErr(t, c, sid, nil) },
			"events": func() error {
				_, err := c.Stream.GetEvents(ctx, &sessionstreamv1.GetEventsRequest{SessionId: sid})
				return err
			},
			"watch activity": func() error {
				st, err := c.Activity.WatchActivity(ctx, &sessionactivityv1.WatchActivityRequest{SessionId: sid})
				if err != nil {
					return err
				}
				defer st.Close()
				_, err = st.Receive()
				return err
			},
			"report activity": func() error {
				_, err := c.Activity.ReportActivity(ctx, &sessionactivityv1.ReportActivityRequest{SessionId: sid, ParticipantId: g.id, State: idle})
				return err
			},
			"session list": func() error {
				_, err := c.Sessions.ListSessions(ctx, &sessionlistv1.ListSessionsRequest{})
				return err
			},
			"who am I": func() error { _, err := c.Identity.WhoAmI(ctx, &identityv1.WhoAmIRequest{}); return err },
			"stage link of a member": func() error {
				_, err := c.Identity.CreateStageLink(ctx, &identityv1.CreateStageLinkRequest{SessionId: sid, CommandId: cmd(), ReadOnly: true})
				return err
			},
			"portal link": func() error {
				_, err := c.Identity.CreatePortalLink(ctx, &identityv1.CreatePortalLinkRequest{CommandId: cmd()})
				return err
			},
			"users":     func() error { _, err := c.User.ListUsers(ctx, &userv1.ListUsersRequest{}); return err },
			"tenants":   func() error { _, err := c.Tenant.ListTenants(ctx, &tenantv1.ListTenantsRequest{}); return err },
			"decisions": func() error { _, err := c.Decision.ListDecisions(ctx, &decisionv1.ListDecisionsRequest{}); return err },
			"minutes list": func() error {
				_, err := c.Minutes.ListMinutes(ctx, &minutesv1.ListMinutesRequest{})
				return err
			},
			"notes": func() error { _, err := c.Note.ListNotes(ctx, &notev1.ListNotesRequest{}); return err },
			"add note": func() error {
				_, err := c.Note.AddNote(ctx, &notev1.AddNoteRequest{CommandId: cmd(), Text: "x", SessionId: sid})
				return err
			},
			"tasks": func() error { _, err := c.Task.ListTasks(ctx, &taskv1.ListTasksRequest{}); return err },
			"deck": func() error {
				_, err := c.Slides.CreateDeck(ctx, &slidesv1.CreateDeckRequest{CommandId: cmd(), Path: "slides/x.md", Content: "# X\n"})
				return err
			},
			"read file": func() error {
				_, err := c.Archive.ReadFile(ctx, &archivev1.ReadFileRequest{Path: "documents/plan.md"})
				return err
			},
			"list files": func() error { _, err := c.Archive.ListFiles(ctx, &archivev1.ListFilesRequest{}); return err },
			"follow changes": func() error {
				st, err := c.Changes.Follow(ctx, &changesv1.FollowRequest{})
				if err != nil {
					return err
				}
				defer st.Close()
				_, err = st.Receive()
				return err
			},
			"create document": func() error {
				_, err := c.Document.CreateDocument(ctx, &documentv1.CreateDocumentRequest{CommandId: cmd(), Path: "notes/guest.md", Content: "x", SessionId: sid})
				return err
			},
			"wiki": func() error { _, err := c.Wiki.ListArtifacts(ctx, &wikiv1.ListArtifactsRequest{}); return err },
		}
		for call, do := range calls {
			wantCode(t, name+": "+call, do(), connect.CodePermissionDenied)
		}
	}

	// The guest commands answer only for the session of the token.
	_, err = g.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: "other", CommandId: cmd()})
	wantCode(t, "guest join of another session", err, connect.CodePermissionDenied)
	_, err = g.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: "other", CommandId: cmd(), Text: "x",
		Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	wantCode(t, "guest utterance in another session", err, connect.CodePermissionDenied)
	_, err = g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: "other"})
	wantCode(t, "guest stage link of another session", err, connect.CodePermissionDenied)
	// A member cannot use the guest commands.
	_, err = ada.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(), Text: "x",
		Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	wantCode(t, "guest command of a member", err, connect.CodePermissionDenied)

	// The Git access refuses the guest token as it refuses a caller who is no member.
	helper := gitHelper(t)
	if out, code := gitAs(t, srv, helper, g.token, t.TempDir(), "ls-remote", gitURL(srv, contracttest.DefaultTenant)); code == 0 {
		t.Errorf("git ls-remote with a guest token worked: %s", out)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, gitURL(srv, contracttest.DefaultTenant)+"/info/refs?service=git-upload-pack", nil)
	req.SetBasicAuth("guest", g.token)
	if res, err := srv.HTTPClient(t).Do(req); err != nil {
		t.Fatal(err)
	} else if res.Body.Close(); res.StatusCode != http.StatusNotFound {
		t.Errorf("git access with a guest token: status %d, want 404", res.StatusCode)
	}

	// Nothing was written: the log holds the joins and the one utterance of the guest.
	var types []string
	for _, ev := range guestLog(t, ada, sid) {
		types = append(types, ev.GetType())
	}
	if got := strings.Join(types, " "); got != "participant.joined participant.joined utterance.final" {
		t.Errorf("log: %s", got)
	}
}

// A guest waits in the waiting room until a human member in the session admits them. Only the
// human members in the session see the waiting room. The join marks the guest and names the
// member who admitted them.
func TestGuestWaitsForTheAdmission(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bob := srv.Participant(t, "bob", "Bob", human)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, bot.Clients, sid)
	if got := waitingGuests(t, ada.Clients, sid); len(got) != 0 {
		t.Fatalf("waiting room before a guest came: %v", got)
	}

	g := newGuest(t, srv, ada, sid, "Grace")
	cmd := coreapi.NewCommandID
	// Before the admission, nothing works but the wait.
	_, err := g.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
	wantCode(t, "join before the wait", err, connect.CodePermissionDenied)
	_, err = ada.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "ada", GuestId: g.id})
	wantCode(t, "admission of a guest who does not wait", err, connect.CodeNotFound)
	g.wait().state(guestWaiting)
	_, err = g.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
	wantCode(t, "join before the admission", err, connect.CodePermissionDenied)
	_, err = g.say("let me in")
	wantCode(t, "utterance before the admission", err, connect.CodePermissionDenied)
	_, err = g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	wantCode(t, "stage link before the admission", err, connect.CodePermissionDenied)

	// The human member in the session sees the name. An agent, a member who is not in the session
	// and a read-only stage link see nobody.
	if got := waitingGuests(t, ada.Clients, sid); len(got) != 1 || got[0].GetGuestId() != g.id || got[0].GetDisplayName() != "Grace" || got[0].GetSince() == nil {
		t.Fatalf("waiting room for ada: %v, want Grace", got)
	}
	if got := waitingGuests(t, bot.Clients, sid); len(got) != 0 {
		t.Errorf("waiting room for an agent: %v, want nobody", got)
	}
	link, err := ada.Identity.CreateStageLink(ctx, &identityv1.CreateStageLinkRequest{ReadOnly: true, SessionId: sid, CommandId: cmd()})
	if err != nil {
		t.Fatal(err)
	}
	if got := waitingGuests(t, srv.WithToken(t, stageToken(t, link.GetUrl())), sid); len(got) != 0 {
		t.Errorf("waiting room for a read-only stage link: %v, want nobody", got)
	}

	// Only a human member who is in the session admits.
	_, err = bot.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "bot", GuestId: g.id})
	wantCode(t, "admission by an agent", err, connect.CodePermissionDenied)
	_, err = bob.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "bob", GuestId: g.id})
	wantCode(t, "admission by a member who has not joined", err, connect.CodeNotFound)
	_, err = ada.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "ada"})
	wantCode(t, "admission without a guest", err, connect.CodeInvalidArgument)
	g.noChange()

	admit(t, ada, g)
	admit(t, ada, g) // once more changes nothing
	g.state(guestAdmitted)
	if got := waitingGuests(t, ada.Clients, sid); len(got) != 0 {
		t.Errorf("waiting room after the admission: %v, want nobody", got)
	}

	// The guest joins, also twice, and takes part.
	joined := g.join()
	if joined.GetParticipantId() != g.id || joined.GetResult().GetEventId() == 0 || joined.GetResult().GetDuplicate() {
		t.Fatalf("join of the guest: %v", joined)
	}
	if again := g.join(); !again.GetResult().GetDuplicate() || again.GetResult().GetEventId() != joined.GetResult().GetEventId() {
		t.Fatalf("second join of the guest: %v, want the first join", again)
	}
	said, err := g.say("hello, I am Grace")
	if err != nil {
		t.Fatal(err)
	}
	voiceCmd := cmd()
	voice := &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: voiceCmd, Text: "and I speak",
		Modality: sessionstreamv1.Modality_MODALITY_VOICE, Overlap: true}
	spoken, err := g.Guest.SubmitUtterance(ctx, voice)
	if err != nil {
		t.Fatal(err)
	}
	if dup, err := g.Guest.SubmitUtterance(ctx, voice); err != nil || !dup.GetResult().GetDuplicate() || dup.GetResult().GetEventId() != spoken.GetResult().GetEventId() {
		t.Fatalf("repeated utterance of the guest: %v, %v", dup, err)
	}
	_, err = g.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(), Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	wantCode(t, "utterance without text", err, connect.CodeInvalidArgument)
	if _, err := g.Guest.SubmitTurnEnd(ctx, &guestcommandsv1.SubmitTurnEndRequest{SessionId: sid, CommandId: cmd()}); err != nil {
		t.Fatalf("turn end of the guest: %v", err)
	}
	if _, err := g.Guest.Pause(ctx, &guestcommandsv1.PauseRequest{SessionId: sid, CommandId: cmd()}); err != nil {
		t.Fatalf("pause of the guest: %v", err)
	}
	_, err = g.Guest.Pause(ctx, &guestcommandsv1.PauseRequest{SessionId: sid, CommandId: cmd()})
	wantCode(t, "second pause", err, connect.CodeFailedPrecondition)
	if _, err := g.Guest.Resume(ctx, &guestcommandsv1.ResumeRequest{SessionId: sid, CommandId: cmd()}); err != nil {
		t.Fatalf("resume of the guest: %v", err)
	}
	if _, err := g.Guest.RaiseHand(ctx, &guestcommandsv1.RaiseHandRequest{SessionId: sid, CommandId: cmd(), Topic: "a question"}); err != nil {
		t.Fatalf("raised hand of the guest: %v", err)
	}
	// A guest marks an own sentence off the record, never the sentence of another participant.
	adaSaid, err := ada.Commands.SubmitUtterance(ctx, &sessioncommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(),
		ParticipantId: "ada", Text: "welcome", Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.Guest.MarkOffTheRecord(ctx, &guestcommandsv1.MarkOffTheRecordRequest{SessionId: sid, CommandId: cmd(), UtteranceEventId: adaSaid.GetResult().GetEvent().GetId()})
	wantCode(t, "mark of a sentence of a member", err, connect.CodePermissionDenied)
	if _, err := g.Guest.MarkOffTheRecord(ctx, &guestcommandsv1.MarkOffTheRecordRequest{SessionId: sid, CommandId: cmd(), UtteranceEventId: spoken.GetResult().GetEventId()}); err != nil {
		t.Fatalf("mark off the record by the guest: %v", err)
	}
	stage, err := g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	if err != nil || !strings.HasPrefix(stage.GetUrl(), srv.URL+"/stage/"+sid+"?code=") {
		t.Fatalf("stage link of the guest: %v, %v", stage, err)
	}

	// The log: the join marks the guest and names ada; the utterances are those of the guest.
	log := guestLog(t, ada, sid)
	var types []string
	for _, ev := range log {
		types = append(types, ev.GetType())
		switch ev.GetId() {
		case joined.GetResult().GetEventId():
			j := ev.GetParticipantJoined()
			if !j.GetGuest() || j.GetAdmittedBy() != "ada" || j.GetParticipantId() != g.id || j.GetDisplayName() != "Grace" ||
				j.GetKind() != sessionstreamv1.ParticipantKind_PARTICIPANT_KIND_HUMAN || ev.GetActorParticipantId() != g.id {
				t.Errorf("join of the guest: %v, want the guest mark and admitted by ada", ev)
			}
		case said.GetResult().GetEventId():
			u := ev.GetUtteranceFinal()
			if u.GetParticipantId() != g.id || u.GetText() != "hello, I am Grace" || u.GetModality() != sessionstreamv1.Modality_MODALITY_TEXT {
				t.Errorf("utterance of the guest: %v", ev)
			}
		case spoken.GetResult().GetEventId():
			if u := ev.GetUtteranceFinal(); !u.GetOffTheRecord() || u.GetText() != "" {
				t.Errorf("utterance off the record: %v, want a placeholder", ev)
			}
		}
		if j := ev.GetParticipantJoined(); j != nil && j.GetParticipantId() != g.id && (j.GetGuest() || j.GetAdmittedBy() != "") {
			t.Errorf("join of a member carries a guest mark: %v", ev)
		}
	}
	want := "participant.joined participant.joined participant.joined utterance.final utterance.final turn.end " +
		"participant.paused participant.resumed hand.raised utterance.final utterance.off_the_record"
	if got := strings.Join(types, " "); got != want {
		t.Errorf("log:\n got %s\nwant %s", got, want)
	}

	// The session list names the guest as a guest.
	list, err := ada.Sessions.ListSessions(ctx, &sessionlistv1.ListSessionsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	marked := 0
	for _, s := range list.GetSessions() {
		for _, p := range s.GetParticipants() {
			if p.GetGuest() != (p.GetParticipantId() == g.id) {
				t.Errorf("session list: participant %v", p)
			}
			if p.GetGuest() {
				marked++
			}
		}
	}
	if marked != 1 {
		t.Errorf("session list names %d guests, want 1", marked)
	}

	// The guest leaves and may come back while the admission holds.
	if _, err := g.Guest.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: cmd()}); err != nil {
		t.Fatalf("leave of the guest: %v", err)
	}
	_, err = g.say("gone")
	wantCode(t, "utterance after the leave", err, connect.CodeFailedPrecondition)
	if back := g.join(); back.GetResult().GetDuplicate() {
		t.Errorf("join after the leave: %v, want a new join", back)
	}
}

// noChange checks that the admission has sent no further state.
func (g *guest) noChange() {
	g.t.Helper()
	select {
	case s := <-g.states:
		g.t.Fatalf("admission of %s: state %v, want no change", g.id, s)
	case err := <-g.errc:
		g.t.Fatalf("admission of %s: the stream ended with %v", g.id, err)
	default:
	}
}

// A human member in the session sends a waiting guest away and removes an admitted guest. Both
// work at once: the hub refuses every later call of the guest.
func TestGuestSentAwayAndRemoved(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	join(t, bot.Clients, sid)
	cmd := coreapi.NewCommandID
	remove := func(a *contracttest.Actor, guestID, cmdID string) (*sessioncommandsv1.RemoveGuestResponse, error) {
		return a.Commands.RemoveGuest(ctx, &sessioncommandsv1.RemoveGuestRequest{SessionId: sid, CommandId: cmdID, ParticipantId: a.ParticipantID, GuestId: guestID})
	}

	// Sent away from the waiting room.
	mallory := newGuest(t, srv, ada, sid, "Mallory").wait()
	mallory.state(guestWaiting)
	_, err := remove(bot, mallory.id, cmd())
	wantCode(t, "removal by an agent", err, connect.CodePermissionDenied)
	_, err = remove(ada, "guest:nobody", cmd())
	wantCode(t, "removal of an unknown guest", err, connect.CodeNotFound)
	_, err = remove(ada, "bot", cmd())
	wantCode(t, "removal of a member", err, connect.CodeNotFound)
	res, err := remove(ada, mallory.id, cmd())
	if err != nil || res.GetResult() != nil {
		t.Fatalf("send a waiting guest away: %v, %v, want no event", res, err)
	}
	mallory.state(guestSentAway)
	mallory.closed()
	if got := waitingGuests(t, ada.Clients, sid); len(got) != 0 {
		t.Errorf("waiting room after the guest was sent away: %v", got)
	}
	_, err = mallory.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
	wantCode(t, "join of a guest who was sent away", err, connect.CodePermissionDenied)
	_, err = ada.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "ada", GuestId: mallory.id})
	wantCode(t, "admission of a guest who was sent away", err, connect.CodeFailedPrecondition)
	// Waiting again does not bring the guest back into the waiting room.
	mallory.wait().state(guestSentAway)
	mallory.closed()

	// Removed from the session. The guest reads the stage until then.
	g := admittedGuest(t, srv, ada, sid, "Grace")
	link, err := g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link.GetUrl())
	swapped, err := srv.Anonymous(t).Identity.ExchangeStageLink(ctx, &identityv1.ExchangeStageLinkRequest{Code: u.Query().Get("code")})
	if err != nil {
		t.Fatal(err)
	}
	stage := srv.AsGuest(t, swapped.GetAccessToken())
	reading := make(chan struct{})
	stageEnd := make(chan error, 1)
	go func() { stageEnd <- streamErr(t, stage, sid, func() { close(reading) }) }()
	select {
	case <-reading:
	case err := <-stageEnd:
		t.Fatalf("stage of the guest: %v", err)
	}

	removeCmd := cmd()
	res, err = remove(ada, g.id, removeCmd)
	if err != nil {
		t.Fatal(err)
	}
	left := res.GetResult().GetEvent()
	if left.GetParticipantLeft().GetParticipantId() != g.id || left.GetActorParticipantId() != "ada" {
		t.Fatalf("removal: %v, want participant.left of the guest with ada as the actor", res)
	}
	if dup, err := remove(ada, g.id, removeCmd); err != nil || !dup.GetResult().GetDuplicate() || dup.GetResult().GetEvent().GetId() != left.GetId() {
		t.Fatalf("repeated removal: %v, %v", dup, err)
	}
	g.state(guestRemoved)
	g.closed()
	wantCode(t, "open stage of a removed guest", <-stageEnd, connect.CodePermissionDenied)
	wantCode(t, "new stage stream of a removed guest", streamErr(t, stage, sid, nil), connect.CodePermissionDenied)
	_, err = g.say("still here?")
	wantCode(t, "utterance of a removed guest", err, connect.CodePermissionDenied)
	_, err = g.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
	wantCode(t, "join of a removed guest", err, connect.CodePermissionDenied)
	_, err = g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	wantCode(t, "stage link of a removed guest", err, connect.CodePermissionDenied)
	_, err = stage.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(), Text: "x",
		Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	wantCode(t, "typed remark of a removed guest", err, connect.CodePermissionDenied)
}

// After the end of the session the hub refuses every call of a guest, the repetition of an
// earlier command too. An invitation that nobody opened lets nobody in.
func TestGuestIsRefusedAfterTheEnd(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	const sid = "weekly"
	join(t, ada.Clients, sid)
	g := admittedGuest(t, srv, ada, sid, "Grace")
	waiting := newGuest(t, srv, ada, sid, "Heidi").wait()
	waiting.state(guestWaiting)
	late := inviteLink(t, srv, ada, sid)
	cmd := coreapi.NewCommandID
	utterance := &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: cmd(), Text: "before the end",
		Modality: sessionstreamv1.Modality_MODALITY_TEXT}
	said, err := g.Guest.SubmitUtterance(ctx, utterance)
	if err != nil {
		t.Fatal(err)
	}

	// A guest is no reader of the staging area of the session.
	if area := contracttest.AreaState(t, srv.TenantStagingDir(contracttest.DefaultTenant), sid); area == nil ||
		strings.Contains(strings.ToLower(area2string(area)), "guest:") {
		t.Errorf("staging area of the session: %v, want ada as the only reader", area)
	}

	end, err := ada.Commands.EndSession(ctx, &sessioncommandsv1.EndSessionRequest{SessionId: sid, CommandId: cmd(), ParticipantId: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	// A guest does not make a session release at once: a human member took part.
	if end.GetRelease().GetState() != sessioncommandsv1.ReleaseState_RELEASE_STATE_WAITING {
		t.Errorf("release after the end: %v, want waiting", end.GetRelease())
	}
	g.state(guestEnded)
	g.closed()
	waiting.state(guestEnded)
	waiting.closed()

	calls := map[string]func() error{
		"repeated utterance": func() error { _, err := g.Guest.SubmitUtterance(ctx, utterance); return err },
		"new utterance":      func() error { _, err := g.say("after the end"); return err },
		"join": func() error {
			_, err := g.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: cmd()})
			return err
		},
		"leave": func() error {
			_, err := g.Guest.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: cmd()})
			return err
		},
		"turn end": func() error {
			_, err := g.Guest.SubmitTurnEnd(ctx, &guestcommandsv1.SubmitTurnEndRequest{SessionId: sid, CommandId: cmd()})
			return err
		},
		"pause": func() error {
			_, err := g.Guest.Pause(ctx, &guestcommandsv1.PauseRequest{SessionId: sid, CommandId: cmd()})
			return err
		},
		"hand": func() error {
			_, err := g.Guest.RaiseHand(ctx, &guestcommandsv1.RaiseHandRequest{SessionId: sid, CommandId: cmd()})
			return err
		},
		"off the record": func() error {
			_, err := g.Guest.MarkOffTheRecord(ctx, &guestcommandsv1.MarkOffTheRecordRequest{SessionId: sid, CommandId: cmd(), UtteranceEventId: said.GetResult().GetEventId()})
			return err
		},
		"stage link": func() error {
			_, err := g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
			return err
		},
		"wait": func() error {
			st, err := g.Guest.WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: sid})
			if err != nil {
				return err
			}
			defer st.Close()
			_, err = st.Receive()
			return err
		},
	}
	for call, do := range calls {
		wantCode(t, "after the end: "+call, do(), connect.CodeFailedPrecondition)
	}

	// The invitation that nobody opened: its guest token opens nothing.
	res, err := srv.Anonymous(t).Identity.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: late, DisplayName: "Ivan"})
	if err == nil {
		st, werr := srv.AsGuest(t, res.GetAccessToken()).Guest.WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: sid})
		if werr == nil {
			_, werr = st.Receive()
			st.Close()
		}
		err = werr
	}
	if code := connect.CodeOf(err); code != connect.CodeFailedPrecondition && code != connect.CodeUnauthenticated {
		t.Errorf("invitation opened after the end: %v, want a refusal", err)
	}
	_, err = ada.Commands.InviteGuest(ctx, &sessioncommandsv1.InviteGuestRequest{SessionId: sid, CommandId: cmd(), ParticipantId: "ada"})
	wantCode(t, "invitation after the end", err, connect.CodeFailedPrecondition)

	// A guest never releases: the commands of the release are session commands, which refuse the
	// guest token. The member still releases.
	_, err = g.Commands.ReleaseSession(ctx, &sessioncommandsv1.ReleaseSessionRequest{SessionId: sid, CommandId: cmd(), ParticipantId: g.id})
	wantCode(t, "release by the guest", err, connect.CodePermissionDenied)
	if _, err := ada.Commands.ReleaseSession(ctx, &sessioncommandsv1.ReleaseSessionRequest{SessionId: sid, CommandId: cmd(), ParticipantId: "ada"}); err != nil {
		t.Errorf("release by the member: %v", err)
	}
}

// area2string is the state of a staging area as text, for a search.
func area2string(area map[string]any) string {
	var b strings.Builder
	for k, v := range area {
		b.WriteString(k + ": ")
		if l, ok := v.([]any); ok {
			for _, e := range l {
				if s, ok := e.(string); ok {
					b.WriteString(s + " ")
				}
			}
		}
		if s, ok := v.(string); ok {
			b.WriteString(s)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// TestCLIGuestCommands: a human member invites, admits and removes a guest with the office CLI. The
// guest acts through the guest commands.
func TestCLIGuestCommands(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	bot := m.user("bot", "Bot", "agent")
	sid := newSession()
	adaLog := ada.join(sid).LogPath
	bot.join(sid)
	ctx := testCtx(t)

	// Only a human member invites. The link goes to stdout, alone.
	bot.fails(1, "permission_denied", "meeting", "invite", "--session", sid)
	out, errOut, code := ada.run("meeting", "invite", "--session", sid)
	prefix := m.srv.URL + "/guest/" + url.PathEscape(sid) + "?code="
	if code != 0 || !strings.HasPrefix(out, prefix) || strings.Count(out, "\n") != 1 || !strings.Contains(errOut, "one guest") {
		t.Fatalf("meeting invite: exit %d, %q, %q", code, out, errOut)
	}
	inv := ada.ok("meeting", "invite", "--session", sid)
	link, _ := inv["url"].(string)
	if !strings.HasPrefix(link, prefix) || inv["expiresAt"] == nil || link == strings.TrimSpace(out) {
		t.Fatalf("meeting invite --json: %v", inv)
	}

	// The guest opens the link and waits.
	res, err := m.srv.Anonymous(t).Identity.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: strings.TrimPrefix(link, prefix), DisplayName: "Grace"})
	if err != nil {
		t.Fatal(err)
	}
	g := &guest{t: t, Clients: m.srv.AsGuest(t, res.GetAccessToken()), sid: sid, id: res.GetParticipantId(), token: res.GetAccessToken()}
	g.wait().state(guestWaiting)

	// The member admits by the ID of the guest.
	ada.fails(2, "usage", "meeting", "admit", "--session", sid)
	ada.fails(2, "usage", "meeting", "admit", "Grace", "--session", sid)
	ada.fails(1, "not_found", "meeting", "admit", "guest:nobody", "--session", sid)
	bot.fails(1, "permission_denied", "meeting", "admit", g.id, "--session", sid)
	if v := ada.ok("meeting", "admit", g.id, "--session", sid); v["guestId"] != g.id || v["admitted"] != true {
		t.Fatalf("meeting admit: %v", v)
	}
	g.state(guestAdmitted)
	joined := g.join()
	if _, err := g.say("thank you"); err != nil {
		t.Fatal(err)
	}
	// The local log of ada shows the guest with the mark and the admitting member.
	var join *sessionstreamv1.Event
	deadline := time.Now().Add(patience)
	for join == nil && time.Now().Before(deadline) {
		for _, l := range readLog(t, adaLog) {
			if l.ev.GetId() == joined.GetResult().GetEventId() {
				join = l.ev
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if j := join.GetParticipantJoined(); !j.GetGuest() || j.GetAdmittedBy() != "ada" || j.GetDisplayName() != "Grace" {
		t.Fatalf("join of the guest in the local log of ada: %v", join)
	}

	// The member removes the guest.
	bot.fails(1, "permission_denied", "meeting", "remove", g.id, "--session", sid)
	removed := ada.ok("meeting", "remove", g.id, "--session", sid)
	ev, _ := removed["event"].(map[string]any)
	if removed["removed"] != true || ev["type"] != "participant.left" || ev["actorParticipantId"] != "ada" {
		t.Fatalf("meeting remove: %v", removed)
	}
	g.state(guestRemoved)
	_, err = g.say("hello?")
	wantCode(t, "utterance of the removed guest", err, connect.CodePermissionDenied)

	// A guest who waits is sent away without an event.
	other := newGuest(t, m.srv, ada.actorOf(t), sid, "Mallory").wait()
	other.state(guestWaiting)
	out, _, code = ada.run("meeting", "remove", other.id, "--session", sid)
	if code != 0 || !strings.Contains(out, "sent "+other.id+" away") {
		t.Fatalf("meeting remove of a waiting guest: exit %d, %q", code, out)
	}
	other.state(guestSentAway)
}

// guestEnv is the environment of a guest at the office CLI: the certificate of the hub, and no
// key, no tenant and no configuration of a member.
func guestEnv(t *testing.T, srv *contracttest.Hub) []string {
	return []string{"OFFICE_HUB=", "OFFICE_CA_CERT=" + srv.CertFile, "OFFICE_TENANT=", "OFFICE_KEY=" + filepath.Join(t.TempDir(), "no-key.pem"),
		"OFFICE_RUNTIME_DIR=" + filepath.Join(t.TempDir(), "run"), "OFFICE_SESSION=", "OFFICE_JSON=", "XDG_CONFIG_HOME=" + t.TempDir()}
}

// waitExit waits for the end of a process and returns its exit code.
func waitExit(t *testing.T, p *contracttest.Process, what string) int {
	t.Helper()
	select {
	case <-p.Done():
	case <-time.After(patience):
		t.Fatalf("%s did not end; stderr: %s", what, p.Stderr())
	}
	return p.Cmd.ProcessState.ExitCode()
}

// TestCLIGuestJoins: a guest joins with the office CLI and no key (dec-guest-access): with the
// invitation link and a name, waiting for the admission in the client; and with the one command
// that the page of the meeting gives to an admitted guest, without a second admission. The guest
// keeps no local log, leaves when the client ends, and the client ends when a member removes the
// guest or the session ends.
func TestCLIGuestJoins(t *testing.T) {
	t.Parallel()
	m := newMachine(t)
	ada := m.user("ada", "Ada", "human")
	sid := newSession()
	ada.join(sid)
	adaActor := ada.actorOf(t)
	ctx := testCtx(t)
	env := guestEnv(t, m.srv)
	invite := func() string { return ada.ok("meeting", "invite", "--session", sid)["url"].(string) }

	// A link for a guest needs its form and, as an invitation, a name. Neither uses the code.
	link := invite()
	if _, errOut, code := contracttest.Run(t, "office", env, "meeting", "join", link); code != 2 || !strings.Contains(errOut, "--name") {
		t.Fatalf("join with an invitation and no name: exit %d, %q, want a usage error", code, errOut)
	}
	if _, errOut, code := contracttest.Run(t, "office", env, "meeting", "join", m.srv.URL+"/stage/"+sid, "--name", "Grace"); code != 2 || !strings.Contains(errOut, "/guest/") {
		t.Fatalf("join with another address: exit %d, %q, want a usage error", code, errOut)
	}

	// With the invitation link: the client waits for the admission.
	grace := contracttest.Start(t, "office", env, "meeting", "join", link, "--name", "Grace", "--json")
	grace.WaitStderr(t, regexp.MustCompile(`waiting room`), patience)
	var waiting []any
	deadline := time.Now().Add(patience)
	for len(waiting) == 0 && time.Now().Before(deadline) {
		waiting, _ = ada.ok("meeting", "guests", "--session", sid)["waiting"].([]any)
	}
	if len(waiting) != 1 {
		t.Fatalf("meeting guests: %v, want Grace", waiting)
	}
	w := waiting[0].(map[string]any)
	gid, _ := w["guestId"].(string)
	if w["displayName"] != "Grace" || !strings.HasPrefix(gid, "guest:") || w["since"] == nil {
		t.Fatalf("meeting guests: %v", w)
	}
	if out, _, code := ada.run("meeting", "guests", "--session", sid); code != 0 || !strings.Contains(out, gid+"\tGrace\t") {
		t.Fatalf("meeting guests as text: exit %d, %q", code, out)
	}
	ada.ok("meeting", "admit", gid, "--session", sid)
	line, err := grace.Stdout.ReadString('\n')
	if err != nil {
		t.Fatalf("output of the join of the guest: %v; stderr: %s", err, grace.Stderr())
	}
	var joined map[string]any
	if err := json.Unmarshal([]byte(line), &joined); err != nil {
		t.Fatalf("join --json of the guest: %q", line)
	}
	stageURL, _ := joined["stageUrl"].(string)
	if joined["guest"] != true || joined["participantId"] != gid || joined["displayName"] != "Grace" || joined["sessionId"] != sid ||
		joined["logPath"] != nil || joined["replicatorPid"] != nil || !strings.Contains(stageURL, "/stage/") {
		t.Fatalf("join --json of the guest: %v", joined)
	}
	// The guest reads and types on the stage that the client named.
	page := openStagePage(t, m.srv, stageURL)
	if status, body := page.say("Hello from Grace", coreapi.NewCommandID()); status != http.StatusNoContent {
		t.Fatalf("message of the guest on the stage: status %d: %s", status, body)
	}
	if said := saidBy(t, adaActor, sid, gid); len(said) != 1 {
		t.Fatalf("utterances of the guest: %v", said)
	}
	// No local log and no replicator for a guest.
	if entries, _ := os.ReadDir(filepath.Join(strings.TrimPrefix(env[4], "OFFICE_RUNTIME_DIR="))); len(entries) != 0 {
		t.Errorf("the guest client wrote into its runtime directory: %v", entries)
	}

	// With the command of the meeting page: the same guest, admitted already, joins at once.
	swapped := newGuest(t, m.srv, adaActor, sid, "Heidi").wait()
	swapped.state(guestWaiting)
	admit(t, adaActor, swapped)
	swapped.state(guestAdmitted)
	cc, err := swapped.Guest.CreateClientCode(ctx, &guestcommandsv1.CreateClientCodeRequest{SessionId: sid})
	if err != nil {
		t.Fatal(err)
	}
	heidi := contracttest.Start(t, "office", env, "meeting", "join", cc.GetUrl(), "--json")
	line, err = heidi.Stdout.ReadString('\n')
	var second map[string]any
	if err != nil || json.Unmarshal([]byte(line), &second) != nil {
		t.Fatalf("join with the command of the page: %q, %v; stderr: %s", line, err, heidi.Stderr())
	}
	if second["participantId"] != swapped.id || second["displayName"] != "Heidi" || second["stageUrl"] != nil || second["duplicate"] != false {
		t.Fatalf("join with the command of the page: %v, want the guest %s without a new stage link", second, swapped.id)
	}
	if w, _ := ada.ok("meeting", "guests", "--session", sid)["waiting"].([]any); len(w) != 0 {
		t.Errorf("the client of an admitted guest waits again: %v", w)
	}
	// The link of the command works once.
	if _, errOut, code := contracttest.Run(t, "office", env, "meeting", "join", cc.GetUrl()); code == 0 || !strings.Contains(errOut, "used or expired") {
		t.Errorf("second use of the command of the page: exit %d, %q", code, errOut)
	}

	// A removal ends the client of the guest.
	ada.ok("meeting", "remove", swapped.id, "--session", sid)
	// With --json the error is the last line on stdout.
	code := waitExit(t, heidi, "the client of the removed guest")
	if rest, _ := io.ReadAll(heidi.Stdout); code == 0 || !strings.Contains(string(rest), "removed you") {
		t.Errorf("client of the removed guest: exit %d, %q", code, rest)
	}

	// The guest leaves when the client ends.
	if err := grace.Cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if code := waitExit(t, grace, "the client of the guest"); code != 0 {
		t.Errorf("client of the guest after Ctrl+C: exit %d, %q", code, grace.Stderr())
	}
	left := false
	for _, ev := range guestLog(t, adaActor, sid) {
		if l := ev.GetParticipantLeft(); l != nil && l.GetParticipantId() == gid && ev.GetActorParticipantId() == gid {
			left = true
		}
	}
	if !left {
		t.Error("the guest did not leave when the client ended")
	}

	// The session ends when the last human member leaves: the client of a guest ends with it.
	ivan := contracttest.Start(t, "office", env, "meeting", "join", invite(), "--name", "Ivan", "--json")
	ivan.WaitStderr(t, regexp.MustCompile(`waiting room`), patience)
	var ivanID string
	for deadline := time.Now().Add(patience); ivanID == "" && time.Now().Before(deadline); {
		if w, _ := ada.ok("meeting", "guests", "--session", sid)["waiting"].([]any); len(w) == 1 {
			ivanID = w[0].(map[string]any)["guestId"].(string)
		}
	}
	ada.ok("meeting", "admit", ivanID, "--session", sid)
	late := invite()
	if _, err := ivan.Stdout.ReadString('\n'); err != nil {
		t.Fatalf("join of the third guest: %v; stderr: %s", err, ivan.Stderr())
	}
	if v := ada.ok("meeting", "leave", "--session", sid); v["sessionEnded"] != true {
		t.Fatalf("leave of the last member: %v", v)
	}
	if code := waitExit(t, ivan, "the client of the guest after the end"); code != 0 || !strings.Contains(ivan.Stderr(), "the meeting has ended") {
		t.Errorf("client of the guest after the end: exit %d, %q", code, ivan.Stderr())
	}
	// An invitation that is opened after the end lets nobody in.
	if _, errOut, code := contracttest.Run(t, "office", env, "meeting", "join", late, "--name", "Late"); code == 0 || !strings.Contains(errOut, "ended") {
		t.Errorf("join with an invitation after the end: exit %d, %q", code, errOut)
	}
}
