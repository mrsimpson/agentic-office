// Package stage is the building block Stage (bb-stage in docs/architecture/05-building-blocks.arc42.md).
//
// It renders one web page per session from the session stream. It realizes if-stage-web, whose
// contract is package web: the addresses, the page, its regions and the event stream. The page is
// shown in a meeting by screen share (dec-stage-screenshare).
//
// How it works:
//
//   - The token must be a stage link token for this session (Identity creates the link). No
//     token, or an unknown or expired token, gives 401 with an error page. A participant token or
//     a link for another session gives 403. The error pages show no session data.
//   - Two kinds of links (dec-stage-input). A read-only link carries its token in the address
//     (?token=…); its page passes the token on to its stream and its artifacts and cannot act. A
//     link with an identity carries a code (?code=…) that works once: the stage swaps it at
//     Identity (if-auth-api) for a token, keeps the token in an HttpOnly cookie whose name holds the
//     session (web.CookieName), and redirects to the page without the code. The token of the
//     address wins over the cookie, so a read-only link stays read-only in every browser.
//   - The message box: a page that came through a link with an identity has the form #say. The
//     script posts a typed remark to <page>/say with a command ID that it creates and a token that
//     is derived from the cookie; the stage refuses a post of another origin or without that
//     token. It sends the remark as a text utterance with the token of the page: for a member
//     through the session commands (TypedRemark), for a guest through the guest commands. The hub
//     checks the rights as for any caller, so a member who is not in the session gets a refusal.
//   - The guest page (dec-guest-access, guest.go): the stage answers the address of an invitation
//     link, /guest/<session>?code=…. The first opening shows a form for the name and does not use
//     the code. The form swaps the code at Identity for a guest token, which the stage keeps in an
//     HttpOnly cookie (web.GuestCookieName), and leads to the waiting room. The waiting room reads
//     the wait stream (/wait, server-sent events "state"): while it is open, the stage holds
//     WaitForAdmission of the guest commands open, so the guest is in the waiting room. After the
//     admission the page goes to /enter, which asks the guest commands for a stage link and
//     redirects to the stage. The stage of a guest shows, next to the message box, a button for
//     the one command that joins with the client: POST /client-code makes a client code with the
//     guest commands and answers "office meeting join '<link>' --mic", together with a prompt for
//     a coding agent that holds the same command. The waiting room shows a prompt without a
//     command: the agent prepares the computer with the guide for guests of the documentation
//     site (web.DocsSite) while the guest waits. The post must carry the
//     header web.StageHeader, which another site cannot send. A guest who types joins in the
//     browser with the first message, without a microphone; a guest who is in the session already
//     gets that join back.
//   - Guests (dec-guest-access): the stage link of a guest comes from the guest commands. The page
//     of a guest shows the content of an artifact only when it comes from the staging area of the
//     session; every other artifact, focused or opened for the own focus, is a placeholder with its
//     path (data-placeholder="guest"). The stream of a guest ends when a member removes the guest.
//     Every page marks a guest among the participants (data-guest) and names the member who
//     admitted them. The page of a human member who is in the session lists the guests who wait
//     for the admission under "Needs attention" (data-need="guest"); the hub sends them to nobody
//     else.
//   - The stage is a view of everything that happens inside a session. For every open page it
//     subscribes to the session stream in-process, through the token check, with the token of
//     the link. So it has exactly the rights of the link. It builds its view from the events and
//     from the staging area of its own session, and has no state or logic of its own.
//   - The staging area: the stage lists the files that the session staged as artifacts next to
//     those that the log names, whichever part wrote them. It reads the area again when the
//     staging repository changes (if-archive-watch). The ID of an artifact is its path; the stored
//     minutes are not listed because the minutes are the first tab
//     already. The session comes from the stage link and from nothing else: the stage reads no
//     staging area of another session.
//   - The page is rendered on the server with an empty view. A small inline script opens the
//     event stream. Every event of the stream is named after a region of the page (status,
//     origin, participants, artifacts, artifact, artifactlog, needs, bots, utterances) and carries the inner HTML of that
//     region, rendered on the server. The script only replaces the region. The first message
//     sends every region; later messages send only regions that changed, so a shown artifact is
//     not reloaded when someone speaks. A reconnect starts from the beginning of the log.
//   - Imported sessions (dec-session-import, risk-imported-conversation): when the log starts with
//     session.imported, the origin region names the source, the title and the participant who
//     imported it, says that the office did not see the conversation happen, and says while the
//     import is not complete. The status says "Imported" instead of "Live". A live session has an
//     empty origin region.
//   - Participants: every participant with its name, "agent" for agents, and a capture status:
//     imported (a speaker of an imported conversation), captured (joined with transcription),
//     paused, not captured, or left.
//   - Raised hands: a hand stays raised until its participant speaks (the next utterance.final
//     of that participant), raises it again (the new topic replaces the old one), or leaves. All
//     hands go down when the session ends. There is no hand.lowered event; the rule is open in
//     #24.
//   - The shown artifact: the last artifact.focused. Its ID is its path, and its ending decides
//     how the stage shows it. The stage reads the file from the archive (if-archive-read) and
//     embeds the HTML document in a sandboxed iframe (srcdoc, no scripts). A Markdown file under
//     "slides/" is a slide deck: the stage asks the render of the slides (if-slides-render) for
//     its fragment and puts the style sheet of the deck around it. An unknown file, a deck that
//     cannot be shown or another ending gives a note instead.
//   - Staged artifacts (concept-session-release): the stage reads as the stage of its session. A
//     staged file of its own session shows its content, read from the staging area; a
//     staged file of another session shows its stub.
//   - Needs attention (region needs): the raised hands with their topic and the agents whose
//     last reply stayed in their own chat. The region is empty, and the page shows nothing, while
//     neither exists. The agents block (region bots) lists each agent with its activity. A page that
//     was opened by a read-only link is read-only: no form, no field, no submit button.
//   - Minutes: the text of the last minutes.updated. The minutes are the first tab; the address
//     of an artifact answers the minutes for the reserved path "minutes", and the tab carries a
//     version of the text so a page that shows the minutes for its own focus reloads them. Messages (region utterances): the last 500 utterances that are not
//     off the record, with corrections applied, in one list that scrolls, in the order of the log. A typed
//     utterance is a line. The spoken sentences between two typed lines are one run: a button with the
//     avatars of the speakers, and the sentences behind it, hidden until the reader opens the run. The
//     page keeps the open runs when the region changes. The message box sits under the list. An imported utterance shows its original time
//     (UTC). A off the record utterance disappears.
//   - Activities (dec-agent-activity): next to the stream of the log, the stage watches the
//     activities of the participants (if-session-activity) with the same token: "working",
//     "working: <tool>", "waiting", or "answered only in its own chat" when an agent ended its
//     turn with a reply that nobody heard. They are not part of the log. If the watch fails, the
//     stage shows the session without them.
//   - After session.ended the status shows that the session has ended, and the stream sends "end"
//     and closes. When the link expires, an open stream shows that and also sends "end".
//   - The stage link may carry an address in the parameter "portal", chosen by the client that
//     created it. If it is a path on this server (one slash at the start, no backslash, no
//     control character), the header shows it as the plain link "Open in portal". Any other value
//     shows no link. The link carries no token and sends no referrer. The stage knows nothing of
//     the portal; the portal asks for its own sign-in.
//   - Static files (dec-ui-base): the page links two style sheets of the same origin, the base of
//     the design system and its own, at /stage/assets/<name>. They need no token because they
//     hold no session data. The name of a style sheet holds a hash of its content, so the answer is
//     cached for a year and a changed file has a new address. An unknown name answers 404. The
//     notice of the third-party licences is served there too.
//   - The look of the tenant (dec-tenant-theme): the stage link names its tenant. The page links the
//     style sheet of the theme of that tenant between the base and its own style sheet, so the
//     tokens of the theme win over those of the base and the layout of the page still applies. A
//     tenant without a theme, and every page without a tenant (the error pages), has only the
//     base. The stage reads the
//     theme and the display name through if-tenant-theme. The header shows the display name of the
//     tenant next to the brand (data-tenant-name).
//   - Theme files: GET /stage/assets/theme/<hash>/theme.css is the style sheet, made by Tenants
//     with the fonts at /stage/assets/theme/<hash>/fonts/<file>.woff2. The address holds a hash of
//     the content and no token and no tenant ID, so it does not tell that a tenant exists; it works
//     only while an active tenant holds the hash. The answer is 200 with
//     "Cache-Control: public, max-age=31536000, immutable", "X-Content-Type-Options: nosniff"
//     and "Content-Security-Policy: default-src 'none'", as "text/css; charset=utf-8" or
//     "font/woff2". An unknown hash, an unknown file and a name of a wrong form answer 404 without
//     data; another method than GET and HEAD answers 405.
//   - No external assets, no frontend build. A Content-Security-Policy allows style sheets of the
//     same origin, inline styles (artifacts in a frame bring their own), fonts of the same origin
//     (the fonts of a theme), the one inline script (by hash) and the event stream of the same
//     origin.
package stage
