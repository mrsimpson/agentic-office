//go:build e2e

package e2e

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/events"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// TestGuestInAMeeting: a human member and an agent meet with the office CLI, and the member lets a
// guest in (dec-guest-access). The guest has no key and no membership: everything goes through the
// invitation link, the guest commands and the stage. The hub, the CLI, the replicators and the
// stage are the real ones. The test follows rs-guest-joins to the end of the session
// (dec-end-with-last-member):
//
//   - a guest token opens nothing but the guest commands;
//   - the guest cannot join before the member admits them;
//   - the admitted guest speaks, and every local log holds the utterance and the join with the
//     guest mark and the admitting member;
//   - the stage of the member has a message box, the read-only stage has none;
//   - the guest types on the stage and sees a placeholder for a focused artifact of the tenant;
//   - the session ends when the last human member leaves, and the hub refuses the guest afterwards.
func TestGuestInAMeeting(t *testing.T) {
	t.Parallel()
	m := newMeeting(t)
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	t.Cleanup(cancel)
	ada := m.user("ada", "human", m.srv.URL)
	bot := m.user("bot", "agent", m.srv.URL)
	// An artifact of the tenant from before the meeting.
	price := t.TempDir() + "/prices.md"
	writeFile(t, price, "# Prices\n\nThe margin is 40 percent.\n")
	m.office(ada, "document", "create", "documents/prices.md", "--file", price)

	follow := func(env []string) (*logWatch, int) {
		v := m.office(env, "meeting", "join", m.sid)
		pid := int(v["replicatorPid"].(float64))
		t.Cleanup(func() { killPID(pid) })
		return watchLog(t, v["logPath"].(string)), pid
	}
	adaLog, _ := follow(ada)
	botLog, botRep := follow(bot)
	session := []string{"--session", m.sid}
	office := func(env []string, args ...string) map[string]any {
		t.Helper()
		return m.office(env, append(args, session...)...)
	}

	// The stage of the member has a message box; the read-only stage has none.
	adaStage := openStage(t, m.srv, office(ada, "stage", "link")["url"].(string))
	if !strings.Contains(adaStage.page, `id="say"`) {
		t.Fatal("the stage of the member has no message box")
	}
	screen := openStage(t, m.srv, office(ada, "stage", "link", "--read-only")["url"].(string))
	if strings.Contains(screen.page, `id="say"`) || strings.Contains(screen.page, "<form") {
		t.Fatal("the read-only stage has a message box")
	}
	if status := adaStage.say(t, "Welcome, the guest joins in a minute."); status != http.StatusNoContent {
		t.Fatalf("message of the member on the stage: status %d", status)
	}

	// The member invites. The guest opens the link under a name.
	link := office(ada, "meeting", "invite")["url"].(string)
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(u.Path, "/guest/") {
		t.Fatalf("invitation link %q", link)
	}
	swapped, err := m.srv.Anonymous(t).Identity.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: u.Query().Get("code"), DisplayName: "Grace"})
	if err != nil {
		t.Fatalf("open the invitation: %v", err)
	}
	gid := swapped.GetParticipantId()
	guest := m.srv.AsGuest(t, swapped.GetAccessToken())

	// A guest token opens nothing but the guest commands: not the session, not the tenant.
	if _, err := guest.Stream.GetEvents(ctx, &sessionstreamv1.GetEventsRequest{SessionId: m.sid}); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("guest token on the session stream: %v, want permission_denied", err)
	}
	git := exec.CommandContext(ctx, "git", "-c", "http.sslCAInfo="+m.srv.CertFile, "-c", "credential.helper=", "ls-remote",
		"https://guest:"+swapped.GetAccessToken()+"@"+strings.TrimPrefix(m.srv.URL, "https://")+"/git/"+contracttest.DefaultTenant)
	git.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
	if out, err := git.CombinedOutput(); err == nil {
		t.Errorf("git ls-remote with a guest token worked: %s", out)
	}
	// The guest cannot join before a member admits them.
	_, err = guest.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID()})
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("join of the guest before the admission: %v, want permission_denied", err)
	}
	wait, err := guest.Guest.WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: m.sid})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wait.Close() })
	state := func(want guestcommandsv1.AdmissionState) {
		t.Helper()
		res, err := wait.Receive()
		if err != nil || res.GetState() != want {
			t.Fatalf("admission of the guest: %v, %v, want %v", res, err, want)
		}
	}
	state(guestcommandsv1.AdmissionState_ADMISSION_STATE_WAITING)
	// The member sees who waits on the own stage, with the ID to admit. The screen shows nobody.
	adaStage.waitFor(t, "the waiting guest on the stage of the member", `data-need="guest"`, "Grace", gid)
	office(ada, "meeting", "admit", gid)
	state(guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED)

	// The guest joins and speaks. Every copy of the log has it, with the guest mark.
	if _, err := guest.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID(), Captured: true}); err != nil {
		t.Fatalf("join of the guest: %v", err)
	}
	if _, err := guest.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID(),
		Text: "Hello, I am Grace from the supplier.", Modality: sessionstreamv1.Modality_MODALITY_VOICE}); err != nil {
		t.Fatalf("utterance of the guest: %v", err)
	}
	for name, w := range map[string]*logWatch{"ada": adaLog, "bot": botLog} {
		us, _ := w.waitUtterances(t, gid, 1, patience)
		if us[0].GetUtteranceFinal().GetText() != "Hello, I am Grace from the supplier." {
			t.Errorf("log of %s: utterance of the guest %v", name, us[0])
		}
		evs, _ := w.events()
		marked := false
		for _, ev := range evs {
			if j := ev.GetParticipantJoined(); j != nil {
				if j.GetParticipantId() == gid {
					marked = j.GetGuest() && j.GetAdmittedBy() == "ada" && j.GetDisplayName() == "Grace"
				} else if j.GetGuest() {
					t.Errorf("log of %s: %s is marked as a guest", name, j.GetParticipantId())
				}
			}
		}
		if !marked {
			t.Errorf("log of %s: the join of the guest has no guest mark with ada as the admitting member", name)
		}
	}
	screen.waitFor(t, "the guest on the screen, marked and with the admitting member", `data-guest="true"`, "admitted by ada")
	if strings.Contains(screen.raw.String(), `data-need="guest"`) {
		t.Error("the read-only stage showed the waiting room")
	}

	// The guest reads the session on the stage and types there.
	stageLink, err := guest.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: m.sid})
	if err != nil {
		t.Fatalf("stage link of the guest: %v", err)
	}
	guestStage := openStage(t, m.srv, stageLink.GetUrl())
	guestStage.waitFor(t, "the session on the stage of the guest", "Hello, I am Grace from the supplier.", `data-participant="ada"`)
	if status := guestStage.say(t, "We can deliver in week 12."); status != http.StatusNoContent {
		t.Fatalf("message of the guest on the stage: status %d", status)
	}
	if us, _ := adaLog.waitUtterances(t, gid, 2, patience); us[1].GetUtteranceFinal().GetText() != "We can deliver in week 12." ||
		us[1].GetUtteranceFinal().GetModality() != sessionstreamv1.Modality_MODALITY_TEXT {
		t.Errorf("typed message of the guest in the log of ada: %v", us[1])
	}

	// A focused artifact of the tenant: content for the member and the screen, a placeholder with
	// the path for the guest.
	office(ada, "stage", "focus", "documents/prices.md")
	guestStage.waitFor(t, "the placeholder on the stage of the guest", `data-placeholder="guest"`, "documents/prices.md")
	adaStage.waitFor(t, "the artifact on the stage of the member", "The margin is 40 percent.")
	screen.waitFor(t, "the artifact on the screen", "The margin is 40 percent.")
	if raw := guestStage.raw.String(); strings.Contains(raw, "margin") || strings.Contains(raw, "40 percent") {
		t.Error("the stage of the guest showed the content of an artifact of the tenant")
	}

	// The last human member leaves: the hub ends the session, and the guest does not stay.
	if left := office(ada, "meeting", "leave"); left["sessionEnded"] != true {
		t.Fatalf("leave of the last human member: %v, want sessionEnded", left)
	}
	state(guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED)
	if types := botLog.waitEvent(t, events.SessionEnded); types[len(types)-1] != events.SessionEnded {
		t.Errorf("log of the agent: %v, want session.ended last", types)
	}
	waitGone(t, "the replicator of the agent", botRep)
	guestStage.waitFor(t, "the end on the stage of the guest", `data-status="ended"`, "event: end")
	_, err = guest.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID(),
		Text: "Is the meeting over?", Modality: sessionstreamv1.Modality_MODALITY_TEXT})
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("utterance of the guest after the end: %v, want failed_precondition", err)
	}
	if status := guestStage.say(t, "Hello?"); status != http.StatusConflict && status != http.StatusForbidden {
		t.Errorf("message of the guest on the stage after the end: status %d, want a refusal", status)
	}
	if _, err := guest.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: m.sid}); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Errorf("stage link of the guest after the end: %v, want failed_precondition", err)
	}
}

// TestGuestSpeaksWithTheClient: an admitted guest copies the one command of the meeting page and
// speaks with the client (dec-guest-access). The client swaps the client code for a token of the
// same guest, joins as captured without a second admission, and the ears run as for a member:
// every sentence is a voice utterance of the guest in the log of the member. The guest marks the
// last sentence off the record from the view. The client of a guest starts no replicator.
func TestGuestSpeaksWithTheClient(t *testing.T) {
	t.Parallel()
	slow(t) // the WAV plays in real time
	lines := []string{"Erster Satz des Gastes.", "Zweiter Satz des Gastes.", "Dritter Satz des Gastes."}
	m := newMeeting(t)
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	t.Cleanup(cancel)
	ada := m.user("ada", "human", m.srv.URL)
	// The guest has the certificate of the hub and the models, and no key.
	guestEnv := append([]string{"OFFICE_HUB=", "OFFICE_CA_CERT=" + m.srv.CertFile, "OFFICE_TENANT=", "OFFICE_KEY=" + t.TempDir() + "/no-key.pem",
		"OFFICE_RUNTIME_DIR=" + t.TempDir(), "OFFICE_SESSION=", "OFFICE_JSON=", "XDG_CONFIG_HOME=" + t.TempDir()}, fakeEnv(t, lines...)...)
	v := m.office(ada, "meeting", "join", m.sid)
	adaRep := int(v["replicatorPid"].(float64))
	t.Cleanup(func() { killPID(adaRep) })
	adaLog := watchLog(t, v["logPath"].(string))

	// The way of the guest through the page, here through the same interfaces: name, wait, admission,
	// and the command with a client code.
	link := m.office(ada, "meeting", "invite", "--session", m.sid)["url"].(string)
	u, _ := url.Parse(link)
	swapped, err := m.srv.Anonymous(t).Identity.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: u.Query().Get("code"), DisplayName: "Grace"})
	if err != nil {
		t.Fatal(err)
	}
	gid := swapped.GetParticipantId()
	browser := m.srv.AsGuest(t, swapped.GetAccessToken())
	wait, err := browser.Guest.WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: m.sid})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wait.Close() })
	if _, err := wait.Receive(); err != nil {
		t.Fatal(err)
	}
	m.office(ada, "meeting", "admit", gid, "--session", m.sid)
	if res, err := wait.Receive(); err != nil || res.GetState() != guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED {
		t.Fatalf("admission: %v, %v", res, err)
	}
	cc, err := browser.Guest.CreateClientCode(ctx, &guestcommandsv1.CreateClientCodeRequest{SessionId: m.sid})
	if err != nil {
		t.Fatal(err)
	}

	// The guest typed in the browser first: joined without the capture (#384). The client then
	// leaves and joins again with the capture.
	if _, err := browser.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: m.sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}

	// office meeting join '<link>' --wav FILE: the session of the helper is the link.
	asGuest := *m
	asGuest.sid = cc.GetUrl()
	e := asGuest.startEars(guestEnv, "--wav", testWAV)
	e.wait("done", 1, patience)
	got, _ := adaLog.waitUtterances(t, gid, len(lines), patience)
	for i, ev := range got {
		u := ev.GetUtteranceFinal()
		if u.GetText() != lines[i] || u.GetModality() != sessionstreamv1.Modality_MODALITY_VOICE {
			t.Errorf("utterance %d of the guest: %v, want %q by voice", i+1, ev, lines[i])
		}
	}
	evs, _ := adaLog.events()
	captured, joins := false, 0
	for _, ev := range evs {
		if j := ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == gid {
			joins++
			captured = j.GetCaptured() && j.GetGuest() && j.GetAdmittedBy() == "ada"
		}
	}
	if !captured || joins != 2 {
		t.Errorf("%d joins of the guest, the last captured: %v; want the join of the browser and a new join of the client with the capture", joins, captured)
	}
	// The view of the guest shows the own sentences as sent; "o" marks the last one off the record.
	e.waitView("the last sentence as sent", func(v map[string]any) bool {
		_, status := utteranceStatus(v)
		u, _ := v["utterance"].(map[string]any)
		return status == "sent" && u["text"] == lines[len(lines)-1]
	}, patience)
	e.key("o")
	adaLog.waitEvent(t, events.UtteranceOffTheRecord)
	e.quit()
	// The guest leaves when the client ends.
	adaLog.waitEvent(t, events.ParticipantLeft)
}
