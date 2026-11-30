# Development Plan: agentic-office (feat/revamp-ui-db-ui-elements branch)

*Generated on 2026-11-28 by Vibe Feature MCP*
*Workflow: [epcc](https://codemcp.github.io/workflows/workflows/epcc)*

## Goal
Revamp the web UI of the stage (`hub/stage/web`) and the portal (`hub/portal/web`):
- DB UX Design System as technical base, without DB fonts and with a neutral colour theme, so a DB theme can be applied later.
- Fix the layout: buttons that wrap into several rows, sections that are hard to understand.
- A dev server for the frontend in the Go codebase.

## Key Decisions
- **Base: DB UX Design System v3, CSS only** (`@db-ux/core-components` and `@db-ux/core-foundations`, 6.5.0 at the time of writing). `db-ui/elements` (Gen 2) is frozen and reaches EOL at the end of 2026, and it needs JS web components. Maintainer, 2026-11-28.
- **CSS delivery: option B.** The hub serves the CSS and the pages allow `style-src 'self'`. Maintainer, 2026-11-28. Who owns the route is open (see Open questions, Q1).
- **Dev server: fixture preview in Go.** Real templates, fixture data, live reload. No hub, no session, no Node at runtime. Maintainer, 2026-11-28.
- **Stage: option A** (wireframes in `.vibe/ui-options.md`). Minutes first, scrolling tab strip, bot rail, transcript as a collapsed drawer. The stage stays read-only (no message box). Maintainer, 2026-11-28.
- **Portal start page: the wiki home** of the tenant. "Up to date" means a page is not older than its newest cited source. Maintainer, 2026-11-28.
- **Reviewing minutes** applies to running sessions only; ended sessions are archive and read-only. Running-session review (mark off the record, rework requests, trim) is tracked in **#293** and is out of scope here. Maintainer, 2026-11-28.
- **Templates and CSS move out of Go strings into files** that are embedded with `go:embed`. The dev preview reads the same files from disk, so a change shows without a rebuild. Agent proposal, to confirm.
- **Session page: CSS-only views** (all sections stay in the HTML, one is shown by CSS). Contract tests that read `data-*` attributes on the session page keep working, and the portal needs no new routes or scripts. Agent proposal, to confirm.
- **Stage CSP keeps `'unsafe-inline'` for styles.** Slide and document artifacts are shown as sandboxed `srcdoc` iframes whose own `<style>` blocks depend on it. The change is to add `'self'`, not to replace it. Found in `hub/stage/artifact.go`.

## Notes
- Both pages are Go string constants today: `hub/stage/web/web.go` (334 lines) and `hub/portal/web/web.go` (437 lines). The stage view model (`view`, `participantView` and others) is unexported in `hub/stage`, so fixtures for the stage must live in that package. The portal has the same shape.
- No shared package is allowed, so each page keeps its own page CSS. The DB UX base is one file, served once.
- `make arch` rules: every Go package belongs to a building block by path, and an import is allowed only along interfaces. A new Go package needs an owner in chapter 5. `hub/main.go` belongs to `bb-office-hub`, the parent of `bb-stage` and `bb-portal`, so it may wire them.
- Contract tests read ids and attributes of both pages. Keep these stable: `data-participant`, `data-capture`, `data-utterance`, `data-artifact`, `data-minutes`, `data-form`, `data-nav`, `data-session`, `data-tenant`, `data-empty`, `data-notice`, `data-error`, region ids (`status`, `origin`, `participants`, `artifacts`, `artifact`, `artifactlog`, `utterances`). The stage test counts `data-utterance` per region, so a bot feed must use another attribute.
- The DB UX bundle defines no `--db-font-family-sans`; the font comes from the DB theme package. Our theme file defines system fonts. The bundle contains only an inline icon fallback font, no DB font files. Icons stay out of the first stage.
- DB UX components are used as CSS classes and `data-*` attributes (`db-button`, `data-variant="brand"`, `db-notification`, `db-tag`, `db-table`), not as custom elements. I read the CSS selectors, not the component docs. The exact markup of each component is to be checked before a template uses it.
- Licence: Apache-2.0. The served CSS must keep the licence notice. No DB logo or other DB brand asset goes in.
- Per AGENTS.md: one issue per work package, a branch `issue-<n>-<topic>`, a PR with `Closes #<n>`, `make test` and `make e2e` before push, `make arch` before commit, an `architecture` issue instead of changing accepted decisions. This branch name (`feat/revamp-ui-db-ui-elements`) holds the planning only and will be replaced by the work package branches.

## Answers to Q1 to Q5 (maintainer, 2026-11-28)
- Q1: stage and portal each serve their own copy of the CSS (`/stage/assets/`, `/portal/assets/`). No new building block.
- Q2: the built CSS is committed. Node is build tooling in `scripts/` only. WP1 records this as a `proposed` decision.
- Q3: "Needs attention" shows raised hands and unspoken agent replies. The bot feed shows agent utterances and activity. No new data.
- Q4: no stale tile and no state column in this epic. Follow-up `architecture` issue: the wiki list carries trust data.
- Q5: the wiki home replaces the tenant start page. Sessions move to `/portal/t/<tenant>/sessions`. Navigation: Wiki, Sessions, Members.
- Still open, agent proposals: files via `go:embed`, CSS-only session views. These stay as proposed and are confirmed in WP2 and WP7 reviews.

## Open questions (all answered, kept for the record)
1. **Q1, owner of the CSS route.** The maintainer chose "the hub serves it". With no shared package, one file for both pages needs an owner. Options: (a) a new building block with its own interface that stage and portal require; (b) stage and portal each serve their own copy under their own prefix, `/stage/assets/` and `/portal/assets/`, with `style-src 'self'`. (b) adds no building block and keeps the no-shared-package rule, but ships the base twice. I recommend (b). The route needs no token (static, no session data), which matters on the stage because its links carry a token.
2. **Q2, Node for the CSS build.** The base comes from npm. A small script under `scripts/` would pick the components we use, drop fonts, add our theme and write the result into the repository; the CSS is committed, so a Go build needs no Node. This follows the docsite precedent (`dec-docsite`: tooling, not a building block). It needs a `proposed` decision because `dec-web-portal` rejected "a frontend build". I recommend committing the output.
3. **Q3, bot feed on the stage.** The data has no "bot asked a question" signal. What exists: raised hands with a topic, agents whose reply was "answered only in its own chat" (`unspoken`), agent activity, and utterances by agents. Proposal: "Needs attention" shows raised hands and unspoken replies; the bot feed shows utterances by agents plus their activity. No new data. Is that enough?
4. **Q4, stale tile. Checked, answer: no.** `ListArtifacts` returns `Artifact` (path, schema, title, summary, tags, source) with no trust data. `Trust` (last change, newest source time, status draft/reviewed/outdated) comes only from `GetArtifact`, one page per call. So a stale count over the whole wiki would need one call per page (N+1), or a wiki API extension (trust in the list, or a "list stale" call). Decision for this epic: the home shows ingest queue, broken links and new minutes. The "stale" tile and the per-page state column are NOT in this epic; the page itself keeps showing its trust block. Follow-up `architecture` issue: "Wiki: stale pages in the list". The per-page state in the list is the same follow-up. Maintainer to confirm.
5. **Q5, tenant start page and sessions.** The wiki home replaces the session list at `/portal/t/<tenant>/`. The list moves to `/portal/t/<tenant>/sessions` and the navigation gets Wiki, Sessions and Members. This changes the documented addresses, so tests and `if-portal-web` text change in place (no backward compatibility). OK?

## Explore
### Tasks
*(none open)*

### Completed
- [x] Created development plan file
- [x] Read both templates, the stage view model and the related decisions
- [x] Read the DB UI README: Gen 2 is EOL at the end of 2026
- [x] Checked `@db-ux/core-components` 6.5.0: CSS classes and data attributes, no font files, sizes
- [x] Checked the architecture test rules and where new packages may live
- [x] Maintainer chose base, CSS delivery, dev server, stage option A, wiki home, review scope
- [x] Opened #293 for running-session review

## Plan
### Tasks
- [x] Maintainer answers Q1 to Q5
- [x] Create the epic, one issue per work package, and the follow-up `architecture` issue for stale pages. Epic #303; WP1 #294, WP2 #295, WP3 #296, WP4 #297, WP5 #298, WP6 #299, WP7 #300, WP8 #301; stale pages #302.
- [x] Code phase

### Work packages
Order follows the dependencies. Each is its own issue, branch and PR.

**WP1: Architecture (decision, ch. 5 and 9, evidence)**
- Record `dec-ui-base` as `proposed`: DB UX v3 CSS only, system fonts, neutral theme, served by the hub, built by tooling and committed. Rejected: db-ui/elements Gen 2 (EOL, needs scripts), web components (scripts, CSP), a frontend app (`dec-web-portal`), inlining the CSS in every page (size, two copies in every response).
- Update `if-stage-web` and `if-portal-web` text: the static CSS address, the CSP, the wiki home, the new addresses. Describe responsibilities only, no file paths or build steps.
- Add the evidence rows. `make arch` passes with `--strict`.

**WP2: Templates and CSS become files (refactor, no visual change)**
- Move the page, region and error templates and the CSS of stage and portal into embedded files. Keep the Go API (`web.Page`, `web.RegionTemplates`, `web.ErrorPage`, the CSP constants).
- Acceptance: all contract and e2e tests stay green without edits.

**WP3: Dev preview (the dev view)**
- A subcommand of the hub binary, `office-hub preview`, serves the stage and portal pages with fixture data on one local address. It is not served by a normal hub run.
- Templates and CSS come from disk, so a change shows after a browser reload; a small script polls a change marker and reloads on its own. The preview adds no auth and listens on localhost only.
- Fixtures cover: a live session with many tabs, long names and a raised hand; an agent with the `unspoken` state; an empty session; an imported session; a deleted session; a portal session with every release state; a wiki index with many tags; an empty tenant; an error page. Narrow and wide screens are checked by resizing, not by fixtures.
- `make ui-dev` starts it. A short developer page in `docs/site` or the README says how.
- Acceptance: one contract test renders every fixture and fails on a template error, so a broken template cannot ship. No test depends on timing.

**WP4: Base CSS, theme, route and CSP**
- `scripts/` tool: install the pinned `@db-ux` packages, select the components in use, drop fonts, add our theme file (system fonts, neutral colours, light and dark), write the CSS and a licence notice into the repository.
- Serve the file per Q1. `style-src` becomes `'self' 'unsafe-inline'` on the stage, `'self'` on the portal. `font-src` and `img-src` stay closed until a decision needs them.
- Measure and record the size (plain and compressed) in the issue. No budget is set before the measurement.
- Contract tests: the CSS address answers without a token, with `text/css` and cache headers, and both CSPs still contain `default-src 'none'`; the portal still has `frame-ancestors 'none'`.

**WP5: Stage option A (read-only)**
- Header: brand, session, status, participant stack (the capture ring and activity dot stay), link to the portal.
- Left: a scrolling tab strip with Minutes as the first tab, then the artifacts; the shared-focus dot and the pulse stay; the artifact log is a collapsed line. Left column scrolls, not the page.
- Right: "Needs attention" (empty = no space), bot feed, transcript drawer with the last sentence as its summary.
- The script keeps the own-focus behaviour and gets a Minutes tab; the CSP hash follows from the script text.
- Narrow screens: one column in the order minutes, attention, bots, transcript.
- Acceptance: contract tests for the stage pass with edits only where an address or a region changed; no button or tab wraps at 360, 768, 1280 and 1920 px (checked by hand in a browser, recorded in the PR).

**WP6: Portal shell and wiki home**
- Navigation: tenant switch, Wiki, Sessions, Members, admin. Page header with one action bar.
- Wiki home: tiles (ingest queue, broken links, new minutes), "Needs review" (minutes not yet cited), tag filter, page list, search. No stale tile and no state column until the wiki list carries trust data (Q4, follow-up issue). Existing wiki pages keep their addresses.
- Sessions list at the new address with the same data as today. Tables become cards on narrow screens.

**WP7: Minutes review page and session page**
- The minutes of an archive session read like a page, with a side panel: ingested or not, cited by, newest source, what the session produced (decisions, tasks, notes), links.
- Session page: sub-navigation (Minutes, Decisions and tasks, Notes, Transcript, Release) done with CSS only. One action bar: Release (primary), Object, and "More" (a `<details>` element) with Trim and Delete. No control wraps its label; the group wraps as a whole.
- Running sessions keep today's "as opened" notice and read-only view.

**WP8: Documentation**
- README or developer page for `make ui-dev` and for how to rebuild the CSS. The user guide screenshots or descriptions of stage and portal if they exist (to check). Changelog is generated (release-please), so no manual entry.

**Follow-up issues (not in this epic)**
- #293 running-session review.
- Stale pages count needs wiki API data (only if Q4 says so).
- An optional DB theme switch, once DB uses it.

### Completed
- [x] Wrote the work breakdown and the open questions

## Code
### Tasks
- [x] WP1 (#294): committed, pushed, PR #304 open with auto-merge (waiting for CI)
- [x] WP2 (#295, PR #306), WP3 (#296 and #307, PR #309), WP4 (#297, PR #310), WP5 (#298, PR #311), WP6 (#299, PR #312), WP7 (#300, PR #313), WP8 (#301, PR #314) merged. WP1 was PR #304. Epic #303 closed.

### Completed
- [x] WP1 text: `dec-ui-base` (proposed) in ch. 9, `if-stage-web` and `if-portal-web` text in ch. 5, four evidence rows. `make arch` passes (0 errors, 0 warnings, 0 hints).

## Commit
### Tasks
- [ ] *To be added when this phase becomes active*

### Completed
*None yet*



---
*This plan is maintained by the LLM. Tool responses provide guidance on which section to focus on and what tasks to work on.*
