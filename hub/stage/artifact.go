package stage

import (
	"context"
	"html/template"

	"connectrpc.com/connect/v2"

	archivev1 "github.com/mrsimpson/agentic-office/hub/archive/api"
	"github.com/mrsimpson/agentic-office/hub/artifacts/render"
)

// Artifacts reads artifacts from the archive in-process (if-archive-read), as the stage of a
// session sees them: a staged file of that session from the staging area, everything else from the
// artifact repository, where a staged file of another session is its stub. archive.ReadService
// implements it. The stage reads only paths that the log of its own session names.
type Artifacts interface {
	Load(ctx context.Context, session string, req *archivev1.ReadFileRequest) (*archivev1.ReadFileResponse, error)
	// Staged lists the files that the staging area of the session holds. The stage shows them as
	// artifacts of its session, whether the log names them or not.
	Staged(ctx context.Context, session string) ([]*archivev1.FileInfo, error)
}

// loadFile loads a file of the archive and renders it as an HTML fragment through the artifact
// render (if-artifact-render, dec-artifact-rendering). The render decides by the schema of the
// file how it looks; a file above its display limit, or one that its part refuses, shows as a
// note with the reason.
//
// For a guest, a file that does not come from the staging area of the session shows as a
// placeholder (dec-guest-access).
func loadFile(ctx context.Context, session, p string, files Artifacts, guest bool) artifactView {
	av := artifactView{ID: p, Kind: "file"}
	if files == nil {
		av.Note = "The stage cannot read the archive."
		return av
	}
	res, err := files.Load(ctx, session, &archivev1.ReadFileRequest{Path: p})
	switch {
	case connect.CodeOf(err) == connect.CodeNotFound:
		av.Note = "There is no artifact " + p + "."
		return av
	case connect.CodeOf(err) == connect.CodeInvalidArgument:
		av.Note = "The stage cannot show the artifact " + p + "."
		return av
	case err != nil:
		av.Note = "The artifact " + p + " could not be loaded."
		return av
	}
	if guest && !res.GetFile().GetStaged() {
		return guestPlaceholder(p)
	}
	// The artifact render turns the file into a fragment (if-artifact-render); the page puts it
	// into its own markup, with the style sheet of the render. A stage has no wiki, so no link
	// leads to another artifact.
	fragment, err := render.Render("", p, res.GetFile().GetContent(), nil, "")
	if err != nil {
		av.Note = "The stage cannot show the artifact " + p + ": " + err.Error()
		return av
	}
	av.Content = template.HTML(fragment) // the artifact render leaves out script, inline style and raw HTML
	return av
}
