# The wiki of the team

A meeting produces words. A week later, most of them are gone, and the team asks the same
questions again. The wiki is the place where what the team says becomes what the team knows.

This page explains what the wiki holds, how a meeting ends up in it, and who does the work. It
uses the pattern of the *LLM wiki* by Andrej Karpathy: agents read what the team leaves behind and
keep linked pages up to date, so that knowledge builds up and nobody has to find it again for
every question.

## Two kinds of things

| | Sources | Pages |
|---|---|---|
| **What they hold** | What happened: minutes, decisions, notes | What the team knows now, for example everything about one customer |
| **Who writes them** | The note taker and the people of a meeting | Humans and agents, mostly the curator |
| **Can they change?** | Never, once released. A correction is a new record that points to the old one. | Yes, at any time. Git keeps every version. |

The transcript of a meeting is neither. Only the people who took part read it. Every member of
the tenant reads the wiki.

## From a meeting to a page

1. **During the meeting,** the note taker writes the sources: minutes, decisions, tasks and
   notes. They wait in a staging area.
2. **After the meeting,** a human who took part releases the meeting. If nobody objects, the hub
   releases it after a grace period (24 hours by default). A sentence that a speaker marked off
   the record is never part of it.
3. **When the sources are released,** the curator reads the sources of the meeting. It updates
   the pages that each source touches, links them and cites the source. Then it sets the
   ingested date of the meeting, also when the meeting added nothing new. The ingest queue
   holds the sources that no agent has read since they were written.
4. **Later,** anyone searches the wiki or follows the links. In the next meeting, the archivist
   brings in what the team already knows.

The wiki has three operations. All of them are work for an agent, because the hub has no model.
It only stores and checks.

- **Ingest:** read a new source, and write or update the pages that it touches.
- **Query:** answer a question from the pages, and name the pages and sources that you used.
- **Lint:** look for contradictions, outdated statements, pages that nothing links to, topics
  without a page and broken links.

## An example

In a meeting, Ada says that the price for the customer Acme goes up in March. The note taker
writes a note: "The price for Acme rises in March." It cites the sentence that it comes from. The
meeting is released the next day.

The curator finds the note in the queue of sources that no page cites. It adds the price to the
page about pricing and to the page about Acme, links both pages, and cites the note. The note
itself does not change.

Weeks later, someone asks in a meeting what Acme pays. The archivist follows the links from the
overview page, finds the page about Acme, and answers in one sentence with the name of the page.

## Why this way

- **Sources stay true.** A page may be rewritten many times. The sources show what was said, so
  you can always check a page against them.
- **Nothing off the record spreads.** A sentence that is off the record stays out of every
  source, so no page can contain it.
- **One writer for the pages.** The people in a meeting are busy talking. A curator works on
  its own time and keeps the wiki consistent.

## Read more

- Who does which work: [The three roles around the wiki](three-roles-around-the-wiki.md).
- The methods behind the rules: [The methods behind the wiki](methods-behind-the-wiki.md).
- Do it: [Release what a session created](../how-to/participate/release-a-session.md),
  [Work on documents](../how-to/participate/documents.md) and
  [Teach the agent the memory of the team](../how-to/agents/memory-of-the-team.md).
- The technical view: [the architecture](../architecture/).
