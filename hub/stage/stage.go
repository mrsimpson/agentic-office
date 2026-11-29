package stage

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mrsimpson/agentic-office/hub/stage/web"

	"connectrpc.com/connect/v2"

	"github.com/mrsimpson/agentic-office/hub/archive/watch"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	sessionactivityv1 "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	"github.com/mrsimpson/agentic-office/hub/session/activityapi/sessionactivityv1connect"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
	"github.com/mrsimpson/agentic-office/hub/session/streamapi/sessionstreamv1connect"
	slidesv1 "github.com/mrsimpson/agentic-office/hub/slides/api"
	"github.com/mrsimpson/agentic-office/hub/tenant/theme"
)

// Slides loads decks in-process (if-slides-api), as the stage of a session sees them: a staged
// deck of that session with its content, a staged deck of another session as its stub.
// slides.Service implements it.
type Slides interface {
	Load(ctx context.Context, session, id string) (*slidesv1.Deck, error)
}

// StageLink is what the stage learns from a stage link token.
type StageLink struct {
	// SessionID is the session of the link.
	SessionID string
	// TenantID is the tenant of the link. The page shows its theme and its display name.
	TenantID string
	// Slides loads the shown decks of the tenant of the link (artifact IDs "slides/<n>"). Nil
	// means the stage shows a note instead.
	Slides Slides
	// Artifacts reads the artifacts of the tenant of the link by their path (if-archive-read). Nil
	// means the stage shows a note instead.
	Artifacts Artifacts
	// Staging reports the changes of the staging repository of the tenant (if-archive-watch). The
	// stage reads the staged files of its session again after each report. Nil means the stage
	// reads them once, when the page opens.
	Staging watch.Watcher
}

// Options configure a Handler.
type Options struct {
	// Session is a transport to the session service behind the token check, for example
	// connectinprocess.New on the server of office-hub. The stage subscribes through it with
	// the token of the link, so it has exactly the rights of the link.
	Session connect.Transport
	// StageSession returns the session and the slide decks of a stage link token: the link names
	// a tenant, and the decks are the decks of this tenant. It returns a link with an empty
	// SessionID for a valid token that is not a stage link, and an error for an unknown, expired
	// or revoked token.
	StageSession func(token string) (StageLink, error)
	// KeepAlive is the interval of comments on an idle event stream. Default 15 seconds.
	KeepAlive time.Duration
	// Themes reads the theme and the display name of a tenant (if-tenant-theme). Nil means the
	// pages have the built-in look only and show no tenant name.
	Themes theme.Reader
}

// Handler serves the stage (if-stage-web).
type Handler struct {
	opts Options
}

// New returns a Handler.
func New(opts Options) *Handler {
	if opts.KeepAlive <= 0 {
		opts.KeepAlive = 15 * time.Second
	}
	return &Handler{opts: opts}
}

// ServeHTTP serves GET <web.AssetPrefix><name> (a style sheet, no token),
// GET <web.ThemePrefix><hash>/theme.css and …/fonts/<file>.woff2 (a theme, no token),
// GET <web.PathPrefix><session>?token=… (the page),
// GET <web.PathPrefix><session>/events?token=… (the event stream) and
// GET <web.PathPrefix><session>/artifact?token=…&path=… (one artifact of the session, for the own
// focus of a browser).
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	// The token is in the URL: never send it on, never cache the page.
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-Content-Type-Options", "nosniff")

	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), web.PathPrefix)
	if !ok {
		h.fail(w, http.StatusNotFound, "Not found", "There is no stage at this address.")
		return
	}
	escaped, sub, _ := strings.Cut(rest, "/")
	// The static files of the page need no token. A session that is called "assets" keeps its
	// event stream and its artifact: those two names are never assets.
	if escaped == "assets" && sub != "" && sub != "events" && sub != "artifact" {
		if themePath, ok := strings.CutPrefix(sub, "theme/"); ok {
			h.theme(w, r, themePath)
			return
		}
		h.asset(w, r, sub)
		return
	}
	sid, err := url.PathUnescape(escaped)
	if err != nil || sid == "" || (sub != "" && sub != "events" && sub != "artifact") {
		h.fail(w, http.StatusNotFound, "Not found", "There is no stage at this address.")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hdr.Set("Allow", "GET, HEAD")
		h.fail(w, http.StatusMethodNotAllowed, "Method not allowed", "The stage only answers GET.")
		return
	}
	token := r.URL.Query().Get("token")
	link, status, title, msg := h.check(token, sid)
	if status != http.StatusOK {
		h.fail(w, status, title, msg)
		return
	}
	switch sub {
	case "events":
		h.events(w, r, sid, token, link)
		return
	case "artifact":
		h.artifact(w, r, sid, token, link)
		return
	}
	h.page(w, r, sid, token, link)
}

// asset answers GET <web.AssetPrefix><name>: a style sheet of the page, or the notice of the
// third-party licences. It needs no token, because it holds no session data. An unknown name
// answers 404 without data.
func (h *Handler) asset(w http.ResponseWriter, r *http.Request, name string) {
	a, ok := web.Embedded().Asset(name)
	if !ok {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	hdr := w.Header()
	hdr.Set("Content-Type", a.Type)
	hdr.Set("Content-Security-Policy", "default-src 'none'")
	if a.Immutable {
		// The name holds a hash of the content, so a changed file has a new address.
		hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		hdr.Set("Cache-Control", "public, max-age=3600")
	}
	hdr.Set("Content-Length", strconv.Itoa(len(a.Body)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(a.Body)
	}
}

// theme answers GET <web.ThemePrefix><rest>: the style sheet of a theme ("<hash>/theme.css") or one
// of its fonts ("<hash>/fonts/<file>.woff2"). It needs no token and names no tenant: the address
// holds a hash of the content. An unknown hash, an unknown file and a name of a wrong form answer
// 404 without data.
func (h *Handler) theme(w http.ResponseWriter, r *http.Request, rest string) {
	hash, file, _ := strings.Cut(rest, "/")
	var t theme.Theme
	ok := h.opts.Themes != nil && web.ThemeHashOK(hash)
	if ok {
		t, ok = h.opts.Themes.ByHash(hash)
	}
	var body []byte
	var typ string
	switch font, isFont := strings.CutPrefix(file, "fonts/"); {
	case !ok:
	case file == "theme.css":
		b, err := t.CSS(web.ThemeFontPrefix(hash))
		if ok = err == nil; ok {
			body, typ = b, "text/css; charset=utf-8"
		}
	case isFont && web.ThemeFontOK(font):
		body, ok = t.FontFile(font)
		typ = "font/woff2"
	default:
		ok = false
	}
	hdr := w.Header()
	hdr.Set("Cache-Control", "no-store")
	if !ok {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hdr.Set("Allow", "GET, HEAD")
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	hdr.Set("Content-Type", typ)
	hdr.Set("Content-Security-Policy", "default-src 'none'")
	// The address holds a hash of the content, so a changed theme has a new address.
	hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	hdr.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(body)
	}
}

// look is what a page shows of the theme: the address of the style sheet of the theme of the
// tenant, or of the default theme (empty if there is none), and the display name of the tenant.
// An empty tenant is a page without a tenant.
func (h *Handler) look(tenantID string) (themeHref, tenantName string) {
	if h.opts.Themes == nil {
		return "", ""
	}
	if tenantID != "" {
		tenantName, _ = h.opts.Themes.TenantName(tenantID)
		if t, ok := h.opts.Themes.ForTenant(tenantID); ok {
			return web.ThemePath(t.Hash), tenantName
		}
	}
	if t, ok := h.opts.Themes.Default(); ok {
		return web.ThemePath(t.Hash), tenantName
	}
	return "", tenantName
}

// check returns http.StatusOK if token is a valid stage link for the session.
func (h *Handler) check(token, sid string) (StageLink, int, string, string) {
	if token == "" {
		return StageLink{}, http.StatusUnauthorized, "No stage link",
			"This address has no token. Ask a participant for the stage link: office stage link."
	}
	if h.opts.StageSession == nil {
		return StageLink{}, http.StatusUnauthorized, "Stage link not valid", "The server cannot check stage links."
	}
	link, err := h.opts.StageSession(token)
	switch {
	case err != nil:
		return StageLink{}, http.StatusUnauthorized, "Stage link not valid",
			"This stage link is unknown or has expired. Ask a participant for a new link: office stage link."
	case link.SessionID == "":
		return StageLink{}, http.StatusForbidden, "Not a stage link",
			"This token is not a stage link. Ask a participant for the stage link: office stage link."
	case link.SessionID != sid:
		return StageLink{}, http.StatusForbidden, "Stage link for another session",
			"This stage link is for another session."
	}
	return link, http.StatusOK, "", ""
}

// fail answers with an error page. It shows no session data and no tenant, so it has the default
// theme.
func (h *Handler) fail(w http.ResponseWriter, status int, title, msg string) {
	href, _ := h.look("")
	w.Header().Set("Content-Security-Policy", web.ErrorCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = web.ErrorPage.Execute(w, map[string]any{"Title": title, "Message": msg, "Status": status, "Theme": href})
}

// page renders the page with an empty view. The event stream fills it.
func (h *Handler) page(w http.ResponseWriter, r *http.Request, sid, token string, link StageLink) {
	themeHref, name := h.look(link.TenantID)
	w.Header().Set("Content-Security-Policy", web.PageCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = executePage(w, web.Page, sid, token, portalLink(r.URL.Query().Get("portal")), themeHref, name, newView().renderAll(), template.JS(web.Script))
}

// executePage writes the page of a session with the HTML of its regions. themeHref is the address
// of the style sheet of a theme and tenantName the display name of the tenant; both may be empty.
func executePage(w io.Writer, page *template.Template, sid, token, portal, themeHref, tenantName string, regions map[string]template.HTML, script template.JS) error {
	q := "?" + url.Values{"token": {token}}.Encode()
	events := web.PathPrefix + url.PathEscape(sid) + "/events" + q
	artifact := web.PathPrefix + url.PathEscape(sid) + "/artifact" + q
	return page.Execute(w, map[string]any{"Session": sid, "Events": events, "Artifact": artifact,
		"Portal": portal, "Theme": themeHref, "TenantName": tenantName, "Regions": regions, "Script": script})
}

// coalesce is how long the stream waits for more events before it sends the changed regions.
// The first events of a stream, the history, arrive in one burst.
const coalesce = 30 * time.Millisecond

// events streams the regions of the view as server-sent events. Each event is named after a
// region and carries its inner HTML. The first message sends all regions; later messages send
// only regions that changed. After session.ended, or when the link expires, it sends "end".
func (h *Handler) events(w http.ResponseWriter, r *http.Request, sid, token string, link StageLink) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.fail(w, http.StatusInternalServerError, "No streaming", "The server cannot stream events.")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	client := sessionstreamv1connect.NewSessionStreamServiceClient(connect.NewClient(h.opts.Session, auth.StaticToken(token)))
	st, err := client.Subscribe(ctx, &sessionstreamv1.SubscribeRequest{SessionId: sid})
	if err != nil {
		h.streamError(w, err)
		return
	}
	defer st.Close()

	evs := make(chan *sessionstreamv1.Event)
	errc := make(chan error, 1)
	go func() {
		for {
			res, err := st.Receive()
			if err != nil {
				errc <- err
				return
			}
			select {
			case evs <- res.GetEvent():
			case <-ctx.Done():
				errc <- ctx.Err()
				return
			}
		}
	}()

	// The activities of the participants (if-session-activity). They are a view only: if they
	// fail, the stage shows the session without them.
	acts := make(chan []*sessionactivityv1.Activity)
	go h.watchActivity(ctx, token, sid, acts)

	// What the staging area of the session holds is part of the session, next to the log. The
	// watch is registered before the first read, so no change is lost between the two.
	staged := make(chan struct{}, 1)
	if link.Staging != nil {
		if sub, err := link.Staging.Watch(); err == nil {
			defer sub.Close()
			go func() {
				for range sub.Changes() {
					select {
					case staged <- struct{}{}:
					default:
					}
				}
			}()
		}
	}
	restage := true

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 2000\n\n")
	flusher.Flush()

	v := newView()
	sent := map[string]string{}
	send := func() {
		for _, region := range web.Regions {
			html := v.render(region)
			if old, ok := sent[region]; ok && old == html {
				continue
			}
			sent[region] = html
			writeEvent(w, region, html)
		}
		flusher.Flush()
	}
	end := func() {
		writeEvent(w, "end", v.Status())
		flusher.Flush()
	}

	timer := time.NewTimer(coalesce)
	pending := true
	keepAlive := time.NewTicker(h.opts.KeepAlive)
	defer keepAlive.Stop()
	for {
		select {
		case ev := <-evs:
			v.apply(ev)
			if !pending {
				pending = true
				timer.Reset(coalesce)
			}
		case as := <-acts:
			v.setActivities(as)
			if !pending {
				pending = true
				timer.Reset(coalesce)
			}
		case <-staged:
			restage = true
			if !pending {
				pending = true
				timer.Reset(coalesce)
			}
		case <-timer.C:
			pending = false
			v.live = true
			restage = v.restage(ctx, sid, link.Artifacts, restage)
			v.refresh(ctx, sid, link.Slides, link.Artifacts)
			send()
		case err := <-errc:
			v.live = true
			restage = v.restage(ctx, sid, link.Artifacts, restage)
			v.refresh(ctx, sid, link.Slides, link.Artifacts)
			switch {
			case errors.Is(err, io.EOF):
				// The stream ends after session.ended.
			case connect.CodeOf(err) == connect.CodeUnauthenticated:
				v.stopped = "The stage link has expired. Ask a participant for a new link."
			case connect.CodeOf(err) == connect.CodePermissionDenied:
				v.stopped = "This stage link is not allowed to show the session."
			default:
				// The server stops or the client went away. The browser reconnects.
				return
			}
			send()
			end()
			return
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		case <-ctx.Done():
			return
		}
	}
}

// artifact answers the artifact region for one artifact of the session: what the page shows when
// its viewer opens a tab for the own browser only (if-stage-web). It reads the log of the session
// with the token of the stage link to learn which artifacts the session has, and shows only those.
// It changes nothing: the focus of the session stays where it is.
func (h *Handler) artifact(w http.ResponseWriter, r *http.Request, sid, token string, link StageLink) {
	p := r.URL.Query().Get("path")
	ctx := r.Context()
	client := sessionstreamv1connect.NewSessionStreamServiceClient(connect.NewClient(h.opts.Session, auth.StaticToken(token)))
	v := newView()
	var after uint32
	for {
		res, err := client.GetEvents(ctx, &sessionstreamv1.GetEventsRequest{SessionId: sid, AfterEventId: after})
		if err != nil {
			h.streamError(w, err)
			return
		}
		for _, ev := range res.GetEvents() {
			v.apply(ev)
			after = ev.GetId()
		}
		if !res.GetMore() || len(res.GetEvents()) == 0 {
			break
		}
	}
	v.restage(ctx, sid, link.Artifacts, true)
	known := false
	for _, e := range v.Artifacts() {
		known = known || e.Path == p
	}
	if !known {
		h.fail(w, http.StatusNotFound, "Not found", "The session has no such artifact.")
		return
	}
	v.focus = p
	if p == MinutesID {
		v.focus = ""
	}
	v.loaded = ""
	v.refresh(ctx, sid, link.Slides, link.Artifacts)
	w.Header().Set("Content-Security-Policy", web.ErrorCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, v.render("artifact"))
}

// watchActivity sends the activities of the session to acts until ctx ends or the watch fails.
func (h *Handler) watchActivity(ctx context.Context, token, sid string, acts chan<- []*sessionactivityv1.Activity) {
	client := sessionactivityv1connect.NewSessionActivityServiceClient(connect.NewClient(h.opts.Session, auth.StaticToken(token)))
	st, err := client.WatchActivity(ctx, &sessionactivityv1.WatchActivityRequest{SessionId: sid})
	if err != nil {
		return
	}
	defer st.Close()
	for {
		res, err := st.Receive()
		if err != nil {
			return
		}
		select {
		case acts <- res.GetActivities():
		case <-ctx.Done():
			return
		}
	}
}

// streamError answers an event stream request that could not subscribe.
func (h *Handler) streamError(w http.ResponseWriter, err error) {
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated:
		h.fail(w, http.StatusUnauthorized, "Stage link not valid", "This stage link is unknown or has expired.")
	case connect.CodePermissionDenied:
		h.fail(w, http.StatusForbidden, "Not allowed", "This stage link is not allowed to show the session.")
	default:
		h.fail(w, http.StatusServiceUnavailable, "Session not available", "The session stream is not available.")
	}
}

// writeEvent writes one server-sent event. Every line of data gets its own "data:" field; the
// browser joins them with newlines.
func writeEvent(w io.Writer, name, data string) {
	var b strings.Builder
	b.WriteString("event: " + name + "\n")
	for _, line := range strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(data), "\n") {
		b.WriteString("data: " + line + "\n")
	}
	b.WriteString("\n")
	_, _ = io.WriteString(w, b.String())
}

// portalLink returns the optional address of the portal that the stage link carries (parameter
// portal), or "" if there is none or it is not safe to show. Only a path on this server is
// shown: it starts with one slash and has no backslash and no control character. The stage
// knows nothing else about it; the client that created the link chose it.
func portalLink(p string) string {
	if len(p) < 1 || len(p) > 512 || p[0] != '/' || strings.HasPrefix(p, "//") {
		return ""
	}
	for _, r := range p {
		if r == '\\' || r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return p
}
