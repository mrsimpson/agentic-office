// Package render is the interface Records render (if-records-render in
// docs/architecture/05-building-blocks.arc42.md). It renders the files of the types of this part for
// the artifact render (if-artifact-render, dec-artifact-rendering): an HTML fragment and the style
// rules of its classes.
//
// The rules:
//
//   - Only a file that the check of the records accepts for the schema is rendered. The answer for
//     another file is an error with the reasons.
//   - The fragment is one element of the class "record" and of the class "record-<type>" (decision,
//     minutes or note). It shows who wrote the record and when, then its text.
//   - The text of a record, and the context and consequences of a decision, are Markdown. They are
//     rendered by the documents part (if-documents-render), so a record looks like a document and
//     its links follow the same rules.
//   - A decision with a title shows it as a heading, unless it repeats the title of the page.
//     A decision shows the decisions it replaces and the decisions that replace it, as far as the
//     file names them.
//   - A stub, the placeholder of a record that waits for the release of its session, shows one
//     sentence and no fields.
//   - Every value that an author wrote is escaped; the fragment has no inline style and no script.
//
// The signatures use only types that Go has built in.
package render

import (
	"fmt"
	"html/template"
	"strings"

	documents "github.com/mrsimpson/agentic-office/hub/documents/render"
	"github.com/mrsimpson/agentic-office/hub/records/check"
)

// CSS is the style sheet of the fragment of a record. The text of a record is a document; its
// rules come with the documents part.
const CSS = `.record{max-inline-size:46rem}
.record .record-meta{margin:0 0 1rem;font-size:.9rem;color:var(--db-adaptive-on-bg-basic-emphasis-80-default)}
.record .record-title{font-family:var(--db-font-family-head);font-size:1.4rem;line-height:1.25;margin:0 0 .8rem}
.record .record-part{margin-block-start:1.4rem}
.record .record-part>h3{font-family:var(--db-font-family-head);font-size:1.05rem;margin:0 0 .4rem}
.record .record-tags{display:flex;flex-wrap:wrap;gap:.4rem;margin:1rem 0 0;padding:0;list-style:none}
.record .record-tags li{border:1px solid var(--db-adaptive-on-bg-basic-emphasis-60-default);border-radius:var(--db-border-radius-sm);padding:.1rem .5rem;font-size:.85rem}
.record .record-stub{font-style:italic}`

var page = template.Must(template.New("record").Parse(`<article class="record record-{{.Type}}">
{{if .Stub}}<p class="record-stub">{{.Stub}}</p>
{{else}}<p class="record-meta">{{.Label}}{{with .Author}} · by {{.}}{{end}}{{with .Time}} · {{.}}{{end}}{{with .Original}} · original time {{.}}{{end}}</p>
{{with .Title}}<h2 class="record-title">{{.}}</h2>
{{end}}{{.Text}}{{with .Context}}<section class="record-part"><h3>Context</h3>
{{.}}</section>
{{end}}{{with .Consequences}}<section class="record-part"><h3>Consequences</h3>
{{.}}</section>
{{end}}{{with .Replaces}}<p class="record-meta">Replaces {{.}}</p>
{{end}}{{with .Tags}}<ul class="record-tags">{{range .}}<li>{{.}}</li>{{end}}</ul>
{{end}}{{end}}</article>
`))

type view struct {
	Type, Label, Author, Time, Title, Stub, Replaces string
	Original                                         string // original_time of a record of an imported session
	Text, Context, Consequences                      template.HTML
	Tags                                             []string
}

// types names the record types by schema.
var types = map[string]string{check.SchemaDecision: "decision", check.SchemaMinutes: "minutes", check.SchemaNote: "note"}

// Render renders the record at filePath with the given content as an HTML fragment. schema is the
// schema that the file names. links maps the path of a link target to its address, and title is
// the title of the page that shows the record.
func Render(schema, filePath string, content []byte, links map[string]string, title string) (string, error) {
	typ, ok := types[schema]
	if !ok {
		return "", fmt.Errorf("the schema %q is not a schema of the records", schema)
	}
	if reasons := check.Validate(schema, filePath, content); len(reasons) > 0 {
		return "", fmt.Errorf("the record is not valid: %s", strings.Join(reasons, "; "))
	}
	v := view{Type: typ}
	if check.IsStub(schema, content) {
		v.Stub = "This " + typ + " waits for the release of its session."
		return execute(v)
	}
	fields, reason := check.Fields(schema, content)
	if reason != "" {
		return "", fmt.Errorf("the record cannot be read: %s", reason)
	}
	v.Label = strings.ToUpper(typ[:1]) + typ[1:]
	if id, ok := number(fields["id"]); ok {
		v.Label += fmt.Sprintf(" %d", id)
	}
	v.Author, v.Time, v.Original = text(fields["author_participant_id"]), text(fields["time"]), text(fields["original_time"])
	if t := text(fields["title"]); t != "" && strings.TrimSpace(t) != strings.TrimSpace(title) {
		v.Title = t
	}
	var err error
	if v.Text, err = markdown(filePath, text(fields[check.TextKey]), links, title); err != nil {
		return "", err
	}
	if v.Context, err = markdown(filePath, text(fields["context"]), links, ""); err != nil {
		return "", err
	}
	if v.Consequences, err = markdown(filePath, text(fields["consequences"]), links, ""); err != nil {
		return "", err
	}
	v.Replaces = ids(fields["supersedes"])
	if tags, ok := fields["tags"].([]any); ok {
		for _, t := range tags {
			v.Tags = append(v.Tags, text(t))
		}
	}
	return execute(v)
}

func execute(v view) (string, error) {
	var b strings.Builder
	if err := page.Execute(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

// markdown renders the text of a record as a document. An empty text is empty.
func markdown(filePath, s string, links map[string]string, title string) (template.HTML, error) {
	if strings.TrimSpace(s) == "" {
		return "", nil
	}
	out, err := documents.Fragment(filePath, []byte(s), links, title)
	return template.HTML(out), err // the documents part leaves out raw HTML and unsafe links
}

func text(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	}
	return fmt.Sprint(v)
}

func number(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

// ids names the decisions of a list of IDs, for example "decision 2, decision 5".
func ids(v any) string {
	list, _ := v.([]any)
	var out []string
	for _, e := range list {
		if n, ok := number(e); ok {
			out = append(out, fmt.Sprintf("decision %d", n))
		}
	}
	return strings.Join(out, ", ")
}
