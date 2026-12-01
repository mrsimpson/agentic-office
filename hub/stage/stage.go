package stage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mrsimpson/agentic-office/hub/stage/web"

	"connectrpc.com/connect/v2"

	"github.com/mrsimpson/agentic-office/hub/archive/watch"
	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	"github.com/mrsimpson/agentic-office/hub/identity/api/identityv1connect"
	sessionactivityv1 "github.com/mrsimpson/agentic-office/hub/session/activityapi"
	"github.com/mrsimpson/agentic-office/hub/session/activityapi/sessionactivityv1connect"
	"github.com/mrsimpson/agentic-office/hub/session/commandsapi/sessioncommandsv1connect"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	"github.com/mrsimpson/agentic-office/hub/session/guestapi/guestcommandsv1connect"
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
	// ParticipantID and DisplayName are the participant of a stage link with an identity
	// (dec-stage-input): the page has a message box that sends typed remarks as this participant.
	// Both are empty for a read-only link.
	ParticipantID, DisplayName string
	// Guest is set when the participant is a guest (dec-guest-access). The page of a guest shows
	// the content of the artifacts that the session staged, and a placeholder for every other one.
	Guest bool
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
	// Hub is a transport to the hub behind the token check, for example connectinprocess.New on
	// the server of office-hub. The stage subscribes through it with the token of the link and
	// sends the typed remarks of a page with it, so it has exactly the rights of the link. It also
	// swaps the code of a stage link with an identity there (if-auth-api).
	Hub connect.Transport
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
// GET <web.PathPrefix><session>?code=… (the entry of a stage link with an identity: it swaps the
// code for a cookie and goes on to the page),
// GET <web.PathPrefix><session> (the page), GET <web.PathPrefix><session>/events (the event
// stream), GET <web.PathPrefix><session>/artifact?path=… (one artifact of the session, for the own
// focus of a browser) and POST <web.PathPrefix><session>/say (a typed remark of a page with an
// identity). The page, the stream and the artifact take the token from the cookie, or for a
// read-only link from the parameter token.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	// The token or the code is in the URL: never send it on, never cache the page.
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("X-Content-Type-Options", "nosniff")

	if rest, ok := strings.CutPrefix(r.URL.EscapedPath(), web.GuestPrefix); ok {
		h.serveGuest(w, r, rest)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), web.PathPrefix)
	if !ok {
		h.fail(w, http.StatusNotFound, "Not found", "There is no stage at this address.")
		return
	}
	escaped, sub, _ := strings.Cut(rest, "/")
	// The static files of the page need no token. A session that is called "assets" keeps its
	// event stream and its artifact: those two names are never assets.
	if escaped == "assets" && sub != "" && sub != "events" && sub != "artifact" && sub != "say" {
		if themePath, ok := strings.CutPrefix(sub, "theme/"); ok {
			h.theme(w, r, themePath)
			return
		}
		h.asset(w, r, sub)
		return
	}
	sid, err := url.PathUnescape(escaped)
	if err != nil || sid == "" || (sub != "" && sub != "events" && sub != "artifact" && sub != "say") {
		h.fail(w, http.StatusNotFound, "Not found", "There is no stage at this address.")
		return
	}
	if sub == "say" {
		if r.Method != http.MethodPost {
			hdr.Set("Allow", "POST")
			h.fail(w, http.StatusMethodNotAllowed, "Method not allowed", "A typed remark is sent with POST.")
			return
		}
	} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
		hdr.Set("Allow", "GET, HEAD")
		h.fail(w, http.StatusMethodNotAllowed, "Method not allowed", "The stage only answers GET.")
		return
	}
	if code := r.URL.Query().Get("code"); code != "" && sub == "" {
		h.enter(w, r, sid, code)
		return
	}
	// A read-only link carries its token in the address. A link with an identity left it in a
	// cookie that the page cannot read. The token of the address wins, so a read-only link stays
	// read-only in a browser that also holds a cookie.
	token, fromCookie := r.URL.Query().Get("token"), false
	if token == "" {
		if ck, err := r.Cookie(web.CookieName(sid)); err == nil {
			token, fromCookie = ck.Value, ck.Value != ""
		}
	}
	link, status, title, msg := h.check(token, sid)
	if status != http.StatusOK {
		h.fail(w, status, title, msg)
		return
	}
	if !fromCookie {
		// A token in the address never acts: only a page that came through the code of a link
		// with an identity has a message box.
		link.ParticipantID, link.DisplayName, link.Guest = "", "", false
	}
	switch sub {
	case "say":
		h.say(w, r, sid, token, link)
		return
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
// tenant (empty if the tenant has none or the page has no tenant), and the display name of the
// tenant. An empty tenant is a page without a tenant.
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
	return "", tenantName
}

// enter answers the address of a stage link with an identity (dec-stage-input): it swaps the code
// of the link for a token, keeps the token in a cookie that the page cannot read, and goes on to
// the page. The code works once, so the address is useless afterwards.
func (h *Handler) enter(w http.ResponseWriter, r *http.Request, sid, code string) {
	const again = "Ask for a new link: a member runs \"office stage link\", a guest joins again with the invitation."
	if h.opts.Hub == nil {
		h.fail(w, http.StatusUnauthorized, "Stage link not valid", "The server cannot check stage links.")
		return
	}
	c := identityv1connect.NewIdentityServiceClient(connect.NewClient(h.opts.Hub))
	res, err := c.ExchangeStageLink(r.Context(), &identityv1.ExchangeStageLinkRequest{Code: code})
	if err != nil {
		h.fail(w, http.StatusUnauthorized, "Stage link not valid", "This stage link is unknown, was opened before or has expired. "+again)
		return
	}
	if res.GetSessionId() != sid {
		h.fail(w, http.StatusForbidden, "Stage link for another session", "This stage link is for another session.")
		return
	}
	// The cookie belongs to the stage of this session only: its name holds the session. Lax, so
	// that it also comes with the first request when the link is opened from another site; the
	// form check guards the posts.
	http.SetCookie(w, &http.Cookie{Name: web.CookieName(sid), Value: res.GetAccessToken(), Path: web.PathPrefix,
		Expires: res.GetExpiresAt().AsTime(), HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
	next := web.SessionPath(sid)
	if p := portalLink(r.URL.Query().Get("portal")); p != "" {
		next += "?" + url.Values{"portal": {p}}.Encode()
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// csrf is the token that a typed remark carries. It is derived from the token of the cookie,
// which scripts and other sites cannot read.
func csrf(token string) string {
	h := sha256.Sum256([]byte("office-stage-csrf\x00" + token))
	return hex.EncodeToString(h[:])
}

// commandIDPattern is the form of the command ID that the page creates for a typed remark.
var commandIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// maxRemark is the longest typed remark, in characters.
const maxRemark = 4000

// say answers POST <web.PathPrefix><session>/say: a remark that the participant of the page typed
// into the message box (dec-stage-input). The stage sends it as a text utterance with the token of
// the page: a member through the session commands, a guest through the guest commands. The hub
// checks the rights as for any caller. The answer is 204, or an error with a plain message.
func (h *Handler) say(w http.ResponseWriter, r *http.Request, sid, token string, link StageLink) {
	refuse := func(status int, msg string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, msg)
	}
	if link.ParticipantID == "" {
		refuse(http.StatusForbidden, "This stage link is read-only: it cannot send a message.")
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "https://"+r.Host && o != "http://"+r.Host {
		refuse(http.StatusForbidden, "The message does not come from this page.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("csrf") != csrf(token) {
		refuse(http.StatusForbidden, "The page is old. Reload it and send the message again.")
		return
	}
	text, id := strings.TrimSpace(r.PostForm.Get("text")), r.PostForm.Get("id")
	switch {
	case text == "":
		refuse(http.StatusBadRequest, "The message is empty.")
		return
	case utf8.RuneCountInString(text) > maxRemark:
		refuse(http.StatusBadRequest, "The message is too long: at most "+strconv.Itoa(maxRemark)+" characters.")
		return
	case !commandIDPattern.MatchString(id):
		refuse(http.StatusBadRequest, "The message has no valid ID. Reload the page.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cc := connect.NewClient(h.opts.Hub, auth.StaticToken(token))
	var err error
	if link.Guest {
		// A guest who types in the browser joins there, without a microphone. A guest who is in
		// the session already, for example with the client, gets that join back.
		g := guestcommandsv1connect.NewGuestCommandsServiceClient(cc)
		if _, err = g.Join(ctx, &guestcommandsv1.JoinRequest{SessionId: sid, CommandId: "join-" + id}); err == nil {
			_, err = g.SubmitUtterance(ctx, &guestcommandsv1.SubmitUtteranceRequest{
				SessionId: sid, CommandId: id, Text: text, Modality: sessionstreamv1.Modality_MODALITY_TEXT})
		}
	} else {
		_, err = sessioncommandsv1connect.NewSessionCommandsServiceClient(cc).SubmitUtterance(ctx, TypedRemark(sid, id, link.ParticipantID, text))
	}
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	msg := err.Error()
	var ce *connect.Error
	if errors.As(err, &ce) {
		msg = ce.Message()
	}
	switch connect.CodeOf(err) {
	case connect.CodeUnauthenticated:
		refuse(http.StatusUnauthorized, "The stage link has expired. Ask for a new link.")
	case connect.CodePermissionDenied:
		refuse(http.StatusForbidden, "Not sent: "+msg)
	case connect.CodeInvalidArgument:
		refuse(http.StatusBadRequest, "Not sent: "+msg)
	case connect.CodeNotFound, connect.CodeFailedPrecondition, connect.CodeAlreadyExists:
		// For example: the participant has not joined the session, or the session has ended.
		refuse(http.StatusConflict, "Not sent: "+msg)
	default:
		refuse(http.StatusServiceUnavailable, "Not sent: the session is not available. Try again.")
	}
}

// check returns http.StatusOK if token is a valid stage link for the session.
func (h *Handler) check(token, sid string) (StageLink, int, string, string) {
	if token == "" {
		return StageLink{}, http.StatusUnauthorized, "No stage link",
			"This address has no stage link, or the link was opened in another browser. Ask a participant for a stage link: office stage link."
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

// fail answers with an error page. It shows no session data and no tenant, so it links no theme.
func (h *Handler) fail(w http.ResponseWriter, status int, title, msg string) {
	w.Header().Set("Content-Security-Policy", web.ErrorCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = web.ErrorPage.Execute(w, map[string]any{"Title": title, "Message": msg, "Status": status})
}

// page renders the page with an empty view. The event stream fills it.
func (h *Handler) page(w http.ResponseWriter, r *http.Request, sid, token string, link StageLink) {
	themeHref, name := h.look(link.TenantID)
	w.Header().Set("Content-Security-Policy", web.PageCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	p := pageData{session: sid, portal: portalLink(r.URL.Query().Get("portal")), themeHref: themeHref, tenantName: name,
		regions: newView().renderAll(), script: template.JS(web.Script)}
	if link.ParticipantID == "" {
		// A read-only page carries the token of its link to its stream and its artifacts.
		p.token = token
	} else {
		p.me, p.guest, p.csrf = link.DisplayName, link.Guest, csrf(token)
		if p.me == "" {
			p.me = link.ParticipantID
		}
	}
	_ = executePage(w, web.Page, p)
}

// pageData is what the page of a session shows.
type pageData struct {
	session string
	// token is the token of a read-only link; the page passes it on in its addresses. It is empty
	// for a page with an identity, whose token is in a cookie.
	token string
	// me is the display name of the participant of a page with an identity, and csrf the token
	// that its message box sends. Both are empty for a read-only page, which has no message box.
	me, csrf string
	// guest is set for the page of a guest.
	guest bool
	// portal is the optional address of the portal. themeHref is the address of the style sheet
	// of a theme and tenantName the display name of the tenant; all may be empty.
	portal, themeHref, tenantName string
	regions                       map[string]template.HTML
	script                        template.JS
}

// executePage writes the page of a session with the HTML of its regions.
func executePage(w io.Writer, page *template.Template, p pageData) error {
	q := ""
	if p.token != "" {
		q = "?" + url.Values{"token": {p.token}}.Encode()
	}
	base := web.SessionPath(p.session)
	data := map[string]any{"Session": p.session, "Events": base + "/events" + q, "Artifact": base + "/artifact" + q,
		"Portal": p.portal, "Theme": p.themeHref, "TenantName": p.tenantName, "Regions": p.regions, "Script": p.script}
	if p.csrf != "" {
		data["Say"], data["CSRF"], data["Me"], data["Guest"] = base+"/say", p.csrf, p.me, p.guest
		if p.guest {
			// The guest page makes the command that joins with the client (dec-guest-access).
			data["Client"] = web.GuestPath(p.session) + "/client-code"
		}
	}
	return page.Execute(w, data)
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
	client := sessionstreamv1connect.NewSessionStreamServiceClient(connect.NewClient(h.opts.Hub, auth.StaticToken(token)))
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
	acts := make(chan *sessionactivityv1.WatchActivityResponse)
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
	v.guest = link.Guest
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
			v.setActivities(as.GetActivities())
			v.setWaiting(as.GetWaitingGuests())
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
			case connect.CodeOf(err) == connect.CodePermissionDenied && link.Guest:
				v.stopped = "You are no longer in this session."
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
	client := sessionstreamv1connect.NewSessionStreamServiceClient(connect.NewClient(h.opts.Hub, auth.StaticToken(token)))
	v := newView()
	v.guest = link.Guest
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
func (h *Handler) watchActivity(ctx context.Context, token, sid string, acts chan<- *sessionactivityv1.WatchActivityResponse) {
	client := sessionactivityv1connect.NewSessionActivityServiceClient(connect.NewClient(h.opts.Hub, auth.StaticToken(token)))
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
		case acts <- res:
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
