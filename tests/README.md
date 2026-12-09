# Tests

How the office is tested. The commands to run the tests are in the [README](../README.md).

We write no unit tests (`dec-contract-tests`). Every building block is tested as a black box
through its interfaces:

- A contract test starts the block with `tests/contracttest` (as a real process, or as a fake that
  follows the same contract) and uses only its interfaces. `contracttest.StartHub` starts
  `office-hub` with TLS, a first system admin and a signing key file (`-signing-key`); `StartHubIn`
  restarts it with the same file. `Hub.Participant` registers a key for a test
  participant and returns authenticated clients. It never imports the package that
  implements the block.
- Every contract test and every end-to-end test calls `t.Parallel()` as its first statement, so
  that the suites run in a few minutes. A test that cannot run in parallel says why in a comment right above the function,
  `// not parallel: <reason>`; `tests/architecture` fails and names every test that does neither.
  The end-to-end tests are independent of the host: the helpers that start the ears pass
  `--no-voice-print` (a test that wants a voice print names its own file) and cap the Whisper
  threads, so that many tests wait side by side. A test that runs Whisper or the speaker model takes
  one of a few slots (`earsModels`: the number of CPUs divided by the threads of one test;
  `E2E_EARS_SLOTS` sets it, for example to 2 to imitate a small machine), so that they do not starve
  each other. The tests wait for events with a generous bound (`patience`), never for a fixed
  time. `make performance` runs with `-parallel 1`, because parallel tests would disturb the
  timing criteria.
- Most end-to-end tests that play a WAV start `office-fakewhisper` (`make build-fake`, a build of
  the client with the tag `fakewhisper`, which `make e2e` and `make e2e-all` build): the voice
  activity detection and the whole pipeline are the real ones, but Whisper is replaced by the
  lines of a text file (`OFFICE_FAKE_TRANSCRIPT`, one sentence per line, the n-th call of the
  transcriber gets the n-th line; the text files lie next to the WAVs). `fakeSpeech` in
  `ears_test.go` makes the environment; under the tag `performance` it gives the real models
  instead. These tests keep the real Whisper: `TestEarsGermanWAV` (the whole pipeline once, and the
  link to whisper.cpp), `TestEarsVocabulary` (the prompt changes the real output) and the voice
  print tests with the gate (`TestVoicePrintLoudspeakers`, `TestVoicePrintOverlapHint`). The normal
  `office` has no stand-in and ignores the variable (`TestOfficeIgnoresTheFakeTranscript`). The
  tests read the models from the model directory (`make models` fills it, also with the speaker
  model of the voice print) and skip without them; no test downloads a model from the internet,
  except `models_test.go`, which downloads from a local mirror.
- `tests/contract/guest_test.go` drives the guest access through the interfaces (`dec-guest-access`):
  the invitation and the guest token of Identity, the guest commands, the waiting room, and that a
  guest token opens nothing else, the Git access included. `lastmember_test.go` checks that a
  session ends when its last human member leaves, and `stage_input_test.go` the stage with an
  identity: the code that works once, the cookie, the message box, and the placeholder that a guest
  sees for an artifact of the tenant. A helper opens the stage as a browser does, with a cookie
  jar. `TestCLISessionView` (`sessionview_test.go`) runs the session view of `office meeting join` with
  the build `office-fakerelease`, which can take a pipe for a terminal: the test reads what the
  view draws, presses keys, and puts its own browser opener and clipboard program first in `PATH`. `tests/e2e/guest_test.go` follows one meeting with
  a guest from the invitation to the end, with the real CLI, replicators and stage.
  `guest_page_test.go` opens the invitation link as a browser does: the form for the name, the
  waiting room, the way to the stage and the one command with a client code.
  `TestCLIGuestJoins` runs `office meeting join <link>` as a guest without a key.
  `TestGuestSpeaksWithTheClient` (end-to-end, slow, needs the VAD model) runs the ears of a guest
  with the stand-in for Whisper.
- `tests/contract/stub_example_test.go` shows a test against a stub service.
- `tests/contract/mcp_test.go` starts `office mcp` and talks to it over stdio with the MCP Go SDK
  client: every tool and its result, the log path that receives the events of all participants,
  errors for bad input, server errors, the slides, decisions, minutes, notes and tasks,
  and that no writer is left
  when the MCP process closes or is killed. `tests/e2e/mcp_test.go`: an agent works only through
  MCP and follows its log with the `tail -f | grep` filter from the tool description.
- `tests/contract/agentrunner_test.go` runs `office agent run` with the ACP test double
  `tests/acpdouble` as the harness (`contracttest.ACPDouble` builds it). The double speaks raw
  ACP JSON-RPC without a library, starts the MCP server that the runner hands it, records every
  step in a file and follows instructions in the prompt text (`please say "…"`, `please run
  "…"`, `please wait 2s`, `please hold` until a release file exists). The tests check the ACP
  steps, the MCP server and its key, the permission rule and `--allow`, the role file, usage
  errors, a harness that stops, that the harness stops with the runner, and the last prompt.
  `agentrunner_wake_test.go` checks the wake strategy `turn-end` (a wake-up at `turn.end`),
  queueing while the agent works, and sentences off the record. `agentrunner_forwardingjudge_test.go`
  checks `--wake llm` with the forwarding judge double `tests/forwardingjudgedouble`
  (`contracttest.ForwardingJudgeDouble`; it judges the last new utterance by fixed rules and records each
  request) and a fake OpenAI-compatible endpoint: a check per utterance, a wake-up in the middle
  of a monologue, no wake-up, `topic_closed`, queueing while a check runs, and the fallback on
  error, time-out and a bad answer. `agentrunner_systemone_test.go` checks `--wake
  decision-model` with a fake System One endpoint: the request, the threshold, `addressed`,
  `topic_closed`, bare and wrapped answers, the key, and the switch to `turn-end` and back. The tests
  wait for records and log lines of the runner, never for a time. `tests/e2e/agentrunner_test.go`
  combines both doubles with a real hub and a human. `tests/contract/config_test.go` runs
  `office agent run` and `office config show` with a temporary configuration folder
  (`XDG_CONFIG_HOME`) and start directory (`contracttest.RunIn`, `contracttest.StartIn`): the user
  file alone, the project file over it, environment and flags over both, the key from the variable
  that `key-env` names, errors with file, line and key, and the output of `config show`.
  `tests/contract/hub_profile_test.go` checks the connection keys and the hub profiles with the
  same setup: `office hub add` (fingerprint from the log of the hub, confirmation, a wrong
  fingerprint, a certificate of a trusted authority), `hub list` and `hub remove`, the order of
  the layers with profiles, and the errors. `tests/e2e/hubprofile_test.go` works with two hubs
  from one client through profiles. The helpers of the contract and end-to-end tests point `XDG_CONFIG_HOME` to an empty folder, which the client honors on
  every system, so a user file of the host never takes part. No real harness and no model run in the
  tests.
- `tests/contract/cli_test.go` and `replicator_test.go` run the real `office` binary and check
  its output and the local log it leaves, including kills of the replicator and torn lines.
- `tests/contract/help_test.go` checks that every command of `office` answers `--help` (and
  `office help <command>`) with its purpose, a usage line and an example, that `office help`
  lists every command and topic, and that `office-hub -h` and `office-hub keygen --help` explain
  themselves. It needs no hub and checks behaviour only.
- `tests/e2e/ears_test.go` runs the ears with the German test WAV (`tests/e2e/testdata/`): the
  sentences reach another participant's local log in order; a network drop (a proxy from
  `contracttest.StartProxy` is cut and restored) loses and duplicates nothing; a pause
  transcribes nothing and ends the turn without `turn.end`; a longer silence after a turn gives
  one `turn.end` of the speaker behind its sentences; `--mic` with a mock recorder. It also checks that no raw audio leaves the
  device: `contracttest.StartDecryptingProxy` ends TLS with the hub's own test certificate and
  records the plaintext. Every recorded byte must decode as a known RPC request
  (`contracttest.DecodeRequests`) with no unknown fields and no long field except the
  transcripts. The tests print the measured times and byte counts (`go test -v`).
- `tests/e2e/quality_test.go` tests the quality scenarios of chapter 10 of the architecture.
  `TestQualitySpeech` lets Ada speak the test sentences in a loop through the decrypting proxy,
  with a bot that follows its log and an open stage. Its subtests are named after the scenarios:
  `qs-no-raw-audio`, `qs-transcript-to-log` (maximum < 200 ms), `qs-speech-to-log`
  (p95 ≤ 1.5 s) and `qs-sender-sees-status` (`sent` and `off_the_record` in the gateway view, and the
  capture status on the stage, each ≤ 1 s). `TestQualityResumeAfterDrop/qs-resume-after-drop`
  cuts Ada's network while she speaks and the bot writes: 0 lost and 0 duplicate events, and
  Ada's local log is complete ≤ 2 s after the network is back. Each scenario prints a line that
  starts with `QS <scenario>` (`grep '^QS '`). In `make e2e-all` these tests check behaviour only
  and never fail on a timing criterion; `make e2e` skips them. `make performance` (build tag `performance`) also checks
  the timing criteria. Two variables set the lengths: `QS_SPEECH_DURATION` (default `60s`) and
  `QS_DROP_DURATION` (default `10s`). `make performance` sets them to `30m` and `60s`, for example
  `make performance QS_SPEECH_DURATION=5m`.
- `tests/contract/archive_test.go` checks the archive through the real hub and its Git
  repository: after `session.ended` the session is in one commit with all events, the original
  of an off-the-record sentence and its mark, and a tree head that verifies; at a short interval
  every write is one commit whose log extends the one before; the hub writes once more when it
  stops; session IDs that are not safe as file names are encoded. The harness reads the
  session-log repository of the tenant (`Hub.SessionLogsDir`, `TenantSessionLogsDir`) with
  `contracttest.SessionCommits` and `ReadArchivedSession`.
- `tests/contract/sessionlogs_repo_test.go` checks that the session logs lie in a second
  repository of the tenant: a clone of the artifact repository has no `sessions/` directory and no
  original of an off-the-record sentence, the session-log repository holds the logs and verifies,
  records land in the artifact repository, and each tenant has its own two repositories.
- `tests/contract/archive_changes_test.go` checks `if-artifact-changes` through the real hub: the
  event of a commit of the archive (created, changed, with the version of the read interface),
  every follower gets every event, path prefixes, only Markdown and YAML,
  outsiders, other tenants and stage links, and a follower that never reads does not hold up the
  commits.
- `tests/contract/archive_changes_push_test.go` checks `if-artifact-changes` for changes that come
  by a real `git push` with the real `git` tool: the same event as for a commit of the archive
  (created, changed, removed, with the version of the read interface), several files in one push
  as one event ordered by path, no event for a push that changes nothing, a push and a commit in
  order, path prefixes, and a follower that has gone.
- `hub/archive/changes_notice_test.go` is the one test file that lies inside a provider tree. The
  notice "main moved" of `if-archive-repository` is an in-process call, and a real push sends it
  right after the push. These cases cannot be made from outside: a late notice (the archive commits
  before the notice of an earlier change by Git arrives), a repeated notice that gives no second
  event, a follower that cannot keep up and is dropped with `resource_exhausted` (the stream blocks
  at once), and an unknown tenant.
- `tests/contract/restore_test.go` checks the restore after a restart. `contracttest.NewGitGate`
  puts a `git` wrapper first in the `PATH` of the hub that can make every commit fail; the test
  writes a session, closes the gate, adds events and kills the hub, so the hub loses the tail.
  After the restart: the archive part is back; commands fail with `unavailable`; a copy shorter
  than the archive is a no-op; a changed event, a forged signature and a wrong number of events
  fail; of two peers that offer at once (one with the original of a sentence off the record, one
  with its placeholder) exactly one fills in; then the IDs continue and the cursor of a peer is
  valid again. A copy of the old tail after the wait forks and fails. After a clean stop there is
  no wait, ended sessions stay ended and repeated command IDs still work.
- `tests/contract/schema_test.go` checks the schema of a session (`dec-session-schema`): every
  tree head of a new session carries the schema of the hub and its signature covers it; package
  `merkle` rejects a head of another schema; the hub rejects an offered copy of another schema.
  To get a stored session of another schema, the test stops the hub, signs the stored tree head
  again with the hub's signing key file but with another schema, and commits it to the archive.
  After the restart the session is readable but not continued, because no migration leads from
  its schema to the one of the hub.
- `tests/contract/migration_test.go` checks the migration of a session of an older schema
  (`dec-session-schema`) with the stored sessions of the schema guard: the first write migrates an
  ended session with one `session.migrated` event per step, a read does not; delete, restore and
  trim work after it; the copy verifies; a peer with the old tree head follows the step; nothing
  migrates twice. A session that still has participants in it is ended by the hub first, after
  the copy of a peer was taken; a session without participants in it migrates and goes on.
  `tests/e2e/restore_test.go` does the same with two CLI participants and their replicators:
  the hub restores 4 events from the archive, a replicator fills in 5 to 7, and both local logs,
  the hub and the archive end with every event exactly once.
- `tests/e2e/archive_test.go` (`TestQualityArchiveNoBackpressure`, `qs-archive-no-backpressure`)
  puts a `git` wrapper first in the `PATH` of the hub that makes every commit take 5 s, and lets
  Ada speak every 100 ms at an interval of 500 ms. It checks that commits never overlap, that
  there are far fewer commits than intervals (no queue), and that the last commit has the whole
  session. Only `make performance` fails on the latency of commands and the stream (maximum
  < 200 ms). `QS_ARCHIVE_DURATION` sets how long Ada speaks (default `12s`).
  `TestArchiveRecordsDoNotWaitForSessionWrites` uses the same wrapper with
  record commits of 2 s, an interval of 100 ms and Ada speaking every 50 ms. The wrapper holds
  every session write until the test lets it go. In each of three rounds the test records a decision
  and a note while a session write is held, and checks that both calls are done while that write is
  still held: no record waits for a session write. Then it lets the write go, so the next round has
  a write of its own, and at the end it checks that the last commit has the whole session. Only
  `make performance` fails on the time of a record call (< 4.5 s: one other commit and its own).
- `tests/e2e/sync_test.go` tests the whole artifact sync path (`dec-artifact-sync`) with the real
  `office-hub`, the real `office` and the plain `git` tool, with several participants and two
  tenants. The contract tests (`sync_init_test.go`, `sync_update_test.go`, `gitpush_test.go`,
  `gitaccess_test.go`) cover each step alone; these tests combine them.
  `TestSyncTwoParticipantsWholePath`: a human and an agent with two clones and a running
  `office sync follow` each; the first commit of the tenant is the only commit of a fresh clone;
  the guard refuses a commit in the main directory; a change by interface and a push from a
  worktree reach the other clone and the hub; an agent pushes 36 Markdown and 6 YAML files in one
  push. `TestSyncTwoWritersConflictStaysInTheWorktree`: the hub interface and a stale worktree
  change the same line; the push is refused, the rebase gives a normal Git conflict that stays in
  the worktree, and the participant solves it with fetch, rebase and push.
  `TestSyncTwoTenantsNeverLeak`: two tenants with humans, agents and a member of both; no file,
  path, record, commit message, author, configuration or follower output of one tenant is in a
  clone of the other, and a refused `sync init` for the other tenant says nothing of the first.
  `TestSyncSessionsNeverReachTheClones` (slow): sessions with off-the-record sentences, a hub
  restart and the end of a session; no sentence is in any clone, new or old. All waits are
  waits for a condition with a long deadline; no test measures time. Run them with
  `make e2e RUN=TestSync` (a named run includes the slow test); `make e2e` skips the slow one.
- `tests/architecture/` checks the code against the arc42 model (`make arch`). It reads the model
  with `arc42 get --format json` and the imports with `go list`. A fixture workspace with
  deliberate violations proves that each rule fails when it should.
- The manual microphone test (`qs-manual-microphone`) is a checklist:
  [`docs/testing/manual-microphone-test.md`](../docs/testing/manual-microphone-test.md).
- The harness uses the binaries in `$OFFICE_BIN_DIR` (the Makefile sets it). Without it, the
  harness builds them with `go build`, so `go test ./tests/contract/...` also works.
- The programs that a test starts never see the `OFFICE_*` variables of your shell or your cloud
  session (`contracttest.Environ`), so a configured hub, tenant or key cannot change a test. A test
  sets the variables it needs itself.

## Schema guard

`tests/contract/schema_guard_test.go` keeps stored data usable across changes of a contract
(`dec-session-schema`). It fails when a stored form changes without a new schema, and when this
code no longer reads the stored data of an older schema. Its files lie in
`tests/contract/testdata/schema/<schema>/`:

- `contract.txt` is the recorded stored form of a schema: the messages, fields, JSON names and
  enum values, and for the session also the dotted type of every event. Comments do not count.
- `log.jsonl` and `tree-head.yaml` are a stored session of a session schema, written by a hub of
  that schema.

The guard covers the session schema, the schemas of the records (decision, minutes, note) and the
schema of the ingest state (`dec-ingest-state`).

A record schema may grow by fields. A reader ignores a field that it does not know, and a file
without the field stays valid, so stored records stay usable in both directions. When you add a
field to a record, record it: run `make build`, then
`OFFICE_BIN_DIR=bin OFFICE_UPDATE_SCHEMA=1 go test -count=1 -run TestSchemaGuardRecordContracts ./tests/contract/`.
The run refuses to write when the contract changed in more than new fields. Every other change of
a record (a field that is gone, renamed or of another type, a new enum value) and every change of
the session needs a new schema.

When `TestSchemaGuardSessionContract` or `TestSchemaGuardRecordContracts` fails for another reason,
you changed a stored form. Do this in the same change:

1. Give the contract a new schema: the next revision of the session schema, or the next version
   of the record schema. Never change the `contract.txt` of an existing schema.
2. Ship the migration from the old schema to the new one, one step per schema: for the session
   a step in `sessionstreamv1.Migrations`. `migration_test.go` then runs it on the stored session
   of every older schema.
3. Record the new schema: run `make build`, then
   `OFFICE_BIN_DIR=bin OFFICE_UPDATE_SCHEMA=1 go test -count=1 -run TestSchemaGuard ./tests/contract/`.
   It writes the `contract.txt` of the current schemas and the stored session of the current
   session schema. Keep the files of the old schemas as they are.

When `TestSchemaGuardStoredSessions` fails, this code no longer reads a stored session of an older
schema, computes other leaves for it, or has no migration for it. Keep the old form readable, or
let the migration read it.
Do not change the stored session of an old schema. `firstSessionRevision` in the test is the oldest
schema a store may still hold; only the maintainer raises it.
