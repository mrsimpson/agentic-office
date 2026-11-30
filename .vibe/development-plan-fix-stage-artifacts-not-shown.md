# Development Plan: agentic-office (fix/stage-artifacts-not-shown branch)

*Generated on 2026-11-22 by Vibe Feature MCP*
*Workflow: [bugfix](https://codemcp.github.io/workflows/workflows/bugfix)*

## Goal
While a session runs, every artifact that it stages must be visible on the stage of that session, whatever its type (decision, note, document, deck). Today the portal lists them, but the stage shows only documents.

## Key Decisions
- Reproduced with a contract test, `TestStageListsStagedArtifactsOfRecords` in `tests/contract/stage_test.go`. It uses only the interfaces (decision, note and document APIs, stage page), as `dec-contract-tests` requires.
- The stage builds its tabs from `artifact.created`, `artifact.changed` and `artifact.focused` events of the session log. It has no other source.
- **Root cause:** the stage is a pure view of the session log (`bb-stage`: "only a view of the session log", "only paths that the log of its own session names"). A tab exists only after `artifact.created`, `artifact.changed` or `artifact.focused`. Only `bb-documents` sends the first two, through `if-session-notice` (`tell` in `hub/documents/service.go`, wired by `Notify: rt.sessions` in `hub/tenantruntime.go`). `bb-records` (decisions, notes, minutes) and `bb-slides` write staged artifacts without telling the session. The portal reads the staging area directly, so it lists them. The stage never learns that they exist.
- **Fix design (agreed with the maintainer):** the stage is a view of everything that happens inside a session, so it may read the staging area of its own session. Records and slides stay unchanged (no `Notify`, no new `requires`).
  - `archive.ReadService` gets a way to list the staged files of one session (selector: the session ID only). It reads the own area only (`Staging.Area`, `Staging.Read`); a session without area gives an empty list.
  - The stage interface `Artifacts` gets that call. The stage merges the listed paths into its tabs (after the minutes, then log order, then staged paths). Deck files `slides/000042.yaml` map to the deck ID `slides/42`.
  - The stage re-reads the list when the staging area changes (`if-archive-watch` on the staging repository), and sends the changed regions.
  - The session ID comes from the stage link token (`StageLink.SessionID`), never from a request or a log event. The tenant comes from the token too (`main.go`).
  - Architecture: `bb-stage` is "a view of everything that happens inside a session"; the rule "only paths that the log of its own session names" becomes "paths that the log names, and the staged files of its own session". Add `if-archive-watch` to `requires` of `bb-stage` if the watch is used. Update `hub/stage/doc.go`.
- **Isolation:** a contract test with two sessions in one tenant (and one with two tenants) shows that the stage of A shows nothing of B, also after a focus event on a path of B.
- Tasks: `hub/tasks` is not staged (local drafts with a session link), so it is out of scope.
- Out of scope: the portal list (works), the stage rendering of files and decks (works, test `TestStageShowsDocuments` shows a note by focus).

## Notes
- Evidence: portal screenshot of session `acme-ausrichtung-20261122-1631` (staged: `decisions/000001.yaml`, `documents/personal/product-lead-ausschreibung.md`, `notes/000001.md`) and stage screenshot of the same session (tabs: Minutes and `product-lead-ausschreibung.md`; artifact log: one line, created by Business Consultant). Both on `office.no-panic.org`.
- Only `hub/documents` calls `notice.Notifier.NoteArtifact` (`hub/documents/service.go`, `tell`). `hub/records` (decisions, minutes, notes), `hub/slides` and `hub/tasks` do not. `hub/tenantruntime.go` passes `Notify` only to documents.
- `if-session-notice` is required only by `bb-documents` in chapter 5; `bb-records` and `bb-slides` list `if-session-release` only.
- The test also exposes a second symptom: a session that changes a staged record (change/remove) would not show either.
- Environment: Go toolchain of the repo, `make build` first (the contract tests need `bin/office-hub`; run with `OFFICE_BIN_DIR=$PWD/bin`). Happens every time, no timing involved.

## Reproduce
### Tasks
*None open*

### Completed
- [x] Created development plan file
- [x] Read the screenshots: portal lists three staged artifacts, stage shows two tabs
- [x] Found the cause path in the code: only documents send artifact events
- [x] Wrote the failing contract test `TestStageListsStagedArtifactsOfRecords`; it fails: tabs `minutes` and `documents/plan.md` only, no `decisions/000001.yaml`, no `notes/000001.md`

## Analyze
### Tasks
*None open*

### Completed
- [x] Traced how the stage gets its tabs (session log only)
- [x] Traced the writers of artifacts: only documents call `NoteArtifact`
- [x] Checked the wiring in `hub/tenantruntime.go` and the model in chapter 5
- [x] Chose the fix design (see Key Decisions)

## Fix
### Tasks
- [x] Full contract run: the only failures are 17 tests (`TestConfig*`, `TestHub*`, `TestGitPushLimits`, `TestSyncJoin...`, `TestMCPWithCLIReplicator`, `TestReplicatorStopsWhenParentDies`) plus `TestAgentRunner*`. They fail the same way on a clean checkout of `main` (user config of this machine, `OFFICE_DECIDE_KEY`, German git messages). Not caused by this change.
- [x] `make e2e` (quick run) and `go vet`: see Verify

### Completed (Fix)
- [x] Isolation contract test `TestStageShowsNothingOfOtherSessions` (two sessions, one tenant; focus on paths of B shows nothing of B)
- [x] `archive.ReadService.Staged(ctx, session)` lists the staged files of one session; `stage.Artifacts` has it
- [x] Stage merges them into the tabs (`view.setStaged`, `stagedID`): deck files map to `slides/<n>`, stored minutes are not listed, tab label is the path except for documents
- [x] Stage re-reads when the staging repository changes (`StageLink.Staging`, wired in `main.go` from `tenantRuntime.stagingWatcher`)
- [x] Chapter 5 `bb-stage` text, `requires` (+ `if-archive-watch`), diagram arrows; `dec-artifacts` text; `hub/stage/doc.go`; `make arch` passes
- [x] `TestStageListsStagedArtifactsOfRecords` passes with decision, note, document and deck, and shows content and changes of a staged decision in focus

### Completed
*None yet*

## Verify
### Tasks
- [x] Stage tests: `TestStageListsStagedArtifactsOfRecords`, `TestStageShowsNothingOfOtherSessions` and the older stage tests pass in the full contract run
- [x] Full contract run (`go test ./tests/contract/`): only the 14 macOS environment tests fail (see Test environment); every stage, document, record, slides, release and agent runner test passes
- [x] Test environment adapted (see Key Decisions "Test environment"); 3 of 17 environment failures fixed, 14 remain
- [x] `make e2e`: all pass except `TestTwoHubsWithProfiles`, same cause as the remaining 14 (see below)
- [x] `make arch` passes; `gofmt` clean; `go vet` of `tests/...` and `hub/...` clean (only the cgo `whisper.h` header is missing on this machine)

### Completed
- [x] Checked that the remaining failures also fail on a clean checkout of `main` (same list)

## Test environment (macOS developer machine)
Cause of the failures that are not about this fix:
- `Environ()` of the harness passed the real `HOME` and the system locale to the programs under test.
- The tests set `XDG_CONFIG_HOME` to get an empty configuration folder. On macOS the client ignores it (`os.UserConfigDir` returns `~/Library/Application Support`), so the real user file was read.
- `alive()` read `/proc`, which macOS does not have.

Changes (test code only):
- `tests/contracttest.Environ()`: `HOME` is an empty temporary directory, `LC_ALL=C`, `LANG`, `LANGUAGE` and `LC_*` are dropped, `XDG_DATA_HOME` stays at the real one so that the models are found.
- `tests/contract/cli_test.go` `alive()`: uses `ps` when there is no `/proc`.

Still failing on macOS, not caused by this fix, and the CI (Linux) is not affected:
- `TestConfig*`, `TestHub*`, `TestConnectionKeysInFiles`, e2e `TestTwoHubsWithProfiles`: they check paths below `$XDG_CONFIG_HOME/agentic-office/client`; the client uses another folder on macOS. A link from `HOME/Library/Application Support` to that folder did not help because the tests compare the printed paths. This is a product question, tracked in issue #266 (honor `XDG_CONFIG_HOME` on every system, or let the tests ask the client for its folder), so it is not changed here.
- `TestGitPushLimits/pack` (also #266): the hub starts `git http-backend` with only `PATH`, so Git answers in the system language (German here) and the test looks for the English text. The test cannot set it; the hub would have to set `LC_ALL=C` for the CGI process.

## Finalize
### Tasks
- [ ] Maintainer reviews the architecture wording (chapter 5 `bb-stage`, `dec-artifacts`)
- [ ] Maintainer decides on issue #266 (config folder on macOS, locale of the Git CGI process)
- [x] Commit and pull request #268 (issue #267) on branch `fix/stage-artifacts-not-shown`
- [ ] Maintainer decides what to do with the stray `*.crt` files that earlier test runs wrote to the real user config folder (`hubs/`)

### Completed
- [x] Merge conflict with main (#264) resolved in `tests/contract/stage_test.go`; PR #268 merged; release 0.4.1 (PR #265) merged
- [x] Code cleanup: no debug output, TODO or FIXME in the diff; `gofmt` clean
- [x] No `.vibe/docs/design.md` exists; the architecture docs are the design record
- [x] `make arch`: 0 errors, 0 warnings, 0 hints
- [x] Final validation: see Verify



---
*This plan is maintained by the LLM. Tool responses provide guidance on which section to focus on and what tasks to work on.*
