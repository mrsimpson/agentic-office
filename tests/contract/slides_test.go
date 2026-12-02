package contract

// Contract tests of the slides part (bb-slides) through if-slides-api, if-slides-check and
// if-slides-render. They start the real office-hub, use only the Connect clients and the
// in-process interfaces, and read the archive repository with git.

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/html"
	"google.golang.org/protobuf/proto"

	coreapi "github.com/mrsimpson/agentic-office/client/core/api"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	slidesv1 "github.com/mrsimpson/agentic-office/hub/slides/api"
	slidescheck "github.com/mrsimpson/agentic-office/hub/slides/check"
	slidesrender "github.com/mrsimpson/agentic-office/hub/slides/render"
	"github.com/mrsimpson/agentic-office/tests/contracttest"
)

// budgetDeck is a deck in the Slidev format with a title, four slides, notes and a layout.
func budgetDeck() string {
	return `---
title: Budget 2027
---

# Budget 2027

The plan for next year

---

# Plan

- Hire two people
- Open an office in Lyon

<!--
Say the numbers slowly.
-->

---
layout: two-cols
---

# Costs

Rent: 4,000 EUR a month

::right::

| Item | EUR |
| ---- | --- |
| Rent | 4,000 |

---

# Questions
`
}

// createDeck creates a deck as a with a new command ID and fails the test on an error.
func createDeck(t *testing.T, a *contracttest.Actor, path, content string) *slidesv1.DeckVersion {
	t.Helper()
	d, err := createDeckIn(t, a, "", path, content)
	if err != nil {
		t.Fatalf("create %s as %s: %v", path, a.ParticipantID, err)
	}
	return d
}

// createDeckIn creates a deck as a, naming session (empty: none).
func createDeckIn(t *testing.T, a *contracttest.Actor, session, path, content string) (*slidesv1.DeckVersion, error) {
	t.Helper()
	res, err := a.Slides.CreateDeck(testCtx(t), &slidesv1.CreateDeckRequest{Path: path, Content: content,
		CommandId: coreapi.NewCommandID(), SessionId: session})
	return res.GetDeck(), err
}

// changeDeckIn changes a deck as a, naming session (empty: none).
func changeDeckIn(t *testing.T, a *contracttest.Actor, session, path, content, base string) (*slidesv1.DeckVersion, error) {
	t.Helper()
	res, err := a.Slides.ChangeDeck(testCtx(t), &slidesv1.ChangeDeckRequest{Path: path, Content: content,
		CommandId: coreapi.NewCommandID(), SessionId: session, BaseVersion: base})
	return res.GetDeck(), err
}

// page is what a browser sees in an HTML fragment.
type page struct {
	tags    map[string]int    // element name: count
	attrs   map[string]bool   // attribute names
	text    map[string]string // element id: its text, white space joined
	classes map[string]int    // class name: count
}

func parsePage(t *testing.T, b []byte) page {
	t.Helper()
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := page{tags: map[string]int{}, attrs: map[string]bool{}, text: map[string]string{}, classes: map[string]int{}}
	var textOf func(n *html.Node) string
	textOf = func(n *html.Node) string {
		if n.Type == html.TextNode {
			return n.Data
		}
		var s []string
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if t := strings.TrimSpace(textOf(c)); t != "" {
				s = append(s, t)
			}
		}
		return strings.Join(s, " ")
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			p.tags[n.Data]++
			for _, a := range n.Attr {
				p.attrs[a.Key] = true
				switch a.Key {
				case "id":
					p.text[a.Val] = textOf(n)
				case "class":
					for _, c := range strings.Fields(a.Val) {
						p.classes[c]++
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return p
}

// TestSlidesCreateAndRead: a deck is a Markdown file at its path. The hub adds the schema to a
// plain Slidev file, and anyone with a participant token reads it through the archive.
func TestSlidesCreateAndRead(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ada := srv.Participant(t, "ada", "Ada", human)

	v := createDeck(t, bot, "slides/budget.md", budgetDeck())
	if v.GetPath() != "slides/budget.md" || v.GetVersion() == "" || v.GetStaged() {
		t.Fatalf("deck version: %v", v)
	}
	for _, who := range []*contracttest.Actor{bot, ada} {
		f, err := readFile(t, who, "slides/budget.md")
		if err != nil || f.GetVersion() != v.GetVersion() {
			t.Fatalf("read as %s: %v, %v", who.ParticipantID, f, err)
		}
		got := string(f.GetContent())
		if !strings.HasPrefix(got, "---\nschema: office.slides.v1\ntitle: Budget 2027\n---\n") || !strings.Contains(got, "Say the numbers slowly.") {
			t.Fatalf("stored deck:\n%s", got)
		}
	}
	// The stored deck is valid for the check, so a push of the same file passes.
	f, _ := readFile(t, ada, "slides/budget.md")
	if reasons := slidescheck.Validate(slidescheck.SchemaDeck, "slides/budget.md", f.GetContent()); len(reasons) != 0 {
		t.Fatalf("the stored deck is not valid: %v", reasons)
	}

	// A deck that names its schema already is stored as it is; a deck without front matter gets
	// a block of its own; a path in a subdirectory works.
	own := "---\nschema: office.slides.v1\n---\n# Own\n"
	createDeck(t, ada, "slides/own.md", own)
	if f, _ := readFile(t, ada, "slides/own.md"); string(f.GetContent()) != own {
		t.Fatalf("a deck with a schema changed: %q", f.GetContent())
	}
	createDeck(t, ada, "slides/team/plain.md", "# Plain\n\n---\n\n# Two\n")
	if f, _ := readFile(t, ada, "slides/team/plain.md"); !strings.HasPrefix(string(f.GetContent()), "---\nschema: office.slides.v1\n---\n# Plain") {
		t.Fatalf("a plain deck: %q", f.GetContent())
	}

	// The path is taken.
	_, err := createDeckIn(t, ada, "", "slides/budget.md", budgetDeck())
	wantCode(t, "a path that is taken", err, connect.CodeAlreadyExists)

	// The deck is listed with the other files of its directory.
	if got := listed(t, ada, "slides"); got["slides/budget.md"] == nil || got["slides/own.md"] == nil || got["slides/team/plain.md"] == nil && len(got) < 3 {
		t.Fatalf("list: %v", got)
	}
}

// TestSlidesRefuseWhatTheHubCannotShow: the hub says in plain words what it does not support,
// with the number of the slide, and stores nothing.
func TestSlidesRefuseWhatTheHubCannotShow(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	cases := []struct{ name, deck, want string }{
		{"a script", "# A\n\n---\n\n# B\n\n<script>alert(1)</script>\n", "slide 2: HTML, scripts and Vue components are not supported"},
		{"a style block", "# A\n\n<style>body{display:none}</style>\n", "slide 1: HTML"},
		{"a Vue component", "# A\n\n<v-click>Later</v-click>\n", "slide 1: HTML"},
		{"inline HTML", "# A\n\nText <b>bold</b> text\n", "slide 1: HTML"},
		{"an iframe", "# A\n\n<iframe src=\"https://evil.example\"></iframe>\n", "slide 1: HTML"},
		{"an image", "# A\n\n![x](https://evil.example/a.png)\n", "an image is not supported"},
		{"interpolation", "# A\n\nTotal: {{ total }}\n", "{{ }}"},
		{"an unknown layout", "# A\n\n---\nlayout: image-right\n---\n\n# B\n", "slide 2: the layout \"image-right\" is not supported"},
		{"a slot without columns", "# A\n\n::right::\n\ntext\n", "needs the layout two-cols"},
		{"front matter that is not YAML", "# A\n\n---\nlayout: [unclosed\n---\n\n# B\n", "slide 2: the front matter is not valid YAML"},
		{"no slides", "---\ntitle: x\n---\n", "the deck has no slides"},
		{"too large", "# A\n\n" + strings.Repeat("x", 1<<20), "at most 1 MiB"},
	}
	for _, c := range cases {
		_, err := createDeckIn(t, ada, "", "slides/"+strings.ReplaceAll(c.name, " ", "-")+".md", c.deck)
		if connect.CodeOf(err) != connect.CodeInvalidArgument || err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want invalid_argument with %q", c.name, err, c.want)
		}
	}
	// Code blocks and comments are fine: what looks like HTML there is text.
	ok := "# A\n\n```html\n<script>alert(1)</script>\n{{ x }}\n---\n```\n\n`<b>`\n\n<!-- a comment -->\n"
	createDeck(t, ada, "slides/fine.md", ok)
	if n := commitsOf(t, srv, "slides"); n != 1 {
		t.Fatalf("refused decks made commits: %d commits of slides, want 1", n)
	}
}

// TestSlidesPathsAndCallers: bad paths and fields, no token, a wrong token and a stage link.
func TestSlidesPathsAndCallers(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	for _, p := range []string{"", "budget.md", "slides/budget.txt", "slides/budget.yaml", "documents/budget.md", "slides/../x.md", "/slides/a.md", "slides/.hidden.md"} {
		_, err := createDeckIn(t, ada, "", p, budgetDeck())
		wantCode(t, "path "+p, err, connect.CodeInvalidArgument)
	}
	_, err := createDeckIn(t, ada, "", "slides/a.md", "")
	wantCode(t, "no content", err, connect.CodeInvalidArgument)
	_, err = ada.Slides.CreateDeck(testCtx(t), &slidesv1.CreateDeckRequest{Path: "slides/a.md", Content: budgetDeck()})
	wantCode(t, "no command_id", err, connect.CodeInvalidArgument)
	stub := string(slidescheck.Stub())
	_, err = createDeckIn(t, ada, "", "slides/a.md", stub)
	wantCode(t, "the stub as content", err, connect.CodeInvalidArgument)

	req := &slidesv1.CreateDeckRequest{Path: "slides/a.md", Content: budgetDeck(), CommandId: coreapi.NewCommandID()}
	_, err = srv.Anonymous(t).Slides.CreateDeck(testCtx(t), req)
	wantCode(t, "no token", err, connect.CodeUnauthenticated)
	_, err = srv.WithToken(t, "not-a-token").Slides.CreateDeck(testCtx(t), req)
	wantCode(t, "a bad token", err, connect.CodeUnauthenticated)

	link, err := ada.Identity.CreateStageLink(testCtx(t), &identityv1.CreateStageLinkRequest{ReadOnly: true, SessionId: "s1", CommandId: coreapi.NewCommandID()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = srv.WithToken(t, stageToken(t, link.GetUrl())).Slides.CreateDeck(testCtx(t), req)
	wantCode(t, "a stage link", err, connect.CodePermissionDenied)
	if n := commitsOf(t, srv, "slides"); n != 0 {
		t.Fatalf("failed calls made commits: %d", n)
	}
}

// TestSlidesIdempotent: a repeated create returns the first result and makes no commit; a reused
// command ID for another deck fails.
func TestSlidesIdempotent(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	bot := srv.Participant(t, "bot", "Bot", agent)
	req := &slidesv1.CreateDeckRequest{Path: "slides/budget.md", Content: budgetDeck(), CommandId: coreapi.NewCommandID()}
	first, err := bot.Slides.CreateDeck(testCtx(t), req)
	if err != nil || first.GetDuplicate() {
		t.Fatalf("first: %v, %v", first, err)
	}
	commits := commitsOf(t, srv, "slides")
	for range 2 {
		again, err := bot.Slides.CreateDeck(testCtx(t), req)
		if err != nil || !again.GetDuplicate() || !proto.Equal(again.GetDeck(), first.GetDeck()) {
			t.Fatalf("repeat: %v, %v; want %v with duplicate", again, err, first.GetDeck())
		}
	}
	other := proto.Clone(req).(*slidesv1.CreateDeckRequest)
	other.Content = "# Other\n"
	_, err = bot.Slides.CreateDeck(testCtx(t), other)
	wantCode(t, "same command ID, other deck", err, connect.CodeAlreadyExists)
	if n := commitsOf(t, srv, "slides"); n != commits {
		t.Fatalf("repeats made commits: %d, want %d", n, commits)
	}
}

// TestSlidesChange: a change names the version that its author read. A stale version is refused
// with the current one, and a change of a deck that does not exist is not found.
func TestSlidesChange(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	bot := srv.Participant(t, "bot", "Bot", agent)
	ada := srv.Participant(t, "ada", "Ada", human)
	v := createDeck(t, bot, "slides/budget.md", budgetDeck())

	changed, err := changeDeckIn(t, ada, "", "slides/budget.md", "# New\n\n---\n\n# Second\n", v.GetVersion())
	if err != nil || changed.GetVersion() == v.GetVersion() || changed.GetStaged() {
		t.Fatalf("change: %v, %v", changed, err)
	}
	f, _ := readFile(t, bot, "slides/budget.md")
	if f.GetVersion() != changed.GetVersion() || !strings.Contains(string(f.GetContent()), "# New") || !strings.Contains(string(f.GetContent()), "schema: office.slides.v1") {
		t.Fatalf("stored deck after the change: %v", f)
	}
	_, err = changeDeckIn(t, bot, "", "slides/budget.md", "# Late\n", v.GetVersion())
	wantCode(t, "a stale version", err, connect.CodeAborted)
	if err != nil && !strings.Contains(err.Error(), changed.GetVersion()) {
		t.Errorf("the error does not give the current version: %v", err)
	}
	_, err = changeDeckIn(t, bot, "", "slides/none.md", "# X\n", v.GetVersion())
	wantCode(t, "a deck that does not exist", err, connect.CodeNotFound)
	_, err = changeDeckIn(t, bot, "", "slides/budget.md", "<script>x</script>\n", changed.GetVersion())
	wantCode(t, "a change that the hub cannot show", err, connect.CodeInvalidArgument)
	_, err = ada.Slides.ChangeDeck(testCtx(t), &slidesv1.ChangeDeckRequest{Path: "slides/budget.md", Content: "# X\n", CommandId: coreapi.NewCommandID()})
	wantCode(t, "no base version", err, connect.CodeInvalidArgument)
}

// TestSlidesInArchive: a create returns only after its commit. The commit holds the Markdown
// file and nothing else, with the participant as its author.
func TestSlidesInArchive(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	bot := srv.Participant(t, "bot", "Bot", agent)
	createDeck(t, bot, "slides/budget.md", budgetDeck())
	repo := srv.ArchiveDir()
	files := strings.Fields(contracttest.Git(t, repo, "show", "--format=", "--name-only", "HEAD"))
	if strings.Join(files, " ") != "slides/budget.md" {
		t.Fatalf("files of the last commit: %v", files)
	}
	if author := strings.TrimSpace(contracttest.Git(t, repo, "log", "-1", "--format=%an")); author != "Bot" {
		t.Errorf("author of the commit: %q", author)
	}
	if all := contracttest.Git(t, repo, "ls-tree", "-r", "--name-only", "HEAD"); strings.Contains(all, ".html") {
		t.Fatalf("the archive holds a rendered deck:\n%s", all)
	}
}

// TestSlidesSurviveRestart: the hub keeps no deck in memory: after a restart the deck is where it
// was, and a repeat of the create is still a duplicate only while the hub runs.
func TestSlidesSurviveRestart(t *testing.T) {
	t.Parallel()
	srv := contracttest.StartHub(t, nil)
	ada := srv.Participant(t, "ada", "Ada", human)
	v := createDeck(t, ada, "slides/budget.md", budgetDeck())
	if code, err := srv.Stop(30 * time.Second); err != nil || code != 0 {
		t.Fatalf("stop: %d, %v", code, err)
	}
	srv = contracttest.StartHubIn(t, srv.DataDir, srv.AdminKey, nil)
	bot := srv.Participant(t, "bot", "Bot", agent)
	f, err := readFile(t, bot, "slides/budget.md")
	if err != nil || f.GetVersion() != v.GetVersion() {
		t.Fatalf("after restart: %v, %v", f, err)
	}
	_, err = createDeckIn(t, bot, "", "slides/budget.md", budgetDeck())
	wantCode(t, "a taken path after the restart", err, connect.CodeAlreadyExists)
}

// TestSlidesRender: the render gives a fragment of the deck (if-slides-render): sections with
// classes, layouts, slots and hidden notes, without script, style or any outside resource. The
// same deck gives the same bytes.
func TestSlidesRender(t *testing.T) {
	t.Parallel()
	deck := []byte("---\nschema: office.slides.v1\ntitle: Budget 2027\n---\n" + strings.SplitN(budgetDeck(), "---\n", 3)[2])
	a, err := slidesrender.Render("office.slides.v1", "slides/budget.md", deck, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := slidesrender.Render("office.slides.v1", "slides/budget.md", deck, nil, "")
	if a != b {
		t.Fatal("the same deck gives other bytes")
	}
	p := parsePage(t, []byte(a))
	if p.tags["section"] != 4 || p.classes["deck"] != 1 || p.classes["layout-two-cols"] != 1 || p.classes["columns"] != 1 ||
		p.classes["slot-left"] != 1 || p.classes["slot-right"] != 1 || p.classes["notes"] != 1 || p.tags["table"] != 1 || p.tags["li"] != 2 {
		t.Errorf("elements %v, classes %v", p.tags, p.classes)
	}
	for _, tag := range []string{"script", "style", "img", "link", "iframe", "html"} {
		if tag != "html" && p.tags[tag] != 0 {
			t.Errorf("the fragment has <%s>", tag)
		}
	}
	for a := range p.attrs {
		if a == "style" || strings.HasPrefix(a, "on") || a == "src" || a == "href" {
			t.Errorf("the fragment has the attribute %s", a)
		}
	}
	if !strings.Contains(p.text["slide-2"], "Plan Hire two people Open an office in Lyon") || !strings.Contains(p.text["slide-2"], "Budget 2027 · 2 / 4") {
		t.Errorf("slide 2: %q", p.text["slide-2"])
	}
	if strings.Contains(a, "<!--") {
		t.Error("a comment reached the fragment")
	}
	if !strings.Contains(slidesrender.CSS, ".notes{display:none}") {
		t.Error("the style sheet does not hide the notes")
	}

	// Text is shown as text.
	hostile := "---\nschema: office.slides.v1\ntitle: \"</title><b>x</b>\"\n---\n# Tom & Jerry &amp; \"quotes\"\n\n`<script>alert(1)</script>`\n"
	h, err := slidesrender.Render("office.slides.v1", "slides/h.md", []byte(hostile), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	hp := parsePage(t, []byte(h))
	if hp.tags["script"] != 0 || hp.tags["b"] != 0 || !strings.Contains(h, "&lt;script&gt;") || !strings.Contains(h, "&lt;/title&gt;&lt;b&gt;x&lt;/b&gt; · 1 / 1") {
		t.Errorf("hostile text became markup:\n%s", h)
	}
	if _, err := slidesrender.Render("office.slides.v1", "slides/h.md", []byte("<script>x</script>"), nil, ""); err == nil {
		t.Error("the render accepts a deck that the check refuses")
	}
}
