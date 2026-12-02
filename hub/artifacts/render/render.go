package render

import (
	"errors"
	"html"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/mrsimpson/agentic-office/hub/artifacts"
)

// MaxBytes is the display limit: a file above it is not rendered. It is about display only.
const MaxBytes = 1 << 20

// ErrTooLarge is the refusal for a file above the display limit. Its text is for the reader.
var ErrTooLarge = errors.New("this file is larger than 1 MiB, so it is not shown here; it is stored and synced as any other file")

// documentsPart is the part that renders a Markdown file without a schema.
const documentsPart = "documents"

const textCSS = `.artifact-text{font-family:ui-monospace,Menlo,Consolas,monospace;font-size:.85rem;white-space:pre-wrap;overflow-wrap:anywhere;max-inline-size:54rem;margin:0;padding:.8rem 1rem;background-color:var(--db-adaptive-bg-basic-level-2-default);border-radius:var(--db-border-radius-sm)}`

// CSS returns the style sheet of all fragments: the rules of the text view, then the rules of each
// part in the order of its list. It is the same for every call, so a caller can serve it under
// the hash of its content.
func CSS() string {
	var b strings.Builder
	b.WriteString(textCSS)
	for _, p := range artifacts.Renderers() {
		b.WriteByte('\n')
		b.WriteString(p.CSS)
	}
	b.WriteByte('\n')
	return b.String()
}

// Render renders the artifact at filePath with the given content as an HTML fragment.
//
// schema is the schema that the file names. A caller that does not know it passes "", and the
// render reads it from the file. links maps the path of a link target to the address that a link
// gets; title is the title of the page that shows the artifact.
//
// It returns an error, in plain words for the reader, for a file above MaxBytes and for a file
// that its part refuses. A file that no part renders shows as text.
func Render(schema, filePath string, content []byte, links map[string]string, title string) (string, error) {
	if len(content) > MaxBytes {
		return "", ErrTooLarge
	}
	if schema == "" {
		if _, named, ok, err := schemaOf(filePath, content); err == nil && ok {
			schema = named
		}
	}
	var owner *artifacts.Part
	switch {
	case schema != "":
		if p, ok := artifacts.Owner(schema); ok && p.Render != nil {
			owner = &p
		}
	case path.Ext(filePath) == ".md":
		for _, p := range artifacts.Renderers() {
			if p.Name == documentsPart {
				owner = &p
				break
			}
		}
	}
	if owner == nil {
		return text(content), nil
	}
	return owner.Render(schema, filePath, content, links, title)
}

// schemaOf returns the schema that the file names, if any.
func schemaOf(filePath string, content []byte) (clean, schema string, named bool, err error) {
	return artifacts.SchemaOf(filePath, content)
}

// text shows the content as it is.
func text(content []byte) string {
	s := strings.ToValidUTF8(string(content), string(utf8.RuneError))
	return "<pre class=\"artifact-text\">" + html.EscapeString(strings.TrimRight(s, "\n")) + "</pre>\n"
}
