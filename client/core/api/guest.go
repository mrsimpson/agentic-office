package coreapi

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	sessioncommandsv1 "github.com/mrsimpson/agentic-office/hub/session/commandsapi"
	sessionstreamv1 "github.com/mrsimpson/agentic-office/hub/session/streamapi"
)

// Speaker is the part of a participant that the ears use: it submits what the participant said
// and the end of a turn, each under a command ID that the ears create. Client is a Speaker, and so
// is Guest.
type Speaker interface {
	SubmitUtterance(ctx context.Context, sessionID, cmdID, text string, modality sessionstreamv1.Modality,
		transcribedAt time.Time, overlap bool) (*sessioncommandsv1.CommandResult, error)
	// SubmitTurnEnd submits turn.end of the participant. An empty participantID means the
	// participant itself.
	SubmitTurnEnd(ctx context.Context, sessionID, cmdID, participantID string) (*sessioncommandsv1.CommandResult, error)
}

// Invitation is what a link for a guest holds (dec-guest-access): the hub, the session and a code
// that works once. The link of an invitation holds Code: the guest gives a name and waits for the
// admission. The link of the command that the page of the meeting shows to an admitted guest holds
// ClientCode: it is the same guest, who is admitted already.
type Invitation struct {
	Hub, SessionID string
	Code           string
	ClientCode     string
}

// Admitted reports whether the link comes from the page of the meeting: the guest has a name and
// is admitted.
func (i Invitation) Admitted() bool { return i.ClientCode != "" }

// ErrNoInvitation means that a text is not an invitation link.
var ErrNoInvitation = errors.New("not an invitation link")

// ParseInvitation reads a link for a guest: <hub>/guest/<session>?code=<code> (an invitation) or
// <hub>/guest/<session>?client=<code> (the command of the page of the meeting). It fails with
// ErrNoInvitation for any other text, so a caller can tell a link from a session ID.
func ParseInvitation(link string) (Invitation, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return Invitation{}, ErrNoInvitation
	}
	i := strings.LastIndex(u.EscapedPath(), "/guest/")
	if i < 0 {
		return Invitation{}, fmt.Errorf("%w: the address has no /guest/<session>", ErrNoInvitation)
	}
	sid, err := url.PathUnescape(u.EscapedPath()[i+len("/guest/"):])
	code, client := u.Query().Get("code"), u.Query().Get("client")
	if err != nil || sid == "" || strings.Contains(sid, "/") || (code == "") == (client == "") {
		return Invitation{}, fmt.Errorf("%w: the address needs a session and a code", ErrNoInvitation)
	}
	return Invitation{Hub: u.Scheme + "://" + u.Host + u.EscapedPath()[:i], SessionID: sid, Code: code, ClientCode: client}, nil
}

// GuestConfig is what a guest needs to enter: the invitation, a display name, and the certificate
// to trust if the hub has a self-signed one.
type GuestConfig struct {
	Invitation Invitation
	// DisplayName is the name that the guest gives with an invitation. A link with a client code
	// needs none: the guest gave the name on the page.
	DisplayName string
	// CACert is a PEM file with the certificate of the hub, or empty for a hub with a certificate
	// of a public authority.
	CACert string
}

// Admission is where a guest stands.
type Admission string

const (
	AdmissionWaiting  Admission = "waiting"
	AdmissionAdmitted Admission = "admitted"
	AdmissionSentAway Admission = "sent-away"
	AdmissionRemoved  Admission = "removed"
	AdmissionEnded    Admission = "session-ended"
)

// Final reports whether the admission will not change any more.
func (a Admission) Final() bool {
	return a == AdmissionSentAway || a == AdmissionRemoved || a == AdmissionEnded
}

// DialGuest swaps the code of an invitation, or a client code, for a guest token and returns the
// guest (dec-guest-access). A code works once: a second call with the same link fails. The
// client core provides it; the wiring of the participant client hands it to the CLI.
type DialGuest func(ctx context.Context, cfg GuestConfig) (Guest, error)

// Guest is a guest of one session: a human who is no member of the tenant. It has no key and keeps
// no copy of the log; its token lives in memory only. Everything goes through the guest commands
// (if-guest-commands). Guest is a Speaker, so the ears work for a guest as for a member.
type Guest interface {
	Speaker
	// SessionID is the session of the invitation, ParticipantID the ID of the guest in it, and
	// DisplayName the name that the guest gave.
	SessionID() string
	ParticipantID() string
	DisplayName() string
	// Admission puts the guest into the waiting room and reports every state of the admission to
	// report until a final one, or until ctx ends. It returns the last state. The guest stays in
	// the waiting room only while Admission runs.
	Admission(ctx context.Context, report func(Admission)) (Admission, error)
	// Join adds the admitted guest to the session. If the guest is in the session without the
	// capture, for example after typing in the browser, and captured is asked for, the guest leaves
	// and joins again with the capture.
	Join(ctx context.Context, captured bool) (*sessioncommandsv1.CommandResult, error)
	Leave(ctx context.Context) (*sessioncommandsv1.CommandResult, error)
	Say(ctx context.Context, text string) (*sessioncommandsv1.CommandResult, error)
	Pause(ctx context.Context) (*sessioncommandsv1.CommandResult, error)
	Resume(ctx context.Context) (*sessioncommandsv1.CommandResult, error)
	RaiseHand(ctx context.Context, topic string) (*sessioncommandsv1.CommandResult, error)
	// MarkOffTheRecord marks an own utterance off the record, by the ID of its event.
	MarkOffTheRecord(ctx context.Context, utteranceEventID uint32) (*sessioncommandsv1.CommandResult, error)
	// StageLink returns a link to the stage of the session for the guest. Its code works once.
	StageLink(ctx context.Context) (string, error)
	// Events are the events of the own commands of the guest, as the hub confirmed them: a guest
	// reads no log, so this is all that the gateway view of a guest shows. The events carry their
	// ID, their type and their payload.
	Events() <-chan *sessionstreamv1.Event
}
