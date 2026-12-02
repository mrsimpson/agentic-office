// Package describe is the interface if-slides-describe of the building block Slides
// (docs/architecture/05-building-blocks.arc42.md). It describes one file of a slide deck for the
// wiki (concept-wiki, dec-wiki): its title and summary, and whether it is the stub of a staged
// deck. The slides part owns the fields of its type, so no other part reads them
// (dec-artifact-sync).
//
// The rules:
//
//   - Only a file that the check of the slides accepts for the schema is described.
//   - The stub of a deck is described as a stub only: no title and no summary.
//   - The title is the field title of the front matter of the first slide. A deck without a title
//     takes the first heading of its first slide, and else the name of its file without ".md".
//   - The summary is the titles of the slides (their first headings), separated by "; ", cut to
//     MaxSummary characters. A text that is cut ends in "…". A slide without a heading counts no
//     title.
//   - A deck has no tags and no links.
//
// The signatures use only types that Go has built in and the type Description of this package.
package describe

import (
	"path"
	"strings"

	"github.com/mrsimpson/agentic-office/hub/slides/check"
	"github.com/mrsimpson/agentic-office/hub/slides/format"
)

// MaxSummary is the longest summary, in characters.
const MaxSummary = 200

// Description is what the slides part tells about one deck.
type Description struct {
	Title   string
	Summary string
	// Stub is true for the stub of a deck. A stub has no other field.
	Stub bool
}

// Describe describes the file at filePath, a path relative to the repository of the tenant, with
// the given content, as a deck of the schema. ok is false when the schema is not the schema of
// decks or the check of the slides refuses the file.
func Describe(schema, filePath string, content []byte) (d Description, ok bool) {
	p := path.Clean(filePath)
	if len(check.Validate(schema, p, content)) > 0 {
		return Description{}, false
	}
	if check.IsStub(content) {
		return Description{Stub: true}, true
	}
	deck, _ := format.Parse(content)
	var titles []string
	for _, s := range deck.Slides {
		if s.Title != "" {
			titles = append(titles, s.Title)
		}
	}
	d.Title = deck.Title
	if d.Title == "" {
		d.Title = strings.TrimSuffix(path.Base(p), ".md")
	}
	d.Summary = cut(strings.Join(titles, "; "), MaxSummary)
	return d, true
}

// cut shortens s to max characters; a text that is cut ends in "…".
func cut(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}
