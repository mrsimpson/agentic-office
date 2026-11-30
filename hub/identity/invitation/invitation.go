// Package invitation is the interface Guest invitation (if-guest-invitation in
// docs/architecture/05-building-blocks.arc42.md): the in-process interface through which the
// meeting session asks Identity for what a guest of one session needs (dec-guest-access).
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

// Link is a link with a code that works once.
type Link struct {
	URL string
	// ExpiresAt is when the code of the link expires.
	ExpiresAt time.Time
}

// Issuer creates the links for the guests of the sessions of one tenant.
type Issuer interface {
	// Invite returns an invitation link to the session. Its code works once and lives until the
	// session ends (SessionEnded), at most 24 hours. The link names the session.
	Invite(sessionID string) (Link, error)
	// GuestStageLink returns a stage link for a guest of the session. As the stage link of a
	// member, it holds a code that works once; the token it gives reads the session and sends a
	// text utterance through the guest commands.
	GuestStageLink(sessionID, guestID, displayName string) (Link, error)
	// SessionEnded ends the invitations of the session that nobody opened, and the tokens of its
	// guests.
	SessionEnded(sessionID string)
}
