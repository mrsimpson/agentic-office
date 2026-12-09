// Package portal is the building block Portal (bb-portal in
// docs/architecture/05-building-blocks.arc42.md). It realizes if-portal-web, whose contract is
// package web: the addresses, the pages and the design of the portal (dec-web-portal).
//
// The portal (/portal/) is the web view of the hub for every user. It has the design of the
// stage, in dark and light, and no scripts. It shows what the key of the user may see: the
// tenants of the user, the sessions of a tenant that the user may see (if-session-list), the
// members of a tenant to its tenant admins, and the administration (users and keys, tenants,
// system admins) to system admins, and the wiki of a tenant to its members.
//
// How it works:
//
//   - "office portal link" prints a link. The link works once and expires after a few minutes.
//     The identity part has the calls behind it: CreatePortalLink (every user; it may name a
//     tenant of the user) and ExchangePortalLink (needs no token).
//   - Opening the link swaps its code for an access token of the key, keeps the token in a cookie
//     that scripts cannot read (office_portal, one hour), and redirects to the tenant that the
//     link names, else to the start page. A used or expired link gives an error page.
//   - Every page asks the auth API who the user is (WhoAmI) and builds the navigation from it:
//     the pages of the open tenant (Wiki, Sessions and, for a tenant admin, Members), the other
//     tenants to switch to, and the administration for a system admin. Every page then asks the interfaces in-process with the token, so the portal has
//     exactly the rights of the key and no rights of its own. A tenant of which the user is no
//     member does not exist for it (404).
//   - The start page of a tenant is the home of its wiki (see below). The page /sessions lists the
//     sessions that the user may see, the newest first: those it joined or imported, and every
//     session for a tenant admin. It asks the session list with the tenant of the page.
//   - The page of a session (session.go) reads the log from the session stream, which decides who
//     may read it (a refusal gives 404), and the minutes, decisions, notes and tasks of the session
//     from their interfaces. It shows the header, the stored minutes (the running minutes while
//     the session runs), the records and the transcript: a sentence off the record is a
//     placeholder and does not appear, a correction replaces the text. A session ID may hold a
//     slash; the pages of a tenant work on the escaped path.
//   - The page shows one view at a time: #minutes (the default), #decisions (decisions and tasks),
//     #notes, #transcript and #release. All views are in the page. The style sheet shows the one
//     that the address names (:target) and the minutes when it names none, so the links can be
//     shared and no script runs. Above the views stand the notices (the refusal because of quotes,
//     deleted, trimmed), a summary strip and the action bar (release, object, and the menu More
//     with trim and delete or restore).
//   - Next to the minutes stands a side panel (minutesPanel) that answers "are these minutes in the
//     wiki?" from the wiki interface: stored minutes that wait for the release are "not in the wiki
//     yet" (the wiki holds released files only); released minutes are in the ingest queue, or
//     ingested when an ingested date of their session covers them (dec-ingest-state). The panel
//     uses GetArtifact of the file: queued, the ingested date, cited by, links, backlinks and the
//     time of the release. If the wiki fails, the panel says that it cannot tell.
//   - The page of a session also shows its release (release.go, concept-session-release): the
//     status and the deadline from GetRelease of the session commands, and the staged artifacts,
//     read through the archive read API, which serves the staged version to the readers of the
//     session. When GetRelease says that the user may release (a human who took part), the page
//     has a form that releases and, while the session waits, one that objects. They post to
//     .../s/<session>/release and .../object and call ReleaseSession and ObjectToRelease; each
//     form carries a command ID, so a form sent twice has one effect. When the hub refuses a
//     release because staged files quote sentences off the record, the page reads the places from
//     the error detail and shows a form "Release anyway" that sends the refused command again
//     with the quote token. Next to each artifact that the release kept back (unreleased of
//     GetRelease), the page has a form "Discard" that posts to .../discard with the path and the
//     version that the page read. It calls the removal of the interface of the type that the
//     directory of the path names (decisions, minutes, notes, slides or documents) with the
//     session; the part of the type decides. A member who may not read the session
//     gets 404 from the session stream; for a released session the page then shows only the
//     release: who released, the co-authors of the release commit and the released artifacts.
//   - The page of an ended session that is not released also has the trim and delete forms
//     (dec-session-trim-delete), for a human who took part and for a human tenant admin. "Trim"
//     keeps the sentence that the user chooses with everything up to the next sentence, and calls
//     TrimSession; the transcript and the running minutes of the page then stop there, and the
//     portal writes the stored minutes again from the log up to the cut (or removes them when no
//     minutes count). "Delete" and "Restore" call DeleteSession and RestoreSession. The sessions
//     page leaves out deleted sessions; "?deleted=1" shows them.
//   - The wiki of a tenant (wiki.go, concept-wiki) asks the view of the wiki (if-wiki-api) with
//     the tenant of the page; every member reads it. The start page of the tenant is the home:
//     tiles with the size of the ingest queue, the number of broken links and the number of
//     minutes in the queue (the sources whose schema is office.minutes.v1), the minutes in the
//     queue as "needs review", every tag with its count (?tag=<tag> filters), the
//     pages, and the search box. It uses ListArtifacts, ListIngestQueue and ListBrokenLinks, and
//     shows no trust data, because the list carries none. /wiki/a/<path> is one artifact: what the index says about
//     it, its content from the archive read API, its links, its backlinks, its cited sources, the
//     documents that cite it and, for a source, whether it is in the ingest queue and its ingested
//     date. A Markdown file shows its front matter as written (the status,
//     owner and reviews of a document) and its text rendered without raw HTML; a link in the text
//     whose target the view knows as an artifact leads to the page of that artifact, and any other
//     relative link shows only its text. Any other file shows as text. /wiki/search?q=<words> is
//     a form without scripts and its hits, best first. /wiki/broken lists the links that lead
//     nowhere, /wiki/queue the sources that no agent has read since they were written. The view leaves out staged
//     artifacts, so their pages give 404.
//   - The start page of the portal (/portal/) lists the tenants of the user. A user with one tenant
//     and no administration goes straight to the wiki home of that tenant.
//   - Register a key: "Register key" opens a form with the user ID, the display name (needed for a
//     new user), the kind and the base64 public key that "office key show" prints. It calls
//     CreateUser for a new user and AddKey for a known one. A refusal shows its message on the
//     form, which keeps what you typed.
//   - Revoke a key: "Revoke" next to a key opens a page that asks you to confirm. It calls
//     RevokeKey. A user keeps at least one key that works: the last key cannot be revoked.
//   - Every form carries a token that is derived from the session of the user, and the portal
//     refuses a post whose Origin is another server.
//   - Static files (dec-ui-base): every page links two style sheets of the same origin, the base
//     of the design system and its own, at /portal/assets/<name>. They need no login and no
//     cookie, because they hold no data of a user. The name of a style sheet holds a hash of its
//     content, so the answer is cached for a year and a changed file has a new address. An unknown
//     name answers 404. The notice of the third-party licences is served there too. The pages
//     have no inline style: the Content-Security-Policy allows style sheets and fonts of the same
//     origin only.
//   - The look of the tenant (dec-tenant-theme): a page of a tenant links the style sheet of the
//     theme of that tenant between the base and its own style sheet, so the tokens of the theme win
//     over those of the base and the layout of the page still applies. The portal asks for the
//     theme and the display name only after the membership check of the page: for a tenant of
//     which the user is no member, the page is the not-found page, with no theme and no name. A
//     tenant without a theme, and every page without a tenant (the result of a portal link, the
//     list of tenants, the administration, the error pages), has only the base. The navigation titles the open tenant with
//     its display name (data-tenant-name), or with its ID when the name is empty; the links keep
//     the ID.
//   - Theme files: GET /portal/assets/theme/<hash>/theme.css is the style sheet, made by Tenants
//     with the fonts at /portal/assets/theme/<hash>/fonts/<file>.woff2. They need no login. The
//     address holds a hash of the content and no tenant ID, so it does not tell that a tenant
//     exists; it works only while an active tenant holds the hash. The answer
//     is 200 with "Cache-Control: public, max-age=31536000, immutable", "X-Content-Type-Options:
//     nosniff" and "Content-Security-Policy: default-src 'none'", as "text/css; charset=utf-8" or
//     "font/woff2". An unknown hash, an unknown file and a name of a wrong form answer 404 without
//     data; another method than GET and HEAD answers 405.
package portal
