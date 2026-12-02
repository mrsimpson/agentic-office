// Package slides is the building block Slides (bb-slides in
// docs/architecture/05-building-blocks.arc42.md). It realizes if-slides-api: it creates, changes
// and removes slide decks, one Markdown file each under "slides" in the archive, in the Slidev
// format (dec-slides-slidev, dec-artifacts). It owns the schema office.slides.v1, the check of a
// deck (if-slides-check), its description for the wiki (if-slides-describe) and its render as an
// HTML fragment (if-slides-render).
//
// How it works:
//
//   - The format is a defined subset of Slidev. Package format of this building block reads it
//     (slides, layouts, notes, what the hub refuses), so the check, the description and the render
//     use the same rules. The hub runs no Node, no Slidev and no browser.
//   - Every call needs the token of a participant. The archive records that participant as the
//     author of the commit: the name is the display name of the token, the address is built from
//     the participant ID.
//   - A create writes a file that must not exist yet. A change names the version that its author
//     read and is refused with aborted when the file has another version by then. The version is
//     the Git object ID of the content.
//   - The part adds the field schema to the front matter of the first slide when the content has
//     none, so a plain Slidev file is a valid input. It refuses a deck that the hub cannot show
//     as written, with the reasons (if-slides-check).
//   - A call may name a session. Only a participant of it may (if-session-release). After the
//     commit the hub tells the session through if-session-notice, which appends artifact.created
//     or artifact.changed with the path of the deck. Commands are idempotent by command ID (kept
//     in memory): a repeated command returns the first result and tells the session again, so a
//     failed notice can be repeated. A removal adds no event.
//   - Staging (concept-session-release): a create that names a session that is not released
//     writes the deck into the staging area of the session, then the stub of a deck (package
//     check) at the same path into the artifact repository through the area
//     (storage.Staging.Stub), with the hub as the author and StubMessage. If the stub cannot be
//     written, the staged file is taken back and the area forgets the path. A path whose staged
//     deck the same session removed keeps its stub, and a create there writes only the staged
//     file. A session that is released, or no session, writes into the artifact repository.
//   - The part keeps no decks in memory. At each write it reads what lies at the path: a deck in
//     the artifact repository (released), a staged deck of the area that names the path, a
//     removed staged deck, or a stub that no area names. A deck in the artifact repository wins
//     over a staged one.
//   - A change or a removal of a staged deck must name its session, and the caller must have
//     taken part in it. While the release of the session moves the area, a write is unavailable
//     and the client repeats it. A change of a released deck goes to the artifact repository and
//     is not held; a removal of a released deck is refused (Git removes it). No call changes a
//     stub, and no call writes the content of a stub.
//   - A removal also discards a staged deck that the release kept back because its path was
//     taken (storage.Staging.Discard): the caller took part in the session, names it, and names
//     the staged version as the base. A write that names a session whose release is done goes to
//     the artifact repository.
//   - The part asks the meeting session before it takes its lock, and it reads the path again
//     under the lock: a write whose path changed meanwhile is aborted.
//   - Open writes the missing stub of every staged deck, which a crash between the two commits of
//     a create leaves. When a push took the path, the deck stays staged and the release keeps it
//     back.
//   - The decks are read through the archive read interface (if-archive-read), which shows a
//     staged deck only to the readers of its session. The render (package render) takes the path
//     and the content of a deck that a reader has read, and gives the fragment.
//   - Error codes: a bad field or a deck that the check refuses is InvalidArgument; a taken path
//     is AlreadyExists; an unknown path is NotFound; a version that is not current is Aborted; a
//     participant that did not take part is PermissionDenied; no valid token is Unauthenticated.
package slides
