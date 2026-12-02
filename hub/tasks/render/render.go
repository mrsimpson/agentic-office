// Package render is the interface Tasks render (if-tasks-render in
// docs/architecture/05-building-blocks.arc42.md). It renders the files of the types of this part for
// the artifact render (if-artifact-render, dec-artifact-rendering): an HTML fragment and the style
// rules of its classes.
//
// The rules:
//
//   - Only a file that the check of the tasks accepts is rendered. The answer for another file is
//     an error with the reasons.
//   - The fragment is one element of the class "task". It shows the title, the status, the
//     assignee and the author, the session, and the description.
//   - The description is plain text: line breaks stay, and no markup is read from it.
//   - Every value is escaped by html/template; the fragment has no inline style and no script.
//
// The signatures use only types that Go has built in.
package render

import (
	"fmt"
	"html/template"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/mrsimpson/agentic-office/hub/tasks/check"
)

// CSS is the style sheet of the fragment of a task.
const CSS = `.task{max-inline-size:46rem}
.task .task-title{font-family:var(--db-font-family-head);font-size:1.4rem;line-height:1.25;margin:0 0 .8rem}
.task .task-facts{display:grid;grid-template-columns:max-content 1fr;gap:.25rem 1rem;margin:0 0 1rem;font-size:.95rem}
.task .task-facts dt{color:var(--db-adaptive-on-bg-basic-emphasis-80-default)}
.task .task-facts dd{margin:0;overflow-wrap:anywhere}
.task .task-description{white-space:pre-wrap;overflow-wrap:anywhere;margin:0}`

var page = template.Must(template.New("task").Parse(`<article class="task">
{{with .Title}}<h2 class="task-title">{{.}}</h2>
{{end}}<dl class="task-facts">{{range .Facts}}<dt>{{.Name}}</dt><dd>{{.Value}}</dd>{{end}}</dl>
{{with .Description}}<p class="task-description">{{.}}</p>
{{end}}</article>
`))

type fact struct{ Name, Value string }

type view struct {
	Title, Description string
	Facts              []fact
}

// task holds the fields of a task file that the fragment shows.
type task struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Status      string `yaml:"status"`
	Assignee    string `yaml:"assignee_participant_id"`
	Author      string `yaml:"author_participant_id"`
	Session     string `yaml:"session_id"`
	Updated     string `yaml:"update_time"`
}

// Render renders the task at filePath with the given content as an HTML fragment. The task has no
// links, so links is not used; title is the title of the page that shows the task and is left out
// of the fragment when the task has the same title.
func Render(schema, filePath string, content []byte, links map[string]string, title string) (string, error) {
	if reasons := check.Validate(schema, filePath, content); len(reasons) > 0 {
		return "", fmt.Errorf("the task is not valid: %s", strings.Join(reasons, "; "))
	}
	var t task
	if err := yaml.Unmarshal(content, &t); err != nil {
		return "", fmt.Errorf("the task cannot be read: %v", err)
	}
	v := view{Description: strings.TrimSpace(t.Description)}
	if strings.TrimSpace(t.Title) != strings.TrimSpace(title) {
		v.Title = strings.TrimSpace(t.Title)
	}
	for _, f := range []fact{
		{"Status", strings.ToLower(strings.TrimPrefix(t.Status, "TASK_STATUS_"))},
		{"Assignee", t.Assignee},
		{"Author", t.Author},
		{"Session", t.Session},
		{"Updated", t.Updated},
	} {
		if f.Value != "" {
			v.Facts = append(v.Facts, f)
		}
	}
	var b strings.Builder
	if err := page.Execute(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}
