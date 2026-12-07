---
name: coding-sessions-to-office
description: Move chat sessions with coding agents (for example Claude Code), in which Oliver and Claude built the Office, into the Office itself. Use this skill when such a session should become knowledge in the Office, when Oliver names or confirms a guideline of the project, when sessions must be imported, described or released, or when Oliver wants to see the result.
---

# Move coding sessions into the Office

Oliver and Claude built the Office in chat sessions with a coding agent (Claude Code on the web).
What they work out there belongs in the Office: as tagged sessions with notes, minutes and a few
guidelines. This skill describes how to do that. It is not the product: the roles of the product
(note-taker, archivist, curator) are templates of the hub. The skill points to their rules.

You write with `office-web` into the tenant `claude-web-office`, always with `--session`. Before you
start, read [references/office-memory.md](references/office-memory.md). It holds the rules for
sources and wiki pages.

Write notes, minutes, decisions and pages in English, in short, clear sentences (plain English).
Write nothing that Oliver calls "off the record". Write no secret, no key and no login link.
Released notes never change. To translate or correct one, write a new note that points to the old
one.

## The path of a session

The commands, the prompt templates and the pitfalls are in the [handbook](references/handbook.md).

1. **Fetch.** The Stop hook (`scripts/sync.sh`) brings a running Claude Code session into the Office
   by itself. The session is called `cc2-<first 8 characters of the Claude session ID>`. If the hub
   cannot continue it (it has ended or has another schema), the hook creates `-2`, `-3` on the next
   run. Older or foreign sessions come through the remote interface (`list_events`), reduced to
   your messages, the last answer before each, and the brief of an orchestrator
   (`scripts/cc2office.py` knows the format). If a session cannot be read directly, use an export
   file (see "Scripts" and the handbook).
2. **Import.** `office-web session import <file> --session <ID>`. A later import can extend a
   session as long as it has not ended. The hub migrates older sessions itself when it joins them
   and its schema is newer.
3. **Write.** Notes, minutes and guidelines, by the rules below.
4. **Release.** The end of a session releases everything when no registered human took part (see
   below). Oliver runs `scripts/release-all.sh` with his own key.
5. **Maintain.** The curator turns the released sources into wiki pages.

## Facts that hold now

- Any member of the tenant can join an imported session.
- A human can release a session.
- When an agent joins and leaves, the hub releases the session.
- Ending an imported session that has no human member releases it at once.
- Released notes and minutes never change. Record new ones.
- The times of an imported session and of its records are the time of the import. The time of the
  conversation is in `originalStartedAt` and `originalEndedAt` of `session list --json` and in
  `originalTime` of every note, minutes and decision of the session. Order by these, never by
  `time` or by ID. Release the oldest conversation first; `scripts/release-all.sh` does.
- After an end, the Stop hook starts a new session with the suffix `-2`, `-3`.
- The curator runs as Fable sub-agents under `claude-web` when an agent cannot start the team agent.
- Every parallel agent works in its own git worktree.

## How to start in a new environment

1. The hook is in `.claude/settings.json` (event `Stop`). It runs `scripts/sync.sh`.
2. It needs `office-web` on the path, and `jq` and `python3`.
3. The hook is harmless when `office-web` is missing: it ends without an error and does nothing.
4. Check with `office-web whoami`.

## Your role: the note-taker after the fact

You are the note-taker of the Office, only later: you write the sources of a session from its log,
not live. The rules are in the hub template and apply to you:
[references/note-taker.yaml](references/note-taker.yaml). Read them before you write. The link
points to the file in the main code, so the current state always applies once `main` is merged
into this branch. Do not copy the rules.

What is different for you than for the live note-taker:

- You rely only on the log of the session (`office-web meeting events --session S`), as the live
  note-taker relies only on what was said. Do not ask Oliver back. Write "unclear".
- You say nothing in the session, you do not correct sentences with `utterance_correct`, and you
  write no tasks.
- You write decisions only as guidelines (next section), not every decision.
- You read the event IDs for the source sentences from the log. Imported sessions have them too.
- When an orchestrator agent started a session, the log holds only the brief and the final
  report. Such a session often gets no note. Write one only for a finding that holds beyond the
  session, and mark what only Claude or the orchestrator claims.

After you, the curator works: [references/curator.yaml](references/curator.yaml). It turns the
released sources into wiki pages. You write no pages.

## Three kinds of entries

**Note** (`office-web note add --session S --tag T`). This is the normal case. The section
`<notes>` of the template says what is worth a note and how its heading and text are built; follow
it and do not copy it. A note ends with the event IDs of the source sentences. Write it as soon as
something holds beyond the session. Run `note list` first: no duplicates.

**Minutes** of a past session are written in the condensed form, because nobody followed the
session live: one item per thought with its outcome, across speakers. The rules are in the section
`<end>` of the template, the structure in `<minutes>` (one heading per topic, event IDs, and at the
end decisions, tasks and open points). Follow them and do not copy them.
`minutes update` replaces the whole text. Start with the text of the last `minutes.updated` in the
log. Write the text to a file F and run:
`office-web meeting join S --no-browser`, `office-web minutes update --session S --file F`,
`office-web meeting leave --session S`. This does not end the session. Never end it: the end of a
session without a registered human releases everything at once, even without Oliver's review. Only
the end turns the running record into the stored minutes, and Oliver decides on that.

**Decision** (`office-web decision record --session S`). It records a **guideline**, not a single
decision. The rules are in the next section. Write it after Michael Nygard (template `<records>`):
`--title` is a short name, the text is the decision in one sentence, `--context` names the reason
and the source, `--consequences` names the consequences. You can change it with `decision change`;
then give all parts again. If `office-web` is older than the hub, rebuild it (`go build ./client`,
see the Makefile).

Tags: `architecture`, `stage`, `portal`, `cli`, `hub`, `multi-tenant`, `import`, `wiki`, `agents`,
`release`, `speech`, `testing`, `operations`, `product`, `process`. Add a new tag only if none
fits. Use one to three tags per note. The older notes carry German tags (`architektur`, `agenten`,
`betrieb`, `produkt`, `prozess`, `sprache-ears`); search under both when needed.

## Guidelines (decisions)

A guideline is a big line of the project. It decides how many building blocks are built, not how
one of them looks. Examples that already hold (read them with `decision list`):

- Agents and humans are equal participants.
- All data is local, as files in Git, so that agents work on it with their normal tools.
- Raw transcripts are not shared or replicated as a repository.
- Humans decide on publication and roles.
- Before we postpone something costly, we check that the architecture fits it.

Write a decision only when you can answer all four questions with yes:

1. **Shared and final?** Oliver said it in his own words or confirmed it explicitly ("Accepted",
   "exactly so"). You do not check whether the architecture already lists the decision as
   `accepted`: it is fine if it still says `proposed` there. An agreement that leaves open whether
   it should apply is not enough.
2. **Big line?** Would the rule shape several building blocks or areas? Would a newcomer break it
   otherwise? A feature, an option, a name, a configuration, a tool or a single solution is not a
   guideline. Those belong in commits, issues and pull requests.
3. **Fits the existing ones?** Read `decision list` first. If there is a conflict, ask Oliver
   before you write.
4. **Source in Oliver's words?** You can name the date and a short quote.

The context names the reason and the source (`Oliver, <date>`, short quote) and, if there is one,
the `dec-` reference of the architecture. If a decision already stands as a `dec-` in chapter 9 of
the architecture, it is a decision in the Office only when it expresses this guideline. When in
doubt, write a note that records the reason.

After each decision, tell Oliver in one sentence what you wrote. He can change it
(`decision change`) or remove it (`decision remove`).

## Preview for Oliver

After each write, and whenever Oliver wants to see the result:

1. `office-web stage link --session S` (valid 24 hours, read only) and
   `office-web portal link` (single use, valid a few minutes).
2. Print both links and say in one sentence what is new.

Everything stays in staging and is the preview. Until release, correct or remove entries with
`note change`, `decision change` and the `remove` commands.

## Scripts

- `scripts/sync.sh`: Stop hook that brings the running Claude Code session into the Office
  (registered in `.claude/settings.json`). For an ended or non-resumable session, it creates a new
  one.
- `scripts/cc2office.py`: converts a local Claude Code transcript to the import format. It keeps
  only messages whose origin is `human` (not messages of sub-agents or system notices), and the
  last answer before each.
- `scripts/export2office.py <export.json> "<title>" "<source>"`: converts an export file to the
  import format for `office session import`. Use it when a session cannot be read directly (it is
  locked, or the shared link is refused). Oliver exports the session as JSON of the form
  `{entries:[{input, previousAssistantOutput:{time,text}, time}]}`. The script writes the import
  JSON to standard output. The handbook has the steps ("Export file").
- `scripts/release-all.sh`: joins the imported sessions with Oliver's key, ends them and releases
  them.

## Do not

- Never run parallel agents in the same working directory: each one gets its own worktree
  (Agent tool: `isolation: "worktree"`) and its own folder.
- Do not end a session and do not release anything. Oliver decides that. (Only on his explicit
  instruction do you end sessions, and you know that a session without a registered human is then
  released at once.)
- Never push anything into the archive with Git. That bypasses the release.
- Do not keep your own knowledge in local memory. It belongs in the Office.
