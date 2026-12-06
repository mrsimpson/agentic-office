# The three roles around the wiki

Three agents share the work on the knowledge of a team. They differ in where they work, what they
read and what they may write. Keeping them apart keeps the wiki trustworthy.

| | Note taker | Archivist | Curator |
|---|---|---|---|
| **Works** | In a meeting, always | In a meeting, when it helps | Outside a meeting, on one task |
| **Starts** | With the meeting | With the meeting | A person, a schedule or CI starts it |
| **Reads** | Only what was said in the meeting | The whole wiki | The released sources and the pages |
| **Writes** | Sources: minutes, decisions, tasks, notes | Nothing, it only speaks | Pages and maps |
| **Name in the template** | `note-taker` | `archivist` | `curator` |

## How they work together

```text
  Meeting                              Wiki
  ───────                              ────
  people speak
      │
      ▼
  note taker  ──── sources ────▶  (released after the meeting)
                                        │
                                        ▼
                                    curator  ──── pages, maps ────▶  the wiki
                                                                       │
  archivist  ◀─────────────── reads ──────────────────────────────────┘
      │
      ▼
  answers in the next meeting
```

The note taker and the curator never meet. The sources are their handover.

## The note taker

The note taker captures a meeting as memory, and only from what was said in it. It does not look
at the wiki. That way a source depends on the meeting and on nothing else, and it can stay as it
was released.

- It corrects transcription errors first, when it is sure of the right words, for example a
  name or a number that the speech recognition heard wrongly. The original sentence stays in the
  log.
- During the meeting it writes the minutes as one item per finished thought. An item has one
  speaker. It never merges the words of two speakers, so a reader can tell who said what.
- After the end it condenses the stored minutes once, before the release: one item per thought
  with its outcome, across speakers, with each speaker named in the sentence. An objection stays
  an item of its own. A person can also start the note taker with this task later, as long as the
  meeting is not released.
- It records decisions with their reason and effects, creates tasks and writes short notes. Each
  note holds one idea that holds beyond the meeting, and it is complete without the meeting. A
  status or a step of the work is not a note.

## The archivist

The archivist researches for a running meeting. It only reads. It writes no minutes, notes or
pages, so the record of the meeting stays the work of the people and of the note taker.

- It starts its own research when a new topic has clearly started. It answers a direct question
  at once.
- It hands longer research to a subagent that runs on a cheap model, so the research does not
  slow the meeting down.
- It speaks when asked, or when what it found changes what the team is about to do, for example
  when an earlier decision covers the topic. It names the page where it found the answer.

## The curator

The curator keeps the wiki. It runs outside a meeting, on one task that someone gives it, for
example "ingest the queue". Nobody can answer its questions, so it decides by itself and ends
with a list of the pages that it changed.

- It turns released sources into pages, merges them into existing pages and links related pages.
- It keeps each page in at least one map and gives each page a summary and a status.
- It replaces a decision with a new decision record that points to the old one.
- It looks for contradictions, outdated pages and broken links, fixes pages and reports the rest.

## Why three and not one

- **Different rights.** The archivist only reads, the note taker writes sources, and the curator
  writes pages. A mistake of one does not spread to the other two.
- **Different times.** The note taker and the archivist must be quick and quiet in a meeting.
  The curator may take its time.
- **Different information.** Only the note taker is bound to the meeting. Only the curator
  needs the whole wiki to write.

A small team can start with the note taker and add the others later.

## Read more

- Get the three agents: [Agent templates](agent-templates.md) and
  [Share an agent with the team](../how-to/agents/share-with-the-team.md).
- Start the curator: [Run an agent once, without a meeting](../how-to/agents/run-once.md).
- The exact role texts: [Agent templates in the reference](../reference/agent-templates.md).
