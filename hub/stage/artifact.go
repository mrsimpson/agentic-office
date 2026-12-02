package stage

import (
	"bytes"
	"context"
	"html"
	"path"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	archivev1 "github.com/mrsimpson/agentic-office/hub/archive/api"
	slidesrender "github.com/mrsimpson/agentic-office/hub/slides/render"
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

// paperCSS styles the document inside its sandboxed frame.
const paperCSS = `body{font:16px/1.6 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;color:#151a21;background:#fff;margin:0;padding:1.6rem 2rem;max-width:60rem}
h1,h2,h3{line-height:1.25;letter-spacing:-.01em}h1{font-size:1.8rem}h2{font-size:1.4rem}code,pre{font-family:ui-monospace,Menlo,Consolas,monospace;background:#f2f4f8;border-radius:6px}
code{padding:.1em .3em}pre{padding:.8rem 1rem;overflow:auto;white-space:pre-wrap}pre code{padding:0;background:none}blockquote{margin-left:0;padding-left:1rem;border-left:3px solid #c5cbd6;color:#4a5361}
table{border-collapse:collapse}td,th{border:1px solid #d5dae3;padding:.3rem .6rem}
@media (prefers-color-scheme:dark){body{color:#ececec;background:#101012}code,pre{background:#1c1c20}blockquote{border-color:#3a3a40;color:#a0a0a8}td,th{border-color:#2e2e34}}`

// markdown renders Markdown without raw HTML: what an author writes cannot become markup.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// slidesDir is the directory of the slide decks. A Markdown file in it is a deck.
const slidesDir = "slides/"

// loadFile loads a Markdown or YAML file of the archive and renders it as an HTML document for a
// sandboxed frame. A schema decides the rendering later (dec-artifacts); a Markdown file, such as
// a note, is shown as text with formatting without its front matter, and a YAML file as it is.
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
	data := res.GetFile().GetContent()
	var body string
	css := paperCSS
	switch {
	case strings.HasPrefix(p, slidesDir) && path.Ext(p) == ".md":
		// A slide deck: the slides part renders its fragment (if-slides-render).
		av.Kind = "slides"
		fragment, err := slidesrender.Fragment(p, data)
		if err != nil {
			av.Note = "The stage cannot show the deck " + p + ": " + err.Error()
			return av
		}
		body, css = fragment, slidesrender.CSS
	case path.Ext(p) == ".md":
		av.Kind = "document"
		var b bytes.Buffer
		if err := markdown.Convert(withoutFrontMatter(data), &b); err != nil {
			av.Note = "The artifact " + p + " could not be rendered."
			return av
		}
		body = b.String()
	default:
		av.Kind = "data"
		body = "<pre>" + html.EscapeString(strings.TrimRight(string(data), "\n")) + "</pre>"
	}
	av.MediaType = "text/html"
	av.Content = "<!DOCTYPE html><html><head><meta charset=\"utf-8\"><style>" + css + "</style></head><body>" + body + "</body></html>"
	return av
}

// withoutFrontMatter returns a Markdown file without its YAML front matter: the text between a
// first line "---" and the next line "---". A file without such a block stays as it is.
func withoutFrontMatter(data []byte) []byte {
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		rest, ok = bytes.CutPrefix(data, []byte("---\r\n"))
	}
	if !ok {
		return data
	}
	for len(rest) > 0 {
		line, next, _ := bytes.Cut(rest, []byte("\n"))
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			return next
		}
		rest = next
	}
	return data
}
