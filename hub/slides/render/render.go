// Package render is the interface if-slides-render of the building block Slides
// (docs/architecture/05-building-blocks.arc42.md). It renders a slide deck in the Slidev format as
// an HTML fragment for the stage, the portal and the wiki (dec-slides-slidev, dec-artifacts).
//
// The rules:
//
//   - Only a deck that the check of the slides accepts is rendered. The answer for another file
//     is an error with the reasons.
//   - The answer is a fragment, not a document: one element of the class "deck" with one section
//     of the class "slide" for each slide. Classes carry the look; the fragment has no inline
//     style, no script and no link to a resource outside the fragment.
//   - Slide n has the id "slide-n", so a link to "#slide-2" shows that slide.
//   - The layout of a slide is the class "layout-<name>". The slots of a slide are elements of
//     the class "slot" and "slot-<name>". The speaker notes are an element of the class "notes"
//     that the style sheet hides.
//   - The text of a slide is Markdown with the GitHub extensions. It goes through goldmark
//     without raw HTML, so what an author writes cannot become markup.
//   - The rendering is deterministic (con-no-intelligence): the same deck gives the same bytes.
//     The fragment holds nothing but the deck: no time, no random value, no hub address.
//   - CSS is the style sheet of the fragment. The page that shows the fragment brings it, from its
//     own origin or inside a frame that it controls.
//
// The signatures use only types that Go has built in.
package render

import (
	"fmt"
	"html"
	"strings"

	"github.com/mrsimpson/agentic-office/hub/slides/check"
	"github.com/mrsimpson/agentic-office/hub/slides/format"
)

// MaxBytes is the longest fragment. A deck that renders to more fails.
const MaxBytes = 4 << 20

// CSS is the style sheet of the fragment of a deck: one slide fills the window, with large text
// that scales with the width.
const CSS = `.deck{margin:0;font-family:system-ui,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;color:#000}
.deck .slide{box-sizing:border-box;min-height:100vh;padding:6vh 6vw 10vh;background:#fff;border-bottom:0.5vh solid #000;position:relative;break-after:page;overflow-wrap:anywhere;font-size:2.6vw;line-height:1.35}
.deck .slide h1{font-size:5vw;line-height:1.15;margin:0 0 3vh}
.deck .slide h2{font-size:4vw;line-height:1.15;margin:0 0 3vh}
.deck .slide h3{font-size:3.2vw;margin:0 0 2vh}
.deck .slide p,.deck .slide ul,.deck .slide ol{margin:0 0 2vh}
.deck .slide ul,.deck .slide ol{padding-left:1.2em}
.deck .slide li{margin:0 0 1vh}
.deck .slide pre{font-size:2vw;padding:1.5vh 1.5vw;background:#f2f4f8;overflow:auto;white-space:pre-wrap}
.deck .slide code{font-family:ui-monospace,Menlo,Consolas,monospace}
.deck .slide table{border-collapse:collapse}
.deck .slide td,.deck .slide th{border:1px solid #888;padding:0.5vh 1vw}
.deck .slide blockquote{margin:0 0 2vh;padding-left:2vw;border-left:0.6vw solid #888}
.deck .layout-cover,.deck .layout-intro,.deck .layout-center,.deck .layout-section,.deck .layout-statement,.deck .layout-fact,.deck .layout-quote,.deck .layout-end{display:flex;flex-direction:column;justify-content:center}
.deck .layout-cover,.deck .layout-center,.deck .layout-section,.deck .layout-statement,.deck .layout-fact,.deck .layout-end{text-align:center}
.deck .layout-cover h1{font-size:7vw}
.deck .layout-section h1{font-size:6vw}
.deck .layout-fact{font-size:6vw;font-weight:700}
.deck .layout-statement{font-size:4.5vw;font-weight:700}
.deck .layout-quote{font-size:3.4vw;font-style:italic}
.deck .layout-two-cols .columns,.deck .layout-two-cols-header .columns{display:grid;grid-template-columns:1fr 1fr;column-gap:4vw}
.deck .slide footer{position:absolute;right:6vw;bottom:3vh;font-size:1.6vw;color:#222}
.deck .notes{display:none}`

// Fragment renders the deck at filePath with the given content as an HTML fragment. It returns an
// error with the reasons in plain words when the check of the slides refuses the deck.
func Fragment(filePath string, content []byte) (string, error) {
	if reasons := check.Validate(check.SchemaDeck, filePath, content); len(reasons) > 0 {
		return "", fmt.Errorf("the deck is not valid: %s", strings.Join(reasons, "; "))
	}
	if check.IsStub(content) {
		return `<div class="deck"><section class="slide layout-center" id="slide-1"><h1>This slide deck waits for the release of its session</h1></section></div>`, nil
	}
	d, _ := format.Parse(content)
	var b strings.Builder
	b.WriteString("<div class=\"deck\">\n")
	for _, s := range d.Slides {
		writeSlide(&b, d, s)
	}
	b.WriteString("</div>\n")
	if b.Len() > MaxBytes {
		return "", fmt.Errorf("the rendered deck is too large")
	}
	return b.String(), nil
}

func writeSlide(b *strings.Builder, d *format.Deck, s format.Slide) {
	fmt.Fprintf(b, "<section class=\"slide layout-%s\" id=\"slide-%d\" aria-label=\"Slide %d of %d\">\n", s.Layout, s.N, s.N, len(d.Slides))
	slot := func(name string) string {
		for _, sl := range s.Slots {
			if sl.Name == name {
				return strings.TrimSpace(sl.Source)
			}
		}
		return ""
	}
	write := func(name, src string) {
		if src != "" {
			fmt.Fprintf(b, "<div class=\"slot slot-%s\">\n%s</div>\n", name, format.HTML(src))
		}
	}
	switch s.Layout {
	case "two-cols":
		b.WriteString("<div class=\"columns\">\n")
		write("left", joinNonEmpty(slot("default"), slot("left")))
		write("right", slot("right"))
		b.WriteString("</div>\n")
	case "two-cols-header":
		write("default", slot("default"))
		b.WriteString("<div class=\"columns\">\n")
		write("left", slot("left"))
		write("right", slot("right"))
		b.WriteString("</div>\n")
	default:
		write("default", slot("default"))
	}
	if s.Notes != "" {
		fmt.Fprintf(b, "<aside class=\"notes\">\n%s</aside>\n", format.HTML(s.Notes))
	}
	fmt.Fprintf(b, "<footer>%s%d / %d</footer>\n</section>\n", footerTitle(d.Title), s.N, len(d.Slides))
}

func footerTitle(title string) string {
	if title == "" {
		return ""
	}
	return html.EscapeString(title) + " · "
}

func joinNonEmpty(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "\n\n" + b
}
