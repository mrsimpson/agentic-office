# Development Plan: agentic-office (feat/external-knowledge-for-agents branch)

*Generated on 2026-11-30 by Vibe Feature MCP*
*Workflow: [epcc](https://codemcp.github.io/workflows/workflows/epcc)*

## Goal
Agents that the runner launches (personal agents and team agents) can search knowledge outside the
tenant repository, for example product or documentation repositories. We use `@codemcp/knowledge`
as the reference tool: an MCP server that gives navigation hints (`list_docsets`, `search_docs`),
after which the agent greps and reads the files itself.

The runner stays independent of that product. It gets two generic features, and knowledge is one
recipe that uses them:

1. `agent.mcp`: extra MCP servers for the harness, in the schema of `mcp.json`.
2. `agent.startup`: a command that the runner runs before it starts the harness, for example to
   initialise or refresh docsets.
3. A docset definition that belongs to the agent and takes effect only when the working directory
   has no `.knowledge` of its own.

## Key Decisions
- **Generic, not product-bound.** No Go code knows `@codemcp/knowledge`. Only the docs and the
  tests use it as an example. (Maintainer: "generically add the knowledge mcp server".)
- **`agent.mcp` reuses the `mcp.json` schema.** Same field names as `mcpServers` of Claude Code and
  Kiro: `command`, `args`, `env` (mapping), and for remote servers `type`, `url`, `headers`.
  The runner maps them to the ACP types (`McpServerStdio`, `McpServerHttpInline`,
  `McpServerSseInline`) and sends them in `session/new` next to `office`.
- **Name `office` is reserved.** A server of that name in `agent.mcp` is an error.
- **No secrets in a file** (existing rule). A value in `env` or `headers` that is exactly
  `${NAME}` is read from the environment of the runner. The run stops with a clear error when the
  variable is not set. No other expansion. (Proposal by me; confirm in review.)
- **Launcher-local only.** `agent.mcp`, `agent.startup` and the docset definition come from the
  user file, the project file, environment or flags, never from the definition of a team agent.
  Any tenant member can change a definition; a startup command or a server there would run code
  on the machine of another member (`dec-team-agents`, `risk-shared-agent-definition`).
- **Permissions: explicit `--allow`.** Configuring a server does not allow its tools.
  The user lists patterns, for example `--allow '*search_docs*' --allow '*list_docsets*'`
  ("--allow all knowledge tools", maintainer). Tool titles differ per harness, so the recipe is
  verified against a real harness in the Code phase.
- **`agent.startup` is an argv list, no shell.** Like `agent.harness`. A user who wants a shell
  writes `[sh, -c, "..."]` or points at a script. It runs once per runner start, in the working
  directory, before the harness starts. Output goes to the runner log. A failure or a timeout is a
  warning and the run goes on (as with the skills injector). Timeout: `agent.startup-timeout`,
  default 2 minutes.
- **Docsets: no runner feature (maintainer, 2026-11-30).** The runner does not write or manage
  docsets and has no `agent.docsets` key. CORRECTION found in Code: `@codemcp/knowledge` 2.2.22
  ignores `PROJECT_DIR` and `KNOWLEDGE_SUBDIR` (tested by hand). It finds `.knowledge/config.yaml`
  only by walking up from its working directory. So the recipe uses a small wrapper script, named
  in `agent.mcp.*.command` and in `agent.startup`: if no `.knowledge/config.yaml` exists in the
  working directory or above it, the wrapper changes into the folder that holds the docsets of the
  agent, then runs the product. That keeps "a `.knowledge` of the working directory wins". The
  runner stays product-free. To confirm with the maintainer (he agreed to an env variable).
- **Secrets (maintainer: confirmed).** `${NAME}` as the complete value of an `env` or `headers`
  entry is read from the runner environment; unset is an error; no other expansion.
- **Flags (maintainer: confirmed).** `agent.mcp` and `agent.startup` are config keys only.
- **Architecture status.** The change touches `bb-agent-runner` and its configuration contract.
  `AGENTS.md` says: align before `accepted`. I record a new decision as `proposed`.
- **Issues.** One issue per work package in `mrsimpson/agentic-office`, branch `issue-<n>-<topic>`
  (the current branch name is temporary).

## Notes
Findings from Explore:
- `client/agentrunner/acpclient/acpclient.go` `Open` sends one MCP server:
  `NewSessionRequest{Cwd, McpServers: []acp.McpServer{{Stdio: &office}}}`. `runner.go` builds the
  `office` server in `Run` and keeps it in `runner.office`; `startHarness` runs again on a restart,
  so the list of servers must live in `runner`, not be rebuilt from scratch.
- ACP: HTTP and SSE servers need the agent capabilities `mcp_capabilities.http` / `.sse`. `Open`
  has the `InitializeResponse`; it must warn and skip a server that the harness cannot use
  (and not fail the whole run).
- Configuration is strict and reflection based (`client/cli/config.go`: `fileConfig`, `walkConfig`).
  It knows string, `[]string`, float64, duration, struct and a mapping of named structs
  (`hubs`). It does not know a mapping of string to string, nor a mapping of named structs with
  lists. `agent.mcp` needs both, so the walker must be extended, with the same error style
  (file, line, full key). `office config show` must list the new keys and their sources.
- Flags: `agentFlags` maps flags to keys. A flag for a whole server list is awkward; `agent.mcp`
  is file only. `--mcp-file PATH` is an option for later, not part of this plan. `agent.startup`
  gets no flag either, because it is a list; the command after `--` already is the harness.
  Decision: keys in files and the environment of the process only. To be confirmed in review.
- Help texts to change: `client/cli/commands/topics.go` (key table), `help.go` (agent run),
  `USER_GUIDE.md` (agent section and a recipe for knowledge), `docs/site/agent/agent-setup.md`.
- Architecture files to change: `05-building-blocks` (bb-agent-runner), `08-concepts`
  (concept-client-configuration, if it names the keys), `09-decisions` (new decision),
  `architecture-evidence.md` (rows with the sources: maintainer chat 2026-11-30). No file paths,
  field types or library calls in the architecture.
- Tests: no unit tests (`AGENTS.md`). Contract tests of `bb-agent-runner` through its interface,
  with a fake ACP harness that records `session/new`. End-to-end: a run with a fake harness and a
  fake stdio MCP server. Nothing may fail on timing. Check the existing tests of `agentrunner`
  and `tests/` for the fake harness before writing a new one.
- Risks: a tool title of `search_docs` differs per harness (verify with opencode and kiro-cli);
  `npx` needs Node.js and network on the launcher machine (document, do not require);
  two runners in one working directory run `refresh` at the same time (document: one working
  directory per agent); a prompt injection in external docs can make the agent put text into
  minutes or wiki (document as a risk, `risk-` entry in chapter 11 only if the maintainer wants it).
- Out of scope: docsets in the team agent definition; auto-allow of tools of a configured
  server; a flag for `agent.mcp`; a Go reimplementation of knowledge.

## Explore
### Tasks
- [x] Read how `@codemcp/knowledge` works (MCP server, `.knowledge/config.yaml`, init/refresh)
- [x] Read the runner, the ACP client, the configuration contract and the skills injector
- [x] Check the ACP types for MCP servers in `acp-go-sdk` v0.13.5
- [x] Align with the maintainer: generic `agent.mcp`, `agent.startup`, no override of `.knowledge`,
  explicit `--allow`

### Completed
- [x] Created development plan file

## Plan
### Tasks
- [x] Write the design and the decisions above into this file
- [x] Review the open points with the maintainer: `${NAME}` rule (yes), docsets via
  `KNOWLEDGE_SUBDIR` in `env` and no runner feature, no flags
- [x] Move to Code

### Work packages (one GitHub issue each, in this order)
1. **WP1 `agent.mcp`: more MCP servers for the harness**
   - config: new `agentFile` fields `mcp` (mapping of named servers) with `command`, `args`,
     `env`, `type`, `url`, `headers`; extend `walkConfig` for a mapping of strings and for named
     entries with lists; checks: name not `office`, stdio needs `command`, http/sse need `url`,
     `${NAME}` rule, no unknown key. Show the keys in `office config show`.
   - `AgentOptions` and `agentrunner.Options`: a list of extra servers (an own small type, no ACP
     type in the CLI).
   - `acpclient.Open`: take a list of servers, drop http/sse servers that the harness cannot use
     with a warning in the log.
   - runner: keep the full list for restarts.
   - tests: contract test (fake harness sees `office` plus the extra servers, in `session/new`);
     config tests through `office config show` and `office agent run` errors.
2. **WP2 `agent.startup`**
   - config: `agent.startup` (list), `agent.startup-timeout` (duration, default 2m).
   - runner: run once in `Run`, after the join and the skills injector and before
     `startHarness`; cwd = working directory; stdout and stderr to the runner log; warning on a
     failure or a timeout; stops with the run (context).
   - tests: a startup command that writes a file is run before the harness starts; a failing one
     only warns; a hanging one is cut at the timeout (use a short timeout and `slow(t)` if it waits
     in real time).
3. **WP3 (dropped)**: docsets of the agent. Decided as a recipe only, see Key Decisions.
4. **WP4 docs and architecture** (the second WP after WP2; now the third issue)
   - Decision `dec-agent-mcp-servers` (proposed): runner hands extra MCP servers and runs a startup
     command; both are local to the launcher and never part of a team agent definition.
   - `bb-agent-runner` text; evidence rows; `make arch` clean.
   - `USER_GUIDE.md`, `topics.go`, `help.go`, `docs/site`: keys, a recipe for
     `@codemcp/knowledge` (config, `--allow` patterns, startup `refresh`), the risks.
   - Verify the recipe by hand with opencode or kiro-cli; if a harness refuses the tools, note it
     in the recipe and open an issue (label `harness`).

### Completed
*None yet*

## Code
### Tasks
- [x] Issues #350 (agent.mcp), #351 (agent.startup), #352 (docs); branch renamed to `issue-350-agent-mcp`
- [x] WP1 `agent.mcp` (config walker, `client/cli/mcp.go`, `acpclient.Open` list, `agentrunner/mcpservers.go`, contract tests in `tests/contract/agentrunner_mcp_test.go`)
- [x] WP2 `agent.startup` and `agent.startup-timeout` (`runStartup`, same test file)
- [x] WP4 docs, architecture (`dec-agent-mcp-servers` proposed, `bb-agent-runner`, evidence), `topics.go`, `help.go`, `USER_GUIDE.md` recipe with wrapper script; `make arch` clean
- [x] `make test` passes after WP1 and WP2
- [x] `make e2e` passes
- [ ] Not done: `docs/site/agent/agent-setup.md` (not needed, it is for setting up the office, not agents); manual check of the `--allow` patterns with opencode or kiro-cli

### Completed
*None yet*

## Commit
### Tasks
- [ ] *To be added when this phase becomes active*

### Completed
*None yet*



---
*This plan is maintained by the LLM. Tool responses provide guidance on which section to focus on and what tasks to work on.*
