# Development Plan: feat-harness-sandboxing (feat/harness-sandboxing branch)

*Generated on 2026-12-03 by Vibe Feature MCP*
*Workflow: [epcc](https://codemcp.github.io/workflows/workflows/epcc)*

## Goal
(Work branch is `feat/harness-sandboxing`; the AGENTS.md rule asks for `issue-<n>-<topic>` branches and one PR per issue. Decide with the maintainer how to use this worktree branch: first issue is #422.)

Find out how the agent runner can confine the harnesses it starts, so that an agent technically cannot
reach beyond what the runner allows. Output of this stage: an options analysis and a recommendation.
No code and no accepted decision before the maintainer chooses (AGENTS.md: own proposals start as `proposed`).

## Key Decisions
Maintainer answers, 2026-12-03 (chat). Still `proposed` in the architecture until the maintainer accepts.
- Use nono as the sandbox, so its documented policy (profiles, groups, `nono why`) is reused.
- Windows: only through WSL2 for now. Native Windows refuses to start a sandboxed harness. This needs documentation.
- Fail closed: if a sandbox is requested and not available, the runner refuses to start.
- A runner proxy (domain allowlist, audit log, optional GET-only and secret filter) is an idea to
  check against nono's own proxy first. On WSL2 with the stock kernel, proxy-only mode is not enforced.
- Packaging: do not bundle nono (about 21 MB on disk, 11 to 15 MB download; `office` is 32 MB).
  Pin one nono version. Every `office agent` command checks for that version first. If it is
  missing or differs, the command exits with code 1 and an error that names the wanted version and
  the download link for the release (for 0.82.0: https://github.com/nolabs-ai/nono/releases/tag/v0.82.0).
  The message is written so that an agent that operates the office knows what to do.
- Sandbox is on by default for `office agent run`. Setting `agent.sandbox` (values `nono`, `off`) and a `--sandbox` flag.
- WSL2 with the stock kernel: the runner starts with the file system sandbox only, and the network
  allowlist is not enforced. It prints a loud warning at start and in the log. (Answer of the
  maintainer on 2026-12-03. My proposal had been to refuse; the maintainer chose to start.) The
  risk chapter and the how-to must say that the network is open in this case.
- Exec the `nono` binary first (`nono run --profile ... -- <harness>`). `nono-go` stays a later option.
- Maintainer, 2026-12-03 (later): pin 0.82.0, keep `dec-agent-sandbox` `proposed`. One PR for the whole
  epic on branch `feat/harness-sandboxing`: draft PR #424 (`Closes #422`, `Refs #423`); the later
  issues are added to it as they land. Keep nono 0.71.0 installed on this machine: it is the "wrong
  version" case, so the runner's error path is tested against a real old nono. Tests that need the
  pinned nono skip here and run where 0.82.0 is installed.

## Notes
- Today the runner starts the harness with `exec.Command` in its own process group
  (`client/agentrunner/acpclient/acpclient.go`). There is no OS-level confinement.
- The runner declares no ACP file system or terminal capability and answers permission requests by a
  rule (`dec-agent-runner-delivery`). That only governs tools that go through ACP. Harnesses have
  native tools (shell, edit) and can ignore or misread the rule. It is a policy, not a boundary.
- The office MCP server and extra MCP servers (`dec-agent-mcp-servers`) are started by the harness,
  so they run inside any sandbox of the harness. The startup command is started by the runner.
- Host tools seen here: `nono` 0.71.0, `sandbox-exec`. No `bwrap`, no `docker`.

## Explore
### Tasks
- [x] Read how the runner starts the harness (acpclient, runner, task, mcpservers)
- [x] Read the architecture of the runner (ch. 5, dec-agent-runner-acp, dec-agent-mcp-servers)
- [x] Check which sandbox tools exist on this host (nono, sandbox-exec)
- [x] Present options to the maintainer and get a direction (answers in Key Decisions)

### Completed
- [x] Created development plan file

## Plan
### Design (proposal, to confirm with the maintainer)
- **Where:** the runner owns the sandbox. `acpclient.Start` gets a wrapped command: the harness
  command becomes `nono run --profile <generated> ... -- <harness command>`. The runner does not
  link nono. Stop still signals the process group (check that SIGTERM reaches the harness through
  `nono run`, which forks and keeps a parent for audit).
- **Switch:** a setting `agent.sandbox` (name to confirm) in the client configuration and a flag on
  `office agent run`. Values: `nono` or `off`. Whether `off` is the default is OPEN: the maintainer
  said "refuse to start when the sandbox is not available", which suggests the default is on.
- **Version check:** every `office agent` command runs `nono --version` first (also with `off`? No:
  only when the sandbox is on). If nono is missing or not the pinned version, the command exits 1.
  The message names the wanted version, the installed one, and the release URL. It must be
  readable for an agent: one line what is wrong, one line what to install, one line how to retry.
- **Policy the runner generates** (agent definitions cannot widen it, `dec-team-agents`):
  - read and write: the working directory (`--cwd`), the runtime directory of the runner
  - read: the token file or key file, the skills directory, the harness's own install and state
    (per harness: `claude`, `opencode`, `kiro-cli` profiles are a starting point), the `office` binary
  - network: first step is nono's own allowlist (`--allow-domain`) for the hub, the model API and the
    domains the agent launcher lists. `--block-net` is not usable, the harness needs the model API.
  - base: the built-in `deny_credentials`, `deny_shell_configs`, `deny_shell_history` groups
- **Platforms:** macOS (Seatbelt) and Linux (Landlock) native. Windows only inside WSL2. Native
  Windows: refuse to start with a message that points to the how-to. On WSL2 with the stock kernel,
  the network allowlist is not enforced (no proxy enforcement): the runner must refuse, or require
  an explicit setting; decide with the maintainer.
- **Architecture changes:** a new interface or a section in `bb-agent-runner` (responsibility: runs
  the harness inside a sandbox, checks the pinned tool). No file paths or flags in the chapters.
  `dec-agent-sandbox` as `proposed` in chapter 9, a risk in chapter 11 (nono is an outside tool that
  changes fast; WSL2 gap; model credentials stay readable by the harness), glossary term "Sandbox",
  evidence rows. `OPEN:` items for what is not verified.
- **Tests:** contract tests with the ACP test double through the runner. Cases: (1) harness cannot
  read a file outside the policy, (2) harness can use the working directory, (3) missing or wrong
  nono version exits 1 with the version and the link, (4) sandbox requested on an unsupported
  platform refuses. Tests that need a real nono skip when it is not installed (with a clear skip
  message); the version check test uses a fake `nono` script, so it runs everywhere.
- **Docs (Diátaxis):** how-to "Run an agent in a sandbox" (install, pinned version, WSL2 steps),
  explanation "What the sandbox protects and what it does not". Reference is generated.

### Tasks
- [x] Ask the maintainer: default on or off; what to do on WSL2 with the stock kernel; name of the setting (on; file system only with a warning; `agent.sandbox`)
- [x] Check the pinned version: propose 0.82.0, flags and profile fields read from its help and `profile guide`; URL `https://github.com/nolabs-ai/nono/releases/tag/v0.82.0`. The local nono is 0.71.0, so the version check will reject it, as intended
- [x] Check nono's proxy: domain + method + path rules work (GET-only is possible); cookie stripping and payload filter are not offered. No runner proxy in the first stage
- [x] First hand test of nono 0.71.0 on macOS with `sh` as the child (results below, to move into the evidence file in the architecture issue)
- [x] Try nono by hand with `opencode acp` and `kiro-cli acp`: which paths each needs (results below; to move into the evidence file in #422)
- [ ] Check on a Linux host (Landlock) and WSL2 by hand: moved to issue #426 (CI probe on ubuntu-latest exists since 8c556b0; no hand test yet)
- [x] Open the GitHub issues in `mrsimpson/agentic-office`: epic #423, architecture #422, version check #417, start in sandbox #418, network #419, platforms #420, docs #421. The epic lists them as a checklist
- [x] (done in the code phase, issue #422) Draft chapter 5, 9, 11, 12 and evidence changes after `arc42 guide chapter <n>` and `arc42 explain <type>`; run `make arch`
- [x] Write the plan of the code tasks below into issues

### Test results: nono 0.71.0, macOS (Seatbelt), child `sh`, flags `--allow <work> --allow-domain example.com`
Run on 2026-12-03 on the maintainer's host. Not yet run on Linux or WSL2, not yet with a real harness.
- Write inside the allowed directory: works.
- Write to a directory in `$HOME` that is not allowed: denied. nono prints the denial and a fix hint.
- Read of a file in `$HOME` outside the policy: denied.
- Read of `~/.zshrc` and `~/.ssh`: denied (the built-in groups apply without a profile).
- Read of a file in the per-user temp directory (`/private/var/folders/...`) outside the work
  directory: **allowed**. The temp area is readable by default. The runner must not put secrets
  there, or the policy must deny it. To check: which group grants it.
- Network: with `--allow-domain`, nono starts a local proxy and sets proxy variables in the child
  (9 variables, the proxy URL contains a token). `https://example.com` works; `https://github.com`
  fails. So the domain allowlist works through the proxy.
- A `POST` to the allowed domain reaches the server (HTTP 405 came from example.com). nono's
  allowlist does not limit the HTTP method here. A GET-only rule needs a runner proxy, or a check
  of newer nono versions (0.82.0 has URL path globs in `--allow-domain`; methods untested).
- The local nono prints an update notice (0.71.0 vs 0.82.0). The notice goes to stderr of the
  runner's child; check that it does not disturb the ACP stdio stream of the harness.
- Test files were removed after the run.

### Test results: nono 0.82.0 (downloaded release binary, macOS arm64, not installed)
- `nono --version` prints `nono 0.82.0`. The release page is
  https://github.com/nolabs-ai/nono/releases/tag/v0.82.0 (the API under `always-further/nono`
  redirects there). Assets: tar.gz for macOS and Linux (arm64, x86_64), deb, rpm.
- A profile entry in `network.allow_domain` can be an object with `endpoints` (method + path glob).
  nono then intercepts TLS and denies everything that no rule matches. Test with
  `{"domain":"example.com","endpoints":[{"method":"GET","path":"/**"}]}`:
  GET gives 200, POST gives 403 ("endpoint rules denied POST"), another domain fails.
  **So a GET-only rule needs no runner proxy.**
- Cookies are not stripped: a GET with a `Cookie` header goes through. Payload filtering for
  secrets is not offered in the flags or the profile guide that I read.
  The cookie and payload ideas stay OPEN; they would need a runner proxy or an upstream feature.
- Interception uses a nono CA that the harness must trust. Go tools need `--trust-proxy-ca` on
  macOS (it changes the user trust store, so avoid it). Check with the real harnesses whether they
  trust the CA (Node: `NODE_EXTRA_CA_CERTS`; nono may set it). OPEN until tested.
- Credential injection (`--credential`, endpoint policy per service) exists: the proxy can inject
  the model API key, so the harness never sees it. Untested; this would remove the "model
  credentials stay readable" risk.
- The temporary profile and the downloaded binary were removed.

### Test results: real harnesses under nono 0.82.0 (macOS, `initialize` request over stdio)
- ACP over stdio passes through `nono run` unchanged. The nono banner and notices go to stderr, so
  stdout carries only the harness's JSON-RPC. Good for `acpclient`.
- `opencode acp` starts and answers `initialize` with `--allow-cwd` plus read/write on its own
  state: `~/.local/share/opencode`, `~/.config/opencode`, `~/.local/state/opencode`,
  `~/.cache/opencode`. Without them it fails at start (it writes a log directory). nono suggests a
  registry profile `nolabs-ai/opencode` (`nono pull`); the local copy of it does not parse in
  0.82.0 (unknown field `undo`), so do not depend on registry profiles. The runner generates the paths itself.
- `kiro-cli acp` starts and answers `initialize` with read/write on
  `~/Library/Application Support/kiro-cli` (macOS) and `~/.kiro`. It does not need `~/.aws`.
  The first failure ("not logged in") was the missing read of its state directory; the second
  ("Operation not permitted") was the missing `~/.kiro`. nono printed no denial for the second one,
  so the runner needs a clear error message for "harness exited right after start under the sandbox".
- `nono run` needs the binary on PATH: a bare `opencode acp` was found only when `PATH` was
  resolved by nono. Use an absolute path for the harness command (OPEN: check what the runner passes).
- `nono why --path <p> --op read` explains a denial (`filesystem.deny` for `~/Library/Keychains`).
  Use it in the how-to for debugging.
- So each harness needs its own list of state paths. Source for the lists: a table in the runner,
  one row per known harness. Unknown harness: the runner starts it with the working directory only
  and the user adds paths in the configuration (OPEN: setting name for extra paths; it must not be
  settable by an agent definition).
- Not yet tested: a full prompt round trip (needs login and network through the proxy), the MCP
  server start from inside the sandbox, SIGTERM through `nono run`, Linux and WSL2.

### Completed
- [x] Maintainer answers on default, WSL2 and setting name
- [x] Pin version: 0.82.0 proposed (has endpoint rules; 0.71.0 is only a local install). The maintainer confirms.
- [x] First hand test of nono (see above)

## Code
### Tasks (one issue each, in this order; branch `issue-<n>-<topic>` and a PR per issue, see AGENTS.md)
- [x] #422 Architecture (committed 52f933b, draft PR #424): `dec-agent-sandbox` (proposed), risk, glossary, evidence, `bb-agent-runner` text
- [x] #417 Version check (code and contract tests written; `./tests/contract/...` passes except `TestDecisionSectionsPush`, which also fails on clean main binaries: see the issue opened for it) of nono in the CLI for every `office agent` command, exit 1 with link
- [x] #418 Policy builder in the runner: working directory, runtime dir, key or token file, hub certificate, office program, state paths of opencode and kiro-cli, user paths (`agent.sandbox-allow`, `agent.sandbox-read`)
- [x] #418 Start the harness through `nono run`; hint when the harness stops at start (macOS tested with real nono 0.82.0; SIGTERM through the group tested with 0.71.0; Linux still OPEN)
- [x] #420 Platform checks (ff8f9b8): no Windows binary exists, so there is nothing to refuse (see findings); on WSL2 with a kernel older than 6.7 the runner warns loudly and sets `wsl2_proxy_policy: insecure_proxy`; `TestSandboxWSL2` injects the kernel name
- [x] #419 Network allowlist from the agent launcher configuration (hub + `agent.sandbox-hosts` + hosts of remote MCP servers; generated profile; macOS tested; endpoint rules (GET-only) NOT done)
- [x] Contract tests: `agentrunner_sandbox_test.go` and `agentrunner_sandbox_policy_test.go` (version check, policy, WSL2, Linux without deny, project file, protected names, real nono where 0.82.0 is installed)
- [x] #421 How-to `docs/how-to/agents/run-in-a-sandbox.md`, explanation `docs/explanation/what-the-sandbox-protects.md`, help text of `office agent run`, config topic (62c8218)

### Completed
- [x] All code tasks of the epic are committed and pushed (head 28b4fca, 15 commits on top of main); CI of the draft PR #424 passed on ed871df. Re-run here: `make arch` clean; the sandbox, runner, team agent, help and config contract tests pass.

## Commit
### Tasks
- [x] Check the branch: clean apart from the untracked plan file, in sync with origin (head 28b4fca)
- [x] Re-run `make arch` and the sandbox, runner, team agent, help and config contract tests: pass
- [x] Found why CI has no run on 28b4fca: PR #424 conflicts with main (16 new commits; GitHub starts no checks on a conflicting PR). Merged origin/main locally (not yet committed): one conflict in `architecture-evidence.md` (both sides kept); main now names team-agent files `agents/<id>.protected.yaml`, so fixed `teamagent_cli_test.go`, `help.go` and `agent-templates.md`; `make arch` and the contract tests pass
- [ ] Commit the merge, push, and check that CI runs on the new head (was: no run reported on 28b4fca (last run: ed871df, all green; 62c8218 and 7471517 had a failed CI job that later commits fixed). Check again before marking the PR ready
- [ ] Mark draft PR #424 ready for review (only after CI is green and the maintainer agrees)
- [ ] Hand-test Linux (Landlock) and WSL2: issue #426
- [ ] Decide with the maintainer (OPEN): project file and `agent.sandbox*`; `team-agent` commands and the nono check; GET-only endpoint rules; expert profile `agents/<id>.protected.nono.json`
- [ ] `dec-agent-sandbox` stays `proposed` until the maintainer accepts it

### Completed
*None yet*



---
*This plan is maintained by the LLM. Tool responses provide guidance on which section to focus on and what tasks to work on.*


## Code notes (#417)
- `client/agentrunner/sandbox.go`: `NonoVersion = "0.82.0"`, `requireSandbox`, `CheckSandbox`. Exact match
  on the version number; the error names the wanted version, what is wrong, the release link and the
  retry. It also says that only the user may switch the sandbox off (an agent must not do it alone).
- `cli.CheckSandbox` is a hook set in `client/main.go` (the CLI does not import the runner). It runs
  in `cmdAgentRun` before the team agent confirmation and before any hub call. `agentrunner.Run` checks
  again (`Options.Sandbox`; empty is an error, so no caller starts without a sandbox by mistake).
- Setting `agent.sandbox` (default `nono`) and flag `--sandbox`; a team agent definition has no key for it.
- "Every `office agent` command": only `agent run` starts a harness today. The other `team-agent`
  commands talk to the hub and need no sandbox. OPEN: ask the maintainer if they should check too.
- Tests: `contracttest.Environ` puts a fake `nono` (answers `--version` only; `NONO_DOUBLE_VERSION`) first in
  PATH, so existing runner tests pass the check. This machine has the real 0.71.0; `TestSandboxRealNono`
  checks the wrong-version error with it.
- Local build needs `third_party/whisper.cpp`: I linked it to the clone of `feat-update-command` (ignored by git).

## Probe: nono 0.71.0 process group (2026-12-03, macOS)
- `nono run -- <cmd>` keeps the child in the process group of `nono` (nono, child and a `log stream`
  helper share one PGID). `kill -TERM -<pgid>` ended all of them in 1.3 s (exit 143). So the existing
  `Stop` of `acpclient` (signal to the group) works through `nono run`. Still to check on Linux.
- `--allow /nonexistent/path` is silently accepted (the command runs, exit 0). The policy builder
  must only list paths that exist, or the user gets no hint for a typo in a path they added.

## Code notes (#418)
- `sandbox.go`: `buildPolicy`, `sandboxCommand`, `harnessState` (table of known harnesses), `Options.harnessCommand`.
  Both `Run` and `runTask` start the harness through it. Paths of the user that do not exist are left out
  with a warning in the log (nono accepts them silently). The state directories of a known harness are
  created by the runner, since a harness that finds one missing makes it and the sandbox would deny that.
- Policy as nono options: `--allow` (read and write) for cwd, runtime dir, state dirs and `agent.sandbox-allow`;
  `--read` for `agent.sandbox-read`; `--read-file` for key or token file, hub certificate, the `office` program.
  The harness is started by its full path (nono needs one). Not in the policy yet: network (#419).
- Real nono 0.82.0 test (`TestSandboxConfines`, skips unless 0.82.0 is on PATH): the harness cannot read or write
  a file outside the policy and can use the working directory. Finding: with the temp area as HOME, nono refuses
  to start (group `system_read_macos` grants `/private/var`, which overlaps nono's state dir). The test uses a home
  below the real home. OPEN: the runner itself starts with such a HOME if the user's `$HOME` is under a granted path
  (rare), and nono's own error then shows through; check on Linux.
- The fake nono in `contracttest` now also handles `nono run ... -- cmd` (records its arguments in
  `NONO_DOUBLE_RECORD`, then execs cmd), so every runner test runs through the sandbox code path.
- The ACP double got `please read "PATH"` and `please write "PATH"` to act like a harness with its own tools.
- Known failure not caused by this work: `TestDecisionSectionsPush`, issue #425.
- Not committed yet (commits only on request). Remaining: #420 platform rules, #419 network allowlist, #421 docs.

## Findings before #419 and #420 (2026-12-03)
- The client does not build for native Windows today: `acpclient` uses `Setpgid` (`go vet` with GOOS=windows fails),
  and the release builds only linux/amd64, linux/arm64 and darwin/arm64. So "native Windows refuses" has no code to
  write: there is no Windows binary that could start a harness. The how-to must say so. WSL2 is plain Linux for the binary.
- #420 then reduces to: on Linux, detect WSL2 and a kernel older than 6.7 and warn loudly that the network allowlist
  is not enforced. That warning only means something once #419 exists. The epic lists #419 before #420: follow it.
- #419 needs the hosts that a harness may reach. The hub is known to the runner. The model API is not: it depends on the
  harness and on the provider the user chose (opencode has many). A default list per harness would be a guess.
  Question for the maintainer (open): default of `agent.sandbox-hosts` when it is empty.
- The sandbox code and tests are not committed yet (commits only on request).

## Idea of the maintainer: expert nono profile per agent (2026-12-03), probe results
Do not use personal profiles of the maintainer as a reference (decision of the maintainer).
Probe with own throwaway files, nono 0.82.0, macOS:
- `--profile <file>` plus the runner's `--allow` flags merge. Endpoint and host rules and extra read paths of the profile take effect.
- A profile file in a folder that the runner does not grant: the harness can neither read nor write it. Inside the
  working directory it can do both. The runner must refuse a profile under any path it grants.
- A profile can widen the policy (read on `~/.config` worked), but the deny groups still win (`~/.ssh` stayed denied).
- `extends` takes profile names only, not file paths.
Design to propose: `agent.sandbox-profile` (path), from the launcher's files and flags only. Never from the tenant repository or
a team agent definition (`dec-team-agents`). The expert profile lives next to the launcher's configuration.
OPEN, to decide with the maintainer: (1) sandbox keys only from the user file and flags, since `.office/config.yaml` in
the working directory is writable by the harness and could switch the sandbox off for the next start (not tested);
(2) per agent: one profile per team agent ID, or one for all.

## Protected names and profiles in the definition (2026-12-03, maintainer ideas, probe results)
Maintainer: (1) a default deny with a precise name filter `.protected.*`; (2) the profile is part of the confirmed version;
(3) the office-assistant skill must not answer the confirmation itself.
Probe, nono 0.82.0, macOS, own throwaway folders (never a personal profile):
- Deny `**/.protected.*` in a profile, working directory granted: read, write, create, rename onto and delete of a file
  with a protected name fail (top level, nested, inside a folder `.protected.dir`); everything else works.
  Symlink, copy and hard link onto a protected name fail. Patterns without an absolute prefix are rooted at the
  workdir only: the runner must write one absolute deny entry per granted directory (also `agent.sandbox-allow`).
- The harness can rename a parent folder (`agents/` to `agents.old/`); the protected file stays unreadable and unchanged
  at the new path. So a restart must find the profile again by its hash, or refuse.
- A `deny` beats a `read` grant, also through `extends`. `bypass_protection` in a profile lifts the deny: the runner must
  read an expert profile as input (allow-list of keys), refuse `bypass_protection`, and write the effective profile itself.
  `extends` takes profile names only, not file paths. nono has no deny flag: the deny needs a generated profile file (#419).
- Linux: Landlock cannot deny inside a grant; nono refuses to start on overlap (docs). NOT tested. Issue opened (Linux in the CI).
Proposal (not recorded in the architecture until Linux is tested): file `agents/.protected.<id>.nono.json` next to
`agents/<id>.yaml` (flat, no clash with a personal agent folder `agents/<id>/`); its hash is part of the version that the
launcher confirms, and the confirmation shows it. `agents/<id>.yaml` has no protected name: decide whether it needs a deny of its own.
OPEN (proposed to the maintainer, no answer yet): sandbox keys (`agent.sandbox*`) only from the user file and flags, project file refused.
Docs todo for #421: `agent.sandbox-allow` and `agent.sandbox-read` exist in code, but the config topic and help list only `agent.sandbox`.
Skill: `office-assistant` now says never to answer `Run it? [y/N]` or pipe `y`; sandbox rules are to be added with the profile work.

## Maintainer, 2026-12-03: the definitions of team agents get a protected name
Wish: `team-agent create` and the templates write the definition under a name that the sandbox filter `.protected.*` covers.
Impact read from the code (not changed yet):
- `hub/tenant/check`: `FilePath`, `AgentOf` (the agent ID must start with a letter or digit, so `.protected.minutes` would be refused today),
  `Validate`; `hub/tenant/service.go:198` and `templates.go:43` write it; `client/core` reads it.
- Tests that commit `agents/<id>.yaml`: `teamagent_cli_test.go`, `teamagents_test.go`, `agentrunner_task_test.go`.
- Docs: help text of `team-agent create` and `agent run`, how-to `share-with-the-team.md`, skill `office-assistant`, chapter 6 (runtime view),
  `dec-team-agents` (accepted: change the text in place, with the maintainer's agreement given here).
- Stored data: existing `agents/<id>.yaml` files in tenant repositories. AGENTS.md: ship a migration, unless the maintainer says that no store needs it.
Open for the maintainer: the exact name, and whether to migrate.

## Done: protected name of the definition (2026-12-03, uncommitted)
- Decided with the maintainer: `agents/<id>.protected.yaml`, no migration. Probe: deny `<dir>/**/*.protected.*` works the same
  (also hits `notes.protected.md`, which is intended). Changed: `hub/tenant/check` (`Suffix`, `FilePath`, `AgentOf`), `client/core`,
  `client/cli` (help, `team-agent create` text), proto comments, the three contract test files, how-to, chapter 6, skill, demo script,
  `dec-agent-sandbox` text, evidence row. `make arch` and the team agent, task, template and sandbox contract tests pass.
- NOT done yet: the runner does not write the deny yet. It needs the generated profile (#419). Until then the rename protects nothing.
- Still open: a launcher that has `agents/` of the tenant inside the working directory must have one absolute deny entry per granted
  directory; the profile file name `agents/<id>.protected.nono.json` (same filter); Linux (#426).

## Probe: network in a nono 0.82.0 profile (macOS, 2026-12-03)
- `network.allow_domain: ["example.com"]` starts nono's proxy and sets `HTTP(S)_PROXY` and `NO_PROXY=localhost,127.0.0.1` in the child. Go and curl reach example.com
  (a plain CONNECT tunnel, no CA needed); any other host fails with "host github.com:443 is not in the allowlist".
- Loopback is NOT reachable with `allow_domain` (not even `127.0.0.1` in the list): `NO_PROXY` makes the client connect directly and Seatbelt refuses.
  `network.open_port: [port]` (bidirectional localhost TCP) opens that one port and no other. `connect_port` is refused on macOS ("Seatbelt cannot filter by TCP port").
- So: a hub on loopback needs `open_port`; any other hub needs `allow_domain`. Plain hostnames mean all ports; a hub on a non-standard port is UNTESTED (OPEN).
- Default decided with the maintainer: hub only; the user adds hosts in `agent.sandbox-hosts`. I add the hosts of remote MCP servers from `agent.mcp` (the launcher chose them).

## Done: generated profile and network (2026-12-03, commits e578503 and da28268)
- The runner writes `<runtime dir>/sandbox-<pid>.protected.json` and starts `nono run --silent --profile <file> -- <harness>`.
  Profile: groups deny_credentials/shell_configs/shell_history, `filesystem.allow/read/read_file`, one `deny` entry
  `<dir>/**/*.protected.*` for the working directory, the runtime directory and `agent.sandbox-allow`, `network.allow_domain` or `block`,
  and `open_port` for a hub on this computer. The file is removed when the run ends.
- Real-nono test (macOS, 0.82.0): hub port reachable, another port on this computer not, protected files unreadable and unwritable,
  SIGTERM to the runner ends the harness.
- CI: `ci.yml` job "test" installs nono (version read from `NonoVersion`, checksum checked) so the sandbox tests run on Linux (#426).
  The first run of the CI answers whether Landlock accepts a deny inside a grant. If not, the deny design changes.
- Not done: GET-only endpoint rules; hub on a non-standard port of another host opens all ports (warning logged); expert profile
  `agents/<id>.protected.nono.json`; project file must not set `agent.sandbox*` (OPEN, proposed); WSL2 warning (#420); docs (#421);
  architecture text for the profile and the protected name beyond `dec-agent-sandbox` (done) and the rule about the project file.
