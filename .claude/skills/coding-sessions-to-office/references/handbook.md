# Handbook: bring a coding session into the Office

The path of a session has five steps. Each step lists its commands and its pitfalls here. The
prompt templates are in `prompts/`. The paths in them are examples: replace them.

## 1. Fetch

- **Running session:** The Stop hook `scripts/sync.sh` does this by itself (see step 5).
- **Older or foreign session** (Claude Code Remote): only through the tool `list_events`, not from
  the shell. `list_events` returns the newest events first. Page back with `before_id = first_id`
  until `has_more` is missing. The filter `kinds` works only after the page is read, so a page can
  be empty.
- Use one small agent per session (Haiku is enough, it only extracts) with
  [prompts/extract.md](prompts/extract.md). The rule: real messages of Oliver (string content,
  `client_platform` ios or web_claude_ai, not synthetic, not from another session), the last answer
  of Claude before each, and the last answer at the end. For sessions that an orchestrator started,
  keep the brief as `orchestrator`. Drop everything else.
- **Pitfalls:** Messages of sub-agents ("Another Claude session sent a message") look like messages
  of a human. Do not let anyone retype by hand what comes as a file. A session can be locked with
  `elevated_session_untrusted_device`: then try nothing. Oliver must open it on the trusted device,
  or export it (next step). Mask secrets and links with a token.

### Export file

Use this step when a session cannot be read directly: it is locked, or the shared link is refused.

1. Oliver exports the session as JSON. The file has this form:
   `{entries:[{input, previousAssistantOutput:{time,text}, time}]}`.
   Each entry holds a message of Oliver (`input`, `time`) and the answer of the agent right before
   it (`previousAssistantOutput`).
2. Convert it:
   `scripts/export2office.py <export.json> "<title>" "<source>" > conversation.json`.
   The script masks secrets. The answer after the last message is not part of the export.
3. Import the result (step 2).

## 2. Import

- `office-web session import <file> --session ccr-<id>` (the title without additions such as
  "started by ...").
- Then fetch the log with event IDs: `office-web meeting events --session S --json` (pages of 1000,
  `--after`). The IDs of the utterances belong in the `Source:` lines of the notes.
- **Pitfall:** When the hub changes the session schema, it does not continue old sessions. A newer
  version migrates them itself on the first write. First rebuild `office-web` from `main`
  (`go build -o bin/office ./client` with the CGO flags from the Makefile).

## 3. Write

- One agent per session (Sonnet or Fable) writes the notes and the minutes with
  [prompts/notes-and-minutes.md](prompts/notes-and-minutes.md). Notes are atomic, the heading
  states the claim, and `Source: [IDs]` ends the note. Minutes: one item per speaker and thought,
  event IDs, decisions, tasks, open points. To write:
  `office-web note add --session S --tag T --file F`, then `office-web meeting join S --no-browser`,
  `office-web minutes update --session S --file F`, `office-web meeting leave --session S`.
- Check (small script): every note has a heading with `#`, a `Source:` line, only event IDs from the
  log, no keys or links with a token, and no duplicate headings.
- Write decisions only as guidelines, see SKILL.md.
- **Worktrees:** Every parallel agent works in its **own git worktree**. When you start it with the
  Agent tool, set `isolation: "worktree"`. The agent then gets its own checkout and cannot
  overwrite a file of another agent. It also puts its files in its own folder. A shared working
  directory mixes up files (this is how notes landed in the wrong session). The same holds for the
  files of a tenant: change them only in a worktree of the clone, never in the main directory.
- **Pitfalls:** An agent does not read its notes back after writing: check them yourself. Retyped
  pages can contain errors.

## 4. Release

- The end of a session releases everything when no registered human took part. With a human, a
  grace period of 24 hours runs. Released notes and minutes never change again (a correction is a
  new note).
- Check everything first and write the minutes. Then run `office-web meeting join S --no-browser`
  and `office-web meeting end --session S`. Or Oliver runs `scripts/release-all.sh` with his key.
- **Pitfall:** Whoever ends a session also releases what is still staged in it. Do this only on
  Oliver's instruction.

## 5. Maintain

- **The curator** turns the released sources into wiki pages. A tenant admin creates it as a team
  agent (`office team-agent create curator --template curator`). **Only a human may start it**
  (`scripts/run-curator.sh`, harness Claude Code through
  `npx -y @agentclientprotocol/claude-agent-acp`, model through `ANTHROPIC_MODEL`). No agent can
  change a definition. Where no human starts it, the curator runs as Fable sub-agents under
  `claude-web` with the role from `references/curator.yaml`. It then writes under the name of that
  agent.
- It writes the pages under `documents/<area>/`. One run per area
  ([prompts/curator-area.md](prompts/curator-area.md)), then one run for sources without a page
  ([prompts/curator-uncited.md](prompts/curator-uncited.md)), then the map, cross-links and lint
  ([prompts/curator-lint.md](prompts/curator-lint.md)).
- **The hook** `scripts/sync.sh` brings the running session into the Office after every turn
  (`cc2-<id>`). If the session has ended or cannot be continued, it starts `-2`, then `-3`. It
  belongs in the cloud environment or in the settings of the repository in which you work. In the
  repository of the Office itself, it does not belong in `main`.

## Facts that hold now

- Any member of the tenant can join an imported session.
- A human can release a session.
- When an agent joins and leaves, the hub releases the session.
- Ending an imported session that has no human member releases it at once.
- Released notes and minutes never change. Record new ones.
- After an end, the Stop hook starts a new session with the suffix `-2`, `-3`.
- The curator runs as Fable sub-agents under `claude-web` when an agent cannot start the team agent.
- Every parallel agent works in its own git worktree.

## How to start in a new environment

1. The hook is in `.claude/settings.json` (event `Stop`) and runs `scripts/sync.sh`.
2. Put `office-web` on the path. The hook also needs `jq` and `python3`.
3. If `office-web` is missing, the hook is harmless: it ends at once and changes nothing.
4. Check with `office-web whoami`.

## Pitfalls at a glance

| Pitfall | Result | Countermeasure |
|---|---|---|
| Messages of sub-agents as text | false messages "from Oliver" | filter by origin (`origin.kind == human`) |
| Schema change of the hub | join and minutes fail | update the hub and `office-web` |
| Ending a session with no human | immediate release | only on instruction, write the minutes first |
| Shared working directory | mixed-up files | every agent in its own worktree (`isolation: worktree`) and its own folder |
| Changing released notes | error `released and never changes` | new note that points to the old one |
| Starting or changing a team agent | `permission_denied` | a human starts and changes it |
| Locked session | `elevated_session_untrusted_device` | Oliver opens it on the trusted device, or exports it (see "Export file") |
| Key pattern `sk-` inside words | destroyed words | word boundary in the pattern |
