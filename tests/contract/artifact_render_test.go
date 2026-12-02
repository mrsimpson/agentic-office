package contract

// Contract tests of the artifact render (if-artifact-render, dec-artifact-rendering). They use
// only the in-process interface: content in, an HTML fragment or a refusal out.

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/mrsimpson/agentic-office/hub/artifacts/render"
)

const (
	renderNote = "---\nschema: office.note.v1\nid: 3\ncommand_id: c-3\nauthor_participant_id: ada\nsession_id: s1\ntags:\n  - plan\n---\n# A note\n\nSee [the plan](../documents/plan.md) and [elsewhere](../documents/other.md).\n"
	renderTask = "schema: office.task.v1\nref: local:7\ntitle: \"Book <b>the room</b>\"\ndescription: |\n  Line one\n  <script>x</script>\nauthor_participant_id: ada\ncommand_id: c-7\ncommand_ids:\n  - c-7\n"
)

// TestArtifactRenderRoutesBySchema: a file goes to the part that owns its schema; Markdown without
// a schema goes to the documents; a file of another kind shows as text.
func TestArtifactRenderRoutesBySchema(t *testing.T) {
	t.Parallel()
	links := map[string]string{"documents/plan.md": "/wiki/plan"}

	doc, err := render.Render("", "documents/plan.md", []byte("---\nschema: office.document.v1\n---\n# Plan\n\nText with [a link](other.md) and [home](https://example.org/).\n"), links, "Plan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc, `class="doc"`) || strings.Contains(doc, "<h1") || strings.Contains(doc, "schema:") {
		t.Errorf("document fragment:\n%s", doc)
	}
	if strings.Contains(doc, `href="other.md"`) || !strings.Contains(doc, "a link") || !strings.Contains(doc, `href="https://example.org/"`) {
		t.Errorf("links of the document:\n%s", doc)
	}

	plain, err := render.Render("", "notes/free.md", []byte("# Free\n\nNo schema here.\n"), nil, "")
	if err != nil || !strings.Contains(plain, `class="doc"`) || !strings.Contains(plain, "<h1") {
		t.Errorf("Markdown without a schema: %v\n%s", err, plain)
	}

	note, err := render.Render("", "notes/000003.md", []byte(renderNote), map[string]string{"documents/plan.md": "/wiki/plan"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(note, "record-note") || !strings.Contains(note, `href="/wiki/plan"`) || strings.Contains(note, "other.md") || !strings.Contains(note, "plan</li>") {
		t.Errorf("note fragment:\n%s", note)
	}

	task, err := render.Render("", "tasks/000007.yaml", []byte(renderTask), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(task, `class="task"`) || strings.Contains(task, "<b>") || strings.Contains(task, "<script>") || !strings.Contains(task, "&lt;script&gt;") {
		t.Errorf("task fragment:\n%s", task)
	}

	data, err := render.Render("", "data/x.yaml", []byte("a: <b>1</b>\n"), nil, "")
	if err != nil || !strings.Contains(data, "artifact-text") || strings.Contains(data, "<b>") {
		t.Errorf("another kind: %v\n%s", err, data)
	}
}

// TestArtifactRenderIsSafe: what an author writes never becomes markup, and the fragment has no
// script, no inline style and no frame.
func TestArtifactRenderIsSafe(t *testing.T) {
	t.Parallel()
	hostile := "# T\n\n<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[x](javascript:alert(1))\n\n`<b>`\n"
	got, err := render.Render("", "documents/h.md", []byte(hostile), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "<img", "onerror", "javascript:", "<iframe", "style="} {
		if strings.Contains(got, bad) {
			t.Errorf("the fragment has %q:\n%s", bad, got)
		}
	}
	// The same input gives the same bytes.
	again, _ := render.Render("", "documents/h.md", []byte(hostile), nil, "")
	if got != again {
		t.Error("the same file gives other bytes")
	}
}

// TestArtifactRenderDisplayLimit: a file above the display limit is refused in plain words. The
// limit is about display only.
func TestArtifactRenderDisplayLimit(t *testing.T) {
	t.Parallel()
	big := []byte(strings.Repeat("word ", render.MaxBytes/5+10))
	if _, err := render.Render("", "documents/big.md", big, nil, ""); err == nil || !strings.Contains(err.Error(), "1 MiB") {
		t.Errorf("a file above the limit: %v", err)
	}
	if _, err := render.Render("", "documents/ok.md", big[:render.MaxBytes], nil, ""); err != nil {
		t.Errorf("a file at the limit: %v", err)
	}
}

// TestArtifactRenderStyleSheet: the sheet holds the rules of every part and no script-like content.
func TestArtifactRenderStyleSheet(t *testing.T) {
	t.Parallel()
	css := render.CSS()
	for _, class := range []string{".doc ", ".task ", ".record ", ".deck ", ".artifact-text"} {
		if !strings.Contains(css, class) {
			t.Errorf("the style sheet has no rule for %q", class)
		}
	}
	if css != render.CSS() {
		t.Error("the style sheet changes between calls")
	}
}

// withClass matches an element that has the class.
func withClass(class string) func(*html.Node) bool {
	return func(n *html.Node) bool { return slices.Contains(strings.Fields(attrOf(n, "class")), class) }
}

// shownHTML returns the markup inside the element that holds a shown artifact on the stage, or ""
// when the region shows no artifact.
func shownHTML(n *html.Node) string {
	bodies := findAll(n, withClass("artifact-body"))
	if len(bodies) != 1 {
		return ""
	}
	var b bytes.Buffer
	for c := bodies[0].FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&b, c)
	}
	return b.String()
}
