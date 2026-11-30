package tenant

import (
	"embed"
	"fmt"
	"sort"

	"github.com/mrsimpson/agentic-office/hub/tenant/check"
)

// The agent templates that the hub ships (dec-agent-templates): definitions of the schema
// office.agent.v1 that a tenant admin assigns to a tenant when they create a team agent. The hub
// copies the text into the repository of the tenant, so the tenant owns the copy and changes it
// with Git like any other definition. A hub that holds a template that does not pass the check of
// the schema does not start.

//go:embed templates/*.yaml
var templateFiles embed.FS

// agentTemplate is a shipped definition with what a tenant admin sees before they choose it.
type agentTemplate struct {
	name        string
	displayName string
	summary     string
	definition  []byte
}

// templateInfo holds what is not in the definition itself: the display name and the summary.
var templateInfo = map[string]struct{ displayName, summary string }{
	"note-taker": {"Note taker", "Captures a meeting: minutes, decisions, tasks and literature notes."},
	"archivist":  {"Archivist", "Looks up the wiki, earlier minutes and decisions during a meeting."},
	"curator":    {"Curator", "Keeps the wiki: ingests released sources, links and lints pages. Runs outside a meeting."},
}

// loadTemplates reads and checks the shipped templates, ordered by name.
func loadTemplates() ([]agentTemplate, error) {
	var out []agentTemplate
	for name, info := range templateInfo {
		data, err := templateFiles.ReadFile("templates/" + name + ".yaml")
		if err != nil {
			return nil, fmt.Errorf("agent template %s: %w", name, err)
		}
		if reasons := check.Validate(check.Schema, check.FilePath(name), data); len(reasons) > 0 {
			return nil, fmt.Errorf("agent template %s is not valid: %v", name, reasons)
		}
		out = append(out, agentTemplate{name: name, displayName: info.displayName, summary: info.summary, definition: data})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out, nil
}
