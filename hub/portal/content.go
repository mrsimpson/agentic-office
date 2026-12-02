package portal

import (
	"html/template"
	"strings"
	"unicode/utf8"

	"github.com/mrsimpson/agentic-office/hub/artifacts/render"
)

// contentView is the content of an artifact as a page shows it: the fragment of the artifact
// render (if-artifact-render, dec-artifact-rendering), or its refusal, and the source of the file
// as written. The source is always there, so the reader can see the file when the render refuses
// it or when the file is not what the render shows.
type contentView struct {
	// Body is the fragment. The artifact render leaves out script, inline style and raw HTML of
	// the author, so the page may put it in as it is.
	Body template.HTML
	// Refusal says in plain words why there is no fragment.
	Refusal string
	// Source is the file as written, in valid UTF-8. Cut is true when the page shows only the
	// start of it (the display limit of the render).
	Source string
	Cut    bool
}

// newContent renders the file at filePath with the content. links maps the path of a link target
// to the address of its page, and title is the title that the page shows above the content.
func newContent(filePath string, content []byte, links map[string]string, title string) contentView {
	src := strings.ToValidUTF8(string(content), string(utf8.RuneError))
	v := contentView{Source: src}
	if len(src) > render.MaxBytes {
		v.Source, v.Cut = src[:render.MaxBytes], true
		for !utf8.ValidString(v.Source) {
			v.Source = v.Source[:len(v.Source)-1]
		}
	}
	fragment, err := render.Render("", filePath, []byte(src), links, title)
	if err != nil {
		v.Refusal = "This file is not shown as a page: " + strings.TrimRight(err.Error(), ".") + "."
		return v
	}
	v.Body = template.HTML(fragment) // the artifact render leaves out raw HTML, script and inline style
	return v
}
