package stage

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"

	"github.com/mrsimpson/agentic-office/hub/stage/web"
)

// PreviewPage is one rendered fixture page of the stage (see Preview).
type PreviewPage struct {
	// Name is the file name of the page, for example "stage-live.html".
	Name string
	// Title says what the fixture shows.
	Title string
	// Path is the address that the real page has, or "" for a page that has none.
	Path string
	// HTML is the page.
	HTML []byte
}

// Preview renders every fixture page of the stage with the templates t, through the code of the
// real stage: the same view, the same region templates and the same page. It is the data of the
// dev preview of office-hub (see the subcommand preview); no stream, session or token is involved.
// It returns every page that rendered and, with them, one error that lists every page that did not.
func Preview(t *web.Templates) ([]PreviewPage, error) {
	var pages []PreviewPage
	var errs []error
	for _, f := range previewSessions() {
		regions := map[string]template.HTML{}
		failed := false
		for _, r := range web.Regions {
			html, err := f.view.renderRegion(t.Regions, r)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: region %s: %w", f.name, r, err))
				failed = true
				continue
			}
			regions[r] = template.HTML(html) // rendered by html/template above
		}
		if failed {
			continue
		}
		// The page has no script: it needs the event stream, which the preview does not have.
		var b bytes.Buffer
		p := pageData{session: f.session, token: "preview", portal: f.portal, regions: regions}
		if f.me != "" {
			// A page with an identity has a message box and no token in its addresses.
			p.token, p.me, p.guest, p.csrf = "", f.me, f.guest, "preview"
		}
		if err := executePage(&b, t.Page, p); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.name, err))
			continue
		}
		pages = append(pages, PreviewPage{Name: f.name, Title: f.title, Path: web.PathPrefix + f.session, HTML: b.Bytes()})
	}
	for _, f := range previewErrors() {
		var b bytes.Buffer
		if err := t.ErrorPage.Execute(&b, map[string]any{"Title": f.heading, "Message": f.message, "Status": f.status}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.name, err))
			continue
		}
		pages = append(pages, PreviewPage{Name: f.name, Title: f.title, HTML: b.Bytes()})
	}
	// The guest page of an invitation link: the form for the name, and the waiting room (without
	// its script, which needs the wait stream).
	for _, f := range []struct {
		name, title string
		data        map[string]any
	}{
		{"guest-name.html", "Guest page: the guest gives a name", map[string]any{"Session": "supplier-call",
			"Action": web.GuestPath("supplier-call"), "Code": "preview", "Name": "", "Error": ""}},
		{"guest-waiting.html", "Guest page: the waiting room", map[string]any{"Session": "supplier-call",
			"Wait": web.GuestPath("supplier-call") + "/wait", "Enter": web.GuestPath("supplier-call") + "/enter", "Prompt": web.AgentPromptWaiting, "Script": template.JS("")}},
	} {
		var b bytes.Buffer
		if err := t.GuestPage.Execute(&b, f.data); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.name, err))
			continue
		}
		pages = append(pages, PreviewPage{Name: f.name, Title: f.title, Path: web.GuestPath("supplier-call"), HTML: b.Bytes()})
	}
	return pages, errors.Join(errs...)
}
