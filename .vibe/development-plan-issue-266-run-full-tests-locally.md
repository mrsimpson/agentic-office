# Development Plan: agentic-office (issue-266-run-full-tests-locally branch)

*Generated on 2026-11-23 by Vibe Feature MCP*
*Workflow: [epcc](https://codemcp.github.io/workflows/workflows/epcc)*

## Goal
Run the full test suite (`make test`, `make e2e`, `make e2e-all`) on the macOS developer machine
and find a good fix for issue #266: 14 contract tests and 1 e2e test fail on macOS, `main` too.
The CI (Linux) is not affected.

## Key Decisions
- **Locale of Git (hub):** set `LC_ALL=C` in the CGI environment of `git http-backend`
  (`hub/gitaccess/gitaccess.go`, `serveGit`). One line, no architecture impact. Open: confirm.
- **Configuration folder (client): fix A, chosen by the maintainer on 2026-11-23.**
  `ClientConfigDir()` honors `XDG_CONFIG_HOME` on every system when it is set, else
  `os.UserConfigDir()`. The same rule applies to `hub/main.go` `defaultDataDir()`. The variable is
  the one injection point. Help texts follow. Rejected: fix B (tests compute the platform folder).
- **Tests:** the existing tests stay as they are. Change a test only if a run shows it is needed,
  and tell the maintainer first. Update the comment in `contracttest.Environ` (the empty `HOME`
  stays, but it no longer protects the configuration file).
- **Second cause found in the first run after fix A (5 tests):** on macOS `/var` is a link to
  `/private/var`. `exec.Cmd.Dir` without `PWD` makes the program see the resolved path, but the
  tests expect the `t.TempDir()` path. Fix in the harness (`contracttest.setDir`): set `PWD` to
  the directory. No product change; a relative path in the test would not help (the program prints
  the absolute path it gets from the system).
- **Dependency injection with a mock:** does not fit here. See Notes.
- **Order:** baseline run first (`make test`, `make e2e`, `make e2e-all`), then the changes, then
  the full run again.

## Notes
- Architecture: `dec-contract-tests` (accepted) says black-box tests, no unit tests, a contract
  test uses the protocol of the interface (the binary for the CLI, no import of the code behind
  it). `dec-client-config-file` says "configuration folder of the system" and does not mention
  `XDG_CONFIG_HOME`. So fix A does not change an accepted decision, but it narrows the wording
  "of the system"; the evidence file says "not tested on macOS" for #102 and #130.
- Why DI with a mock does not help: the tests start the real `office` binary as a process. A mock
  object in the test process cannot reach into another process. The seam between test and program
  is the process environment (`XDG_CONFIG_HOME`, `HOME`, `LC_ALL`). The test would also test a
  mock, not the real folder lookup. An in-process mock would need a unit test, which
  `con-no-unit-tests` forbids.
- Already done: `contracttest.Environ` gives empty `HOME` and `LC_ALL=C` (fixed 3 tests). The CGI
  process of the hub inherits only `PATH`, so `LC_ALL=C` does not reach Git there.
- `e2e-all` (slow tests) has not run on this machine yet; more macOS failures may be hidden.
- Ready locally: cmake, go, node, whisper build in `third_party/whisper.cpp/build_go`, models in
  `~/.local/share/agentic-office/models`, binaries in `bin/`.

## Explore
### Tasks

### Completed
- [x] Decide fix A or B for the configuration folder with the maintainer (A)
- [x] Check whether other code uses `os.UserConfigDir()` (hub `defaultDataDir`, `client/core/api/config.go`)
- [x] Created development plan file
- [x] Read issue #266
- [x] Found the causes in `client/core/api/config.go` and `hub/gitaccess/gitaccess.go`
- [x] Checked the architecture (`dec-contract-tests`, `dec-client-config-file`)

## Plan
### Tasks
- [ ] Baseline run: `make test`, `make e2e`, `make e2e-all`; save the output to files in the temp folder; list every failure
- [ ] Client: `ClientConfigDir()` in `client/core/api/config.go` uses `$XDG_CONFIG_HOME` if it is set and not empty, else `os.UserConfigDir()`; update its comment
- [ ] Hub: `defaultDataDir()` in `hub/main.go` follows the same rule; update the `data-dir` flag text
- [ ] Hub: add `LC_ALL=C` to the CGI environment in `serveGit` (`hub/gitaccess/gitaccess.go`); explain why in a comment
- [ ] Help texts: `client/cli/commands/help.go` and `topics.go` (say "or $XDG_CONFIG_HOME on every system")
- [ ] Comment in `contracttest.Environ`: the empty `HOME` keeps the real home out; it no longer protects the configuration file
- [ ] Check other users of `os.UserConfigDir()` and of the platform folder (grep) and change every one (no old form stays)
- [ ] Full run again (`make test`, `make e2e`, `make e2e-all`); fix what is left or open an issue (label `architecture` if the model is wrong)
- [ ] `make arch` and `make lint`
- [ ] `architecture-evidence.md`: add an evidence row for this change; update "not tested on macOS" notes only if the runs are green
- [ ] Commit (Conventional Commits, English) and PR with `Closes #266`, only when the maintainer asks

### Edge cases
- `XDG_CONFIG_HOME` empty: treat as not set (as the XDG rule says).
- A relative `XDG_CONFIG_HOME`: the XDG rule says to ignore it; `os.UserConfigDir()` returns an error for it on Linux. Follow `os.UserConfigDir()` here: use the variable only if the path is absolute.
- Windows is not a target; no extra case.

### Completed
*None yet*

## Code
### Tasks
- [ ] Commit and PR (`Closes #266`) only when the maintainer asks
- [ ] `make lint` needs `buf`, which is not installed here (user space install, or leave to CI)

### Completed
- [x] Baseline run: 14 contract tests plus `TestGitPushLimits/pack` failed (e2e not run before)
- [x] Client: `ClientConfigDir()` honors an absolute `XDG_CONFIG_HOME` on every system
- [x] Hub: `defaultDataDir()` follows the same rule; `LC_ALL=C` in the CGI environment of `serveGit`
- [x] Help texts, `USER_GUIDE.md`, `docs/site/agent/agent-setup.md`, `tests/README.md` updated
- [x] Harness: comment in `contracttest.Environ`; `setDir` sets `PWD` (fixes the 5 `/var` vs `/private/var` failures)
- [x] `make test` green (architecture, contract, hub/archive); `make e2e-all` green (1 skip: NER model not downloaded)
- [x] `make arch` green; evidence file updated (no "not tested on macOS" left for #102 and #130)

## Commit
### Tasks
- [x] Cleanup: no debug output, TODO or FIXME in the diff
- [x] Docs: user guide, agent setup, tests README, evidence file updated (no `.vibe/docs` files exist)
- [x] Final validation: `make test`, `make e2e-all`, `make arch` green on macOS
- [x] Commit e3ecc57, push, PR #269 with `Closes #266`, auto-merge enabled
- Not part of the change, stays untracked: `hub.crt` (empty, from 11 Nov), `docs/.DS_Store`, `.vibe/`
