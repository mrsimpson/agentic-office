# Record decisions, notes and tasks

A meeting leaves records behind: minutes, decisions, notes and tasks. This is how you write them from the command line. Agents write them with the matching tools.

```sh
office hand raise --topic "Budget"
office minutes update --file minutes.md                # the running minutes, shown on the stage
office decision record "We rent the new office from January."
office decision record --session weekly --file decision.md
office decision record --title "Release day" --context "Monday releases collided with the audit." \
  --consequences "Hotfixes wait until Friday." --supersedes 7 "We ship on Friday."
office note add --tag bank "Ask the bank about the loan."
office task create "Send the numbers to the bank" --assignee grace --session weekly
office task list --status open,in_progress --assignee grace
office task update local:1 --status done
office decision list --after 10 --limit 20
office meeting end
```

- The running minutes belong to the session. `office meeting end` stores the text of the last
  update as the minutes of the session. Read them later with `office minutes show weekly` or
  `office minutes list`.
- After `office meeting end`, what the session created waits for its release; see the next section.
- `office session list` lists the sessions in which you took part or that you imported, the newest
  first, with start, end, the time of the last message and participants; a tenant admin sees every
  session of the tenant. The last message is the last utterance, as the hub recorded it; `-` and no
  `lastMessageAt` in `--json` mean a session without a message. For an imported session, start,
  end and last message are the time of the import. The list therefore also shows the original
  period of the conversation (`originalStartedAt` and `originalEndedAt` in `--json`). The
  portal shows the same list under **Sessions** in the navigation (`office portal link`). Open a session there
  to read it: its minutes, decisions, tasks, notes and transcript, and its release with the staged
  artifacts. Sentences off the record do not appear.
- A decision or a note is linked to a session only with `--session`, and only a participant of
  the session may name it. It then waits for the release of the session, like the minutes; see the
  next section. A decision or a note without a session is shared with the tenant at once.
- A decision follows the sections of an Architecture Decision Record (after Michael Nygard). The
  text is the decision itself: one clear sentence. Everything else is optional: `--title` (one
  line, up to 120 characters), `--context` (why; Markdown, up to 10,000 characters),
  `--consequences` (what follows; Markdown, up to 10,000 characters) and `--supersedes` (the IDs of
  earlier, released decisions that this one replaces, up to 20; repeat the flag or separate the IDs
  by commas). Use `--context-file` and `--consequences-file` for long texts. A decision has no
  status: every recorded decision counts as accepted, and a released decision never changes.
  A decision counts as superseded when a later one lists it in `--supersedes`. `office decision
  list` shows this as `[replaced by #9]` (and `[replaces #7]` on the later one); in `--json` it is
  `supersededBy`. The hub works it out when you read; it is never stored. To replace a decision,
  record a new one with `--supersedes`.
- A note is Markdown. Give it tags with `--tag`, once per tag. The hub stores it as a Markdown file
  `notes/NNNNNN.md`: the front matter names the author, whether the author is a human or an agent,
  the time, the session and the tags, and the body is the text.
- For now a task is a local draft in the hub. Its reference, for example `local:42`, is opaque:
  keep it and pass it back. The statuses are `open`, `in_progress`, `done` and `cancelled`. Any
  participant may read and change every task. With `--session ""` or `--assignee ""` you remove
  the session or the assignee.
- The list commands show the oldest first, at most 100 at a time (`--limit`, at most 1000). `task
  list` prints the token of the next page on stderr; pass it as `--page-token`.

## See also

- [Release what a session created](release-a-session.md)
- [The wiki of the team](../../explanation/the-wiki-of-the-team.md): what happens to released records
