---
name: docs-diataxis
description: Use when you write or change user-facing documentation in this repository: docs/tutorials, docs/how-to, docs/explanation, the README or the docsite.
---

# Documentation after Diátaxis

[Diátaxis](https://diataxis.fr) (Daniele Procida) gives every page one purpose. Pick the quadrant
first. If a text needs two, split it.

| Quadrant | The reader asks | Here | Rule |
|---|---|---|---|
| Tutorial | "Show me." | `docs/tutorials/` | One guided path with a result. No choices, no theory. |
| How-to | "How do I do X?" | `docs/how-to/` | Steps for one task. No reasons: link to the explanation. |
| Reference | "What exactly is X?" | made at build time | From `office help` and the template files. Never copy by hand. |
| Explanation | "Why, and how does it fit?" | `docs/explanation/` | Ideas, reasons, one example. No steps. No new facts. |

## In this repository

- One Markdown file is one page. The first heading is its title; `index.md` is the page of its
  folder. Link with relative paths: they work on GitHub and on the site.
- Add every new page to `nav` in `docs/site/site-config.mjs`. `make docs` fails otherwise.
- The architecture (`docs/architecture/`, arc42) is for contributors and outside this scheme:
  link to it, never restate it. `AGENTS.md` and `tests/README.md` are for developers.
- The README is the front door: what it is, where to start, no steps.
- `docs/site/agent/` holds the entry points for agents (`llms.txt`, `agent-setup.md`). The build
  checks the commands that they name.
- Write plain language (ISO 24495-1): short sentences, defined terms, one example.
- Run `make docs`. Details: `docs/site/README.md`.
