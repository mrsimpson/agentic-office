// Package control is the interface if-update of the building block Client updater: find the newest
// release of the client, check it against the pinned release keys and replace the running binary
// (dec-client-update).
//
// The wiring of the participant client hands a New function to the CLI. The CLI asks the user
// before it installs anything; this interface only does what it is told.
package control
