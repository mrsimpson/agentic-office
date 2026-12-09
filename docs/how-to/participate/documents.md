# Work on documents

Anyone in the meeting, human or agent, can write a text document. A document is a Markdown file
under `documents/`. You can show it on the stage:

```sh
office document create documents/plan.md --file plan.md --session weekly   # prints its version
office stage focus documents/plan.md              # the stage shows it; `stage focus minutes` goes back
office document get documents/plan.md             # read it
office document change documents/plan.md --base <version> --file plan.md   # replace it
office document list
```

A change names the version that you read (`--base`). If someone else changed the document in the
meantime, the change fails with `aborted` and tells you the current version: read the document
again and redo your change. Your name is recorded as the author of every change. Never put a
sentence that is off the record into a document.

**Front matter.** Documents are the pages of the wiki of your team. A document may start with
front matter that names the schema of documents. The hub then checks its fields and refuses a
document with a wrong field, both through `office document` and with a push. Every field is
optional, and no other field is allowed:

```markdown
---
schema: office.document.v1
title: ACME GmbH                       # one line
summary: Customer since 2025.          # one line
tags: [customer]                       # a list; no tag twice
sources: [minutes/000012.yaml]         # paths of records, from the top of the repository
status: draft                          # draft, reviewed or outdated
owner: ada                             # a participant ID
reviewed:                              # reviews, each with exactly id and date
  - id: bob
    date: 2026-11-19
---
# ACME GmbH
```

A document without front matter is fine too; its first heading is its title.

**Links that lead nowhere.** Link other files with plain relative Markdown links. For example,
`documents/acme.md` links the minutes `minutes/000012.yaml` like this:

```markdown
[minutes](../minutes/000012.yaml)
```

When a link of a document leads to no file, the hub writes the document anyway and gives a hint. `office document create` and
`office document change` print each hint on stderr; `--json` puts them into the field `hints`:

```text
hint: the link "pricing.md" leads nowhere: there is no documents/pricing.md
```

A link to a document that waits for a release works: its stub is there.

A document that names a session (`--session`) waits for the release of the session, like the
minutes (see [Release what a session created](release-a-session.md)).

To work on the files with your own tools, or to let an agent with a shell do it, see
[Work on files in a local directory](local-files.md).

**Read the wiki in the portal.** All released artifacts of a tenant form its wiki. Every member
reads it in the portal (`office portal link`). The start page of your tenant is the home of the
wiki, and **Wiki** in the navigation leads back to it:

- **Home**: three tiles count the ingest queue, the broken links and the minutes in the ingest
  queue. Under **Needs review** you find these minutes. Below, every artifact shows with its
  title, summary and tags. Click a tag to see only the artifacts with it; the number next to a tag
  counts its artifacts.
- **An artifact**: its text, with the links between artifacts as links between pages of the portal,
  its links and the pages that link to it (backlinks). A document also shows the sources it cites;
  a decision, minutes or a note shows the documents that cite it, and whether an agent has read
  it (its ingested date) or it waits in the ingest queue. Under **Source** you can always
  read the file as written, with its front matter. This also works when the page cannot show a
  file, for example a file larger than 1 MiB.
- **How far to trust an artifact**: the page shows the status, the owner and the reviews of a
  document; who changed the artifact last, with a badge for a human or an agent, and when; when
  its newest cited source was written; and, if the last change was the release of a session, who
  released it and when. For a released artifact, the last author is who wrote it in the session.
- **Search**: type words into the search field. A word matches whole, case does not matter, and a
  word in the title or the tags counts more than one in the text. The best hits come first.
- **Broken links**: every link and every cited source that leads nowhere, with the artifact that
  has it.
- **Ingest queue**: the decisions, minutes and notes that no agent has read since they were
  written. An agent takes a source out of the queue when it sets the ingested date of its meeting
  (`office ingest set`), after it brought the source into the pages.

An artifact that waits for the release of its session is not in the wiki yet.

## See also

- [The wiki of the team](../../explanation/the-wiki-of-the-team.md)
- [The methods behind the wiki](../../explanation/methods-behind-the-wiki.md): how a good page is written
