# The methods behind the wiki

The wiki does not invent its own way of keeping knowledge. It follows methods that people have
used for a long time, and that agents already know. A role can then name a method in a few words
instead of explaining it. This page lists the methods, their authors and the rule that each one
gives.

## The methods

| Method | By | What the office takes from it |
|---|---|---|
| **LLM wiki pattern** | Andrej Karpathy | The three operations: ingest, query and lint. Agents keep linked pages up to date. |
| **Literature notes** (from the Zettelkasten method of Niklas Luhmann) | Sönke Ahrens, *How to Take Smart Notes* | A note in your own words about one source. The note taker writes them from a meeting. |
| **Atomic notes** | Zettelkasten | One idea per note, so a note can be linked and reused. |
| **Evergreen notes** | Andy Matuschak | A note has a title that states its claim, is written in your own words, and links to related notes, each link with a reason. Notes grow over time. |
| **Maps of Content** | Nick Milo, *Linking Your Thinking* | A map lists the pages of one area. Every page belongs to at least one map. |
| **Progressive summarization** | Tiago Forte, *Building a Second Brain* | A page gets a one-line summary and a status, so a reader decides quickly whether to read on. |
| **Architecture decision record** | Michael Nygard, *Documenting Architecture Decisions* | A decision has a title, the decision itself, its context and its consequences. A later decision can replace an earlier one. |
| **PROV-O** | W3C | A page or note names the source it was derived from. |
| **SKOS** | W3C | A map has broader and narrower pages. |

## Five relations

The relations between pieces of knowledge are kept small on purpose. Every link gives one
sentence that says why it exists.

| Relation | Between | Example |
|---|---|---|
| **Derived from** | A page or note and its source | The page about pricing cites the note from Tuesday's meeting. |
| **Related to** | Two notes or pages | "The Acme contract sets the price. See the page about pricing." |
| **Broader and narrower** | A map and its pages | The map "Customers" lists the page about Acme. |
| **Supersedes** | A decision and the one it replaces | The new decision on the release date replaces the old one. |
| **Contradicts or is outdated** | Two statements that cannot both hold | Lint finds it and the curator fixes the page. |

## Who uses which method

- The **note taker** writes literature notes and atomic notes, cites the sentences they come from
  and records decisions after Nygard.
- The **archivist** starts at a map, follows the links between notes and answers like a query of
  the LLM wiki.
- The **curator** does ingest and lint. It promotes literature notes into evergreen notes and
  maps, gives each page a summary and a status, and writes the new decision that replaces an old
  one.

## What the office does not take

- **PARA** (Tiago Forte) sorts notes by how soon you need them. That suits one person who sets
  their own priorities. A shared wiki has no single owner of priorities.
- **Diátaxis** is a scheme for software documentation. It is the structure of these pages, but
  not of the knowledge of a team.
- **The Zettelkasten method alone** has no overview of topics, and a team needs pages about
  things such as customers and projects. That is why maps and pages come on top of the notes.

## Read more

- [The wiki of the team](the-wiki-of-the-team.md) and
  [The three roles around the wiki](three-roles-around-the-wiki.md).
- The decision and its alternatives: [the architecture](../architecture/).
