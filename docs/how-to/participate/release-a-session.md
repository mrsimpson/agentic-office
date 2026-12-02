# Release what a session created

Every member of the tenant reads the artifact repository, and nothing can be taken out of it
again. So what a session creates waits in a staging area of the session until it is released.
Only the people and agents who took part read it there.

```sh
office meeting end                     # prints when the hub releases the session
office session release weekly          # release it now
office session hold weekly             # or object: the hub then does not release it
office meeting end --release           # end and release in one go
office session release weekly --accept-quotes <token>   # release despite quotes (see below)
```

- **Who releases.** Every human who took part may release or object, also after leaving. An agent
  never does; the hub refuses it. If no human took part, for example a meeting of agents or an
  import that only agents worked on, the hub releases the session at its end.
- **The grace period.** Otherwise the hub releases the session 24 hours after its end. The operator
  sets another length for the whole hub with `office-hub -release-grace-period 2h`.
- **During the grace period** you can still mark your own sentence off the record. That mark reaches
  no local log and no agent any more: correct the staged files yourself, ask their authors, or
  object with `office session hold`. An objection holds the session until a human releases it.
- **The release** moves everything the session staged into the artifact repository in one commit,
  with you (or the hub) as the author, and the authors of the artifacts as co-authors.
- **A path that is taken.** The release replaces only the stub of a staged artifact, or writes
  where no file is. If someone pushed their own file at that path, for example while the hub was
  down, the release keeps the pushed file and releases everything else. The staged artifact is
  then not released: it stays in the staging area, and the people who took part still read it.
  The page of the session in the portal shows it as "not released: the path is taken", with a
  button "Discard". Everyone who took part may discard it there, or with the remove command of
  its type and `--session`, for example `office document remove documents/plan.md --base "$V"
  --session weekly`. When the last such artifact is gone, the session leaves the staging area,
  and everyone reads the file at that path. To keep the artifact, first read it and create it
  again at a new path with the command of its type, for example `office document get
  documents/plan.md --out plan.md` and `office document create documents/plan-2.md --file plan.md
  --session weekly`, then discard it.
- **Quotes off the record.** Before every release, the hub searches the staged files for
  sentences that are off the record, word for word (sentences of at least three words; case and
  spaces do not count). If it finds one, it refuses the release with an error, and nothing is
  released. `office session release` then prints each place (file, line and the event of the
  sentence, never the sentence) and a token, and exits with 1. With `--json` it prints an error
  object with the code `failed_precondition`, the places (`quotes`) and the token (`quoteToken`);
  the MCP tool `session_release` returns the same error. Correct the files and release again, or release anyway with
  `--accept-quotes <token>`. The hub searches again and releases only if it finds exactly the same
  quotes; if a staged file changed in between, you get new places and a new token. The hub changes
  no content.
- **The grace period ends with quotes.** Then the hub does not release the session but holds it,
  as if someone had objected. A human who took part releases it with the token. A session without
  humans is released at its end all the same.
- **In the portal**, the page of a session has five views: Minutes, Decisions and tasks, Notes,
  Transcript and Release. The Release view shows the release status, when the hub releases it,
  and the staged artifacts to everyone who took part and to the tenant admins. A human who took
  part gets a button "Release now" and, while the session waits, a button "Object" in the bar
  under the title. If the hub refuses a release because of quotes, the page lists the places and
  a button "Release anyway" above the views. Other members see a session only after its release:
  the released artifacts, who released them and their authors.
- After the end, a session takes only the release, the objection, notes about artifacts and,
  until the release, marks off the record.

**Staged minutes, decisions, notes, documents and slides.** Until the release, every participant
of the session may correct or remove them. Name the session of the artifact with `--session`:

```sh
office minutes show weekly --json              # the ID of the minutes, and "staged": true
office minutes change 3 --session weekly --file minutes.md
office decision change 4 --session weekly "We ship on Monday."   # also replaces the title, context, consequences and supersedes
office note remove 7 --session weekly
office document get documents/plan.md --json   # the version, and "staged": true
office document change documents/plan.md --base <version> --session weekly --file plan.md
office document remove documents/plan.md --base <version> --session weekly
office document get slides/budget.md --json    # the version, and "staged": true
office slides change slides/budget.md deck.md --base <version> --session weekly
office slides remove slides/budget.md --base <version> --session weekly
```

- Only the participants of the session and the tenant admins read a staged record. Every other
  member sees only its number and that it waits for a release; the artifact repository and every
  clone hold the same stub instead of the record.
- A removed record is gone for good: its number is not used again, and only a new record brings
  its content back.
- After the release a record never changes. Record a new one that refers to it. A released
  document changes with `document change` like any other document, and the change is shared at
  once, whatever session it names. A released deck changes with `slides change` like a document, and the change is shared at
  once, whatever session it names.
- A record, a document or a deck that names a session that is already released is shared with the
  tenant at once.
- The stage of a session shows the staged artifacts of that session. A staged artifact of another
  session shows as its stub.

## See also

[The wiki of the team](../../explanation/the-wiki-of-the-team.md) explains what happens to a session after its release.
