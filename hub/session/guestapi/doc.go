// Package guestapi is the interface Guest commands (if-guest-commands in
// docs/architecture/05-building-blocks.arc42.md). It is a stub: the contract is not written yet.
//
// A guest token opens only this interface (dec-guest-access). It will hold the waiting for the
// admission, join, leave, text and voice utterances, the end of a turn, pause and resume of the own
// capture, raising a hand, marking an own sentence off the record, and a stage link for the own
// session.
package guestapi
