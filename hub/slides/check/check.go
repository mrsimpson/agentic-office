// Package check is the interface if-slides-check of the building block Slides
// (docs/architecture/05-building-blocks.arc42.md): it checks one file of a slide deck against the
// schema that the file names (dec-artifact-sync), and it holds the stub of a staged deck.
//
// The same check serves two callers, so every rule exists once. The artifacts part asks it before
// the hub accepts a push. The slides part asks it before it writes a deck.
//
// A deck is a Markdown file in the Slidev format (dec-slides-slidev) at the path
// "slides/<name>.md". It names its schema in the field "schema" of the front matter of its first
// slide:
//
//	---
//	schema: office.slides.v1
//	title: Budget 2027
//	---
//
// The check refuses a deck that the hub cannot show as written, and says why in plain words, for
// example HTML, scripts, Vue components, images or an unknown layout. The rules of the format are
// in package format of this building block. The file must be at most MaxBytes long.
//
// The schema has a second form: the stub of a staged deck (concept-session-release). A deck that
// waits for the release of its session lies in the staging area of the session, and its stub lies
// at the same path in the artifact repository. Every stub of a deck has the same content (Stub):
// it names no session, no time and no author. The check accepts exactly that content.
//
// The signatures use only types that Go has built in.
package check

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/mrsimpson/agentic-office/hub/slides/format"
)

// SchemaDeck is the schema of a slide deck. The name is the contract of the type and its version.
const SchemaDeck = "office.slides.v1"

// Dir is the directory of the decks in the archive.
const Dir = "slides"

// SchemaKey is the field of the front matter that names the schema.
const SchemaKey = "schema"

// MaxBytes is the longest deck.
const MaxBytes = 1 << 20

// stub is the content of every stub of a deck.
const stub = "---\nschema: " + SchemaDeck + "\nstub: true\n---\nThis slide deck waits for the release of the session that wrote it.\n"

// Stub returns the content of the stub of a deck: the same for every staged deck.
func Stub() []byte { return []byte(stub) }

// IsStub reports whether content is the stub of a deck.
func IsStub(content []byte) bool { return string(content) == stub }

// Schemas returns the names of the schemas that this part owns.
func Schemas() []string { return []string{SchemaDeck} }

// PathProblem returns why p is not the path of a deck, or "". The path of a deck is
// Dir/<name>.md. The caller checks that p is a clean path inside the repository.
func PathProblem(p string) string {
	if !strings.HasPrefix(p, Dir+"/") || path.Ext(p) != ".md" {
		return "the path of a slide deck is " + Dir + "/<name>.md"
	}
	return ""
}

// Validate checks the content of the file at filePath against the schema. It returns the reasons
// in plain words, or nothing when the file is valid. A file is valid in one of two forms: a deck,
// or the stub of a deck (Stub), byte for byte.
func Validate(schema, filePath string, content []byte) []string {
	if schema != SchemaDeck {
		return []string{fmt.Sprintf("the schema %q is not a schema of the slides", schema)}
	}
	if PathProblem(path.Clean(filePath)) != "" {
		return []string{fmt.Sprintf("a file of the schema %s lies in %s/ and ends in .md", schema, Dir)}
	}
	if IsStub(content) {
		return nil
	}
	return Check(content)
}

// Check checks a deck as the hub accepts it: the format, and the field schema in the front matter
// of the first slide. It does not look at the path.
func Check(content []byte) []string {
	if len(content) > MaxBytes {
		return []string{"the deck is too large: at most 1 MiB"}
	}
	if !utf8.Valid(content) {
		return []string{"the deck must be text in UTF-8"}
	}
	d, reasons := format.Parse(content)
	if !d.LeadFront {
		return append(reasons, fmt.Sprintf("a deck names the schema %s in the front matter of its first slide", SchemaDeck))
	}
	if got, _ := d.Front[SchemaKey].(string); got != SchemaDeck {
		reasons = append(reasons, fmt.Sprintf("the field %s must be %q", SchemaKey, SchemaDeck))
	}
	for _, k := range []string{"stub", "staged"} {
		if _, has := d.Front[k]; has {
			reasons = append(reasons, fmt.Sprintf("a deck never has the field %s; a stub has exactly the content of the stub of a deck", k))
		}
	}
	if t, has := d.Front["title"]; has {
		if s, ok := t.(string); !ok || strings.TrimSpace(s) == "" {
			reasons = append(reasons, "the field title must be one line of text")
		}
	}
	return reasons
}
