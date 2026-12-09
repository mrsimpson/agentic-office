# AGENTS.md

Guidance for agents working in this repository.

## Language

- Write all architecture documents and all artifacts in **English**. This covers code, comments,
  commit messages, issues, pull requests, schemas and documentation.
- Write in **plain language** as defined by **ISO 24495-1** (Plain language — Governing principles
  and guidelines):
  - Write for the reader: know who reads it and what they need to do with it.
  - Make it easy to find: clear headings, the most important information first.
  - Make it easy to understand: short sentences, active voice, common words, one idea per sentence.
    Define terms that readers might not know (see the glossary in chapter 12).
  - Make it easy to use: concrete examples, lists for steps and options, no filler.
- Conversations with the maintainer may be in German. The written artifacts stay in English.

## Code

- All components are written in **Go** and live in this monorepo with one toolchain
  (see `dec-languages` in `docs/architecture/09-decisions.arc42.md`). The only extra tool is the
  C/C++ compiler that whisper.cpp needs through cgo.
  The documentation site in `docs/site/` is documentation tooling in Node.js, not a component
  (see `dec-docsite`).
- The code follows the building blocks of chapter 5 (`concept-module-boundaries`). Every building
  block and every interface has exactly one path. An interface lies inside the path of its
  provider and owns its types, including its Protobuf contract. There is no shared or common
  package.
- A building block may only use interfaces it provides or lists in `requires`. To add a
  dependency, change the model first. `make arch` checks this and fails on every violation.
- **No unit tests.** Test each building block as a black box through its interfaces (contract
  tests). Use only the provided interfaces; do not reach into the inside of a block. End-to-end
  tests combine real blocks. See `dec-contract-tests`.
- End-to-end tests check behaviour only and never fail on timing. `make e2e` is the quick run;
  it skips tests that wait in real time on purpose. Mark such a test with `slow(t)`.
  `make e2e-all` runs every end-to-end test; the CI uses it. Timing criteria
  belong in the performance tests (build tag `performance`, `make performance`), which run on
  the reference host. See `dec-performance-tests`.

## Workflow

- All work is tracked in GitHub issues in `mrsimpson/agentic-office`. One issue per work package.
  The first stage is tracked in one epic issue with sub-issues.
- Work on one issue at a time, in the order of the epic. Work on a branch (`issue-<n>-<topic>`)
  and open a pull request with `Closes #<n>` in its description. Run `make test` and `make e2e`
  before you push, and `make e2e-all` when you change the ears, the session log, the archive or
  the restore. Enable auto-merge on the pull request: it merges when the required CI checks
  (`.github/workflows/ci.yml`) pass. Never push to `main` directly.
- Do not enable auto-merge on a pull request that proposes an architecture change (a new or
  changed decision, concept or building block). The maintainer reviews and merges it.
- Use Conventional Commits.
- When you hit a problem during implementation (a bug, a gap in the architecture, a blocked
  dependency), open a new issue yourself: describe the problem, what you tried, and what you need.
  Link it to the issue you were working on. Then continue with other work if you can.
- Work without waiting for a human. If an action needs a permission or a credential you do not
  have, do not wait: mock the external API or service, open an issue with the label `mocked`
  that says what is mocked and what the real thing needs, and continue.
- Install tools only in user space, never with root.
- To try a change on the shared hub `https://office.no-panic.org` in a cloud session, use
  `office-web` (installed by the start hook, see the README). It is `bin/office` with the key of
  the user `claude-web` and the tenant `claude-web-office`, where that user is a tenant admin.
  Write only there; read other tenants with `--tenant`. Plain `office` and the tests never reach
  the shared hub.
- No backward compatibility in the code: do not keep old names, files, flags, formats or
  forwarding packages. When you change something, change every user of it and remove the old form.
  Stored data is different: when a change makes stored data unreadable or unusable (for example a
  new session schema), ship a migration for it in the same change, so old data stays usable. The
  schema guard of the contract tests fails without it (`tests/README.md`, "Schema guard"). Remove
  the migration code when the maintainer says that no store needs it any more
  (`dec-session-schema`).
- Do not change accepted architecture decisions on your own. If the code shows that the
  architecture is wrong or incomplete, open an issue with the label `architecture`.

## User documentation

- User-facing documentation follows Diátaxis: `docs/tutorials/`, `docs/how-to/`, `docs/explanation/`,
  and a reference that the build makes from the programs. Read the skill `docs-diataxis`
  (`.claude/skills/docs-diataxis`) before you write or change a page. `docs/site/README.md` says
  how the site is built.
- A fact lives in one place. Link to it; do not copy it.

## Architecture documentation

- The architecture lives in `docs/architecture/` as arc42 chapters (`*.arc42.md`).
- Use the arc42 CLI (`npx @doctc/arc42`). Before you write or change a chapter, run
  `arc42 guide chapter <n>` and `arc42 explain <type>`. Do not rely on remembered syntax.
- Run `make arch` before you commit. It validates with `--strict`: fix all errors, warnings and
  hints, or suppress a hint with an ignore directive and a reason that you record in the evidence.
- Keep implementation details out of the architecture: no file paths, field types, library calls
  or lint rules, and no build, publishing or CI mechanics. Describe responsibilities, contracts
  and qualities. Implementation details belong in the code and its README files. If a change does
  not alter who is responsible for what, or how the parts interact, leave the architecture as it
  is. Describe the current state only, never its history; history belongs in commit messages. The
  skill `arc42-language` (`.claude/skills/arc42-language`) holds the rules of the arc42 tooling.
- Do not invent facts. Mark open questions with `OPEN:`. Record where each fact comes from in
  `docs/architecture/architecture-evidence.md`.
- We are in an early planning phase. Change decisions in place. Do not mark them as `superseded`
  or `deprecated` until the maintainer says the architecture is baselined.
- Architecture is about decisions and trade-offs. Align with the maintainer before you record a
  decision as `accepted`. Your own proposals start as `proposed`.
