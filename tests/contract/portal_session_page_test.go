package contract

// Contract tests of the page of a session in the portal (if-portal-web): one view at a time with a
// sub-navigation, the action bar with its More menu, and the side panel of the minutes that says
// whether they are in the wiki. The tests read the page as a browser gets it; they do not see the
// style sheet, so what they check is the structure that the style sheet works on.

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// within reports whether n lies below an element that match accepts.
func within(n *html.Node, match func(*html.Node) bool) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && match(p) {
			return true
		}
	}
	return false
}

// inView reports whether n lies in one of the views of a session page.
func inView(n *html.Node) bool { return within(n, withAttr("data-view", "")) }

// A session page holds five views, each with the sub-navigation, and every record stays in the
// document. The first item is the default; each item links to the address of its view and marks
// itself as current in its own view. The action bar keeps the release forms; trim and delete sit in
// a More menu. The page has no inline style and no script, and the notice about quotes is not in a
// view, so no view hides it.
func TestPortalSessionPageStructure(t *testing.T) {
	t.Parallel()
	m := newMeetingArgs(t, "-release-grace-period", "1h")
	ada := m.join("Ada", kHuman)
	bot := m.join("Bot", kAgent)
	m.say(ada, "We meet on Monday.")
	m.say(ada, "Then we ship.")
	m.stageDocument(ada, "documents/plan.md", "# Plan\n\nWe meet on Monday.\n")
	addTaggedNote(t, m.a(ada), "Ask the bank.", m.sid, "bank")
	m.end(ada)
	tenant := contracttest.DefaultTenant
	page := m.srv.URL + "/portal/t/" + tenant + "/s/" + url.PathEscape(m.sid)
	b, _, _ := openPortal(t, m.srv, m.a(ada), tenant)
	_, doc, body := portalPage(t, b, page)

	// The five views, in order, each with its sub-navigation. The item of the view is current.
	views := findAll(doc, withAttr("data-view", ""))
	var ids []string
	for _, v := range views {
		id, _ := attr(v, "data-view")
		ids = append(ids, id)
		nav := findAll(v, withAttr("aria-label", "Views of the session"))
		if len(nav) != 1 {
			t.Fatalf("the view %s has %d sub-navigations", id, len(nav))
		}
		var items, current []string
		for _, a := range findAll(nav[0], byTag("a")) {
			link, _ := attr(a, "data-view-link")
			items = append(items, link)
			if h, _ := attr(a, "href"); h != "#"+link {
				t.Errorf("the item %s links to %q", link, h)
			}
			if _, ok := attr(a, "aria-current"); ok {
				current = append(current, link)
			}
		}
		wantList(t, "the items of the sub-navigation in "+id, items, []string{"minutes", "decisions", "notes", "transcript", "release"})
		wantList(t, "the current item in "+id, current, []string{id})
	}
	wantList(t, "the views", ids, []string{"minutes", "decisions", "notes", "transcript", "release"})
	// The targets of the items exist, so the page can show the view that an address names.
	for _, id := range ids {
		if n := findAll(doc, func(n *html.Node) bool { v, _ := attr(n, "id"); return v == id }); len(n) != 1 {
			t.Errorf("the address #%s has %d targets", id, len(n))
		}
	}
	// The counts: decisions and tasks, notes, sentences. The release item shows its state.
	nav := findAll(views[0], withAttr("aria-label", "Views of the session"))[0]
	var labels []string
	for _, a := range findAll(nav, byTag("a")) {
		labels = append(labels, strings.Join(strings.Fields(text(a)), " "))
	}
	wantList(t, "the items", labels, []string{"Minutes", "Decisions and tasks 0", "Notes 1", "Transcript 2", "Release waiting"})

	// Every section is in the document, whichever view shows.
	for _, key := range []string{"data-note", "data-utterance", "data-artifact", "data-release"} {
		if len(findAll(doc, withAttr(key, ""))) == 0 {
			t.Errorf("the page has no %s", key)
		}
	}
	for _, key := range [][2]string{{"data-empty", "decisions"}, {"data-empty", "tasks"}, {"data-empty", "minutes"}} {
		if len(findAll(doc, withAttr(key[0], key[1]))) != 1 {
			t.Errorf("the page has no %s=%s", key[0], key[1])
		}
	}
	for _, key := range []string{"data-note", "data-utterance", "data-artifact", "data-release"} {
		for _, n := range findAll(doc, withAttr(key, "")) {
			if !inView(n) {
				t.Errorf("%s is outside every view", key)
			}
		}
	}

	// The action bar: the release forms; trim and delete in the More menu and in nothing else.
	bar := one(t, doc, "data-actions", "")
	for _, f := range []string{"release", "object"} {
		if got := findAll(bar, withAttr("data-form", f)); len(got) != 1 || inView(got[0]) {
			t.Errorf("the form %s is not in the action bar", f)
		}
	}
	more := findAll(bar, func(n *html.Node) bool { _, ok := attr(n, "data-more"); return ok && n.Data == "details" })
	if len(more) != 1 {
		t.Fatalf("the action bar has %d More menus", len(more))
	}
	for _, f := range []string{"trim", "delete"} {
		if got := findAll(doc, withAttr("data-form", f)); len(got) != 1 || !within(got[0], func(n *html.Node) bool { return n == more[0] }) {
			t.Errorf("the form %s is not in the More menu", f)
		}
		fields := formOf(t, doc, f)
		if fields.Get("csrf") == "" || fields.Get("command_id") == "" {
			t.Errorf("the form %s has no csrf or command: %v", f, fields)
		}
	}
	if len(findAll(more[0], byTag("summary"))) != 1 {
		t.Errorf("the More menu has no summary")
	}

	// No inline style, no script, no event handler.
	if len(findAll(doc, withAttr("style", ""))) != 0 || len(findAll(doc, byTag("script"))) != 0 || len(findAll(doc, byTag("style"))) != 0 {
		t.Errorf("the page has inline style or script")
	}
	for _, n := range findAll(doc, func(n *html.Node) bool {
		for _, a := range n.Attr {
			if strings.HasPrefix(a.Key, "on") {
				return true
			}
		}
		return false
	}) {
		t.Errorf("an event handler on %s", n.Data)
	}
	if strings.Contains(body, "<script") {
		t.Errorf("the page has a script")
	}

	// An agent who took part reads the page without the forms and without the More menu.
	bb, _, _ := openPortal(t, m.srv, m.a(bot), tenant)
	_, bdoc, _ := portalPage(t, bb, page)
	if len(findAll(bdoc, withAttr("data-more", ""))) != 0 || len(findAll(bdoc, withAttr("data-form", ""))) != 0 {
		t.Errorf("an agent got forms")
	}
	if len(findAll(bdoc, withAttr("data-view", ""))) != 5 {
		t.Errorf("an agent does not get the five views")
	}
}

// The side panel of the minutes says what the portal can know from the interfaces of the hub:
// staged minutes are not in the wiki (it holds released files only); after the release the wiki
// holds them and lists them in the ingest queue until an agent sets the ingested date of the
// session (dec-ingest-state); then the panel says up to when, and names the documents that cite
// them. It also counts what the session produced, with links to the views.
func TestPortalMinutesPanel(t *testing.T) {
	t.Parallel()
	m := newMeetingArgs(t, "-release-grace-period", "1h")
	ada := m.join("Ada", kHuman)
	m.say(ada, "We hire two people.")
	if _, err := m.s(ada).UpdateMinutes(m.ctx(), &sessioncommandsv1.UpdateMinutesRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: ada, Text: "# Hiring\n\nWe hire two people."}); err != nil {
		t.Fatal(err)
	}
	addTaggedNote(t, m.a(ada), "Ask the bank.", m.sid, "bank")
	m.end(ada)
	tenant := contracttest.DefaultTenant
	page := m.srv.URL + "/portal/t/" + tenant + "/s/" + url.PathEscape(m.sid)
	b, _, _ := openPortal(t, m.srv, m.a(ada), tenant)

	state := func() (string, *html.Node) {
		t.Helper()
		_, doc, _ := portalPage(t, b, page)
		panel := one(t, doc, "data-panel", "")
		if !inView(panel) {
			t.Errorf("the panel is outside the minutes view")
		}
		var states []string
		for _, n := range findAll(panel, withAttr("data-ingest", "")) {
			s, _ := attr(n, "data-ingest")
			states = append(states, s)
		}
		if len(states) != 1 {
			t.Fatalf("the panel has %d states: %q", len(states), text(panel))
		}
		return states[0], panel
	}

	// Before the release: the minutes are staged, so they are not in the wiki.
	if s, panel := state(); s != "staged" || len(findAll(panel, withAttr("data-wiki-page", ""))) != 0 {
		t.Errorf("the state before the release: %s\n%s", s, text(panel))
	}

	// After the release: in the wiki and in the ingest queue.
	if _, err := m.releaseBy(ada); err != nil {
		t.Fatal(err)
	}
	minutes := "minutes/000001.yaml"
	waitFor(t, "the minutes in the ingest queue", func() bool { return slices.Contains(wikiQueue(t, m.a(ada)), minutes) })
	s, panel := state()
	if s != "queue" {
		t.Fatalf("the state after the release: %s\n%s", s, text(panel))
	}
	open := one(t, panel, "data-wiki-page", minutes)
	if h, _ := attr(open, "href"); h != wikiPath(tenant, "/a/"+minutes) {
		t.Errorf("the link to the minutes in the wiki: %q", h)
	}
	if len(findAll(panel, withAttr("data-cited-by", ""))) != 0 {
		t.Errorf("the panel lists documents that cite nothing")
	}
	if len(findAll(panel, withAttr("data-released", ""))) != 1 {
		t.Errorf("the panel does not say when the minutes were released: %q", text(panel))
	}
	// The queue is the normal state: a short sentence and a neutral badge, no warning.
	badge := one(t, panel, "data-ingest", "queue")
	if sem, _ := attr(badge, "data-semantic"); sem != "neutral" {
		t.Errorf("the badge of the queue state is %q, want neutral", sem)
	}
	if got := text(panel); strings.Contains(got, "They wait in the ingest queue") || !strings.Contains(got, "No agent has read the session since they were written") {
		t.Errorf("the sentence of the queue state: %q", got)
	}
	if h := hrefs(panel, "Ingest queue"); len(h) != 1 || h[0] != wikiPath(tenant, "/queue") {
		t.Errorf("the link to the ingest queue: %q", h)
	}
	// The times sit in a closed details; the session has one note and no decision or task, so only the note is counted.
	if got := text(panelDetails(t, panel)); !strings.Contains(got, "Stored by the hub") || !strings.Contains(got, "Last change") || !strings.Contains(got, "Released") {
		t.Errorf("the details of the panel: %q", got)
	}
	if got := strings.Join(strings.Fields(text(one(t, panel, "data-produced", ""))), " "); got != "1 note" {
		t.Errorf("what the session produced: %q", got)
	}

	// A document cites the minutes: they stay in the queue.
	p := newPusher(t, m.srv, m.a(ada), "Ada", tenant)
	p.write("documents/hiring.md", "---\nschema: office.document.v1\ntitle: Hiring\nsources: ["+minutes+"]\n---\n# Hiring\n\nWe hire two people.\n")
	p.commit("cite the minutes")
	p.mustPush()
	waitFor(t, "the minutes cited", func() bool { return len(artifactPaths(wikiArtifact(t, m.a(ada), minutes).GetCitedBy())) == 1 })
	if s, panel := state(); s != "queue" {
		t.Fatalf("the state after the citation: %s\n%s", s, text(panel))
	}

	// An agent sets the ingested date of the session: ingested, and the panel names the document.
	if _, err := setIngested(t, m.a(ada), m.sid, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the minutes ingested", func() bool { return !slices.Contains(wikiQueue(t, m.a(ada)), minutes) })
	s, panel = state()
	if s != "ingested" {
		t.Fatalf("the state after the citation: %s\n%s", s, text(panel))
	}
	cite := one(t, panel, "data-cited-by-entry", "documents/hiring.md")
	if got := hrefs(cite, "Hiring"); len(got) != 1 || got[0] != wikiPath(tenant, "/a/documents/hiring.md") {
		t.Errorf("the link of the citing document: %q", got)
	}

	// What the session produced: counts with links to the views that hold them.
	produced := one(t, panel, "data-produced", "")
	links := map[string]string{}
	for _, a := range findAll(produced, withAttr("data-produced-link", "")) {
		k, _ := attr(a, "data-produced-link")
		links[k], _ = attr(a, "href")
	}
	if links["notes"] != "#notes" {
		t.Errorf("the links of what the session produced: %v", links)
	}
	if got := strings.Join(strings.Fields(text(produced)), " "); got != "1 note" {
		t.Errorf("what the session produced: %q", got)
	}
	if links["decisions"] != "" || links["tasks"] != "" {
		t.Errorf("the panel links views that hold nothing: %v", links)
	}
	if got := text(panel); !strings.Contains(got, "1 document cites these minutes.") || !strings.Contains(got, "An agent read the session up to") {
		t.Errorf("the sentence of the ingested state: %q", got)
	}
}

// panelDetails returns the closed details of the side panel and fails when it is open or missing.
func panelDetails(t *testing.T, panel *html.Node) *html.Node {
	t.Helper()
	d := findAll(panel, withAttr("class", "meta"))
	if len(d) != 1 || d[0].Data != "details" {
		t.Fatalf("the details of the panel: %q", text(panel))
	}
	if _, open := attr(d[0], "open"); open {
		t.Errorf("the details of the panel are open")
	}
	return d[0]
}

// A session that produced nothing shows no counts in the panel, not a list of zeros.
func TestPortalMinutesPanelNoCounts(t *testing.T) {
	t.Parallel()
	m := newMeetingArgs(t, "-release-grace-period", "1h")
	ada := m.join("Ada", kHuman)
	m.say(ada, "We hire two people.")
	if _, err := m.s(ada).UpdateMinutes(m.ctx(), &sessioncommandsv1.UpdateMinutesRequest{SessionId: m.sid,
		CommandId: coreapi.NewCommandID(), ParticipantId: ada, Text: "# Hiring\n\nWe hire two people."}); err != nil {
		t.Fatal(err)
	}
	m.end(ada)
	tenant := contracttest.DefaultTenant
	b, _, _ := openPortal(t, m.srv, m.a(ada), tenant)
	_, doc, _ := portalPage(t, b, m.srv.URL+"/portal/t/"+tenant+"/s/"+url.PathEscape(m.sid))
	panel := one(t, doc, "data-panel", "")
	if len(findAll(panel, withAttr("data-produced", ""))) != 0 || len(findAll(panel, withAttr("data-produced-link", ""))) != 0 {
		t.Errorf("the panel counts what the session did not produce: %q", text(panel))
	}
	if strings.Contains(text(panel), "The session produced") {
		t.Errorf("the panel has a heading for nothing: %q", text(panel))
	}
	if got := text(panelDetails(t, panel)); !strings.Contains(got, "Stored by the hub") {
		t.Errorf("the details of the panel: %q", got)
	}
}
