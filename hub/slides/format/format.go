// Package format reads a slide deck in the Slidev format (sli.dev), the subset that the hub
// supports. It is inside the building block Slides and no interface: the check, the description
// and the render of the slides part all read a deck through it, so the rules exist once.
//
// The subset (dec-slides-slidev):
//
//   - A deck is one Markdown file. A line "---" outside a fenced code block ends a slide.
//   - A block of YAML right after such a line, closed by another line "---", is the front matter
//     of the slide. A file that starts with "---" has the front matter of its first slide first;
//     Slidev calls it the headmatter. The fields "layout" and "title" have a meaning. The other
//     fields are valid and ignored, so a deck written for Slidev stays valid.
//   - The layouts are those of Layouts. The layouts two-cols and two-cols-header take the slots
//     "::left::" and "::right::".
//   - The speaker notes of a slide are its trailing HTML comment.
//   - The text is Markdown with the GitHub extensions (tables, task lists, strikethrough). Code
//     blocks are shown as plain code.
//   - Everything else is refused with a reason in plain words: HTML (this covers scripts, styles
//     and Vue components), the interpolation "{{ }}" outside code, and images, because the
//     fragment of a deck loads nothing. HTML comments are allowed and are not shown.
package format

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

// DefaultLayout is the layout of a slide that names none.
const DefaultLayout = "default"

var layouts = []string{"default", "cover", "intro", "center", "section", "statement", "fact", "quote", "end", "none", "two-cols", "two-cols-header"}

// Layouts returns the layouts that the hub supports.
func Layouts() []string { return append([]string(nil), layouts...) }

// Slot is a part of the text of a slide. The text before the first slot line is the slot
// "default"; a line such as "::right::" starts the slot of that name.
type Slot struct {
	Name   string
	Source string
}

// Slide is one slide of a deck.
type Slide struct {
	// N is the number of the slide, starting at 1.
	N      int
	Layout string
	Slots  []Slot
	// Notes is the Markdown of the speaker notes, or "".
	Notes string
	// Title is the text of the first heading of the slide, or "".
	Title string
}

// Deck is a deck that was read.
type Deck struct {
	// Title is the field "title" of the front matter of the first slide, else the title of the
	// first slide, else "".
	Title  string
	Slides []Slide
	// Front holds the fields of the front matter of the first slide, or nil when the file does
	// not start with front matter.
	Front map[string]any
	// LeadFront is true when the file starts with the front matter of its first slide.
	LeadFront bool
}

// Parse reads a deck. It returns the reasons in plain words why the hub cannot show the file as a
// deck, or none. The deck is valid only when there are no reasons.
func Parse(content []byte) (*Deck, []string) {
	src := strings.ReplaceAll(string(content), "\r\n", "\n")
	raw, lead, reasons := split(src)
	d := &Deck{LeadFront: lead}
	if lead {
		d.Front = raw[0].front
	}
	for i, r := range raw {
		n := i + 1
		s := Slide{N: n, Layout: DefaultLayout}
		if l, has := r.front["layout"]; has {
			name, ok := l.(string)
			switch {
			case !ok:
				reasons = append(reasons, fmt.Sprintf("slide %d: the field layout must be the name of a layout", n))
			case !supported(name):
				reasons = append(reasons, fmt.Sprintf("slide %d: the layout %q is not supported; the layouts are %s", n, name, strings.Join(layouts, ", ")))
			default:
				s.Layout = name
			}
		}
		body, notes := splitNotes(r.body)
		s.Notes = notes
		s.Slots = splitSlots(body)
		reasons = append(reasons, slotProblems(n, s)...)
		for _, sl := range s.Slots {
			reasons = append(reasons, markdownProblems(n, sl.Source)...)
			if s.Title == "" {
				s.Title = firstHeading(sl.Source)
			}
		}
		if notes != "" {
			reasons = append(reasons, markdownProblems(n, notes)...)
		}
		d.Slides = append(d.Slides, s)
	}
	// A file with front matter and no text has no slides.
	hasText := false
	for _, s := range d.Slides {
		hasText = hasText || strings.TrimSpace(joinSlots(s)) != ""
	}
	if !hasText {
		d.Slides = nil
		return d, append(reasons, "the deck has no slides")
	}
	if t, ok := d.Front["title"].(string); ok {
		d.Title = strings.Join(strings.Fields(t), " ")
	}
	if d.Title == "" {
		d.Title = d.Slides[0].Title
	}
	return d, reasons
}

func joinSlots(s Slide) string {
	var b strings.Builder
	for _, sl := range s.Slots {
		b.WriteString(sl.Source)
	}
	return b.String()
}

// WithSchema returns the content with the field "schema" in the front matter of its first
// slide, so that an agent can send a plain Slidev file. The content stays as it is when the first
// slide has a field "schema" already. A file without front matter at its start gets a block of
// its own.
func WithSchema(content []byte, schema string) []byte {
	src := strings.ReplaceAll(string(content), "\r\n", "\n")
	for {
		line, rest, found := strings.Cut(src, "\n")
		if !found || strings.TrimSpace(line) != "" {
			break
		}
		src = rest
	}
	d, _ := Parse([]byte(src))
	if d.LeadFront {
		if _, has := d.Front["schema"]; has {
			return []byte(src)
		}
		first, rest, _ := strings.Cut(src, "\n")
		return []byte(first + "\nschema: " + schema + "\n" + rest)
	}
	// A bare line "---" at the start only opens the first slide.
	if first, rest, found := strings.Cut(src, "\n"); found && isSeparator(first) {
		src = rest
	}
	return []byte("---\nschema: " + schema + "\n---\n" + src)
}

func supported(layout string) bool {
	for _, l := range layouts {
		if l == layout {
			return true
		}
	}
	return false
}

// rawSlide is a slide before its text is read.
type rawSlide struct {
	front map[string]any
	body  string
}

var frontStart = regexp.MustCompile(`^[A-Za-z0-9_$-]+:(\s|$)`)

func isSeparator(line string) bool { return strings.TrimRight(line, " \t\r") == "---" }

// fence follows the fenced code blocks of a text, line by line.
type fence struct {
	char byte
	size int
}

// step reads a line and tells whether the line is inside a fenced code block, or opens or closes
// one.
func (f *fence) step(line string) bool {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return f.size > 0
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 {
		return f.size > 0
	}
	switch {
	case f.size == 0:
		if t[0] == '`' && strings.Contains(t[n:], "`") {
			return false // an inline span, not a fence
		}
		f.char, f.size = t[0], n
		return true
	case t[0] == f.char && n >= f.size && strings.TrimSpace(t[n:]) == "":
		f.char, f.size = 0, 0
		return true
	}
	return true
}

// split cuts a text into its slides. lead is true when the text starts with the front matter of
// its first slide.
func split(text string) (slides []rawSlide, lead bool, reasons []string) {
	var chunks [][]string
	var cur []string
	var f fence
	for _, line := range strings.Split(text, "\n") {
		if in := f.step(line); !in && isSeparator(line) {
			chunks = append(chunks, cur)
			cur = nil
			continue
		}
		cur = append(cur, line)
	}
	chunks = append(chunks, cur)

	i := 0
	startsWithSeparator := len(chunks) > 1 && len(chunks[0]) == 0
	if len(chunks) > 1 && blank(chunks[0]) {
		i = 1
	}
	for ; i < len(chunks); i++ {
		s := rawSlide{}
		if i > 0 && i+1 < len(chunks) && len(chunks[i]) > 0 && frontStart.MatchString(chunks[i][0]) {
			// A block of fields after a separator is the front matter of the next slide.
			var m map[string]any
			if err := yaml.Unmarshal([]byte(strings.Join(chunks[i], "\n")), &m); err != nil {
				first, _, _ := strings.Cut(err.Error(), "\n")
				reasons = append(reasons, fmt.Sprintf("slide %d: the front matter is not valid YAML: %s", len(slides)+1, first))
			}
			if m == nil {
				m = map[string]any{}
			}
			s.front = m
			if len(slides) == 0 && startsWithSeparator {
				lead = true
			}
			i++
		}
		s.body = strings.Join(chunks[i], "\n")
		slides = append(slides, s)
	}
	for len(slides) > 0 {
		last := slides[len(slides)-1]
		if last.front != nil || strings.TrimSpace(last.body) != "" {
			break
		}
		slides = slides[:len(slides)-1]
	}
	return slides, lead, reasons
}

func blank(lines []string) bool { return strings.TrimSpace(strings.Join(lines, "")) == "" }

var slotLine = regexp.MustCompile(`^::([a-z][a-z0-9-]*)::$`)

// splitSlots cuts the text of a slide at its slot lines.
func splitSlots(body string) []Slot {
	slots := []Slot{{Name: "default"}}
	var cur []string
	var f fence
	flush := func() { slots[len(slots)-1].Source = strings.Join(cur, "\n"); cur = nil }
	for _, line := range strings.Split(body, "\n") {
		if in := f.step(line); !in {
			if m := slotLine.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
				flush()
				slots = append(slots, Slot{Name: m[1]})
				continue
			}
		}
		cur = append(cur, line)
	}
	flush()
	return slots
}

func slotProblems(n int, s Slide) []string {
	var out []string
	cols := s.Layout == "two-cols" || s.Layout == "two-cols-header"
	for _, sl := range s.Slots[1:] {
		switch {
		case !cols:
			out = append(out, fmt.Sprintf("slide %d: the line ::%s:: needs the layout two-cols or two-cols-header", n, sl.Name))
		case sl.Name != "left" && sl.Name != "right" && sl.Name != "default":
			out = append(out, fmt.Sprintf("slide %d: the slot ::%s:: is not supported; the slots are ::left:: and ::right::", n, sl.Name))
		}
	}
	return out
}

// splitNotes cuts the speaker notes, the trailing HTML comment, from the text of a slide.
func splitNotes(body string) (text, notes string) {
	t := strings.TrimRight(body, " \t\r\n")
	if !strings.HasSuffix(t, "-->") {
		return body, ""
	}
	i := strings.LastIndex(t, "<!--")
	if i < 0 {
		return body, ""
	}
	if j := strings.LastIndex(t[:i], "\n"); strings.TrimSpace(t[j+1:i]) != "" {
		return body, ""
	}
	inner := t[i+len("<!--") : len(t)-len("-->")]
	return t[:i], strings.TrimSpace(inner)
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// prepare parses Markdown, reports what the hub does not show, and removes the comments from the
// tree. The text is rendered without raw HTML, so what an author writes cannot become markup.
func prepare(src string) (ast.Node, []byte, []string) {
	b := []byte(src)
	doc := markdown.Parser().Parse(text.NewReader(b))
	var drop []ast.Node
	var found []string
	seen := map[string]bool{}
	add := func(kind, reason string) {
		if !seen[kind] {
			seen[kind] = true
			found = append(found, reason)
		}
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := n.(type) {
		case *ast.HTMLBlock:
			var raw bytes.Buffer
			for i := 0; i < t.Lines().Len(); i++ {
				seg := t.Lines().At(i)
				raw.Write(seg.Value(b))
			}
			if t.HasClosure() {
				raw.Write(t.ClosureLine.Value(b))
			}
			if isComment(raw.String()) {
				drop = append(drop, n)
			} else {
				add("html", htmlReason(raw.String()))
			}
			return ast.WalkSkipChildren, nil
		case *ast.RawHTML:
			var raw bytes.Buffer
			for i := 0; i < t.Segments.Len(); i++ {
				seg := t.Segments.At(i)
				raw.Write(seg.Value(b))
			}
			if isComment(raw.String()) {
				drop = append(drop, n)
			} else {
				add("html", htmlReason(raw.String()))
			}
		case *ast.Image:
			add("image", "an image is not supported: the fragment of a deck loads nothing from outside")
		case *ast.CodeSpan:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			if bytes.Contains(t.Segment.Value(b), []byte("{{")) {
				add("interpolation", "the text has {{ }}, which Slidev fills in with Vue; put it into a code block or write it differently")
			}
		}
		return ast.WalkContinue, nil
	})
	for _, n := range drop {
		if p := n.Parent(); p != nil {
			p.RemoveChild(p, n)
		}
	}
	return doc, b, found
}

func isComment(raw string) bool {
	t := strings.TrimSpace(raw)
	return strings.HasPrefix(t, "<!--") && strings.HasSuffix(t, "-->") && strings.Count(t, "-->") == 1
}

func htmlReason(raw string) string {
	t := strings.Join(strings.Fields(raw), " ")
	if r := []rune(t); len(r) > 40 {
		t = string(r[:40]) + "…"
	}
	return fmt.Sprintf("HTML, scripts and Vue components are not supported (found %q); write Markdown", t)
}

// markdownProblems returns the reasons for slide n why the hub does not show a text.
func markdownProblems(n int, src string) []string {
	_, _, found := prepare(src)
	for i := range found {
		found[i] = fmt.Sprintf("slide %d: %s", n, found[i])
	}
	return found
}

// HTML renders the Markdown of a slot or of the notes of a slide as HTML. Comments are not
// shown, and raw HTML never reaches the output; a deck that the check accepts has none.
func HTML(src string) string {
	doc, b, _ := prepare(src)
	var out bytes.Buffer
	if err := markdown.Renderer().Render(&out, b, doc); err != nil {
		return ""
	}
	return out.String()
}

// firstHeading returns the plain text of the first heading of a Markdown text, or "".
func firstHeading(src string) string {
	b := []byte(src)
	doc := markdown.Parser().Parse(text.NewReader(b))
	title := ""
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			title = strings.Join(strings.Fields(plainText(h, b)), " ")
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return title
}

func plainText(n ast.Node, src []byte) string {
	var sb strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Image:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			sb.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				sb.WriteByte(' ')
			}
		case *ast.String:
			sb.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return sb.String()
}
