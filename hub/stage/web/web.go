// Package web is the stage view (if-stage-web): the web page of one session that a browser opens
// with a stage link, and its event stream.
//
// Addresses:
//
//	GET /stage/<escaped session>?code=<code>           the entry of a stage link with an identity:
//	                                                   swaps the code for a cookie (CookieName) and
//	                                                   redirects to the page; the code works once
//	GET /stage/<escaped session>                       the page
//	GET /stage/<escaped session>/events                server-sent events for the page
//	GET /stage/<escaped session>/artifact?path=<path>  the artifact region for one artifact of the
//	                                                   session, for the own focus of a browser
//	GET /guest/<escaped session>?code=<code>           the address of an invitation link: a form
//	                                                   where the guest gives a name
//	POST /guest/<escaped session>                      the form (fields code, name): swaps the code
//	                                                   for a guest token in a cookie
//	                                                   (GuestCookieName) and redirects to the page
//	GET /guest/<escaped session>                       the waiting room of the guest
//	GET /guest/<escaped session>/wait                  server-sent events "state": waiting, admitted,
//	                                                   sent-away, removed, ended or refused
//	GET /guest/<escaped session>/enter                 for an admitted guest: redirects to the stage
//	                                                   with a stage link of the guest
//	POST /guest/<escaped session>/client-code          for an admitted guest: JSON {"command",
//	                                                   "prompt"}: the command that joins with the
//	                                                   client, and the prompt for a coding agent
//	                                                   that holds the same command; needs the
//	                                                   header StageHeader
//	POST /stage/<escaped session>/say                  a typed remark of the participant of the
//	                                                   page (form fields text, id, csrf); only with
//	                                                   the cookie of a link with an identity
//	GET /stage/assets/<name>                           a style sheet of the page (Assets); no token
//	GET /stage/assets/theme/<hash>/theme.css           the style sheet of a theme (ThemePath); no token
//	GET /stage/assets/theme/<hash>/fonts/<file>.woff2  a font file of a theme; no token
//
// The page, the stream and the artifact take the token of the link from the cookie. A read-only
// link has no cookie: its token is the parameter token of every address, and its page has no
// message box.
//
// A page with an identity (dec-stage-input) has a message box: the form #say with the field
// #say-text. The script sends it to the say address with a command ID that it creates, so a
// repeated send has no extra effect. The answer is 204, or an error status with a plain message
// that the page shows. A read-only page has no form, no field and no submit button.
//
// The page has regions (Regions). Every event of the stream is named after a region and carries
// the inner HTML of that region; the one inline script (Script) only replaces the region. An
// event "end" ends the stream. The page links three style sheets of its own origin (Assets): the
// base of the design system, the style sheet of the artifact render and the page. Between them it links the style sheet of the theme
// (dec-tenant-theme) of the tenant of the stage link, if the tenant has one, and it
// shows the display name of the tenant. The address of a theme holds a hash of its content and
// neither a token nor a tenant ID, so it does not tell that a tenant exists. Its
// Content-Security-Policy (PageCSP) allows style sheets of the same origin only (artifacts are fragments in
// the page and use the style sheet of the artifact render), fonts of the same origin, the inline script by its hash
// and the event stream of the same origin. An error page (ErrorPage, ErrorCSP) shows no session
// data.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"strings"

	"github.com/mrsimpson/agentic-office/hub/artifacts/render"
)

// PathPrefix is where the stage is mounted. Identity creates links <public-url>/stage/<session>.
const PathPrefix = "/stage/"

// SessionPath returns the address of the page of a session. Its event stream, its artifacts and
// its typed remarks lie below it.
func SessionPath(session string) string { return PathPrefix + url.PathEscape(session) }

// GuestPrefix is where the stage answers invitation links (dec-guest-access): Identity creates
// links <public-url>/guest/<session>?code=<code>.
const GuestPrefix = "/guest/"

// GuestPath returns the address of the guest page of a session. Its wait stream (/wait), its way
// on to the stage (/enter) and its client code (/client-code) lie below it.
func GuestPath(session string) string { return GuestPrefix + url.PathEscape(session) }

// GuestCookieName returns the name of the cookie that holds the guest token of a session. The
// stage sets it below GuestPrefix, HttpOnly, when it swaps the code of an invitation; the page
// cannot read it.
func GuestCookieName(session string) string {
	sum := sha256.Sum256([]byte(session))
	return "office_guest_" + hex.EncodeToString(sum[:8])
}

// DocsSite is the address of the documentation site. The guest page names its index for agents
// (DocsSite + "/llms.txt") in the prompt that a guest gives to a coding agent. It is the only place
// of the hub that holds the address; the build of the site has it in docs/site/site-config.mjs.
const DocsSite = "https://mrsimpson.github.io/agentic-office"

// agentPrompt starts the prompt that a guest gives to a coding agent, in the waiting room and after
// the admission: the agent prepares the computer with the guide for guests of the site.
const agentPrompt = "Prepare this computer to join an agentic-office meeting as a guest. Read " + DocsSite +
	"/llms.txt and follow the guide for guests."

// AgentPromptWaiting is the prompt of the waiting room. The guest is not admitted yet, so there is
// no command and no code: the agent prepares the computer and stops.
const AgentPromptWaiting = agentPrompt + " Stop before you join: I will give you a command after the host admits me."

// AgentPromptAdmitted returns the prompt of an admitted guest: the same preparation, and the one
// command with the client code. command is the command as the page shows it on its own, so the two
// blocks of the page cannot differ.
func AgentPromptAdmitted(command string) string {
	return agentPrompt + " The host admitted me. Run exactly this command, with my microphone: " + command
}

// StageHeader is the request header that the scripts of the pages send with every POST that acts
// for a guest. Another site cannot send it, so such a request comes from a page of the stage.
const StageHeader = "X-Office-Stage"

// CookieName returns the name of the cookie that holds the token of a stage link with an identity
// for a session (dec-stage-input). The stage sets it below PathPrefix, HttpOnly, when it swaps the
// code of the link; the page cannot read it. The name holds a hash of the session ID, so a browser
// keeps the stages of several sessions apart.
func CookieName(session string) string {
	sum := sha256.Sum256([]byte(session))
	return "office_stage_" + hex.EncodeToString(sum[:8])
}

// AssetPrefix is where the static files of the page are served. They need no token: they hold no
// session data.
const AssetPrefix = PathPrefix + "assets/"

// Asset is a static file that the page links: a style sheet, or the notice of the third-party
// licences that the base style sheet needs.
type Asset struct {
	// Name is the last part of the address. A style sheet has a hash of its content in its name, so
	// a changed file has a new address and a browser never uses a stale copy.
	Name string
	// Type is the media type of the answer.
	Type string
	// Body is the content.
	Body []byte
	// Immutable says that the name carries a hash of the content, so the file may be cached for ever.
	Immutable bool
}

// Path returns the address of the asset.
func (a Asset) Path() string { return AssetPrefix + a.Name }

// ThemePrefix is where the themes are served: <ThemePrefix><hash>/theme.css and
// <ThemePrefix><hash>/fonts/<file>.woff2.
const ThemePrefix = AssetPrefix + "theme/"

// ThemePath returns the address of the style sheet of the theme with this hash.
func ThemePath(hash string) string { return ThemePrefix + hash + "/theme.css" }

// ThemeFontPrefix returns the address that a font file of the theme with this hash is served
// below; the style sheet of the theme names its fonts there.
func ThemeFontPrefix(hash string) string { return ThemePrefix + hash + "/fonts/" }

// ThemeHashOK reports whether s has the form of the hash of a theme: 32 lowercase hex digits.
func ThemeHashOK(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ThemeFontOK reports whether s is the name of a font file of a theme: "<name>.woff2" with a name
// of 1 to 64 letters, digits, "_" or "-" that starts with a letter or a digit.
func ThemeFontOK(s string) bool {
	name, ok := strings.CutSuffix(s, ".woff2")
	if !ok || name == "" || len(name) > 64 {
		return false
	}
	for i, c := range name {
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || (c != '_' && c != '-')) {
			return false
		}
	}
	return true
}

// Regions are the regions of the page. Each region is an element with this ID. Every event of the
// event stream is named after one and carries its inner HTML; the stream sends a region again only
// when its HTML changed.
var Regions = []string{"status", "origin", "participants", "artifacts", "artifact", "artifactlog", "needs", "bots", "utterances"}

//go:embed embed/*
var files embed.FS

// SourceDir is the directory of the embedded files in a checkout of the repository. The preview
// reads the files from there, so a change shows without a new build.
const SourceDir = "hub/stage/web/embed"

// Templates are the templates and the script of the page, parsed from a set of files.
type Templates struct {
	// Page is the page of a session with every region. Fields: Session, Events (the address of
	// the event stream), Artifact, Portal, Regions (the inner HTML of every region, by name),
	// Script, and optional Theme (the address of the style sheet of a theme) and TenantName.
	Page *template.Template
	// ErrorPage is the page for a missing, unknown, expired or wrong token. Fields: Title,
	// Message and Status.
	ErrorPage *template.Template
	// Regions renders the inner HTML of each region (one template per name in Regions).
	Regions *template.Template
	// Script is the one inline script of the page.
	Script string
	// GuestPage is the page of an invitation link. With Code it is the form where the guest gives a
	// name (fields Session, Action, Code, Name, Error); without, it is the waiting room (fields
	// Session, Wait, Enter, Prompt, Script). GuestScript is the one inline script of the waiting room.
	GuestPage   *template.Template
	GuestScript string
	// Assets are the static files of the page, served at AssetPrefix.
	Assets []Asset
}

// Asset returns the asset with this name (the last part of its address).
func (t *Templates) Asset(name string) (Asset, bool) {
	for _, a := range t.Assets {
		if a.Name == name {
			return a, true
		}
	}
	return Asset{}, false
}

// styleSheets are the style sheets of the page, in the order in which the page links them: the
// base of the design system first, then the page, which may override the base.
var styleSheets = []string{"base.css", "stage.css"}

// Load parses the files page.html, error.html, regions.html and script.js in fsys and reads the
// style sheets (base.css, stage.css) and third-party-notices.txt as assets. The files of the
// package are the files in embed/; the preview loads them from disk.
func Load(fsys fs.FS) (*Templates, error) {
	read := func(name string) (string, error) {
		b, err := fs.ReadFile(fsys, name)
		return string(b), err
	}
	t := &Templates{}
	paths := map[string]string{} // source file name -> address
	for _, file := range styleSheets {
		body, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		a := Asset{Name: strings.TrimSuffix(file, ".css") + "-" + hex.EncodeToString(sum[:6]) + ".css",
			Type: "text/css; charset=utf-8", Body: body, Immutable: true}
		t.Assets = append(t.Assets, a)
		paths[file] = a.Path()
	}
	// The style rules of the artifact fragments come from the artifact render, not from a file.
	sheet := []byte(render.CSS())
	sheetSum := sha256.Sum256(sheet)
	art := Asset{Name: "artifact-" + hex.EncodeToString(sheetSum[:6]) + ".css", Type: "text/css; charset=utf-8", Body: sheet, Immutable: true}
	t.Assets = append(t.Assets, art)
	paths["artifact.css"] = art.Path()
	notice, err := fs.ReadFile(fsys, "third-party-notices.txt")
	if err != nil {
		return nil, err
	}
	t.Assets = append(t.Assets, Asset{Name: "third-party-notices.txt", Type: "text/plain; charset=utf-8", Body: notice})
	funcs := template.FuncMap{"asset": func(file string) (string, error) {
		if p, ok := paths[file]; ok {
			return p, nil
		}
		return "", fmt.Errorf("no style sheet %q", file)
	}}
	parse := func(name string, funcs template.FuncMap) (*template.Template, error) {
		text, err := read(name)
		if err != nil {
			return nil, err
		}
		return template.New(strings.TrimSuffix(name, ".html")).Funcs(funcs).Parse(text)
	}
	if t.Page, err = parse("page.html", funcs); err != nil {
		return nil, err
	}
	if t.ErrorPage, err = parse("error.html", funcs); err != nil {
		return nil, err
	}
	if t.Regions, err = parse("regions.html", nil); err != nil {
		return nil, err
	}
	if t.Script, err = read("script.js"); err != nil {
		return nil, err
	}
	if t.GuestPage, err = parse("guest.html", funcs); err != nil {
		return nil, err
	}
	if t.GuestScript, err = read("guest.js"); err != nil {
		return nil, err
	}
	return t, nil
}

// Embedded returns the templates and the script that are compiled into the program.
func Embedded() *Templates { return embedded }

// embedded are the templates compiled into the program. The files are part of the package, so a
// failure to load them is a programming error.
var embedded = func() *Templates {
	sub, err := fs.Sub(files, "embed")
	if err != nil {
		panic(err)
	}
	t, err := Load(sub)
	if err != nil {
		panic(err)
	}
	return t
}()

// ErrorPage is the page for a missing, unknown, expired or wrong token. It shows no session
// data. Fields: Title, Message and Status.
var ErrorPage = embedded.ErrorPage

// Script opens the event stream and replaces each region with the HTML the server rendered. The
// messages are a scroll box: they follow new utterances while the reader is at its end; a reader
// who scrolled up keeps the place and gets a button that jumps to the end. A run of spoken
// sentences opens and closes on a click; the page remembers which runs are open.
//
// A click on a tab sets the own focus of this browser: the page fetches that artifact from the
// artifact address and shows it instead of the shared focus, which it keeps for later. Nothing
// changes for anyone else. While the own focus is set, the tab of the shared focus pulses after
// each change of the shared focus. A click on the tab of the shared focus follows the session again.
var Script = embedded.Script

var scriptHash = func() string {
	h := sha256.Sum256([]byte(Script))
	return "'sha256-" + base64.StdEncoding.EncodeToString(h[:]) + "'"
}()

// Page is the page of a session with every region. Fields: Session, Events (the address of the
// event stream), Regions (the inner HTML of every region, by name), Script, and optional Theme
// and TenantName.
var Page = embedded.Page

// PageCSP is the Content-Security-Policy of the page. Style sheets and fonts come from the same
// origin (the fonts of a theme); the inline styles stay because the artifacts that the page shows
// in a frame bring their own style blocks (a frame with srcdoc takes the policy of the page).
var PageCSP = "default-src 'none'; style-src 'self'; font-src 'self'; script-src " + scriptHash +
	"; connect-src 'self'; base-uri 'none'; form-action 'none'"

// GuestPage is the page of an invitation link, and GuestScript the script of its waiting room.
var (
	GuestPage   = embedded.GuestPage
	GuestScript = embedded.GuestScript
)

// GuestCSP is the Content-Security-Policy of the guest page: its form posts to the same origin,
// and its script, allowed by its hash, reads the wait stream of the same origin.
var GuestCSP = func() string {
	h := sha256.Sum256([]byte(GuestScript))
	return "default-src 'none'; style-src 'self'; font-src 'self'; script-src 'sha256-" +
		base64.StdEncoding.EncodeToString(h[:]) + "'; connect-src 'self'; base-uri 'none'; form-action 'self'"
}()

// ErrorCSP is the Content-Security-Policy of the error page.
const ErrorCSP = "default-src 'none'; style-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'"

// Assets are the static files of the page that are compiled into the program.
var Assets = embedded.Assets

// RegionTemplates render the inner HTML of each region (one template per name in Regions) from
// the view of a session.
var RegionTemplates = embedded.Regions
