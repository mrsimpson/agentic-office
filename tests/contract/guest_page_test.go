package contract

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/html"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// docsSite is the documentation site, and agentPrompt the start of the prompt that the guest page
// gives a guest for a coding agent.
const (
	docsSite    = "https://mrsimpson.github.io/agentic-office"
	agentPrompt = "Prepare this computer to join an agentic-office meeting as a guest. Read " + docsSite + "/llms.txt and follow the guide for guests."
)

// waitState waits until the wait stream of a guest page sent the state.
func waitState(t *testing.T, s *stageStream, want string) {
	t.Helper()
	deadline := time.After(patience)
	for s.region("state") != want {
		select {
		case <-s.notify:
		case <-deadline:
			t.Fatalf("guest page: state %q, want %q", s.region("state"), want)
		}
	}
}

// The invitation link opens a page of the stage (dec-guest-access): the guest gives a name, waits
// in the waiting room, and after the admission gets the stage with a message box and one command
// that joins with the client. The command holds a client code for the same guest, so the client
// needs no second invitation and no second admission.
func TestGuestPage(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	const sid = "supplier call"
	join(t, ada.Clients, sid)
	link := srv.URL + "/guest/" + url.PathEscape(sid) + "?code=" + inviteLink(t, srv, ada, sid)
	base := srv.URL + "/guest/" + url.PathEscape(sid)

	jar, _ := cookiejar.New(nil)
	hc := srv.HTTPClient(t)
	hc.Jar = jar
	b := &stagePage{t: t, srv: srv, hc: hc}

	// Opening the link shows the form and does not use the code.
	for range 2 {
		res, body := b.do(http.MethodGet, link, nil, nil)
		doc := parseDoc(t, body)
		if res.StatusCode != http.StatusOK || len(findAll(doc, withAttr("name", "name"))) != 1 || len(findAll(doc, withAttr("name", "code"))) != 1 ||
			res.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(res.Header.Get("Cache-Control"), "no-store") {
			t.Fatalf("invitation link: status %d, want the form for the name: %s", res.StatusCode, body)
		}
	}
	code := strings.TrimPrefix(link, base+"?code=")
	if res, body := b.do(http.MethodPost, base, url.Values{"code": {code}, "name": {"  "}}, nil); res.StatusCode != http.StatusBadRequest || !strings.Contains(body, `name="code"`) {
		t.Fatalf("form without a name: status %d, want the form again", res.StatusCode)
	}
	if res, _ := b.do(http.MethodPost, base, url.Values{"code": {code}, "name": {"Grace"}}, map[string]string{"Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("form from another origin: status %d, want 403", res.StatusCode)
	}
	// A browser names the origin of a posted form "null", because the page sends no referrer. Such a
	// form counts only when the browser says that it comes from this server.
	for _, site := range []string{"", "cross-site", "same-site"} {
		h := map[string]string{"Origin": "null"}
		if site != "" {
			h["Sec-Fetch-Site"] = site
		}
		if res, _ := b.do(http.MethodPost, base, url.Values{"code": {code}, "name": {"Grace"}}, h); res.StatusCode != http.StatusForbidden {
			t.Fatalf("form with the origin null and Sec-Fetch-Site %q: status %d, want 403", site, res.StatusCode)
		}
	}
	// Without a cookie there is no waiting room.
	if res, _ := b.do(http.MethodGet, base+"/wait", nil, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("wait stream without an invitation: status %d, want 401", res.StatusCode)
	}

	// The name swaps the code for a cookie that the page cannot read, and leads to the waiting room.
	// The form arrives as a browser sends it: the origin "null", and from this server.
	res, body := b.do(http.MethodPost, base, url.Values{"code": {code}, "name": {"Grace"}}, map[string]string{"Origin": "null", "Sec-Fetch-Site": "same-origin"})
	if res.StatusCode != http.StatusOK || res.Request.URL.RawQuery != "" || len(findAll(parseDoc(t, body), withAttr("id", "waiting"))) != 1 {
		t.Fatalf("after the name: status %d at %s, want the waiting room: %s", res.StatusCode, res.Request.URL, body)
	}
	// While the guest waits, the page gives a prompt for a coding agent: the guide of the site, to
	// prepare the computer, and no command and no code yet.
	prompt := findAll(parseDoc(t, body), withAttr("id", "agent-prompt"))
	if len(prompt) != 1 || !strings.HasPrefix(text(prompt[0]), agentPrompt) || !strings.Contains(text(prompt[0]), "stop before you join") && !strings.Contains(text(prompt[0]), "Stop before you join") {
		t.Fatalf("prompt of the waiting room: %v", prompt)
	}
	if p := text(prompt[0]); strings.Contains(p, "office meeting join") || strings.Contains(p, "code=") || strings.Contains(p, "client=") || strings.Contains(p, "/guest/") {
		t.Errorf("the prompt of the waiting room holds a command or a code: %q", p)
	}
	// The site that the prompt names is the one that the client names in its help.
	if help, _, _ := contracttest.Run(t, "office", nil, "help"); !strings.Contains(help, docsSite+"/") {
		t.Errorf("office help does not name the documentation site %s of the guest page", docsSite)
	}
	u, _ := url.Parse(base)
	var cookie *http.Cookie
	for _, c := range jar.Cookies(u) {
		if strings.HasPrefix(c.Name, "office_guest_") {
			cookie = c
		}
	}
	if cookie == nil || strings.Contains(body, cookie.Value) || strings.Contains(body, "ogt_") {
		t.Fatalf("the guest token is not in a cookie only: %v", cookie)
	}
	// The code is used: another browser gets nothing with the link.
	other := &stagePage{t: t, srv: srv, hc: srv.HTTPClient(t)}
	if res, _ := other.do(http.MethodPost, base, url.Values{"code": {code}, "name": {"Mallory"}}, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("second use of the invitation: status %d, want 401", res.StatusCode)
	}

	// Before the admission the guest waits; the page gives no stage and no command.
	wait := openStageWith(t, hc, base+"/wait")
	waitState(t, wait, "waiting")
	var gid string
	deadline := time.Now().Add(patience)
	for gid == "" && time.Now().Before(deadline) {
		if ws := waitingGuests(t, ada.Clients, sid); len(ws) == 1 && ws[0].GetDisplayName() == "Grace" {
			gid = ws[0].GetGuestId()
		}
	}
	if gid == "" {
		t.Fatal("ada does not see Grace in the waiting room")
	}
	if res, _ := b.do(http.MethodGet, base+"/enter", nil, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("way to the stage before the admission: status %d, want 403", res.StatusCode)
	}
	stageHeader := map[string]string{"X-Office-Stage": "1", "Origin": srv.URL}
	if res, _ := b.do(http.MethodPost, base+"/client-code", url.Values{}, stageHeader); res.StatusCode != http.StatusForbidden {
		t.Errorf("client command before the admission: status %d, want 403", res.StatusCode)
	}

	if _, err := ada.Commands.AdmitGuest(ctx, &sessioncommandsv1.AdmitGuestRequest{SessionId: sid, ParticipantId: "ada", GuestId: gid}); err != nil {
		t.Fatal(err)
	}
	waitState(t, wait, "admitted")

	// The page goes on to the stage of the guest: a message box and the place for the command.
	res, body = b.do(http.MethodGet, base+"/enter", nil, nil)
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Request.URL.Path, "/stage/") || res.Request.URL.RawQuery != "" {
		t.Fatalf("way to the stage: status %d at %s", res.StatusCode, res.Request.URL)
	}
	page := &stagePage{t: t, srv: srv, hc: hc, base: res.Request.URL.String(), body: body, doc: parseDoc(t, body)}
	if f := page.form(); f == nil || attrOf(f, "data-guest") != "true" || len(findAll(page.doc, withAttr("id", "client"))) != 1 ||
		len(findAll(page.doc, withAttr("id", "client-prompt"))) != 1 {
		t.Fatalf("the stage of the guest has no message box and no place for the command: %s", body)
	}

	// One command to copy. It needs the header of the page, and every call gives a new code.
	if res, _ := b.do(http.MethodPost, base+"/client-code", url.Values{}, map[string]string{"Origin": srv.URL}); res.StatusCode != http.StatusForbidden {
		t.Errorf("client command without the header of the page: status %d, want 403", res.StatusCode)
	}
	command := func() string {
		t.Helper()
		res, body := b.do(http.MethodPost, base+"/client-code", url.Values{}, stageHeader)
		var v struct{ Command, Prompt string }
		if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &v) != nil {
			t.Fatalf("client command: status %d: %q", res.StatusCode, body)
		}
		m := regexp.MustCompile(`^office meeting join '(` + regexp.QuoteMeta(base) + `\?client=[A-Za-z0-9_-]+)' --mic$`).FindStringSubmatch(v.Command)
		if m == nil {
			t.Fatalf("client command: %q", v.Command)
		}
		// The prompt for an agent: the guide for guests of the site, and the same command.
		if !strings.HasPrefix(v.Prompt, agentPrompt) || !strings.HasSuffix(v.Prompt, "Run exactly this command, with my microphone: "+v.Command) ||
			strings.Count(v.Prompt, "client=") != 1 {
			t.Fatalf("prompt for an agent: %q, want the guide and the command %q", v.Prompt, v.Command)
		}
		return m[1]
	}
	first, second := command(), command()
	if first == second {
		t.Fatal("two commands hold the same client code")
	}
	clientCode := func(link string) string { u, _ := url.Parse(link); return u.Query().Get("client") }

	// The guest types in the browser: that joins the guest, without a microphone.
	if status, body := page.say("Hello from the browser", coreapi.NewCommandID()); status != http.StatusNoContent {
		t.Fatalf("message of the guest: status %d: %s", status, body)
	}
	var joined *sessionstreamv1.Event
	for _, ev := range guestLog(t, ada, sid) {
		if j := ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == gid {
			joined = ev
		}
	}
	if j := joined.GetParticipantJoined(); joined == nil || !j.GetGuest() || j.GetAdmittedBy() != "ada" || j.GetCaptured() || j.GetDisplayName() != "Grace" {
		t.Fatalf("join of the guest in the browser: %v", joined)
	}
	if said := saidBy(t, ada, sid, gid); len(said) != 1 || said[0].GetUtteranceFinal().GetText() != "Hello from the browser" {
		t.Fatalf("utterances of the guest: %v", said)
	}

	// The client code gives a token of the same guest in the same session: no new admission.
	anon := srv.Anonymous(t).Identity
	_, err := anon.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{})
	wantCode(t, "exchange without a client code", err, connect.CodeInvalidArgument)
	_, err = anon.ExchangeInvitation(ctx, &identityv1.ExchangeInvitationRequest{Code: clientCode(first), DisplayName: "Eve"})
	wantCode(t, "a client code as an invitation", err, connect.CodeUnauthenticated)
	swapped, err := anon.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{Code: clientCode(first)})
	if err != nil || swapped.GetParticipantId() != gid || swapped.GetSessionId() != sid || swapped.GetDisplayName() != "Grace" {
		t.Fatalf("exchange of the client code: %v, %v, want the guest %s", swapped, err, gid)
	}
	_, err = anon.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{Code: clientCode(first)})
	wantCode(t, "second exchange of the client code", err, connect.CodeUnauthenticated)
	client := srv.AsGuest(t, swapped.GetAccessToken())
	if _, err := client.Guest.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		Text: "and from the client", Modality: sessionstreamv1.Modality_MODALITY_VOICE}); err != nil {
		t.Fatalf("utterance with the token of the client: %v", err)
	}
	if ws := waitingGuests(t, ada.Clients, sid); len(ws) != 0 {
		t.Errorf("the client of an admitted guest waits again: %v", ws)
	}
	// The same guest joins twice, in the browser and with the client: it is one participant, and
	// the second join returns the first.
	again, err := client.Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), Captured: true})
	if err != nil || !again.GetResult().GetDuplicate() || again.GetResult().GetEventId() != joined.GetId() || again.GetParticipantId() != gid {
		t.Fatalf("join of the client after the join in the browser: %v, %v, want the first join", again, err)
	}
	// The client makes a new command too; the stage link cannot.
	if _, err := client.Guest.CreateClientCode(ctx, &guestcommandsv1.CreateClientCodeRequest{SessionId: sid}); err != nil {
		t.Errorf("client code with the token of the client: %v", err)
	}

	// A removal ends both ways at once.
	if _, err := ada.Commands.RemoveGuest(ctx, &sessioncommandsv1.RemoveGuestRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "ada", GuestId: gid}); err != nil {
		t.Fatal(err)
	}
	if res, _ := b.do(http.MethodPost, base+"/client-code", url.Values{}, stageHeader); res.StatusCode != http.StatusForbidden {
		t.Errorf("client command of a removed guest: status %d, want 403", res.StatusCode)
	}
	if swapped, err := anon.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{Code: clientCode(second)}); err == nil {
		_, err = srv.AsGuest(t, swapped.GetAccessToken()).Guest.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID()})
		wantCode(t, "join with a client code of a removed guest", err, connect.CodePermissionDenied)
	}
	if status, _ := page.say("still here", coreapi.NewCommandID()); status != http.StatusForbidden {
		t.Errorf("message of a removed guest: status %d, want 403", status)
	}
	gone := openStageWith(t, hc, base+"/wait")
	waitState(t, gone, "removed")
}

// A guest types in the browser first and then speaks with the client (#384). A participant joins
// once, so the join of the client returns the join of the browser, which has no capture. The
// client of a guest then leaves and joins again with the capture; this test takes the same steps
// through the guest commands. The admission holds across the leave: the waiting room keeps it, not
// the join. When the client ends, the guest has left; the next typed message joins the guest again
// without the capture.
func TestGuestJoinsAgainWithTheCapture(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	const sid = "supplier-call"
	join(t, ada.Clients, sid)
	screen := openStage(t, srv, stageLink(t, ada, sid))

	// The guest is admitted and types in the browser: joined, not captured.
	g := newGuest(t, srv, ada, sid, "Grace").wait()
	g.state(guestWaiting)
	admit(t, ada, g)
	g.state(guestAdmitted)
	link, err := g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	if err != nil {
		t.Fatal(err)
	}
	page := openStagePage(t, srv, link.GetUrl())
	if status, body := page.say("typed first", coreapi.NewCommandID()); status != http.StatusNoContent {
		t.Fatalf("message in the browser: status %d: %s", status, body)
	}
	screen.wait("participants", "the guest, not captured", func(n *html.Node) bool {
		el := participantEl(n, g.id)
		return el != nil && attrOf(el, "data-capture") == "not-captured"
	})

	// The client swaps a client code and joins with the microphone: it gets the first join back,
	// and learns that it has no capture.
	cc, err := g.Guest.CreateClientCode(ctx, &guestcommandsv1.CreateClientCodeRequest{SessionId: sid})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(cc.GetUrl())
	swapped, err := srv.Anonymous(t).Identity.ExchangeClientCode(ctx, &identityv1.ExchangeClientCodeRequest{Code: u.Query().Get("client")})
	if err != nil {
		t.Fatal(err)
	}
	client := srv.AsGuest(t, swapped.GetAccessToken()).Guest
	first, err := client.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), Captured: true})
	if err != nil || !first.GetResult().GetDuplicate() || first.GetCaptured() {
		t.Fatalf("join of the client after the join in the browser: %v, %v, want the first join without the capture", first, err)
	}
	// Leave and join again with the capture. No member admits again.
	if _, err := client.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatalf("leave of the client: %v", err)
	}
	second, err := client.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), Captured: true})
	if err != nil || second.GetResult().GetDuplicate() || !second.GetCaptured() || second.GetResult().GetEventId() <= first.GetResult().GetEventId() {
		t.Fatalf("second join of the client: %v, %v, want a new join with the capture", second, err)
	}
	if ws := waitingGuests(t, ada.Clients, sid); len(ws) != 0 {
		t.Errorf("the guest waits again after the leave: %v", ws)
	}
	g.noChange() // the admission did not change
	if _, err := client.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		Text: "spoken", Modality: sessionstreamv1.Modality_MODALITY_VOICE}); err != nil {
		t.Fatalf("utterance after the new join: %v", err)
	}
	screen.wait("participants", "the guest as captured", func(n *html.Node) bool {
		el := participantEl(n, g.id)
		return el != nil && attrOf(el, "data-capture") == "captured" && attrOf(el, "data-guest") == "true"
	})
	// A join that asks for the capture again gets the captured join back.
	if again, err := client.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: coreapi.NewCommandID(), Captured: true}); err != nil ||
		!again.GetResult().GetDuplicate() || !again.GetCaptured() {
		t.Fatalf("third join of the client: %v, %v", again, err)
	}

	// The client ends: the guest leaves. A message in the browser joins again, without the capture.
	if _, err := client.Leave(ctx, &guestcommandsv1.LeaveRequest{SessionId: sid, CommandId: coreapi.NewCommandID()}); err != nil {
		t.Fatal(err)
	}
	screen.wait("participants", "the guest as left", func(n *html.Node) bool {
		el := participantEl(n, g.id)
		return el != nil && attrOf(el, "data-capture") == "left"
	})
	if status, body := page.say("typed again", coreapi.NewCommandID()); status != http.StatusNoContent {
		t.Fatalf("message in the browser after the client ended: status %d: %s", status, body)
	}
	screen.wait("participants", "the guest again, not captured", func(n *html.Node) bool {
		el := participantEl(n, g.id)
		return el != nil && attrOf(el, "data-capture") == "not-captured"
	})

	// The log: three joins of the guest (browser, client, browser), each with the guest mark and
	// ada as the admitting member, and the capture only for the client.
	var captures []bool
	var types []string
	for _, ev := range guestLog(t, ada, sid) {
		if j := ev.GetParticipantJoined(); j != nil && j.GetParticipantId() == g.id {
			if !j.GetGuest() || j.GetAdmittedBy() != "ada" {
				t.Errorf("join of the guest: %v", ev)
			}
			captures = append(captures, j.GetCaptured())
		}
		if ev.GetActorParticipantId() == g.id {
			types = append(types, ev.GetType())
		}
	}
	if len(captures) != 3 || captures[0] || !captures[1] || captures[2] {
		t.Errorf("captures of the joins of the guest: %v, want false, true, false", captures)
	}
	// A message typed in the browser ends the turn of the guest; the sentence of the client was
	// spoken, so the client ends that turn itself (dec-stage-input).
	want := "participant.joined utterance.final turn.end participant.left participant.joined utterance.final participant.left " +
		"participant.joined utterance.final turn.end"
	if got := strings.Join(types, " "); got != want {
		t.Errorf("events of the guest:\n got %s\nwant %s", got, want)
	}
}
