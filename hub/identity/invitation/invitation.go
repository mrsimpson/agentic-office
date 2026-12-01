// Package invitation is the interface Guest invitation (if-guest-invitation in
// docs/architecture/05-building-blocks.arc42.md): the in-process interface through which the
// meeting session asks Identity for what a guest of one session needs (dec-guest-access): the
// invitation link, the stage link of a guest, and the client code of an admitted guest.
//
// Identity checks nothing about the session: the meeting session has checked that the caller is a
// human member in it, or an admitted guest. Identity keeps the code of an invitation, swaps it once
// for a guest token that is bound to the session, and lets that token pass only to the guest
// commands.
package invitation

import "time"

// GuestPrefix starts the participant ID of every guest. A registered participant ID cannot hold
// ":", so the ID of a guest never matches one.
const GuestPrefix = "guest:"

// ClientCodeParam is the parameter of a link that holds a client code. An invitation link holds its
// code in the parameter "code".
const ClientCodeParam = "client"

// Link is a link with a code that works once.
type Link struct {
	URL string
	// ExpiresAt is when the code of the link expires.
	ExpiresAt time.Time
}

// Issuer creates the links for the guests of the sessions of one tenant.
type Issuer interface {
	// Invite returns an invitation link to the session. Its code works once and lives at most 24
	// hours. Identity does not know when the session ends: the meeting session refuses every call
	// of a guest after the end, so a code that is opened later lets nobody in. The link names the
	// session.
	Invite(sessionID string) (Link, error)
	// GuestStageLink returns a stage link for a guest of the session. As the stage link of a
	// member, it holds a code that works once; the token it gives reads the session and sends a
	// text utterance through the guest commands.
	GuestStageLink(sessionID, guestID, displayName string) (Link, error)
	// ClientCode returns a link with a client code for an admitted guest of the session. The guest
	// gives it to the client ("office meeting join <link>"), which swaps the code for a token of
	// the same guest in the same session. The code works once and lives a few minutes. The link
	// has the address of the invitation and the parameter ClientCodeParam.
	ClientCode(sessionID, guestID, displayName string) (Link, error)
}
