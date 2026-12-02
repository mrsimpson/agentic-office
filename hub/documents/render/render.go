// Package render is the interface Documents render (if-documents-render in
// docs/architecture/05-building-blocks.arc42.md). It renders the files of the types of this part for
// the artifact render (if-artifact-render, dec-artifact-rendering): an HTML fragment and the style
// rules of its classes.
//
// The rules:
//
//   - A document is Markdown with the GitHub extensions. The front matter is not part of the text
//     and is left out.
//   - The text goes through goldmark without raw HTML, so what an author writes cannot become
//     markup. Unsafe links are left out.
//   - A relative link whose target the caller names in links leads to the address that links
//     gives. Any other relative link shows only its text. A link to another site and a link to a
//     place on the page stay as they are.
//   - A first heading of level 1 that repeats the title of the page is left out, because the page
//     shows the title itself. Any other heading stays.
//   - The fragment is one element of the class "doc". Classes carry the look; the fragment has no
//     inline style and no script.
//   - The rendering is deterministic (con-no-intelligence): the same input gives the same bytes.
//
// The signatures use only types that Go has built in.
package render

import (
	"bytes"
	"net/url"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/mrsimpson/agentic-office/hub/documents/markdown"
)

// CSS is the style sheet of the fragment of a document. It uses the tokens of the design system
// (dec-ui-base), so the theme of a tenant reaches the text (dec-tenant-theme).
const CSS = `.doc{max-inline-size:46rem;overflow-wrap:anywhere;font-size:1.05rem;line-height:1.7;color:var(--db-adaptive-on-bg-basic-emphasis-100-default)}
.doc>:first-child{margin-block-start:0}
.doc>:last-child{margin-block-end:0}
.doc h1,.doc h2,.doc h3,.doc h4{font-family:var(--db-font-family-head);line-height:1.25;text-transform:none;letter-spacing:normal;font-weight:700;margin:1.6em 0 .5em}
.doc h1{font-size:1.9rem;margin-block-start:0}
.doc h2{font-size:1.4rem}
.doc h3{font-size:1.15rem}
.doc h4{font-size:1rem}
.doc p,.doc ul,.doc ol,.doc pre,.doc blockquote{margin-block:0 .9em}
.doc ul,.doc ol{padding-inline-start:1.4em}
.doc li+li{margin-block-start:.25em}
.doc code,.doc pre{font-family:ui-monospace,Menlo,Consolas,monospace;background-color:var(--db-adaptive-bg-basic-level-2-default);border-radius:var(--db-border-radius-xs)}
.doc code{padding:.1em .3em;font-size:.92em}
.doc pre{padding:.8rem 1rem;overflow:auto;max-inline-size:100%;white-space:pre-wrap}
.doc pre code{padding:0;background:none}
.doc blockquote{margin-inline:0;padding-inline-start:1rem;border-inline-start:3px solid var(--db-adaptive-on-bg-basic-emphasis-60-default);color:var(--db-adaptive-on-bg-basic-emphasis-80-default)}
.doc table{font-size:.95rem;border-collapse:collapse;display:block;overflow-x:auto;max-inline-size:100%}
.doc th,.doc td{border:1px solid var(--db-adaptive-on-bg-basic-emphasis-60-default);padding:.35rem .7rem;text-align:start}
.doc hr{border:0;border-block-start:1px solid var(--db-adaptive-on-bg-basic-emphasis-60-default);margin-block:1.5em}
.doc img{max-inline-size:100%}`

// markdownRenderer renders without raw HTML: goldmark leaves it out unless it is told not to.
var markdownRenderer = goldmark.New(goldmark.WithExtensions(extension.GFM))

// Render renders the Markdown document at filePath with the given content as an HTML fragment.
// links maps the path of a link target, from the top of the repository, to the address that the
// link leads to; title is the title of the page that shows the document. schema is the schema
// that the file names, or "" if it names none.
func Render(schema, filePath string, content []byte, links map[string]string, title string) (string, error) {
	_ = schema
	body := content
	if _, rest, ok := markdown.SplitFrontMatter(content); ok {
		body = rest
	}
	return Fragment(filePath, body, links, title)
}

// Fragment renders the Markdown text body, without front matter, as a fragment of the class
// "doc". It is the rule of the text of a document, for the parts that have Markdown text of their
// own and want the same look.
func Fragment(filePath string, body []byte, links map[string]string, title string) (string, error) {
	doc := markdownRenderer.Parser().Parse(text.NewReader(body))
	dropTitle(doc, title, body)
	var found []*ast.Link
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if l, ok := n.(*ast.Link); ok && entering {
			found = append(found, l)
		}
		return ast.WalkContinue, nil
	})
	for _, l := range found {
		dest := strings.TrimSpace(string(l.Destination))
		u, err := url.Parse(dest)
		if err != nil {
			unlink(l)
			continue
		}
		if u.Scheme != "" || u.Host != "" || strings.HasPrefix(dest, "#") {
			continue // a link to another site, or to a place on the page
		}
		if href, ok := links[path.Join(path.Dir(filePath), u.Path)]; ok && !strings.HasPrefix(dest, "/") {
			l.Destination = []byte(href)
			continue
		}
		unlink(l)
	}
	var b bytes.Buffer
	b.WriteString("<div class=\"doc\">\n")
	if err := markdownRenderer.Renderer().Render(&b, body, doc); err != nil {
		return "", err
	}
	b.WriteString("</div>\n")
	return b.String(), nil
}

// dropTitle removes the first element of the document when it is a level 1 heading with the text
// of the page title.
func dropTitle(doc ast.Node, title string, body []byte) {
	h, ok := doc.FirstChild().(*ast.Heading)
	if !ok || h.Level != 1 || strings.TrimSpace(title) == "" {
		return
	}
	var b strings.Builder
	_ = ast.Walk(h, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := n.(*ast.Text); ok && entering {
			b.Write(t.Segment.Value(body))
		}
		return ast.WalkContinue, nil
	})
	if strings.TrimSpace(b.String()) == strings.TrimSpace(title) {
		doc.RemoveChild(doc, h)
	}
}

// unlink replaces a link with its text.
func unlink(l *ast.Link) {
	parent := l.Parent()
	for c := l.FirstChild(); c != nil; {
		next := c.NextSibling()
		parent.InsertBefore(parent, l, c)
		c = next
	}
	parent.RemoveChild(parent, l)
}
