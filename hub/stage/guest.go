package stage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	identityv1 "github.com/mrsimpson/agentic-office/hub/identity/api"
	"github.com/mrsimpson/agentic-office/hub/identity/api/auth"
	"github.com/mrsimpson/agentic-office/hub/identity/api/identityv1connect"
	guestcommandsv1 "github.com/mrsimpson/agentic-office/hub/session/guestapi"
	"github.com/mrsimpson/agentic-office/hub/session/guestapi/guestcommandsv1connect"
	"github.com/mrsimpson/agentic-office/hub/stage/web"
)

// The guest page (dec-guest-access): the stage answers the address of an invitation link. The
// guest gives a name; the stage swaps the code of the link at Identity for a guest token and keeps
// it in a cookie that the page cannot read. The page then shows the waiting room: while its wait
// stream is open, the guest is in the waiting room of the session. After the admission the page
// goes on to the stage with a stage link of the guest. There the guest types, or copies the one
// command that joins with the client; the stage makes that command with the guest token.

// askAgain is what a guest does when an invitation does not work.
const askAgain = "Ask a member of the meeting for a new invitation."

// serveGuest answers the addresses below web.GuestPrefix. rest is the escaped path after it.
func (h *Handler) serveGuest(w http.ResponseWriter, r *http.Request, rest string) {
	escaped, sub, _ := strings.Cut(rest, "/")
	sid, err := url.PathUnescape(escaped)
	if err != nil || sid == "" || (sub != "" && sub != "wait" && sub != "enter" && sub != "client-code") {
		h.fail(w, http.StatusNotFound, "Not found", "There is no meeting at this address.")
		return
	}
	post := sub == "" || sub == "client-code"
	switch {
	case r.Method == http.MethodPost && post:
	case r.Method == http.MethodGet && sub != "client-code", r.Method == http.MethodHead && sub != "client-code":
	default:
		w.Header().Set("Allow", "GET, HEAD")
		if sub == "client-code" {
			w.Header().Set("Allow", "POST")
		}
		h.fail(w, http.StatusMethodNotAllowed, "Method not allowed", "This address does not take the method.")
		return
	}
	if h.opts.Hub == nil {
		h.fail(w, http.StatusServiceUnavailable, "Not available", "The server cannot take guests.")
		return
	}
	token := ""
	if ck, err := r.Cookie(web.GuestCookieName(sid)); err == nil {
		token = ck.Value
	}
	switch {
	case sub == "" && r.Method == http.MethodPost:
		h.guestEnter(w, r, sid)
	case sub == "" && token == "":
		// The first opening of the link: ask for the name. The code is not used yet.
		code := r.URL.Query().Get("code")
		if code == "" {
			h.fail(w, http.StatusUnauthorized, "No invitation",
				"Open the invitation link that a member of the meeting gave you, in the browser where you opened it first.")
			return
		}
		h.guestForm(w, http.StatusOK, sid, code, "", "")
	case token == "":
		h.fail(w, http.StatusUnauthorized, "No invitation", "Open your invitation link first.")
	case sub == "":
		h.guestWaitingRoom(w, sid)
	case sub == "wait":
		h.guestWait(w, r, sid, token)
	case sub == "enter":
		h.guestToStage(w, r, sid, token)
	case sub == "client-code":
		h.guestClientCode(w, r, sid, token)
	}
}

// guestForm renders the form where the guest gives a name.
func (h *Handler) guestForm(w http.ResponseWriter, status int, sid, code, name, errMsg string) {
	w.Header().Set("Content-Security-Policy", web.GuestCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = web.GuestPage.Execute(w, map[string]any{"Session": sid, "Action": web.GuestPath(sid), "Code": code, "Name": name, "Error": errMsg})
}

// guestWaitingRoom renders the waiting room. Its script opens the wait stream.
func (h *Handler) guestWaitingRoom(w http.ResponseWriter, sid string) {
	w.Header().Set("Content-Security-Policy", web.GuestCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = web.GuestPage.Execute(w, map[string]any{"Session": sid, "Wait": web.GuestPath(sid) + "/wait",
		"Enter": web.GuestPath(sid) + "/enter", "Prompt": web.AgentPromptWaiting, "Script": template.JS(web.GuestScript)})
}

// sameOrigin reports whether a post comes from a page of this server, as far as the browser says.
// The pages of the stage send no referrer, and a browser then names the origin of a posted form
// "null", also for a form of this server. So for "null" the answer comes from Sec-Fetch-Site, which
// the browser sets itself and a page cannot change.
func sameOrigin(r *http.Request) bool {
	switch o := r.Header.Get("Origin"); o {
	case "", "https://" + r.Host, "http://" + r.Host:
		return true
	case "null":
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	default:
		return false
	}
}

// guestEnter takes the form: it swaps the code of the invitation for a guest token under the name
// that the guest gave. The code works once.
func (h *Handler) guestEnter(w http.ResponseWriter, r *http.Request, sid string) {
	if !sameOrigin(r) {
		h.fail(w, http.StatusForbidden, "Form not valid", "The form does not come from this page.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil || r.PostForm.Get("code") == "" {
		h.fail(w, http.StatusBadRequest, "Form not valid", "Open your invitation link again.")
		return
	}
	code, name := r.PostForm.Get("code"), strings.TrimSpace(r.PostForm.Get("name"))
	if name == "" {
		h.guestForm(w, http.StatusBadRequest, sid, code, name, "Give your name.")
		return
	}
	c := identityv1connect.NewIdentityServiceClient(connect.NewClient(h.opts.Hub))
	res, err := c.ExchangeInvitation(r.Context(), &identityv1.ExchangeInvitationRequest{Code: code, DisplayName: name})
	switch {
	case connect.CodeOf(err) == connect.CodeInvalidArgument:
		// The code is not used: the guest corrects the name.
		h.guestForm(w, http.StatusBadRequest, sid, code, name, "This name does not work: use 1 to 64 characters.")
		return
	case err != nil:
		h.fail(w, http.StatusUnauthorized, "Invitation not valid", "This invitation is unknown, was used before or has expired. "+askAgain)
		return
	case res.GetSessionId() != sid:
		h.fail(w, http.StatusForbidden, "Invitation for another meeting", "This invitation is for another meeting.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: web.GuestCookieName(sid), Value: res.GetAccessToken(), Path: web.GuestPrefix,
		Expires: res.GetExpiresAt().AsTime(), HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, web.GuestPath(sid), http.StatusSeeOther)
}

// guestCommands returns the guest commands with the guest token of the cookie.
func (h *Handler) guestCommands(token string) guestcommandsv1connect.GuestCommandsServiceClient {
	return guestcommandsv1connect.NewGuestCommandsServiceClient(connect.NewClient(h.opts.Hub, auth.StaticToken(token)))
}

// guestWait streams the admission of the guest as server-sent events named "state". While the
// stream is open, the guest is in the waiting room. It ends after the admission and after every
// final state.
func (h *Handler) guestWait(w http.ResponseWriter, r *http.Request, sid, token string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.fail(w, http.StatusInternalServerError, "No streaming", "The server cannot stream events.")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 2000\n\n")
	flusher.Flush()
	send := func(state string) {
		writeEvent(w, "state", state)
		flusher.Flush()
	}
	st, err := h.guestCommands(token).WaitForAdmission(ctx, &guestcommandsv1.WaitForAdmissionRequest{SessionId: sid})
	states := make(chan guestcommandsv1.AdmissionState)
	errc := make(chan error, 1)
	if err != nil {
		errc <- err
	} else {
		defer st.Close()
		go func() {
			for {
				res, err := st.Receive()
				if err != nil {
					errc <- err
					return
				}
				select {
				case states <- res.GetState():
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	keepAlive := time.NewTicker(h.opts.KeepAlive)
	defer keepAlive.Stop()
	for {
		select {
		case s := <-states:
			switch s {
			case guestcommandsv1.AdmissionState_ADMISSION_STATE_WAITING:
				send("waiting")
			case guestcommandsv1.AdmissionState_ADMISSION_STATE_ADMITTED:
				send("admitted")
				return
			case guestcommandsv1.AdmissionState_ADMISSION_STATE_SENT_AWAY:
				send("sent-away")
				return
			case guestcommandsv1.AdmissionState_ADMISSION_STATE_REMOVED:
				send("removed")
				return
			case guestcommandsv1.AdmissionState_ADMISSION_STATE_SESSION_ENDED:
				send("ended")
				return
			}
		case err := <-errc:
			switch connect.CodeOf(err) {
			case connect.CodeFailedPrecondition:
				send("ended")
			case connect.CodeUnauthenticated, connect.CodePermissionDenied:
				send("refused")
			default:
				// The server stops, the client went away, or the stream ended early: the browser
				// reconnects unless it has a final state.
				if !errors.Is(err, io.EOF) && ctx.Err() == nil {
					return
				}
			}
			return
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		case <-ctx.Done():
			return
		}
	}
}

// guestRefusal answers a call of the guest commands that the hub refused.
func (h *Handler) guestRefusal(w http.ResponseWriter, err error) {
	switch connect.CodeOf(err) {
	case connect.CodeFailedPrecondition:
		h.fail(w, http.StatusConflict, "Meeting ended", "The meeting has ended.")
	case connect.CodeUnauthenticated:
		h.fail(w, http.StatusUnauthorized, "Invitation not valid", "Your invitation has expired. "+askAgain)
	case connect.CodePermissionDenied:
		h.fail(w, http.StatusForbidden, "Not admitted", "A member of the meeting has not let you in, or has removed you.")
	default:
		h.fail(w, http.StatusServiceUnavailable, "Meeting not available", "The meeting is not available. Try again.")
	}
}

// guestToStage sends an admitted guest on to the stage: it asks the guest commands for a stage link
// of the guest and redirects to it. The stage swaps its code for the cookie of the stage.
func (h *Handler) guestToStage(w http.ResponseWriter, r *http.Request, sid, token string) {
	res, err := h.guestCommands(token).CreateStageLink(r.Context(), &guestcommandsv1.CreateStageLinkRequest{SessionId: sid})
	if err != nil {
		h.guestRefusal(w, err)
		return
	}
	// Only the path and the code: the guest stays on the address that the browser used.
	u, err := url.Parse(res.GetUrl())
	if err != nil || u.Query().Get("code") == "" {
		h.fail(w, http.StatusServiceUnavailable, "Meeting not available", "The meeting is not available. Try again.")
		return
	}
	http.Redirect(w, r, web.SessionPath(sid)+"?"+url.Values{"code": {u.Query().Get("code")}}.Encode(), http.StatusSeeOther)
}

// guestClientCode answers the command that joins with the client, "office meeting join <link with a
// client code> --mic", and the prompt for a coding agent that holds the same command, as JSON
// {"command", "prompt"}. An error is plain text. The code works once and lives a few minutes; every call makes a
// new one. The request must carry web.StageHeader, which only a page of this server can send.
func (h *Handler) guestClientCode(w http.ResponseWriter, r *http.Request, sid, token string) {
	answer := func(status int, msg string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, msg)
	}
	if !sameOrigin(r) || r.Header.Get(web.StageHeader) == "" {
		answer(http.StatusForbidden, "The request does not come from the page of the meeting.")
		return
	}
	res, err := h.guestCommands(token).CreateClientCode(r.Context(), &guestcommandsv1.CreateClientCodeRequest{SessionId: sid})
	if err != nil {
		switch connect.CodeOf(err) {
		case connect.CodeFailedPrecondition:
			answer(http.StatusConflict, "The meeting has ended.")
		case connect.CodePermissionDenied, connect.CodeUnauthenticated:
			answer(http.StatusForbidden, "You are not in this meeting any more.")
		default:
			answer(http.StatusServiceUnavailable, "No command: the meeting is not available. Try again.")
		}
		return
	}
	// The command has one text: the prompt for an agent holds it as the page shows it.
	cmd := ClientCommand(res.GetUrl())
	body, err := json.Marshal(map[string]string{"command": cmd, "prompt": web.AgentPromptAdmitted(cmd)})
	if err != nil {
		answer(http.StatusInternalServerError, "No command. Try again.")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	_, _ = w.Write(body)
}

// ClientCommand is the one command that a guest copies to join with the client. The link is in
// single quotes, so a shell takes it as one word.
func ClientCommand(link string) string {
	return "office meeting join '" + strings.ReplaceAll(link, "'", "%27") + "' --mic"
}
