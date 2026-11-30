# UI options: stage and portal

Wireframes for review. Not part of the repository docs.

Rules for all options:
- Buttons never wrap their label. A group of buttons wraps as a whole, or folds into a "More" menu.
- Tab strips scroll sideways. They never wrap into rows.
- Every `data-*` attribute and id that the contract tests read stays.
- DB UX v3 CSS, system fonts, one accent colour, served by the hub.

## Stage

What matters: minutes, bot interaction, artifacts created in the session. People talk on an audio
channel, so the transcript is for checking, not for reading.

### Stage A: minutes first, bot rail on the right

```
+--------------------------------------------------------------------------------+
| (AO) Session weekly-planning  [live]          (AL)(GH)[NB][WB]   [Open portal] |
+---------------------------------------------------------+----------------------+
| [Minutes*] [Decisions 2] [Notes 3] [slides/road..] [..>]| NEEDS ATTENTION      |
+---------------------------------------------------------+ notes-bot asks:      |
|  written by notes-bot, updated 40 s ago                 | "Decision or wish?"  |
|                                                         | [Decision] [Wish]    |
|  Weekly planning, 28 Nov                                +----------------------+
|  AGENDA                                                 | BOTS                 |
|   1. Release 0.9 status ...                             | [NB] added date ...  |
|  DECISIONS                                              | [WB] created slides  |
|   - Ship 0.9 on Tuesday if e2e is green                 | (AL) to notes-bot .. |
|  OPEN                                                   |                      |
|   - Who owns the ingest queue?                          +----------------------+
|                                                         | [ message the bots ] |
|  > Artifact log (3)                                     +----------------------+
|                                                         | > Transcript         |
|                                                         |   Grace: Point 3 ... |
+---------------------------------------------------------+----------------------+
```

- The tab strip scrolls. The tab of the shared focus keeps its dot and its pulse.
- "Needs attention" shows a bot question or a raised hand. It is empty most of the time and then takes no space.
- The transcript is one collapsed line with the last sentence. It opens as a drawer.

### Stage B: three lanes, transcript as caption bar

```
+--------------------------------------------------------------------------------+
| header as in A                                                                 |
+----------------------------+---------------------------+-----------------------+
| MINUTES (live, always)     | ARTIFACT IN FOCUS         | BOTS                  |
|                            | [tabs scroll ->]          | thread + message box  |
| ...                        |  slides / document        |                       |
+----------------------------+---------------------------+-----------------------+
| Transcript:  Grace: Point 3, who takes the ingest queue ...      [open all v]   |
+--------------------------------------------------------------------------------+
```

- Minutes are always visible next to the shared artifact. Good for a big screen.
- Three columns are tight below about 1400 px. They fold to A on narrow screens.

### Stage C: screen share mode

```
+--------------------------------------------------------------------------------+
| header                                                                         |
+--------------------------------------------------------------------------------+
| [Minutes*] [slides] [docs] [tasks]                                             |
|                                                                                |
|                       artifact fills the page                                  |
|                                                                                |
+--------------------------------------------------------------------------------+
| [NB] notes-bot: added the release date ...    [Bots (4)] [Transcript]          |
+--------------------------------------------------------------------------------+
```

- Most calm. Bots and transcript are drawers that open over the artifact.
- Weakest for bot interaction: a bot question can be missed.

## Portal

What matters: browse the wiki, see that everything is ingested and up to date, review minutes.

### Portal 1: wiki home with knowledge health

```
+---------------+----------------------------------------------------------------+
| (AO) Office   | Tenant acme / Wiki                                [Search...    ] |
| Ada Lovelace  |                                                                |
|               | [Ingest queue 7] [Broken links 2] [Stale pages 4] [Minutes 12] |
| acme          |                                                                |
|  Wiki *       | Needs review                                                   |
|  Sessions     |  Minutes 28 Nov weekly-planning   [new]     [Review]           |
|  Members      |  Minutes 27 Nov retro             [new]     [Review]           |
|               |                                                                |
| Admin         | All pages        tags: [all] [roadmap 5] [decision 9] ...      |
|  Keys         |  Title            Summary         Tags       State            |
|  Tenants      |  Roadmap          ...             roadmap    up to date        |
|               |  Release plan     ...             release    stale: newer src  |
+---------------+----------------------------------------------------------------+
```

- The home is the wiki, not the tenant's session table.
- "Stale" means a page is older than the newest source it cites. The wiki interface already gives
  the newest-source time and the last change (architecture evidence, issue #235), so no new
  contract is needed for this. I have not checked how the wiki part exposes it in code.
- "Needs review" is open: no interface says who reviewed which minutes. See the questions.

### Portal 2: reviewing minutes (paper plus panel)

```
+---------------+------------------------------------------+---------------------+
| nav           | Wiki / Minutes / weekly-planning         | STATUS              |
|               | Weekly planning, 28 Nov     [Approve v]  | Ingested: yes       |
|               |                                          | Cited by: 2 pages   |
|               |  AGENDA                                  | Newest source: 14:32|
|               |   1. Release 0.9 status ...             +---------------------+
|               |  DECISIONS                               | FROM THIS SESSION   |
|               |   - Ship 0.9 on Tuesday ...             |  3 decisions        |
|               |  OPEN                                    |  2 tasks            |
|               |   - Who owns the ingest queue?           |  1 note             |
|               |                                          +---------------------+
|               |                                          | LINKS / BACKLINKS   |
|               |                                          |  Roadmap            |
|               |                                          |  Release plan       |
+---------------+------------------------------------------+---------------------+
```

- The minutes read like a page. The panel answers "is this in the wiki, and where".
- "Approve" only appears if we add a review step. Not in the current architecture.

### Portal 3: session page with sub-navigation

```
Session weekly-planning                      [Release now]   [More v: Object, Trim, Delete]
[Minutes*] [Decisions and tasks] [Notes] [Transcript] [Release]
```

- Replaces the wall of eight sections. One view at a time, minutes first.
- The action bar is one row. Destructive actions sit in "More", with the existing confirm pages.
- "More" needs a menu. A `<details>` element works without scripts and keeps the portal CSP.

## Questions for the maintainer

1. Stage: A, B or C? My pick is A, with the "Needs attention" block from this page.
2. Portal: is the wiki home the right start page for a member, or should it stay the session list?
3. Does "review minutes" mean reading them, or an explicit approval that the hub records? An
   approval is a new interface and a new decision. Reading needs nothing new.
4. "Up to date" for the wiki: is "page older than its newest cited source" the right test?
