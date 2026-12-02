package contract

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	documentv1 "github.com/mrsimpson/agentic-office/hub/documents/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// The stage with an identity (dec-stage-input) and the stage of a guest (dec-guest-access).

// stagePage is a browser that opened a stage link with an identity: it holds the cookie.
type stagePage struct {
	t    *testing.T
	srv  *contracttest.Hub
	hc   *http.Client
	base string // the address of the page, without a code
	doc  *html.Node
	body string
}

// identityLink creates a stage link with the identity of the actor.
func identityLink(t *testing.T, a *contracttest.Actor, sid string) string {
	t.Helper()
	res, err := a.Identity.CreateStageLink(testCtx(t), &identityv1.CreateStageLinkRequest{SessionId: sid, CommandId: coreapi.NewCommandID()})
	if err != nil {
		t.Fatalf("create a stage link: %v", err)
	}
	return res.GetUrl()
}

// openStagePage opens a stage link with an identity as a browser does: it follows the redirect and
// keeps the cookie.
func openStagePage(t *testing.T, srv *contracttest.Hub, link string) *stagePage {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	hc := srv.HTTPClient(t)
	hc.Jar = jar
	p := &stagePage{t: t, srv: srv, hc: hc}
	res, body := p.do(http.MethodGet, link, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("open the stage link: status %d: %s", res.StatusCode, body)
	}
	if q := res.Request.URL.RawQuery; strings.Contains(q, "code=") || strings.Contains(q, "token=") {
		t.Fatalf("the page of a link with an identity keeps a secret in its address: %s", res.Request.URL)
	}
	p.base, p.body, p.doc = res.Request.URL.String(), body, parseDoc(t, body)
	return p
}

func (p *stagePage) do(method, address string, form url.Values, header map[string]string) (*http.Response, string) {
	p.t.Helper()
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(testCtx(p.t), method, address, body)
	if err != nil {
		p.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := p.hc.Do(req)
	if err != nil {
		p.t.Fatalf("%s %s: %v", method, address, err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		p.t.Fatal(err)
	}
	return res, string(b)
}

// form returns the message box of the page, or nil.
func (p *stagePage) form() *html.Node {
	if f := findAll(p.doc, withAttr("id", "say")); len(f) == 1 {
		return f[0]
	}
	return nil
}

// say posts a message as the page does and returns the status and the answer.
func (p *stagePage) say(text, id string) (int, string) {
	p.t.Helper()
	f := p.form()
	if f == nil {
		p.t.Fatal("the page has no message box")
	}
	action, _ := attr(f, "data-say")
	token, _ := attr(f, "data-csrf")
	u, err := url.Parse(p.base)
	if err != nil {
		p.t.Fatal(err)
	}
	ref, err := u.Parse(action)
	if err != nil {
		p.t.Fatal(err)
	}
	res, body := p.do(http.MethodPost, ref.String(), url.Values{"text": {text}, "id": {id}, "csrf": {token}}, map[string]string{"Origin": p.srv.URL})
	return res.StatusCode, body
}

// stream opens the event stream of the page.
func (p *stagePage) stream() *stageStream {
	p.t.Helper()
	mains := findAll(p.doc, withAttr("id", "stage"))
	if len(mains) != 1 {
		p.t.Fatal("the page has no element #stage")
	}
	events, _ := attr(mains[0], "data-events")
	if strings.Contains(events, "token=") {
		p.t.Fatalf("the event stream of a page with an identity carries a token: %s", events)
	}
	u, _ := url.Parse(p.base)
	ref, err := u.Parse(events)
	if err != nil {
		p.t.Fatal(err)
	}
	return openStageWith(p.t, p.hc, ref.String())
}

// saidBy returns the utterance.final events of a participant in a session.
func saidBy(t *testing.T, a *contracttest.Actor, sid, pid string) []*sessionstreamv1.Event {
	t.Helper()
	var out []*sessionstreamv1.Event
	for _, ev := range guestLog(t, a, sid) {
		if u := ev.GetUtteranceFinal(); u != nil && u.GetParticipantId() == pid {
			out = append(out, ev)
		}
	}
	return out
}

// endedTurnAfter checks that a participant ended the turn once after the utterance: a typed message
// is a finished turn like a spoken one that the ears end, and an agent with the wake strategy
// turn-end wakes only on a turn.end of another participant.
func endedTurnAfter(t *testing.T, a *contracttest.Actor, sid, pid string, utterance *sessionstreamv1.Event) {
	t.Helper()
	var ends []*sessionstreamv1.Event
	for _, ev := range guestLog(t, a, sid) {
		if te := ev.GetTurnEnd(); te != nil && te.GetParticipantId() == pid && ev.GetId() > utterance.GetId() {
			ends = append(ends, ev)
		}
	}
	if len(ends) != 1 || ends[0].GetActorParticipantId() != pid {
		t.Errorf("turn.end of %s after the typed message: %v, want exactly one, sent by %s", pid, ends, pid)
	}
}

// The stage link of a member carries the identity: its code works once, the token stays in a
// cookie that the page cannot read, and the page has a message box that sends a text utterance as
// the member. A read-only link gives a page without a box that cannot send.
func TestStageMessageBox(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	bob := srv.Participant(t, "bob", "Bob", human)
	const sid = "team meeting"
	join(t, ada.Clients, sid)
	link := identityLink(t, ada, sid)

	// The first request swaps the code for a cookie and goes on to the page without the code.
	hc := srv.HTTPClient(t)
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, _ := http.NewRequestWithContext(testCtx(t), http.MethodGet, link, nil)
	first, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	if first.StatusCode != http.StatusSeeOther || first.Header.Get("Location") != "/stage/"+url.PathEscape(sid) {
		t.Fatalf("first request of the link: status %d, location %q", first.StatusCode, first.Header.Get("Location"))
	}
	var cookie *http.Cookie
	for _, c := range first.Cookies() {
		if strings.HasPrefix(c.Name, "office_stage_") {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value == "" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode ||
		cookie.Path != "/stage/" {
		t.Fatalf("cookie of the stage link: %+v, want an HttpOnly, Secure cookie for the stage", cookie)
	}
	// The code works once: the address is useless afterwards.
	if res, _ := get(t, srv, link); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("second request of the link: status %d, want 401", res.StatusCode)
	}

	// The page of ada: a message box, and no token anywhere in the page.
	page := openStagePage(t, srv, identityLink(t, ada, sid))
	f := page.form()
	if f == nil || len(findAll(f, byTag("textarea"))) != 1 || len(findAll(f, withAttr("type", "submit"))) != 1 {
		t.Fatalf("the page of a member has no message box with a field and a send button")
	}
	if me := findAll(f, func(n *html.Node) bool { return attrHas(n, "data-me") }); len(me) != 1 || text(me[0]) != "Ada" {
		t.Errorf("the message box does not name Ada")
	}
	if strings.Contains(page.body, "token=") || strings.Contains(page.body, "ost_") || strings.Contains(page.body, cookie.Value) {
		t.Errorf("the page holds a token")
	}
	stream := page.stream()
	stream.wait("participants", "ada on the stage", func(n *html.Node) bool { return participantEl(n, "ada") != nil })

	// A message becomes a text utterance of ada, once per message ID.
	id := coreapi.NewCommandID()
	if status, body := page.say("  Hello from the stage  ", id); status != http.StatusNoContent {
		t.Fatalf("send a message: status %d: %s", status, body)
	}
	if status, body := page.say("Hello from the stage", id); status != http.StatusNoContent {
		t.Fatalf("send the message again: status %d: %s", status, body)
	}
	said := saidBy(t, ada, sid, "ada")
	if len(said) != 1 || said[0].GetUtteranceFinal().GetText() != "Hello from the stage" ||
		said[0].GetUtteranceFinal().GetModality() != sessionstreamv1.Modality_MODALITY_TEXT || said[0].GetCommandId() != id ||
		said[0].GetActorParticipantId() != "ada" {
		t.Fatalf("utterances of ada: %v, want one typed utterance with the ID of the message", said)
	}
	// The message ends the turn of ada, once, although it was sent twice.
	endedTurnAfter(t, ada, sid, "ada", said[0])
	stream.wait("utterances", "the message in the transcript", func(n *html.Node) bool {
		return strings.Contains(text(n), "Hello from the stage")
	})

	// What the stage refuses.
	action, _ := attr(f, "data-say")
	sayURL := srv.URL + action
	token, _ := attr(f, "data-csrf")
	post := func(form url.Values, header map[string]string) int {
		res, _ := page.do(http.MethodPost, sayURL, form, header)
		return res.StatusCode
	}
	ok := url.Values{"text": {"x"}, "id": {coreapi.NewCommandID()}, "csrf": {token}}
	if got := post(url.Values{"text": {"x"}, "id": {coreapi.NewCommandID()}}, nil); got != http.StatusForbidden {
		t.Errorf("message without the token of the page: status %d, want 403", got)
	}
	if got := post(ok, map[string]string{"Origin": "https://evil.example"}); got != http.StatusForbidden {
		t.Errorf("message from another origin: status %d, want 403", got)
	}
	if got := post(url.Values{"text": {"   "}, "id": {coreapi.NewCommandID()}, "csrf": {token}}, nil); got != http.StatusBadRequest {
		t.Errorf("empty message: status %d, want 400", got)
	}
	if got := post(url.Values{"text": {strings.Repeat("x", 4001)}, "id": {coreapi.NewCommandID()}, "csrf": {token}}, nil); got != http.StatusBadRequest {
		t.Errorf("message that is too long: status %d, want 400", got)
	}
	if got := post(url.Values{"text": {"x"}, "id": {"no id"}, "csrf": {token}}, nil); got != http.StatusBadRequest {
		t.Errorf("message without a valid ID: status %d, want 400", got)
	}
	if res, _ := page.do(http.MethodGet, sayURL, nil, nil); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET of the say address: status %d, want 405", res.StatusCode)
	}
	if n := len(saidBy(t, ada, sid, "ada")); n != 1 {
		t.Errorf("ada has %d utterances after the refused messages, want 1", n)
	}

	// A member who is not in the session reads the stage, but the hub refuses the message as for
	// any caller.
	bobPage := openStagePage(t, srv, identityLink(t, bob, sid))
	if status, body := bobPage.say("May I?", coreapi.NewCommandID()); status != http.StatusConflict || !strings.Contains(body, "not a participant") {
		t.Errorf("message of a member who has not joined: status %d: %s, want 409", status, body)
	}

	// The read-only link: a page without a box, and no way to send.
	ro := stageLink(t, ada, sid)
	res, body := get(t, srv, ro)
	if res.StatusCode != http.StatusOK || len(res.Cookies()) != 0 {
		t.Fatalf("read-only page: status %d, cookies %v", res.StatusCode, res.Cookies())
	}
	doc := parseDoc(t, body)
	for _, tag := range []string{"form", "textarea", "input", "select"} {
		if n := findAll(doc, byTag(tag)); len(n) != 0 {
			t.Errorf("the read-only page has %d <%s> elements", len(n), tag)
		}
	}
	if len(findAll(doc, withAttr("id", "say"))) != 0 || len(findAll(doc, withAttr("type", "submit"))) != 0 {
		t.Errorf("the read-only page has a message box")
	}
	u, _ := url.Parse(ro)
	roSay := srv.URL + "/stage/" + url.PathEscape(sid) + "/say?token=" + url.QueryEscape(u.Query().Get("token"))
	plain := &stagePage{t: t, srv: srv, hc: srv.HTTPClient(t)}
	if res, _ := plain.do(http.MethodPost, roSay, ok, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("message with a read-only link: status %d, want 403", res.StatusCode)
	}
	// In a browser that holds the cookie of ada, the read-only link stays read-only.
	if res, body := page.do(http.MethodGet, ro, nil, nil); res.StatusCode != http.StatusOK || len(findAll(parseDoc(t, body), withAttr("id", "say"))) != 0 {
		t.Errorf("read-only link in the browser of ada: status %d, want a page without a message box", res.StatusCode)
	}
	if res, _ := page.do(http.MethodPost, roSay, ok, nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("message with a read-only link in the browser of ada: status %d, want 403", res.StatusCode)
	}
	// Without a link, the page asks for one.
	if res, _ := get(t, srv, srv.URL+"/stage/"+url.PathEscape(sid)); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("page without a link: status %d, want 401", res.StatusCode)
	}
	if n := len(saidBy(t, ada, sid, "ada")) + len(saidBy(t, ada, sid, "bob")); n != 1 {
		t.Errorf("the session has %d utterances, want 1", n)
	}
}

// A guest reads the session on the stage and types there. The page shows the content of what the
// session staged, and a placeholder with the path for a focused artifact of the tenant. A member
// who is in the session sees who waits. A removed guest loses the stage at once.
func TestStageOfAGuest(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	ctx := testCtx(t)
	const sid = "supplier-call"
	// An artifact of the tenant, written before the meeting, and a document that the session stages.
	writeDoc(t, ada, "documents/prices.md", "# Prices\n\nThe margin is 40 percent.\n")
	join(t, ada.Clients, sid)
	if _, err := ada.Document.CreateDocument(ctx, &documentv1.CreateDocumentRequest{Path: "documents/agenda.md",
		Content: "# Agenda\n\nDelivery dates.\n", CommandId: coreapi.NewCommandID(), SessionId: sid}); err != nil {
		t.Fatal(err)
	}
	adaPage := openStagePage(t, srv, identityLink(t, ada, sid))
	adaStage := adaPage.stream()
	readOnly := openStage(t, srv, stageLink(t, ada, sid))

	// The guest waits: the page of the member shows the name, the read-only page does not.
	g := newGuest(t, srv, ada, sid, "Grace").wait()
	g.state(guestWaiting)
	need := adaStage.wait("needs", "the waiting guest on the page of ada", func(n *html.Node) bool {
		return len(findAll(n, withAttr("data-need", "guest"))) == 1
	})
	if el := findAll(need, withAttr("data-need", "guest"))[0]; attrOf(el, "data-guest-id") != g.id || !strings.Contains(text(el), "Grace") {
		t.Errorf("waiting guest on the stage: %s", text(el))
	}
	admit(t, ada, g)
	g.state(guestAdmitted)
	g.join()
	adaStage.wait("needs", "no waiting guest after the admission", func(n *html.Node) bool {
		return len(findAll(n, withAttr("data-need", "guest"))) == 0
	})
	if strings.Contains(readOnly.region("needs"), "Grace") {
		t.Errorf("the read-only stage showed the waiting room: %s", readOnly.region("needs"))
	}

	// The stage of the guest, through the link of the guest commands.
	link, err := g.Guest.CreateStageLink(ctx, &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	if err != nil {
		t.Fatal(err)
	}
	page := openStagePage(t, srv, link.GetUrl())
	f := page.form()
	if f == nil || attrOf(f, "data-guest") != "true" {
		t.Fatalf("the page of the guest has no message box of a guest")
	}
	stage := page.stream()
	// Everyone sees that Grace is a guest and who admitted her.
	for name, st := range map[string]*stageStream{"guest": stage, "member": adaStage, "read-only": readOnly} {
		n := st.wait("participants", "the guest on the "+name+" stage", func(n *html.Node) bool { return participantEl(n, g.id) != nil })
		el := participantEl(n, g.id)
		if attrOf(el, "data-guest") != "true" || !strings.Contains(text(el), "admitted by Ada") {
			t.Errorf("%s stage: the participant %s does not show as a guest admitted by Ada: %s", name, g.id, text(el))
		}
		if attrOf(participantEl(n, "ada"), "data-guest") != "" {
			t.Errorf("%s stage: ada shows as a guest", name)
		}
	}

	// The guest types on the stage.
	if status, body := page.say("We deliver in week 12.", coreapi.NewCommandID()); status != http.StatusNoContent {
		t.Fatalf("message of the guest: status %d: %s", status, body)
	}
	said := saidBy(t, ada, sid, g.id)
	if len(said) != 1 || said[0].GetUtteranceFinal().GetText() != "We deliver in week 12." {
		t.Fatalf("utterances of the guest: %v", said)
	}
	endedTurnAfter(t, ada, sid, g.id, said[0])

	focus := func(path string) {
		t.Helper()
		if _, err := ada.Commands.FocusArtifact(ctx, &sessioncommandsv1.FocusArtifactRequest{SessionId: sid,
			CommandId: coreapi.NewCommandID(), ParticipantId: "ada", ArtifactId: path}); err != nil {
			t.Fatal(err)
		}
	}
	srcdoc := func(n *html.Node) string {
		if frames := findAll(n, byTag("iframe")); len(frames) == 1 {
			return attrOf(frames[0], "srcdoc")
		}
		return ""
	}
	// What the session staged shows its content to the guest.
	focus("documents/agenda.md")
	stage.wait("artifact", "the staged document on the stage of the guest", func(n *html.Node) bool {
		return strings.Contains(srcdoc(n), "Delivery dates.")
	})
	// An artifact of the tenant shows as a placeholder with its path, and never its content.
	focus("documents/prices.md")
	n := stage.wait("artifact", "the placeholder on the stage of the guest", func(n *html.Node) bool {
		return len(findAll(n, withAttr("data-placeholder", "guest"))) == 1
	})
	if all := stage.region("artifact"); strings.Contains(all, "margin") || strings.Contains(all, "40 percent") || len(findAll(n, byTag("iframe"))) != 0 {
		t.Errorf("the stage of the guest shows the content of an artifact of the tenant: %s", all)
	}
	if !strings.Contains(text(n), "documents/prices.md") {
		t.Errorf("the placeholder does not name the path: %s", text(n))
	}
	adaStage.wait("artifact", "the artifact of the tenant on the stage of ada", func(n *html.Node) bool {
		return strings.Contains(srcdoc(n), "The margin is 40 percent.")
	})
	readOnly.wait("artifact", "the artifact of the tenant on the read-only stage", func(n *html.Node) bool {
		return strings.Contains(srcdoc(n), "The margin is 40 percent.")
	})
	// The own focus of the browser of the guest gives the same placeholder.
	own := func(path string) (int, string) {
		res, body := page.do(http.MethodGet, page.base+"/artifact?path="+url.QueryEscape(path), nil, nil)
		return res.StatusCode, body
	}
	if status, body := own("documents/prices.md"); status != http.StatusOK || strings.Contains(body, "margin") || !strings.Contains(body, `data-placeholder="guest"`) {
		t.Errorf("own focus of the guest on an artifact of the tenant: status %d: %s", status, body)
	}
	if status, body := own("documents/agenda.md"); status != http.StatusOK || !strings.Contains(body, "Delivery dates.") {
		t.Errorf("own focus of the guest on a staged document: status %d: %s", status, body)
	}

	// A removal ends the stage of the guest at once.
	if _, err := ada.Commands.RemoveGuest(ctx, &sessioncommandsv1.RemoveGuestRequest{SessionId: sid, CommandId: coreapi.NewCommandID(),
		ParticipantId: "ada", GuestId: g.id}); err != nil {
		t.Fatal(err)
	}
	stage.waitEnd()
	if status := stage.region("status"); !strings.Contains(status, "no longer in this session") {
		t.Errorf("status of the stage of a removed guest: %s", status)
	}
	if status, _ := page.say("still here", coreapi.NewCommandID()); status != http.StatusForbidden {
		t.Errorf("message of a removed guest: status %d, want 403", status)
	}
	// A new stream of the removed guest carries nothing of the session.
	again := page.stream()
	again.waitEnd()
	if strings.Contains(again.region("participants"), "ada") || strings.Contains(again.region("utterances"), "week 12") ||
		!strings.Contains(again.region("status"), "no longer in this session") {
		t.Errorf("new stream of a removed guest: participants %q, status %q", again.region("participants"), again.region("status"))
	}
	if n := len(saidBy(t, ada, sid, g.id)); n != 1 {
		t.Errorf("the guest has %d utterances, want 1", n)
	}
}
