# Architecture Decisions

All decisions come from the concept discussion on 2026-11-06 and the first review. Decisions the
maintainer made explicitly are `accepted`. Proposals that still need confirmation are `proposed`.

## Headless, no intelligence in the application

**Context:** Agents improve fast, and every team uses different ones. **Decision:** The application
only exposes APIs (MCP, CLI) and media connectors. The agent makes the judgements.
**Consequences:** The hub stays deterministic and testable. Features that need judgement do not
belong in the hub (`dec-models-in-client`).

```arc42
:::decision
id: dec-headless-byoa
title: Headless office, bring your own agent
status: accepted
date: 2026-11-06
addresses: con-no-intelligence
:::
```

## The rule "no intelligence" binds the hub, not the client

**Context:** The rule "no intelligence" was written for the whole application. The hub holds the
state of the team and needs governance: its results must be deterministic and traceable. The
client runs on the computer of a participant, and the ears already use a speech model there. To
keep an agent in a meeting at a sensible cost, the client may want to ask a small model whether
the agent should act. **Decision:** `con-no-intelligence` applies to the hub only. The
participant client may contain models, generative or not, on the participant's side. The office
ships no generative model; a user brings a forwarding judge or a decision model
(`dec-byo-decision-model`). **Consequences:** The
hub stays as it is. A model in the client can only change what the client of that participant
does, never what the hub stores or how it decides. Tests of the client use test doubles of such
models and never call a real model. **Rejected:** a model in the hub (no governance); no model in
the client at all (the agent would have to be woken at every utterance, also when nobody needs
it).

```arc42
:::decision
id: dec-models-in-client
title: The rule "no intelligence" binds the hub, not the client
status: accepted
date: 2026-11-11
addresses: con-no-intelligence
:::
```

## An agent runner drives the agent harness over ACP

**Context:** Claude Code, opencode and Kiro work in turns (`con-turn-based-agents`). They finish
a turn and wait for a human. Following the local log with `tail -f` in a background task works
only while the agent is in a turn, and people must use a keyword so that a filter wakes the
agent. People want to address the agent in plain words. **Decision:** A new part of the client,
the agent runner, keeps the agent in the meeting. It follows the local log of the agent and
starts the agent's turns. Runner and harness are separate programs. They talk over the Agent
Client Protocol (ACP): the runner is the ACP client and starts the harness as its ACP agent over
standard input and output. The runner opens one ACP session per meeting and hands it the office
tools as an MCP server that runs with the key of the agent. **Consequences:** Every harness that
speaks ACP can take part without code for that harness in the office. The agent keeps its
context across the meeting in one ACP session. The agent still acts only through the office
tools, as itself. A harness that does not speak ACP still works through MCP or the
CLI and the log file. The runner depends on a protocol that is young and still changes.
**Rejected:** a runner per harness (code for every product); building the agent into the office
(`dec-headless-byoa`); MCP notifications to wake the agent (most clients do not pass them on,
`con-turn-based-agents`).

```arc42
:::decision
id: dec-agent-runner-acp
title: An agent runner drives the agent harness over ACP
status: accepted
date: 2026-11-11
addresses: con-turn-based-agents, qg-usability
:::
```

## Check after each utterance whether to wake the agent

**Context:** The agent should notice when it is addressed, without a keyword. It should also
notice when a speaker starts a new topic within a monologue, or talks about something that
concerns the role of the agent. The end of a turn (`turn.end`) comes too late for that.
**Decision:** After each utterance of another participant, the runner checks whether to wake the
agent. A forwarding judge or a decision model that the user brings makes the check
(`dec-byo-decision-model`). When it says the agent should act, the runner sends the agent what others said since its last delivery,
as one prompt. Each utterance says who spoke and whether that participant is a human or an
agent. The agent decides by itself how to act: answer, raise its hand, or update the minutes
silently. Without such a model, a check per utterance would wake the agent at every
utterance. So the wake strategy `turn-end` wakes the agent at each change of speaker instead, and
the runner says at start that it does not notice a new topic within a monologue
(`dec-agent-runner-delivery`). **Consequences:** People talk to the agent in plain words, and the
agent can follow topics within a long monologue. The check runs for every utterance, so the model
must be fast and cheap. An agent may act while someone still speaks; it should not interrupt
speech, but raise its hand or write. **Rejected:** a wake-up only at each change of speaker (it
misses a new topic within a monologue); a keyword (not natural).

```arc42
:::decision
id: dec-wake-check-per-utterance
title: Check after each utterance whether to wake the agent
status: accepted
date: 2026-11-12
addresses: con-turn-based-agents, qg-usability
:::
```

## Notification strategy of the agent runner

**Context:** The runner must deliver what was said reliably, while the agent may be busy and the
log may grow. The harness works in turns and does not follow the session by itself, so the runner
decides when to notify it over ACP. **Decision:** The runner has one notification strategy with
one exchangeable part, the wake strategy, which the user chooses at the start: by default it wakes
the agent at each change of speaker, or a model that the user brings decides after each utterance
(`dec-byo-decision-model`). The runner delivers everything new since the last delivery as one
prompt, one prompt at a time, in the order of the log (`bb-agent-runner`). The first prompt
holds all instructions of the runner; a prompt that wakes the agent carries data only: what was
said, when and by whom, and what the runner knows about it. It answers permission
requests of the harness by a rule of the user; by default it allows the office tools only. It always allows the harness to read the skills that it hands to it (`dec-skills`), and nothing else of the file system. If a
turn ends with text in the agent's chat and the agent neither spoke nor raised its hand, the runner
asks it once whether the text was meant for the meeting. A failing model never wakes the agent by
itself: the utterances wait for the next change of speaker, and after repeated failures the runner
wakes at each change of speaker until the model answers again. **Consequences:** Nothing is lost
and nothing is sent twice within one ACP session. A slow agent gets fewer, larger prompts. A
failing model costs at most the wake-ups at each change of speaker. An unattended agent cannot run
other tools unless the user allows them. An answer that the agent wrote only in its chat costs one
more prompt instead of being lost. The agent reads each instruction once, and a wake-up shows only
what is new; in a long meeting, the agent must keep the first prompt in mind. **Rejected:**
instructions in every wake-up (they repeat the first prompt and hide what is new); cancelling a running prompt when a new turn comes
(the agent would lose its work); one prompt per turn while busy (the agent would lag behind more
and more); checks in parallel (answers could come out of order); waking the agent at every
utterance without a model (too many wake-ups); waking it at every failed check (a broken model
would wake it at every utterance); branches on "is a model configured" instead of one exchangeable
wake strategy.

```arc42
:::decision
id: dec-agent-runner-delivery
title: Notification strategy of the agent runner towards the harness
status: accepted
date: 2026-11-12
addresses: qg-resumability, qg-usability, risk-retraction-leak, risk-agent-wakeups, risk-harness-drift
:::
```

## An agent runs one task without a session, driven over ACP

**Context:** Some agents work outside a meeting, for example a curator that reads released
sources and writes and lints wiki pages (`concept-wiki`). A human, a cron job or a CI job starts
them on purpose. The runner needs a session today: it joins, follows the log and waits for the
meeting. Agent harnesses have non-interactive flags of their own, but the flags differ for each
harness. An earlier separate task option was removed as feature creep (issue 286): it changed how
the agent took part in a meeting. **Decision:** The runner has a second mode, one task without a
session. The user gives the task in place of a session. The runner joins no session, runs no
replicator, follows no log and uses no wake strategy. It opens one ACP session with the office
tools without a session, hands the harness the skills, sends one prompt with the role and the task
and no instructions for a meeting, waits for the end of the turn, and stops the harness. It does
not restart the harness. It ends with an error when the turn fails or the harness stops. A task
and a session exclude each other, and the wake options are refused with a task. The role, the
tools, the confirmation and the token of a team agent work as for a meeting, so what the agent
writes names the agent launcher and the confirmed version of the definition. A tool that needs a
session takes it as an argument; the tools for documents, tasks, notes and records need none.
**Consequences:** One mode works with every harness that speaks ACP, with no code for a harness.
A curator runs from cron or CI with the same definition that a meeting uses. A task that fails
halfway leaves what the agent already wrote; a rerun must be safe, which is a duty of the role.
Nobody answers a question of the agent during the task. The mode differs from the removed task
option: it adds no behaviour to a meeting and has no session at all. **Rejected:** the
non-interactive flags of each harness (they differ, and the office would follow every change);
a wrapper that only a cron job can use (a human and CI need the same); keeping the session
requirement and a dummy session (it writes a session log and a participant for no meeting, and
the wake machinery would run for nothing); a restart loop for a failed harness (a task has no log
that tells the new harness what it missed, and a cron job can start the run again).

```arc42
:::decision
id: dec-agent-task-mode
title: An agent runs one task without a session, driven over ACP
status: accepted
date: 2026-11-30
addresses: qg-usability, con-turn-based-agents
:::
```

## The activity of an agent is short-lived and not part of the log

**Context:** While an agent works, for example searches the web or writes the minutes, nobody in
the meeting sees it. With a slow tool call the agent seems to hang or to ignore the question, and
an answer that the agent wrote only in its own chat is lost without a trace. The agent runner
knows these facts. The session log is the wrong place for them: it is append-only, signed,
replicated to every peer and kept forever, and the details of a tool call can carry sentences that
are off the record. **Decision:** The activity of a participant is a short-lived state next to the
log (`if-session-activity`). Only the participant reports its own activity; the agent runner does
it for its agent. A report names a tool by its name only, never by its arguments. The stage shows
the activity next to the participant. **Consequences:** The humans see that an agent works and with
which tool, and that an answer got lost. The log, the archive and the copies of the peers stay free
of it, so it costs no storage and cannot leak into them. After a restart of the hub the activities
are gone until the runners renew them. Whoever holds a stage link sees the tool names.
**Rejected:** an event for the activity in the log (stored forever, replicated to every peer,
grows the log with noise, and its details could leak); the title or the arguments of a tool call
on the stage (can carry what was said off the record); a channel outside the hub (a second server
next to the hub).

```arc42
:::decision
id: dec-agent-activity
title: The activity of an agent is short-lived and not part of the log
status: accepted
date: 2026-11-19
addresses: qg-usability, qg-confidentiality, risk-retraction-leak
:::
```

## A forwarding judge or a decision model that the user brings

**Context:** The runner checks after each utterance whether to wake the agent
(`dec-wake-check-per-utterance`). Waking a harness with a large model for this costs time and
money, and a small model decides faster and cheaper. The hub must stay without intelligence
(`con-no-intelligence`), and the office should not pick a model for its users. **Decision:** The
user brings the model, of one of two kinds, each with its own interface. A forwarding judge
(`if-forwarding-judge`, wake strategy `llm`) is a general language model that judges by a prompt
and says whether the agent should act, whom the speaker addressed and whether a topic has closed.
A decision model (`if-decision-model`, wake strategy `decision-model`) is a small model made to
answer questions about a state with probabilities; a threshold of the user turns them into yes or
no. Towards the runner, both hide behind one wake strategy with the runner's own request and
verdict; only the strategy maps them to the external contract. The runner wakes the agent when it
should act, and tells it when a block of topics has ended; what the agent does then comes from its
role. If the model fails,
the runner falls back to the change of speaker (`dec-agent-runner-delivery`). **Consequences:**
The office ships no model and stays free of a model vendor. A wrong "no" can keep the agent
silent when it was addressed; the utterances stay queued and reach it with the next prompt, so
nothing is lost. The System One API comes from one vendor, and another vendor states that it is
compatible (`risk-decision-model-api`). **Rejected:** a model built into the office; one fixed
vendor API; one contract for both kinds (a chat model answers with booleans and a reason, a
decision model with probabilities).

```arc42
:::decision
id: dec-byo-decision-model
title: A forwarding judge or a decision model that the user brings
status: accepted
date: 2026-11-12
addresses: con-no-intelligence, qg-performance, qg-usability, risk-agent-wakeups, risk-decision-model-api
:::
```

## Own speech-to-text pipeline with Whisper

**Context:** No transcribed stream is available. **Decision:** We connect Whisper ourselves.
**Consequences:** We decide how fine-grained events are and when they are sent (end of sentence,
change of speaker). This allows the agent to process in stages. **Rejected:** transcription by the
meeting tool, because it is not available and cannot be controlled.

```arc42
:::decision
id: dec-own-whisper
title: Own speech-to-text pipeline with Whisper and staged events
status: accepted
date: 2026-11-06
addresses: qg-performance
:::
```

## Local gateway, single ear

**Context:** Whisper does not tell speakers apart. Loudspeakers and rooms cause echo and mixed
signals. **Decision:** Each human transcribes only themselves, locally, with a headset or with a
voice print (`dec-voice-print`). **Consequences:** Who is speaking follows from the setup. Raw
audio stays local. Rooms with several speakers at one microphone are not covered.
**Rejected:** central speaker recognition (pyannote) on a mixed signal.

```arc42
:::decision
id: dec-local-single-ear
title: Local transcription per participant (single ear)
status: accepted
date: 2026-11-06
addresses: con-privacy-law, con-own-voice-only, qg-confidentiality, risk-speaker-mode
:::
```

## Voice print keeps the single ear with loudspeakers

**Context:** With loudspeakers, the voices of other participants reach the microphone. They would
end up in the owner's transcript. **Decision:** The owner enrols a voice print once, on the
device. The ears compare the speech of each sentence with the print in short windows and drop
every part that does not match, before Whisper. Dropped audio is discarded and never transcribed
or sent. Enrolment needs explicit consent, the print stays on the device, and the owner can delete
it at any time. The print is a file that only the owner's user can read; it is not encrypted,
because the owner decided so on 2026-11-27 and anyone who can read the owner's account can
already read the models and the local log. A client without a print keeps working as before and
needs a headset.
**Consequences:** The single ear also holds with loudspeakers, and in a room where other people
speak near the microphone. No playback signal is needed, so the same rule works on every
operating system. Where the owner and another voice speak at once, the louder voice wins: words
of the owner may be missing, or words of someone else may stay in (`dec-overlap-hint`). A very
short sentence has little voice to compare, and the owner's own voice matches the print less
closely there. The limit for a match therefore depends on the length of the speech: it is low
for a very short sentence and rises evenly to its full value for a sentence of about one and a
half seconds. Missing words of the owner cost more than words that are attributed wrongly,
because the overlap hint tells the agent about the second case and nothing tells it about the
first; so when the measurements allow a choice, the limit lies closer to the other voices than
to the owner. A short sentence that passes with a weak match carries the hint. The ears have one more local model, which they
download like the other models (`dec-model-download`) and run in plain Go, as the model for
named-entity recognition (`dec-ner-model`). A voice print is biometric data (Art. 9 GDPR).
**Rejected:** echo cancellation (removes what the computer plays, but not people in the same
room, and needs the playback signal of each operating system; it may be added in front of the
voice print if overlap turns out to be the main failure); deduplication on the server alone
(cannot tell whose voice it was and so records other people); central speaker recognition (raw
audio would leave the device).
OPEN: Which accuracy is good enough on real meetings, and how many false drops of the owner are
acceptable? Measurements so far use synthetic remote voices.

```arc42
:::decision
id: dec-voice-print
title: Local voice print drops sentences of other voices (single ear with loudspeakers)
status: accepted
date: 2026-11-27
addresses: con-own-voice-only, con-privacy-law, qg-confidentiality, risk-speaker-mode
:::
```

## The ears flag an utterance that probably hides another voice

**Context:** The voice print (`dec-voice-print`) drops the parts of a sentence that are not the
owner's. It cannot separate two voices that speak at the same time. Where people talk over each
other, the text of the owner may be incomplete, or it may contain words of someone else. An agent
reads every utterance as what the owner said. **Decision:** The ears add a yes-or-no hint to an
utterance when they heard another voice, or a voice they could not assign, at the same time as
the utterance or directly before or after it, within the same stretch of speech. The hint is
part of the utterance. The hub stores it and passes it on and judges nothing (`con-no-intelligence`).
The agent runner gives the hint to the agent with the utterance, and its first prompt says what
it means: the text may be incomplete or may hold words of someone else, so the agent should ask
before it acts on a doubtful sentence. The hint is only set when the ears use a voice print.
Without a voice print the ears know nothing about other voices, so the hint is absent, and
absent does not mean that one voice spoke. An utterance off the record carries no hint.
**Consequences:** An agent can ask back instead of acting on doubtful text. The hint is a guess:
a false alarm costs one question, and a miss is possible when one voice is much louder than the
other. The hint carries no audio, no score and no data of the voice print. **Rejected:** a
separate event for the hint (it must stay in order with its utterance and belongs to it); the
similarity score as a number (it invites every reader to choose its own limit, and the score
depends on the model); a marker inside the text (it would pollute the transcript and the quotes
of the minutes).
OPEN: Should the minutes agent or the stage show the hint to people too?

```arc42
:::decision
id: dec-overlap-hint
title: Utterance hint when the ears suspect another voice (overlap)
status: accepted
date: 2026-11-27
addresses: risk-speaker-mode, qg-usability
:::
```

## Stage by screen share instead of a meeting tool integration

**Context:** Bots for Zoom, Teams or Meet are costly and tied to one platform. **Decision:** The
hub renders a stage as a web page that is shown by screen share. **Consequences:** It works with
any tool. The agent's presence is visual. People without a client still see what happens.

```arc42
:::decision
id: dec-stage-screenshare
title: Stage by screen share
status: accepted
date: 2026-11-06
addresses: con-any-meeting-tool, qg-usability
:::
```

## Text first, speech output later

**Decision:** At first, agents contribute only as text on the stage. **Consequences:** The humans
keep control of the conversation: an agent raises its hand visibly, and the moderator gives the
floor. Speech output can be added later through the audio of the
screen share, without changing the architecture. The person who shares will then need echo
cancellation.

```arc42
:::decision
id: dec-text-first
title: Text first, speech output later
status: accepted
date: 2026-11-06
addresses: qg-usability
:::
```

## Gateway as a CLI

**Decision:** The gateway is part of the office CLI. For a human at a terminal, joining a meeting
shows the session in the terminal: the participants and what each one does, what needs attention,
the transcript, and the names of the artifacts with their log. It does not show the content of an
artifact; that stays with the stage. The person acts with single keys: mute and unmute, mark the
last own sentence off the record, hand on the way into the session (the join command, an
invitation for a guest, the admission of a waiting guest), open the portal, leave the session, and
quit the view while staying in the session. Leaving and quitting ask first. On a small terminal
the view shows only the transcript and the rest on demand.

For an agent, and without a terminal, the gateway is a line output of the participant's own
utterances with their status, and it takes the same commands for muting and marking off the record.
A guest gets this line output, too.

**Consequences:** There is no separate program for the user interface. The view is built from the
local log and from the activities of the session, which the client core hands on; the CLI needs no
further interface of the hub. Joining a meeting at a terminal stays in the foreground and no longer
opens the stage by itself. A guest reads no session log, so a guest sees only the own utterances.
**Considered:** a line output for everybody (shows only the own utterances; the member needs the
stage and a second terminal for everything else); the stage as the only view of the session (needs
a browser next to the terminal that captures the speech).

```arc42
:::decision
id: dec-gateway-cli
title: Gateway as a CLI
status: accepted
date: 2026-11-06
addresses: qg-usability
:::
```

## Session log as a local file

**Context:** Agents work in turns, and MCP push rarely reaches the model. **Decision:** `join` starts
a local replicator that copies the log over a socket. It returns a file path at once, and the agent
follows that file. **Consequences:** The agent sets its pace with filters, the history is
searchable, and nothing depends on client features. It needs a shared file system.
**Rejected:** MCP notifications as the main channel; long polling as the main channel.

```arc42
:::decision
id: dec-log-as-file
title: Session log as a locally replicated file
status: accepted
date: 2026-11-06
addresses: con-turn-based-agents, qg-performance, qg-resumability
:::
```

## One participant model

**Decision:** Humans and agents are participants with the same tools. For humans with a microphone,
speech is also transcribed. **Consequences:** The gateway is joining with the microphone. The whole system can be
tested without any agent.

```arc42
:::decision
id: dec-unified-participant
title: Humans and agents as participants of the same kind
status: accepted
date: 2026-11-06
addresses: qg-usability
:::
```

## CLI and MCP as equals

**Decision:** All features are available through the CLI and through MCP, built on one shared core.
This holds for the tools and for the live layer. **Consequences:** Two thin adapters. The CLI is not
an add-on.

```arc42
:::decision
id: dec-cli-and-mcp
title: CLI and MCP from one shared core
status: accepted
date: 2026-11-06
addresses: con-turn-based-agents
:::
```

## No partials in the log

**Decision:** Partial transcripts (`partial`) are not replicated. Only final utterances and signals
are. **Consequences:** Less noise, a smaller file, a shorter path into the log. Whoever needs
partials can get them later through a separate option.

```arc42
:::decision
id: dec-no-partials-in-log
title: No partials in the session log
status: accepted
date: 2026-11-06
addresses: qg-performance
:::
```

## Idempotent commands with client IDs

**Context:** After a network drop, a client does not know if its last command arrived.
**Decision:** Every command carries an ID that the client creates. The IDs are unique and sortable
by time. The hub stores the ID with the event. If the same ID arrives again, the hub returns
the existing event and creates no new one. This also applies to `join`: the client keeps its join
command ID, so a restarted client stays the same participant. **Consequences:** Clients can simply
repeat commands after a drop. The hub must keep the IDs at least for the life of the session.
The spike confirmed this: 0 lost and 0 duplicate events while the replicator was killed three
times.

```arc42
:::decision
id: dec-idempotent-commands
title: Idempotent commands with client-generated IDs
status: accepted
date: 2026-11-06
addresses: qg-resumability
:::
```

## Connect RPC for commands and stream

**Context:** We want one typed contract for synchronous commands and for the session stream.
**Decision:** Define both interfaces in Protobuf and serve them with Connect RPC: unary calls for
commands, server streaming for the session stream. The lines of the local JSONL file use the
canonical JSON form of the same event messages. **Consequences:** One schema for hub, clients
and file format. Connect also speaks gRPC and gRPC-Web, and its own protocol is plain HTTP with
JSON, so other clients can join without a special library. Maturity differs by language (see
`risk-connect-maturity`); with Go we use the stable connect-go. **Rejected:** plain gRPC (needs
grpc-web and a proxy in the browser); tRPC (TypeScript only); WebSocket with JSON Schema (typed only
by documentation).

```arc42
:::decision
id: dec-connect-rpc
title: Connect RPC with Protobuf for session commands and stream
status: accepted
date: 2026-11-06
addresses: qg-performance, qg-resumability, risk-connect-maturity
:::
```

## Go for everything, one monorepo

**Context:** We want one toolchain in one monorepo. The CLI should be easy to install. The ears need
local Whisper. **Decision:** All parts are written in **Go**: server, CLI, MCP server, log
replicator, ears and stage. They live in one monorepo with one shared core. The stage is rendered on
the hub with Go templates and gets live updates through server-sent events. It needs no
TypeScript and no frontend build. **Reasons:** connect-go is stable (v2); there is an official MCP
SDK for Go; Go builds one static binary for the CLI; whisper.cpp has Go bindings, so the ears need
no Python. **Consequences:** One language, one build, shared types between all parts. The ears use
whisper.cpp, so building the ears also needs a C/C++ compiler. Rich interaction in the
browser would need a new decision. **Considered:** Rust (official connect-rust since 2026-08, but
still 0.x; strong for real-time audio, slower development); Python for the ears (connect-python not
stable); TypeScript for the stage (second toolchain).

```arc42
:::decision
id: dec-languages
title: Go for all parts in one monorepo
status: accepted
date: 2026-11-06
addresses: risk-connect-maturity, risk-whisper-latency, qg-performance
:::
```

## Local key pairs, one actor per agent

**Context:** Participants and agents must prove who they are. We want no secrets stored on the
hub. **Decision:** Every participant, including every personal agent, has its own Ed25519 key
pair, created locally. A team agent is the one exception: it has no key pair and runs with a token
that a member asks for with their own key, unless a tenant admin registers a key for a run
without a human (`dec-team-agents`). Only the public key is sent to the hub. In the first stage, keys are registered
by hand at first contact. Agents act as themselves, not on behalf of a human. The stage is opened
with a read-only link. A participant can have several keys (several devices), and an admin can
remove a key. **Proposed details:** challenge and response with a short-lived access token bound
to the key. **Consequences:** No shared secrets; agents
need only a key file. Enrollment needs a manual step. **Considered:** OIDC with
an existing identity provider (standard, but heavy for a small team); mTLS with client certificates
(strong, but certificate management and awkward in the browser); static API tokens (secret on the
hub, no binding to a device); passkeys (good for humans in the browser, not for CLI and agents).

```arc42
:::decision
id: dec-auth-keypair
title: Local Ed25519 key pairs, one actor per agent
status: accepted
date: 2026-11-06
addresses: qg-confidentiality, con-privacy-law
:::
```

## Contract tests instead of unit tests

**Context:** The architecture is still changing. Tests should survive changes inside a building
block. **Decision:** We write no unit tests. Each building block gets black-box contract tests
against its provided interfaces. A test uses the protocol that the interface itself uses: it starts
the binary for a command-line interface and does not import the code behind it. An interface with
consumers on several protocols gets one test for each protocol. End-to-end tests run real processes
across several blocks. **Consequences:** The interfaces in chapter 5 must be precise enough to test against. Tests stay
valid when the inside of a block changes. Errors deep inside a block are found through its
interfaces, which can make them harder to locate. **Rejected:** unit tests per function.

```arc42
:::decision
id: dec-contract-tests
title: Black-box contract tests instead of unit tests
status: accepted
date: 2026-11-06
addresses: con-no-unit-tests, con-contract-tests
:::
```

## Architecture test against the arc42 model

**Context:** Rules about module boundaries erode when nothing checks them. **Decision:** A test
checks the code against the building block view on every test run (`concept-module-boundaries`).
It reads the model from the arc42 tooling itself, not with an own parser, and the dependencies of
the code from the Go toolchain. It fails on code without a building block, on a dependency
between building blocks that does not go through a required interface, on a test that reaches
into a building block, on a required interface that is never used, and on two elements of the
model that share a path. A small workspace with
deliberate violations proves that each rule fails when it should. **Consequences:** Every change
of a dependency needs a change of the model first. The tests need the arc42 tooling and fail
without it; they do not skip. **Rejected:** an own parser of the chapter files (it would drift
from the arc42 syntax); a shared package for common types (it becomes the place where boundaries
erode).

```arc42
:::decision
id: dec-architecture-test
title: The code is tested against the building block view
status: accepted
date: 2026-11-07
addresses: con-contract-tests
:::
```

## Performance tests separate from end-to-end tests

**Context:** A timing criterion made the end-to-end tests fail on a slower host, although every
function worked. **Decision:** End-to-end tests check behaviour only and never fail on timing.
The timing criteria of the quality scenarios run as separate performance tests on the reference
host. **Consequences:** The end-to-end tests run on every host. Performance needs its own run and
its own reference host.

```arc42
:::decision
id: dec-performance-tests
title: Performance tests separate from end-to-end tests
status: accepted
date: 2026-11-07
addresses: qg-performance
:::
```

## Events after a cursor

**Context:** A participant may miss events (a gap in its copy), and some agents have no file
system to follow. **Decision:** The session stream also answers a one-time request: "give me the
events after cursor N". The hub is the only writer of a session log and gives every event an
ID that grows by one, so the order is free of conflicts and a gap is visible from the IDs alone.
A participant polls this request when it finds a gap, or instead of a local file. No event needs
the ID of its predecessor. **Consequences:** Agents without a file system can take part by
polling. A suppressed utterance must keep its ID (`dec-off-the-record`). If the hub loses a
log, it restores it from the archive and the peers, so cursors stay valid
(`dec-restore-from-peers`). **Rejected:** a long-poll tool only for MCP; a predecessor ID in every event (not needed with a
single writer).

```arc42
:::decision
id: dec-events-from-cursor
title: Events after a cursor, with gap-free IDs from one writer
status: accepted
date: 2026-11-07
addresses: risk-no-filesystem, qg-resumability
:::
```

## Off the record instead of retraction

**Context:** A spoken sentence has been heard by everyone in the meeting, and agents have already
read it. A retraction pretends that it was never said. **Decision:** What is said stays said.
Utterances are never retracted or removed. A participant can mark their own sentence off the
record afterwards. This is its own command; the hub checks that the caller is the speaker. The
mark is a new event. The interfaces then suppress the text: they deliver a placeholder with the
same ID, the stage hides it, and it must not go into any artifact. This is a rule for
the people and agents who write, not a check of the hub; the release gives the speaker time after
the end of the session (`concept-session-release`). Agents that already read it must respect the
mark. A correction of the sentence is hidden with it (`dec-utterance-correction`). The raw log
keeps the original. Marking the sentences of others
(moderation) is out of scope for the first stage. **Consequences:** The log stays
complete and honest. Suppression works for every reader that uses the interfaces, but not for
what an agent already holds in its context. The published session keeps the original and the
mark; reading it from the archive also gives the placeholder (`dec-session-persistence`).
**Rejected:** retraction; a hold period before
the live stream (it adds seconds of latency; the release holds only what is shared with the
tenant); a general classification command (not needed yet).

```arc42
:::decision
id: dec-off-the-record
title: Own sentences can be marked off the record; no retraction
status: accepted
date: 2026-11-07
addresses: risk-retraction-leak, qg-confidentiality
:::
```

## A correction is a new event with an author

**Context:** Whisper hears names, terms and numbers wrongly. Agents then write "wording unclear"
into the minutes or draw wrong conclusions from the error, and minutes and notes should rely on
the session alone. A cleaner agent could fix the text for the others (issue 173).
**Decision:** Any participant of a running session, a person or an agent, can correct the text of
any utterance with a session command. The correction is a new event that points to the original
and names its author; the original stays in the log, so what the ears heard stays checkable. The
last correction of an utterance counts. The hub checks only that the utterance exists, that the
text is not empty, and that the session runs: it does not judge the text. A correction of an
utterance that is off the record is refused, and a mark off the record that comes later hides the
original and all its corrections: the interfaces deliver the corrections as placeholders that keep
their leaf hash (`dec-off-the-record`, `dec-merkle-log`). Readers show the corrected text together
with the author, so a corrected sentence never passes for something the speaker said word for
word. The agent runner delivers the corrected text marked with its author, and tells an agent about
a correction of a sentence that it got before. An agent corrects only when it is sure of the right
word. **Consequences:** Names and terms in the minutes follow the corrected text, and the
transcript stays honest. Every participant can change what everyone reads, but never silently:
the author is in the log. The hub needs no model and no central service (`con-no-intelligence`).
Agents that already read the original keep it in their context, as with an off-the-record mark.
The session schema gets a new revision (`dec-session-schema`). **Rejected:** rewriting the original
(it breaks the log and its signatures); a separate store for corrections (a second source of truth
that readers must merge); only the speaker may correct (a speaker cannot hear the transcription
errors that others read, and an agent that takes the minutes could not fix a name); a cleaner
service in the hub that corrects automatically (`con-no-intelligence`, and a central model
service that all sessions depend on).

```arc42
:::decision
id: dec-utterance-correction
title: A correction is a new event with an author
status: accepted
date: 2026-11-30
addresses: risk-agent-rewrites-speech, risk-retraction-leak, qg-confidentiality
:::
```

## A local recording tells the voices apart on the device and becomes an import

**Context:** Many conversations happen without a session: in a meeting room, or in a call that
the office does not take part in. The owner wants to keep them and use them later like an imported
conversation. In a session the ears transcribe only their owner (`con-own-voice-only`), so they
cannot capture such a conversation. **Decision:** The client has a local recording apart from any
session. It uses the same audio input, voice activity detection and Whisper as the ears. The voice
print names the owner. The other voices are told apart on the device: each stretch of speech that
is not the owner's joins the most similar voice heard before, or becomes a new one, named
"Speaker 1" to "Speaker n" in the order in which they first speak. Audio stays in memory for one
sentence at a time and is never stored or sent. The result is a file in the import format
(`dec-import-format`) that the owner checks and imports with the session import
(`dec-session-import`). The owner confirms at the start that everyone present agreed; the source
of the file says so. Without a voice print, the recording does not start. **Consequences:** A
conversation in a room becomes a session without a room ear and without a central model
(`con-no-intelligence`). The recording sends nothing, so it is the owner's own file until the
import; the hub sees it only as an imported conversation. Telling other voices apart is a guess:
two similar voices may become one speaker, and one voice may split into two, mostly after short
sentences. The owner corrects the names in the file. The consent of the others rests on the
confirmation of the owner, not on a step of their own. **Rejected:** recording raw audio first and
telling the voices apart afterwards (more accurate, but a file with the voices of everyone would
lie on the device); recording without a voice print (the owner would be one of the numbered
speakers); sending the recording directly to the hub (the owner could not check the speakers
first); speaker recognition in the hub (`dec-local-single-ear`, raw audio would leave the device).
OPEN: How well does it tell real voices apart? Measured so far only with two synthetic voices.

```arc42
:::decision
id: dec-local-recording
title: A local recording tells the voices apart on the device and becomes an import
status: proposed
date: 2026-12-14
addresses: con-privacy-law, qg-confidentiality, qg-usability, risk-consent
:::
```

## Consent by joining with the microphone

**Context:** Capture and storage of speech need consent (GDPR, § 201 German Criminal Code).
**Decision:** Joining with the microphone is the consent to capture and to storage, also of the raw
transcript. Only participants who join with the microphone are transcribed. Joining a session at
all is the consent that every other participant keeps a copy of the session and that the hub
stores it in the archive (`dec-session-persistence`). The stage shows the
capture status to everyone. Censorship is possible only by marking a sentence off the record later
(`dec-off-the-record`). **Consequences:** No extra step in the meeting. Raw audio still never
leaves the device.

```arc42
:::decision
id: dec-consent-by-mic
title: Joining with the microphone is the consent to storage
status: accepted
date: 2026-11-07
addresses: risk-consent, con-privacy-law, qg-confidentiality
:::
```

## The hub persists sessions through an archive

**Context:** The hub orders every event and holds the complete log while a session runs. Every
peer holds a copy too, but as the reading interface for agents, not as storage.
**Decision:** The hub is the gateway to the archive: it brings the semantics (order, checks,
signatures, placeholders), and an external Git repository is the pure storage behind it. The hub
writes the log of a session to the archive at a configurable interval and at `session.ended`.
Writing never holds up the session: it runs in the background, at most one write is in progress,
and a write that takes longer than the interval makes the next write take everything that has
come since. More frequent is better; the interval only has to stay above the usual commit time.
Peers do not publish. **Consequences:** One place writes, so there is no race between writers.
A Git commit is slow, so the archive is always a little behind; the peers' copies cover the
rest (`dec-restore-from-peers`). OPEN: which remote repository. **Rejected:** every peer publishes (redundant when the
hub has the log); a commit per event that the session waits for (it slows every command);
fully peer-to-peer ordering without a hub.

```arc42
:::decision
id: dec-session-persistence
title: The hub persists sessions to a Git repository through an archive
status: accepted
date: 2026-11-07
addresses: risk-archive-latency, qg-resumability, qg-performance
:::
```

## The session log is a Merkle tree signed by the hub

**Context:** The Git repository is pure storage outside our control, and after a crash the hub
takes the missing events from a peer. Neither must be able to change a session unnoticed.
**Decision:** The events of a session are the leaves of a Merkle tree, as in Certificate
Transparency. The hub signs the tree head (root hash and size), at least with every write to the
archive and in `session.ended`. Anyone can check a stored session against its signed tree head,
and a consistency proof shows that a longer log extends a shorter one. The leaf of an utterance
that is off the record, and of each of its corrections, keeps its hash, so a copy with
placeholders still verifies.
**Consequences:** Changes in the repository and forged peer copies are visible. The signing key
of the hub needs protection. **Rejected:** a plain hash chain (it cannot prove that one log
extends another without the whole log).

```arc42
:::decision
id: dec-merkle-log
title: Merkle tree with tree heads signed by the hub
status: accepted
date: 2026-11-07
addresses: risk-forged-copy, qg-confidentiality
:::
```

## Peers fill in what the archive does not have yet

**Context:** After a crash, the hub has lost the events since its last write to the archive.
**Decision:** The hub restores a session from the archive. Any peer that still has a longer copy
supplies the missing events; the hub accepts them only if a consistency proof against the last
signed tree head holds, and continues the IDs after them. The first copy that fits wins.
**Consequences:** Cursors stay valid, so no epoch is needed. No order among the peers is needed.
**Rejected:** an epoch that only tells peers that the log is lost; restoring only from the peer
that joined first.

```arc42
:::decision
id: dec-restore-from-peers
title: The hub restores from the archive; peers fill in the rest
status: accepted
date: 2026-11-07
addresses: qg-resumability
:::
```

## Every peer holds a signed tree head over its whole copy

**Context:** The hub accepts a peer copy only against a tree head it signed
(`dec-restore-from-peers`, `dec-merkle-log`). But the events that the hub lost in a crash are
exactly the ones after its last write to the archive, so the stored tree head does not cover them.
After the restart, the hub also does not know how long the longest copy is. **Decision:** The
session stream carries a tree head signed by the hub together with the last event the hub has.
So every peer holds a signed head over its whole copy, and keeps it next to its local log. A peer
whose cursor the hub does not know offers the events the hub misses with that head. The hub checks
the signature with its own key, that the events give the root hash, and a consistency proof
between its own head and the head of the copy. After a restart, a session that has not ended
takes no commands until a peer copy fits or a configurable wait is over, so no new event can take
the ID of a lost one. There is no wait if the hub stopped after a last write of every session.
**Consequences:** A forged or changed copy fails, and the hub needs no extra storage per event.
Every batch of the stream costs one signature. Commands of a restored session can fail for up to
the wait; clients repeat them, which is safe (`dec-idempotent-commands`). OPEN: a session that the
hub never wrote to the archive is unknown after a crash until a peer offers a whole copy; a peer
that comes back after the wait has a copy that forks. **Rejected:** a head signed only at every
write to the archive (it does not cover the lost events); accepting a tail without a signed head
(anyone could add events); persisting a head on the hub for every event (a write per event).

```arc42
:::decision
id: dec-signed-head-in-stream
title: The stream carries signed tree heads; a restored session waits for peers
status: accepted
date: 2026-11-07
addresses: qg-resumability, risk-forged-copy
:::
```

## One interface of the hub for every type of record

**Context:** Decisions, minutes, notes, tasks and slides are different things with different
lives. Teams already use tools of their own for some of them, for example issues for tasks.
**Decision:** The hub offers its own interface for every type: sessions, decisions, minutes,
notes, tasks and slides. Each interface owns its types (`concept-module-boundaries`). Behind
every interface, the hub decides where the records are stored; the storage can be exchanged per
type without changing the interface. The building blocks: one part of the hub for decisions,
minutes and notes, one for tasks, one for slides, and one
archive part that all of them use for storage.
**Consequences:** A new type is a new interface. An agent always knows what it writes.
**Rejected:** one journal for all kinds (it mixes
records with different lives); tasks only in the hub (teams have their own task tools).

```arc42
:::decision
id: dec-records-per-type
title: One interface of the hub for every type of record
status: accepted
date: 2026-11-07
addresses: qg-usability
:::
```

## Everything as YAML in a local Git repository first

**Context:** The storage behind the interfaces should be local and predictably fast at first, and
replaceable later. **Decision:** At first, the hub stores every type as YAML files in a local Git
repository on the hub host and commits locally; notes are Markdown with YAML front matter
(`dec-wiki`). The push to a remote is mocked. Tasks are local
drafts too. Later, tasks are synced with the task tool of the team (for example GitHub or GitLab
issues), and the synced task replaces the local draft. **Consequences:** No external service is
needed to start, and commits stay fast. Sessions are written in the background at an interval
(`dec-session-persistence`). The session log is the exception to YAML: it is stored with one
line per event, in the same format as the local log of the peers, because it only grows and every
write appends lines. The repository has no work tree, so that a push and the archive can both move
its branch (`dec-artifact-sync`). **Rejected:** a database (not needed yet);
external task tools from the start (slow and not predictable).

```arc42
:::decision
id: dec-yaml-git-storage
title: Every type as YAML in a local Git repository; push mocked
status: accepted
date: 2026-11-07
addresses: risk-archive-latency, qg-performance
:::
```

## The signing key of the hub is given at start

**Context:** The hub signs tree heads. Clients and readers of the archive trust these signatures.
A key that the hub creates by itself on first start is easy to lose or replace without anyone
noticing. **Decision:** The operator gives the hub its signing key when the hub starts, at first
as the name of a key file on the command line. The hub does not create a signing key by itself
and does not start without one. **Consequences:** The operator controls the key and can keep it
with other secrets. Replacing the key is a deliberate act. OPEN: how clients pin the public key
of the hub. **Rejected:** a key that the hub creates in its data directory.

```arc42
:::decision
id: dec-hub-signing-key
title: The signing key is given to the hub at start
status: accepted
date: 2026-11-07
addresses: risk-forged-copy, qg-confidentiality
:::
```

## A session belongs to exactly one schema, and a change of the schema migrates old sessions

**Context:** The leaves of the Merkle tree depend on the encoding of the events, and the encoding
depends on the version of the session contract. A client with another version could compute
other leaves and reject a correct copy. Every change of the schema leaves sessions of the old
schema behind. If the hub only reads them, they cannot be deleted, trimmed or corrected any more,
and code for old schemas piles up. **Decision:** A session has one schema, the version of
the session contract it was started with, and keeps it while a participant is in it, because the
participants follow it with that schema. The session records its schema. A hub with another
schema does not continue such a session. A session of an older schema that nobody follows moves
to the schema of the hub by a migration: an ended session, and a session without a participant in
it, such as an imported conversation. The hub appends one event that
names the old schema and the size of the log, and signs every later head with the new schema. The
migration does not rewrite events. It needs the leaf of every stored event to stay the same, so a
change of the schema keeps the leaves of stored events; a change that cannot keep them carries the
leaf hashes of the old events. The stored form of an old event must stay readable too; a change
that gives a part of an event a new name says how the old form is read. Every change of the
schema ships its migration, as one step from the schema before it; a session that is several
schemas behind takes every step, with one event per step. A migration runs when something writes
to the session for the first time after the update; reading a session does not migrate it. A
released session migrates like any other: the event changes nothing that was released. A session
of the old schema that still has a participant in it does not go on: the hub first takes the
copies of its peers, as after every restart (`dec-restore-from-peers`), then ends the session and
migrates it. A session without a participant in it migrates and goes on, so the importer of a
conversation can still extend it.
The migration event carries the last tree head of the old schema, signed by the hub. A session is
verified with the schema of each stretch of its log: a verifier that holds a head of the old
schema follows the migration events from that head to the new one, and accepts a change of the
schema only there. **Consequences:** Copies and archived sessions stay verifiable after
an update of the contract, and old sessions stay deletable, trimmable and open for minutes. An
update of the hub ends every session of the old schema that still has a participant in it. Every
change of the
schema costs a migration and its test. The migration event is a new event, so it belongs to a
schema revision itself. Each migration writes its events and one archive commit per session, when
the session is first written. The code of a step is removed when the maintainer says that no
store holds a session of its schema any more; until then a session that nobody writes keeps its
old schema.
**Rejected:** a leaf format that is independent of the contract (more work now, not needed yet);
commands of the old schema on old sessions (the hub would keep every schema it ever had); a
one-off rewrite of old logs (it breaks the signed chain and the copies of peers).

```arc42
:::decision
id: dec-session-schema
title: A session belongs to exactly one schema, and a change of the schema migrates old sessions
status: accepted
date: 2026-11-07
addresses: risk-forged-copy, qg-resumability
:::
```

## The end of a session is a milestone, not a stop

**Context:** People keep working after a meeting: artifacts arrive later, and what a session
created waits for its release (`concept-session-release`). **Decision:** The end of a session is a
milestone that triggers other work, for example the write to the archive and the start of the
grace period. It never blocks other work; the triggered work runs in the background, and its result
appears as an event in the session log. A session is never opened again: after the end, it takes no
command of a participant, and a later meeting is a new session. It takes only three kinds of
events: changes of the release status, notices about artifacts, and, until the release, a mark that
puts a sentence off the record. The hub stores such an event before it acknowledges it, because no
peer follows an ended session any more. Participants write the running minutes through the session
commands, and the hub stores their last version at the end (`rs-session-ends`). **Consequences:**
Streams, replicators and agents stop following a session at its end; its later events come only on
request. A release is final, because nothing opens the session again. **Rejected:** an end that
rejects all later work (artifacts and the release come after it); opening an ended session again
with a later command (its release would never be final); minutes written only through the minutes
interface (the stage and agents would not see them change during the meeting).

```arc42
:::decision
id: dec-session-end-milestone
title: The end of a session is a milestone, not a stop
status: accepted
date: 2026-11-07
addresses: qg-usability, risk-archive-latency
:::
```


## Imported conversations become marked sessions

**Context:** Many conversations happen outside the office: in other meeting tools, in chats, or
with an agent. The team wants minutes, decisions, notes and tasks from them, like from a session.
The hub did not see these conversations happen, so it cannot order and sign their messages one by
one, and nobody may mistake such a session for a live one. **Decision:** The hub has its own
interface to import a whole conversation as a new session (`if-session-import`). The meeting
session realizes it, so every session log keeps one writer. The first event marks the session as
imported, with its source and the participant who imported it. The speakers become imported
participants that never match a registered participant. Until the import is complete, only the
participant who started it may add to it. After that, it is a session like any other: participants
join, write minutes and end it, and the stream, the archive, the restore and the release treat it
like every other session (`concept-session-release`). The participant who imported it counts as a
participant. Until the session ends, that participant can extend it with a longer version of the
same conversation, also to continue an import that stopped halfway. The hub takes such an
extension only if it starts with every imported utterance of the session, unchanged and in the same
order; the new utterances follow the last event of the log. The signed tree heads prove who imported the log and that it has not changed
since; they do not prove that the speakers said what it says. **Consequences:** Agents and humans
derive records from an imported session through the existing interfaces, without a second path.
Readers recognise an imported session by its first event. The new events are a new revision of
the session schema (`dec-session-schema`). A conversation that goes on stays one session, and the
log never loses or changes what it held. Imported utterances of an extension can follow live events
of the session. The hub records an imported session when the import runs, so its own times say
nothing about the conversation. The original time of each utterance is therefore kept and passed
on: the session list names the original period of an imported session, and every record that names
the session carries the latest original time of the session at the time of its write. The author
of a note may instead say when its statement was made, inside the original period of the session;
the hub cannot check more than that. Readers
order imported sessions and their records by these times. OPEN: nobody can mark an imported sentence off the record, because the speakers
are not participants with a key. **Rejected:** a
separate part of the hub with its own log (two writers); a signature per imported message (it
would claim an order the hub never saw); ending the session with the import (participants could
not write minutes into it); matching imported speakers to registered participants by name (the
hub cannot check it); a second session for the longer conversation (it repeats everything that the
first one holds); replacing the log of the session with the longer conversation (the tree heads
promise that a log only grows).

```arc42
:::decision
id: dec-session-import
title: Imported conversations become marked sessions
status: proposed
date: 2026-11-07
addresses: qg-usability, risk-imported-conversation
:::
```

## A session is trimmed or deleted by events, never by rewriting the log

**Context:** A meeting is cancelled after a few sentences, or nobody ends it, and the minutes hold
far too much. Humans want to delete such a session, or cut it off at a chosen sentence. The log of a
session only grows and is signed (`dec-merkle-log`). **Decision:** A trim and a delete are recorded
in the log, like every other change of a session. Readers apply them; the log itself stays as it
was. Both can be undone. They apply to an ended session that is not released, and they never end a
session. Human members who took part and tenant admins may do them; agents and guests may not. What the session
already staged or released stays as it is. **Consequences:** The log, its signatures and the
restore from peers stay valid. The cut-off sentences stay in the session log, which only the
participants, the importer and the tenant admins read (`concept-session-release`); the tenant never
sees them. The minutes and the search for sentences off the record before a release follow the trim.
**Rejected:** cutting events out of the log (a log only grows); a second, edited copy of the log
(two sources of truth); a trim that ends a running session on its own (the end stays a visible
step); allowing only tenant admins (a meeting that nobody ended would wait for an admin).

```arc42
:::decision
id: dec-session-trim-delete
title: A session is trimmed or deleted by events, never by rewriting the log
status: accepted
date: 2026-11-25
addresses: qg-usability
:::
```

## An own JSON format for imported conversations, read by the client

**Context:** Conversations come from many tools, each with its own export. The import interface
should not change with every new tool. **Decision:** The first import format is our own: one JSON
document per conversation with its title, its source, its participants and its utterances in
order. The client core reads it and sends the conversation to the hub in pages, so the CLI and the
MCP server accept the same format. The help of the client ("office help import-format") documents the format with an example.
Adapters for other formats, for example chat exports or WebVTT transcripts of meeting tools, are
later work in the client and translate into the same pages. **Consequences:** The hub knows only
the import interface, not the formats of other tools. An agent can write a conversation as one
JSON object, in a file or directly as the argument of the MCP tool. A very long conversation is
one file, but goes to the hub in pages. **Rejected:** one line per message (the file then needs a
header line of another kind, and an agent cannot write it as one object); the JSON form of the
interface itself (paging and enum names would leak into a format for authors); reading the
formats in the hub (every new tool would change the hub).

```arc42
:::decision
id: dec-import-format
title: An own JSON format for imported conversations, read by the client
status: proposed
date: 2026-11-07
addresses: qg-usability, con-no-intelligence
:::
```

## The client chooses its speech model by language and speed and downloads it on first use

**Context:** The ears need a Whisper model and a voice activity model. The client is published as
a ready binary, so a participant has no build step that could fetch them. One model does not fit
every meeting: a large model transcribes names and terms better, and a model fine-tuned for one
language better still, but both are too slow for live use without a GPU. A small model is fast
on every computer, but makes more mistakes. **Decision:** The client knows a catalogue of speech
models by name and chooses by the spoken language and the wish for speed: the best model for the
language, or the fast model on request or when the client has no GPU support. A participant can
name any model of the catalogue or a model file. A missing model of the catalogue is downloaded
once, from its public source or a mirror, and checked against a checksum that is pinned in the
client. **Consequences:** The first join with the microphone needs the network and takes longer;
later joins are offline. Only model files come in; no audio, text or identity goes out
(`qg-confidentiality`). A changed or damaged file at the source stops the download instead of
changing the transcription. A new model needs a new client. OPEN: whether the large models are
fast enough for live use on the GPUs of participant laptops (minimum hardware, chapter 7).
**Rejected:** models inside the binary (gigabytes for agents that never listen); a download
without a checksum (the client would load whatever the source serves); one fixed model for
everyone (worse for German, or too slow without a GPU); detecting the GPU from the hardware (the
binary can only use what it was built with).

```arc42
:::decision
id: dec-model-download
title: The client chooses its speech model by language and speed and downloads it on first use
status: proposed
date: 2026-11-10
addresses: qg-usability, qg-confidentiality
:::
```

## The client updates itself from a release that the pipeline signed

**Context:** Participants install the client as a binary from the GitHub release (`dec-model-download`
describes the same channel for models). Without a command, they download and unpack by hand and
compare a checksum that lies next to the archive. That checksum protects against a damaged download
but not against a replaced release: whoever can change the archive can change the file beside it.
The client runs on the computers of participants with their keys, so a forged client is a serious
loss. **Options:** trust the checksum file next to the archive; trust TLS and the name of the
repository only; sign each archive; sign one manifest per release. **Decision:** The release pipeline
signs one manifest per release with an ed25519 key. The manifest names the tag and the SHA-256 of
every archive of the release. The private key is a secret of the pipeline; the client carries a short
list of public keys. The command `office update` loads the manifest and its signature from the latest
release, believes only a manifest that a pinned key signed, loads the archive of the tag that the
manifest names, and compares its checksum before it unpacks anything. It runs the new binary with
`version` and requires the tag. It keeps the old binary as a way back and replaces it with one rename.
It never asks for more rights than the user has. It asks the user first and shows what will happen. It
refuses a build that is no release, a downgrade and a call without a terminal unless the user says so
with a flag. The client also shows a hint on a terminal when a newer release exists: at most one check
a day, only a signed manifest counts, every failure is silent, one variable of the environment
switches it off, and it never installs. The production client has a fixed release repository, only
HTTPS and a fixed key list; a build for tests has its own key and a loopback address.
**Consequences:** A replaced archive, a mixed set of archives and an old release shown as a new one
all fail the check. Whoever holds the private key of the pipeline can publish a release that clients
accept; the key must stay a secret of the pipeline and never pass through a chat or an agent session.
Releases that were made before the first signed one cannot update themselves; they need one manual
install. The hint is a request that the participant did not ask for: the release host sees the
address of the computer. The client carries two public keys. The pipeline signs with the first. The private half of the
second is a backup that the maintainer keeps offline; it signs nothing in normal operation. If the
first key is lost or stolen, the maintainer makes a new key, puts it into the pipeline and ships a
client that pins the backup and the new key. The pipeline cannot sign that release, because old
clients do not know the new key; the maintainer signs it by hand with the backup key. Clients that
carry the backup key then update and drop the lost key. A client that has not updated yet still
trusts the lost key, so a rotation narrows the window and does not close it. OPEN: a second rotation,
because the backup key is then in use and needs its own backup.
**Rejected:**
the checksum file alone (no protection against a replaced release); signing each archive (it does not
tie an archive to its tag, so an old signed archive passes for a new release); the GitHub API for
discovery (a rate limit and a token for something that two static files answer); an update that runs
in the background without asking (a participant must know when the program changes).

```arc42
:::decision
id: dec-client-update
title: The client updates itself from a release that the pipeline signed
status: proposed
date: 2026-11-30
addresses: qg-confidentiality, qg-usability, risk-release-key
:::
```

## The ears give Whisper the vocabulary of the project and the names of the participants

**Context:** Whisper often misspells names and terms of a project, for example product names,
abbreviations and the names of the people in the meeting. These words matter most in minutes and
tasks. Whisper accepts a short text as a prompt before each sentence and then prefers its words
and spellings. The prompt is short: Whisper keeps only the last part of a long one.
**Decision:** The ears build the prompt from two sources: a vocabulary file of the project in the
working directory of the client (or a file the participant names), then the display names of the
participants of the session, which the client knows from its local log. The terms keep their
order in the file; the names follow. What does not fit is cut at the end, so the first terms of
the file always count. The ears report how many terms and names they use and how many they cut.
The previous sentence as additional context is an option and off by default, because nobody has
measured yet whether it helps. **Consequences:** A team improves the transcription by writing a
plain text file; no model is trained. The vocabulary and the names stay on the device like the
audio (`concept-edge-transcription`). A wrong or very long vocabulary can make Whisper write a
term that was not said. OPEN: the effect on the error rate is not measured; a measurement corpus
is out of scope of the epic. **Rejected:** fine-tuning a model per team (training data and
compute that a team does not have); correcting the text after Whisper (it cannot recover a word
that Whisper did not hear as such).

```arc42
:::decision
id: dec-vocabulary-prompt
title: The ears give Whisper the vocabulary of the project and the names of the participants
status: proposed
date: 2026-11-11
addresses: qg-usability, qg-confidentiality
:::
```

## A multilingual NER model in plain Go finds the names in project documents

**Context:** A good vocabulary needs the names of people, organisations, places and products of a
project (`dec-vocabulary-prompt`), in German and English. Rules alone find CamelCase names and
acronyms, but not "Katharina Weber" or "Sonnenstrahl GmbH". Models in the client are allowed as
long as they do not generate text (`con-no-intelligence` applies to the hub). The client is Go,
and its only native library is whisper.cpp (`dec-languages`). **Options:** a pure-Go NER library
(the known one has an English model only); an ONNX model through the ONNX runtime (fast, but a
second native library for every platform of the client); Python tools such as spaCy or Flair (good
German models, but a Python runtime next to the client); a generative model (excluded, it writes
text). **Decision:** The client runs a multilingual DistilBERT model for named-entity recognition
(Davlan, `distilbert-base-multilingual-cased-ner-hrl`, AFL-3.0) with its own forward pass in
plain Go. It knows German, English and eight more languages. The client downloads the weights on
first use with a pinned checksum, like the speech models (`dec-model-download`). Rules for
CamelCase words, acronyms and words of headings add terms that the model does not know.
**Consequences:** The client needs no new native library and runs the same on every platform. The
model only labels words; it never writes text. The forward pass in Go is slow on large projects,
and the model was trained on news, so it misses many technical terms; the rules cover part of
that. OPEN: whether the speed is good enough for large projects; the ONNX runtime is the faster
option. **Rejected:** the
options above, for the reasons given.

```arc42
:::decision
id: dec-ner-model
title: A multilingual NER model in plain Go finds the names in project documents
status: proposed
date: 2026-11-11
addresses: qg-usability, qg-confidentiality, con-no-intelligence
:::
```

## The client reads its options from YAML files: a user file, overridden by a project file

**Context:** The agent runner alone has more than ten options, among them the URL and the model
of a decision model. A user types them again at every start, and a team cannot share them. A key
of a model must not end up in a file that a team checks in. **Decision:** The client reads its
options from two files in YAML (`concept-client-configuration`). The user file lies in the
configuration folder of the client, where the key and the certificate of the hub already are. The
project file in the folder `.office` of the start directory overrides it key by key, like the
vocabulary of the project. Environment variables override both files, and command-line options
override everything. A
file names the environment variable of a key, never the key. **Consequences:** An agent with its
role and its decision model starts with one short command, and a team can keep one project file
per role in its repository. A typo in a file stops the command instead of being ignored. **Rejected:** TOML (the
maintainer chose YAML); options only on the command line (long commands, nothing to share);
keys in the file (a checked-in file would leak them).

```arc42
:::decision
id: dec-client-config-file
title: The client reads its options from YAML files, a user file overridden by a project file
status: accepted
date: 2026-11-12
addresses: qg-usability, qg-confidentiality
:::
```

## The client keeps named hub profiles and learns a hub certificate by its fingerprint

**Context:** A participant can work with several hubs, each with its own address, tenant and
certificate. Copying the certificate of a self-signed hub by hand is easy to get wrong and hard
to share. **Decision:** The configuration files (`dec-client-config-file`) also hold the
connection to a hub: single settings (address, tenant, certificate, private key path) and named
hub profiles with the same four values. A participant chooses a profile in a file, by an
environment variable or by an option; a single setting of the same or a higher source overrides a
value of the profile. A client command adds a profile: it reads the certificate that the hub
presents, shows its fingerprint and stores the certificate only after the participant has
confirmed the fingerprint against the log of the hub. A hub with a certificate from a trusted
authority needs no stored certificate. **Consequences:** A new participant sets up a hub with one
command and one comparison. One client works with several hubs. The trust in a self-signed hub
rests on the participant's comparison, as with the first SSH connection to a host. The decision
extends `dec-client-config-file` and adds no dependency between building blocks. **Rejected:** a
profile that holds the certificate itself (a certificate changes with each renewal); trusting the
certificate at first use without a comparison (a person in the middle would go unnoticed); a
separate file for the profiles (a second place to look, and the project file could not choose a
profile).

```arc42
:::decision
id: dec-hub-profiles
title: The client keeps named hub profiles and learns a hub certificate by its fingerprint
status: accepted
date: 2026-11-14
addresses: qg-usability, qg-confidentiality
:::
```

## Multi-tenancy in one hub

**Context:** The hub has one archive repository, one signing key and one list of participants,
and one admin file. A team can use it, but several organisations cannot share a hub.
**Decision:** One hub serves several tenants. An organisation is one tenant, and a tenant has one
local git repository with a directory for each kind of content. Users are global: they are
registered at the hub first and then assigned to tenants. The hub keeps users, keys, tenants and
system admins and the memberships with their roles in its own git repository, and only Identity
writes there. The role per tenant is `member` or `tenant admin`; a separate system admin role runs
the hub. Authentication stays with Ed25519 key pairs (`dec-auth-keypair`); first contact for
further users works through an invitation. One signing key of the hub signs the tree
heads of all tenants. Identity checks every change and the loaded state against fixed rules (`concept-multi-tenancy`).
**Consequences:** Every interface of the hub needs a tenant, and the archive
needs a tenant in every call. The file of admin keys is removed. At start, the hub reads the hub
repository and builds the index from keys to users in memory. Revoking a key happens once, at the
hub. **Rejected:** one hub per tenant (many processes to operate, no single user list); several
repositories per tenant (no use case; directories separate content); users that belong to exactly
one tenant (advisers and agents would need several accounts); keys or memberships inside each tenant repository
(a revoked key would have to be removed in every tenant, and files in a tenant repository cannot
be trusted for rights); OIDC (see `dec-auth-keypair`); one
signing key per tenant (only useful when tenants distrust the operator). **Out of scope:**
synchronisation of a repository with 0..n remotes. OPEN: whether a tenant needs its own
signing key later.

```arc42
:::decision
id: dec-multi-tenancy
title: One hub serves several tenants, each with one git repository
status: accepted
date: 2026-11-12
addresses: qg-confidentiality
:::
```

## Artifacts: a path, a schema and a focus

**Context:** Humans and agents work together in one session. They create notes, slide decks,
documents and changes to documents, and the stage must be able to show any of them.
**Decision:** An artifact is a file in the git repository of the tenant, and its path is its
identity. What a session creates waits for its release under the same path
(`concept-session-release`). Text (Markdown) and data (YAML) are artifacts; the hub refuses other files. The file
names its schema inside itself, the hub ships the schemas, and a schema decides how the hub checks
the artifact and how the stage renders it. A text file without a schema is shown as plain text.
Every type keeps its own interface that creates and changes its artifacts
(`dec-records-per-type`). Something that lives in another system, such as a task, is a small YAML
artifact that holds the URL of the real thing. Every participant may create and change artifacts
and set the focus. A participant may also change artifacts with Git on their own computer
(`dec-artifact-sync`). A change applies to the head of the repository and names the version its
author read; the hub refuses it when the artifact has changed since. A session refers to several
artifacts and exactly one has the focus. The minutes are the first artifact and keep the focus
until another artifact gets it. The archive stores every change in one commit, and the rule for
off the record applies when an artifact is created. The archive offers an interface to read
artifacts by path (`if-archive-read`), and the stage reads through it (`bb-stage`).
**Consequences:** The stage chooses its renderer by the schema. The session
log needs events for created, changed and focused artifacts. Decisions, minutes, notes, slides and
tasks keep their interfaces and each has a schema; what they share is the path, the schema
reference, the commit per change, the version check and the focus. **Rejected:** schemas defined
by the tenant; one artifact in focus per participant (it breaks the shared screen); branches and
proposals for changes; files of any type (the stage cannot show them); one general write
interface for all types (an agent should know what it writes).

```arc42
:::decision
id: dec-artifacts
title: Artifacts: a path, a schema and a focus
status: accepted
date: 2026-11-12
addresses: qg-usability
:::
```

## Slide decks are Markdown in the Slidev format, rendered in Go

**Context:** A slide deck was a YAML file with a title, bullets and notes. Agents do not know this
format, but they know Slidev (sli.dev) well. The stage, the portal and the wiki must show a deck
as part of a page, and the hub must not run code that a participant or an agent wrote.
**Decision:** A slide deck is a Markdown file in the Slidev format at the path `slides/<name>.md`;
the path is its identity, as for a document (`dec-artifacts`). The slides part reads a defined
subset in Go and renders each slide with the Markdown library of the hub, as an HTML fragment of
classes only (`if-slides-render`). The subset has the slides that `---` ends, the front matter of a
slide with a layout from a short list, the speaker notes as the trailing comment of a slide, and
Markdown with tables and code blocks. The check says in plain words what the hub does not support,
for example HTML, scripts, Vue components, images and unknown layouts, so an agent gets an error
and not a deck that looks wrong. The deck names its schema in the front matter of its first
slide; the create call adds it when it is missing. The interface takes the Markdown text and
works like the documents interface: a change names the version that its author read, and the
session rules are those of documents (`concept-session-release`). The file stays valid for Slidev:
anyone clones the artifact repository and runs Slidev on their computer for animations and PDF
export. **Consequences:** The old YAML format, its check, its description and its calls are
removed; no tenant had a deck, so nothing is migrated. The slides part keeps no deck in memory
and no longer follows the archive. The stage reads a deck from the archive like any file and asks
the render for its fragment. **Rejected:** running Slidev on the hub (`slidev build` makes a
single-page app with scripts that cannot be a fragment, a deck may hold Vue components and scripts
that would run on the hub host, and it adds a second language and a second deployment, which
`dec-languages` does not allow); keeping the YAML format next to Markdown (two formats for one
type); a rendered file in the archive (the output is derived, `dec-artifact-sync`). **Out of
scope:** a sandboxed exporter for PDF or a static site; it would be a building block of its own
with its own decision. A deck fits into a page without a frame: a slide has the ratio 16:9 and
the width of its column, and its text scales with that width (container query units).
OPEN: which further parts of Slidev the subset takes, for example images that the tenant stores.
The render interface for all types (`dec-artifact-rendering`) routes the render by schema through
`bb-artifacts`.

```arc42
:::decision
id: dec-slides-slidev
title: Slide decks are Markdown in the Slidev format, rendered in Go
status: proposed
date: 2026-12-02
addresses: qg-usability
:::
```

## An artifact looks the same on the stage, in the portal and in the wiki

**Context:** The stage, the portal session page and the wiki pages of the portal each turn the
content of an artifact into HTML in their own way. The stage chooses the way by the name of the file,
not by the schema, and shows a deck inside a frame. The portal renders Markdown only and shows every
other file as plain text. The helpers that render Markdown and cut the front matter exist several
times, and only the portal turns a link between artifacts into a working link. Two surfaces show the
same file in two looks. `dec-artifacts` says that the schema decides how the stage renders an
artifact, and a shared package is not allowed (`concept-module-boundaries`). **Decision:** The
artifacts part offers one render interface for all types (`if-artifact-render`), next to the check and
the description. The part that owns a type renders it, as it checks it; the artifacts part routes a
request by the schema and reads no field of a type. The answer is an HTML fragment that the caller
puts into its page: no frame, no script, no inline style and no raw HTML of the author. Text is
escaped, and Markdown is rendered without raw HTML. The caller passes the targets of relative links;
the renderer links those and leaves the text of all others. The interface owns a display limit: it
refuses to render a file above it, in plain words. The limit is about display only. It does not limit
what the hub stores, checks or syncs, and an agent still reads a large file through Git as any other.
The interface also owns the style rules of the classes that a fragment uses, in the tokens of the design system
(`dec-ui-base`) so that the theme of a tenant (`dec-tenant-theme`) reaches the content. The stage and
the portal serve one sheet from their own origin. Who may see a file, a stub, a guest and what a link
does stay with the caller, because they are rules of access and of the page. **Consequences:** One
change of a look changes all surfaces. A new type adds a render next to its check and its
description. The portal shows content that it cannot show today. The strict content security policy
of the portal stays closed. The stage no longer needs inline styles for artifacts, which
`dec-ui-base` assumes today. A format that needs a script cannot be rendered. **Rejected:** a frame
for each artifact (a second document with its own styles, and the portal would need an address that
serves content); a shared rendering package (`concept-module-boundaries`); a new building block that
holds all renderers (it would learn every type, and the owner of a type owns its schema,
`dec-artifact-sync`); a renderer that runs in the browser, such as reveal.js, Slidev or docsify
(scripts and a frontend build, `dec-web-portal`, `dec-ui-base`); each surface decides what a link
does (the same work, written three times); accepting the duplication (the looks drift apart).
OPEN: How a deck fits into a page without a frame (`dec-slides-slidev`). OPEN: The owner of the style
sheet: each part writes the rules of its classes and the artifacts part combines them (proposal).

```arc42
:::decision
id: dec-artifact-rendering
title: An artifact looks the same on the stage, in the portal and in the wiki
status: accepted
date: 2026-12-02
addresses: qg-usability
:::
```

## Artifacts reach the participant's computer through Git

**Context:** People and agents want to read and change the artifacts of their tenant with ordinary
tools on their own computer, and they want the changes of others to arrive there. A change can
start in an interface of the hub or on a computer. **Decision:** Git is the transport. The hub
serves the artifact repository of every tenant over the Git protocol, behind a gate that checks
the token and the membership, and with rules that every push must pass (`bb-git-access`). Git does
the rest; the hub has no layer of its own that translates Git. The participant client keeps a clone
in a directory that the participant has set up on purpose; its main directory is a mirror of the
hub, and local work happens beside it (`bb-sync`). The schema belongs to its type: the part of the
hub that owns a type owns its schemas and checks its files, for its interface and for a push alike
(`bb-artifacts`); Tenants owns the schema of the definition of a team agent, which no agent may change
(`dec-team-agents`). The archive and a push move the repository without a lock between them, and the
archive tells the clients that follow the tenant which artifacts changed (`if-artifact-changes`).
Git access never serves the session logs, which hold the original of sentences that are off the
record (`dec-off-the-record`), or what sessions have not released (`concept-session-release`).
**Consequences:** Git is the position of a clone, so there is no cursor and no replay. A push
passes the same rules as an interface call. The parts that keep files of the archive learn about
pushes from the archive (`if-archive-watch`). **Rejected:** a Git protocol layer of our own in the
hub (a gate and rules in Git are enough); a login over SSH (a second port and a second way to give
access); a sync in both directions by the client (the participant solves conflicts anyway, and it
would be a second writer); a lock around every push (it holds up the records for as long as an
upload takes); branches and proposals on the hub (`dec-artifacts`); the session logs on a hidden
branch of the same repository (the separation would hang on one setting); a part that owns all
schemas (a schema belongs to its type); JSON as an artifact type (not now).

```arc42
:::decision
id: dec-artifact-sync
title: Artifacts reach the participant's computer through Git
status: accepted
date: 2026-11-16
addresses: qg-usability, qg-confidentiality, risk-push-bypass, risk-push-size, risk-unsigned-commits, risk-stale-memory
:::
```

## A web portal for the people of a tenant, behind a one-time link

**Context:** The people of a tenant need a place to find their sessions after they ended, and to
read the artifacts and the wiki of the tenant, besides the CLI, MCP and their Git clone. The stage
shows only one running session for a screen share. System admins need a view of users and keys,
and tenant admins one of their members. People have keys and no passwords, and a browser cannot
sign a challenge without more work. **Decision:** One web portal for every user of the hub
(`if-portal-web`), part of the hub and without logic of its own. A user asks for a link with the
CLI. The link works once and expires after a few minutes. The portal swaps it for an access token
of the key, which the page cannot read. Every page calls the interfaces of the hub with this token, so the portal has
exactly the rights of the key. The portal reads only, except the administration of keys by system
admins and the release of a session by a human member who took part (`concept-session-release`). Writing
content stays with the CLI, MCP and Git (`dec-artifact-sync`). The stage stays separate: it is
opened by a link without login, for one session, for a screen share. The meeting session lists the
sessions that a caller may see through an interface of its own (`if-session-list`).
**Consequences:** No password and no new login flow; one link and one design for every user and
every admin. The link is useless after its first use, so a link on a shared screen does no harm
once it was opened. Every page goes through an interface that checks the rights, so the portal
cannot show more than the CLI. **Rejected:** separate views for admins and for members (two
logins, two designs, and no place for tenant admins); a password (a second secret to keep); a
signature in the browser (needs scripts and a new key format); a token in the URL for the whole
session, like the stage link (the URL stays in the history and on the screen); a single-page
application with a frontend build (a second toolchain, `dec-languages`); the list of sessions as a
call of the session stream (the stream replicates the log of one session; a list across sessions
has another question and other rights); the portal reading the stored logs itself (logic and a
check of rights in a view).

```arc42
:::decision
id: dec-web-portal
title: A web portal for the people of a tenant, behind a one-time link
status: accepted
date: 2026-11-19
addresses: qg-usability, qg-confidentiality
:::
```

## Ended sessions leave memory and load on demand

**Context:** The session log stays in memory after it is archived, and the restore loads every
session at start. With several tenants, memory grows with the sum of all sessions
(`risk-session-memory`). **Decision:** A session that has ended and that nobody
follows leaves memory. A later read loads it again from the archive with the same events and the
same signed tree head. At start, the restore loads only sessions that have not ended.
**Consequences:** A read of an old session can take as long as a read from the archive. The
restore, the replication and the stage must work with a session that is loaded again.
**Rejected:** a memory limit per tenant (decide it later if a measurement shows the need); keeping
everything in memory and buying more memory (cost grows with every tenant).

```arc42
:::decision
id: dec-session-eviction
title: Ended sessions leave memory and load on demand
status: accepted
date: 2026-11-12
addresses: risk-session-memory
:::
```

## One documentation site with Starlight

**Context:** The project had no public documentation. The user guide, the developer texts and the
architecture lived in the repository only. Readers should find everything at one address.
**Decision:** One documentation site, built with **Starlight**. It has a start page, the user
guide, a command reference, the pages for developers and the architecture as a section. The site
takes its content from the files of the repository and from the help of the programs, so a fact has
one source and the site cannot differ from them. **Consequences:** The docsite is documentation
tooling, not a building block and not part of the office, so the decision `dec-languages` stays as
it is. It uses Node.js, which the architecture checks need already. **Rejected:** two sites, one
for the architecture and one for the rest (two addresses, two navigations); copies of the Markdown
files inside the site (they drift from the originals).

```arc42
:::decision
id: dec-docsite
title: One documentation site with Starlight
status: accepted
date: 2026-11-15
addresses: qg-usability
:::
```

## The artifacts of a tenant form a wiki that agents keep

**Context:** A team leaves a lot behind: minutes, decisions, notes and documents. Single records
do not grow into knowledge. An agent has to find and combine the same facts again for every
question, and a human cannot see how a note, a decision and a plan relate. The pattern "LLM wiki"
solves this: agents read the sources once and keep a set of linked pages up to date. The hub has no
model of its own (`con-no-intelligence`). A session is read only by its readers, because its log
holds the original of sentences off the record (`dec-off-the-record`).

**Decision:** All artifacts of a tenant form one wiki with sources, pages and a skill, and agents
maintain it (`concept-wiki`). The wiki holds artifacts, never sessions: pages cite released
records, never a transcript. Every type keeps its own interface for writing
(`dec-records-per-type`) and describes its own files. A read-only wiki part derives the index, the
links, the backlinks and the search from these descriptions (`if-wiki-api`); humans browse it in
the portal, and agents use their clone. Links are plain relative Markdown links, and a link that
leads nowhere is a hint, never a refusal. Responsibility for an artifact is claimed in the session,
and the history of the archive is the log of the wiki.

**Consequences:** Notes are Markdown files with front matter (`dec-yaml-git-storage`), and
documents have an optional schema for the front matter of a page. Every part that owns a type
describes its files next to its check. Apart from the release (`concept-session-release`), nothing
in the hub keeps a sentence off the record out of a record or a page: ingest copies statements into
documents and into the history of every clone (`risk-retraction-leak`). A clone of the tenant
repository opens as a wiki in ordinary Markdown tools (`dec-artifact-sync`). Semantic checks such
as contradictions or gaps stay with the agents. The derived view grows with the tenant
(`risk-wiki-memory`).

**Rejected:**

- Notes as pages that agents change: notes are memories, and changing them would rewrite what
  happened.
- A note type of its own for agent pages next to documents: the same mechanics twice, and humans
  would not keep the line between them.
- The archive as the owner of the wiki: the archive knows no content on purpose, and it lies on the
  path of every commit.
- A wiki part that reads the fields of every type: the schema belongs to its type
  (`dec-artifact-sync`).
- A guide document in the tenant that agents may change: it acts as a prompt for every agent, so
  one member's agent could change the rules of all agents.
- A fixed ingester per session, for example whoever keeps the minutes: a claim in the session is
  visible to humans and agents and needs no new rule in the hub.
- A link check that refuses a write: a push check sees one file at a time, a rename would need to
  fix every link in the same step, and a broken link in the minutes would block the end of a session.
- The portal builds the index and the search: the portal has no logic of its own.
- An index file and a log file that agents write: every ingest would change the same files.
- Wiki links in double brackets: not plain Markdown, and renderers differ.
- Search for agents through MCP and the CLI: agents have the clone, and their local tools are faster
  and more flexible.
- Semantic search in the hub: it needs a model (`con-no-intelligence`).

OPEN:

- Who ingests a source that no session claimed, for example a note written outside a session.
- Content that only some members of a tenant may read, such as a confidential session: every
  member reads everything and holds a clone, so this needs encryption for several parties in a
  distributed storage (#190, #194).

```arc42
:::decision
id: dec-wiki
title: The artifacts of a tenant form a wiki that agents keep
status: accepted
date: 2026-11-19
addresses: qg-usability, con-no-intelligence
:::
```

## The records part keeps the ingest state of each session

**Context:** The ingest queue lists the released sources that an agent still has to read
(`concept-wiki`). A citation alone cannot tell whether an agent read a source. Some sources add
nothing new to the pages, for example a session that repeats what the wiki already says. No page
cites them. A queue of the sources that no document cites would keep them for good, every ingest
would read them again, and the size of the queue would not tell whether the office has ingested
what it knows. The LLM wiki pattern records every ingest in a log file, which `dec-wiki` rejects.

**Decision:** The records part keeps the ingest state of every released session, and of every
source that names no session. These are its targets. An ingest state holds an ingested date or
none. The ingested date is the time up to which an agent read all released sources of the target
and found nothing more to add to the pages. The ingest state is no record and no source: it
changes, and its target is its identity.

- **Who sets it.** Every participant of the tenant, human or team agent, sets it with a command of
  its own interface. The command names the target and the time up to which the caller read, or
  none. The curator sets it after every ingest of a session, once it has read all released sources
  of that session.
- **What the hub refuses.** A session that is not released, a time in the future, and a single
  source that names a session. Every caller gets the same answer for a session that is not
  released as for one that does not exist, so the answer tells nothing about a session that the
  caller may not read (`concept-multi-tenancy`).
- **How it is stored.** One file per target in the artifact repository. A change is written outside
  any session, so it is never staged and never held. The history of the archive shows who set a
  date, when, and the earlier values. When two callers set the same target, the later call wins.
  No push writes or changes an ingest state: the hub vouches for its author, its time and the
  release check.
- **The queue.** A source is in the queue when the ingested date of its session, or its own for a
  source without a session, is not later than the time that the source carries. For a record that
  the hub writes, this is the time when the hub wrote it. Citations do not decide the queue; they
  show which documents draw on a source. The original time of an imported session does not count.
- **How an agent finds the queue.** It reads its clone of the artifact repository: the sources,
  their sessions and times, and the ingest states. The portal shows the queue from the wiki part.

**Consequences:**

- The queue holds what no agent has read since its last ingest, so it can become empty. An ingest
  that ends without setting the date leaves its sources in the queue, even when pages cite them.
- A note that comes later, a record that the release kept back and that a participant records
  again, and every source of a cleared date are in the queue again.
- The date means "read, and nothing more to add to the pages as they were then". A source whose
  citing page is removed later does not return to the queue. Clearing the date of its session
  brings it back.
- A wrong date hides every source of a session (`risk-wrong-ingested-date`). The history of the
  archive shows who set it, and the same command repairs it.
- The wiki part follows only the artifact repository. It groups sources by session but reads
  nothing of a session. The artifact check describes the session and the time of a record, and
  the target and the date of an ingest state. The ingest state is not in the index or the search.
- The ingest state touches neither the session log nor the session schema.
- The owner of a type can keep its files from every push, which Git access must enforce.
- A pushed record carries the time that the pusher writes. A record that a push brings or changes
  with an old time in a dated session stays hidden, as other files that bypass the hub
  (`risk-push-bypass`).
- The curator and the office memory skill ingest per session and set the date at the end.
- A record that a push brings with a session that does not exist has no date that the hub
  accepts, so it stays in the queue for good. A member repairs it by push: the member removes the
  record and, when its text matters, records it again as a note without a session. Released
  records never change, so a repair never edits one. Agents report such records and leave them as
  they are. A record that names a session that is not released yet leaves the queue with the date
  of that session after its release.

**Rejected:**

- A mark per source that the curator pushes: a type without an interface, the curator would need
  Git, the hub could not vouch for the author, and a mark on a stub would hide a source from its
  release on.
- An event in the session log: an ended session takes only changes of the release status, notices
  about artifacts and marks off the record (`dec-session-end-milestone`); a new event needs a new
  session schema; a member who did not take part may not write into a session; and the wiki part
  would have to read sessions.
- A new record per setting, where the newest counts: it keeps records immutable only on paper,
  grows with every setting in the view and in every clone, and gives every change an identity that
  nobody needs.
- A record that may change: "records never change" would need an exception in many places.
- A reason as text: text can contradict a record and would itself need corrections.
- One record per ingest run, or per session with a list of sources: a run is no concept of the
  office, and the wiki part would have to compare lists.
- Citing the source in a page that already holds its knowledge: it fills the sources of pages with
  evidence that adds nothing, and a session without a topic has no page.
- A dismissal in the portal: the portal has no logic of its own, and an agent ingests.

OPEN:

- Rights by role (#14, #15, #22), and whether a human should confirm the date of a whole session.
- Whether lint looks for dated sessions whose citing pages were removed.
- What happens to the ingest state of a session that is deleted.
- Whether Git access should refuse a pushed record that names a session that is not released. It
  would need to learn the state of a session during a push.

```arc42
:::decision
id: dec-ingest-state
title: The records part keeps the ingest state of each session
status: accepted
date: 2026-12-08
addresses: qg-usability, con-no-intelligence, risk-wrong-ingested-date
:::
```

## A staging repository per tenant holds what a session has not released

**Context:** What a session creates waits for a release by a human before every member sees it
(`concept-session-release`). Until then, only the readers of the session may read it, nobody may
clone it, and its name must stay free for the release. Every member clones the artifact repository
and its whole history (`dec-artifact-sync`), so nothing that waits may lie there. The repository of
the session logs is for the meeting session only, and no other part reads it.

**Decision:** Each tenant has a third repository in the archive: a staging repository with the same
layout as its artifact repository. It holds one area for each session that is not released, with
the staged artifacts, the readers of the session and the state of its release. Git access never
serves it. In the artifact repository, a stub reserves the name of every staged artifact. The
archive moves the area of a session into the artifact repository in one commit; the meeting
session decides when. The author and the time of that commit record by whom and when the artifacts
were released.

**Consequences:** The state of every release lies in the staging repository, so the deadlines
survive a restart without a scheduler of their own. The parts that keep artifacts follow the
staging repository like the artifact repository (`if-archive-watch`). The part that owns a type
also owns its stub and the check of the stub. Every member sees the names of staged artifacts and
when a session writes, but not their content. The release never replaces a file that is not the
recorded stub (`if-archive-storage`); the price is a staged artifact that a participant discards
when its path was taken.

**Rejected:**

- Staged artifacts in the artifact repository with a status field: every member clones the
  repository, so the field would hide nothing.
- Staged artifacts in the repository of the session logs: only the meeting session uses it, and
  the stage could not show a staged artifact.
- A branch of the artifact repository: Git access serves the artifact repository, and the
  separation would hang on one setting (`dec-artifact-sync`).
- The time and the person of the release written into each file: the release commit already holds
  both, and history is never rewritten.
- No stub, and a check of each push against the staging area: a link to a staged artifact would
  lead nowhere, and a name could still be taken between the check and the release.
- A part that moves a staged file to a new path when another file holds its path: a document has
  no ID to take the next one from, and every part would need its own answer to the same race.
- An archive that knows the content of a stub: it would have to know every type.
- A move call that creates a kept artifact at a new path and discards it in one step: every type
  interface would need it, and a create followed by a discard does the same.
- Kept artifacts that stay for good as a record of what was not released: the readers of the
  session could not read the file that holds the path.
- A message broker or a scheduler for the deadlines: the staging repository already keeps the
  state.

```arc42
:::decision
id: dec-staging-repository
title: A staging repository per tenant holds what a session has not released
status: accepted
date: 2026-11-20
addresses: qg-confidentiality, risk-retraction-leak
:::
```

## Skills carry the conventions of the office to every agent

**Context:** Many agents work in one office, in different harnesses and for different people. They
can only work together if they follow the same conventions. The hub has no model
(`con-no-intelligence`), so it cannot enforce them. **Decision:** The office writes its
conventions for agents as skills in the open Agent Skills format. They ship with the office, are
the same for every tenant and are never changed by a model. A human installs them with the usual
skill tooling. The office decides for each skill whether the agent runner also hands it to the
harness that it starts: it hands over the office memory skill, but not the office assistant skill,
which helps a human. Rules of one team come from the role of an agent. How a meeting works for an
agent, and how the agent takes part in the conversation, is a process of the agent runner, not a
convention: the runner gives it in its first prompt, and the role may change how the agent takes
part. Skills hold the conventions that matter only in some situations. **Consequences:** Every harness that
reads skills can take part, and a new convention reaches all agents with a release. Nothing checks
that an agent follows a skill; the hub still checks every request. **Rejected:** conventions only
in the help of the CLI (an agent reads them only when it asks); only in the first prompt of the
runner (an agent without a runner gets none).

```arc42
:::decision
id: dec-skills
title: Skills carry the conventions of the office to every agent
status: accepted
date: 2026-11-20
addresses: qg-usability, con-no-intelligence
:::
```

## Team agents: one shared identity without a shared key

**Context:** An agent exists only on the computer of its creator today: its definition is in a
local file and its identity is a private key in a local folder. Other members of a tenant cannot
use it. Most agents are meant for a whole team. **Decision:** A team agent belongs to a tenant, not
to a person. It is an actor of its own and has no private key: every member runs it with a token
that Identity issues as the agent, and the token names the agent launcher and the confirmed version
of the definition (`concept-identity`). The definition is a file of the tenant with a schema and a
version, which Git keeps. It is configuration, not an artifact, and it holds nothing that depends
on one computer or one hub (`bb-tenants`). Members change it with the file interfaces they use for
every file (`dec-artifact-sync`); no agent changes it. The harness, the working directory and the
credentials of a model stay on the computer of the agent launcher. For a run without a human, for
example on a server, a tenant admin may register a key for the agent; it then runs as a personal
agent does (`dec-auth-keypair`). The rights stay coarse on purpose: a tenant admin creates,
renews and removes team agents and registers their keys, and every member lists, starts and changes
every team agent of the tenant. Renewing changes the display name or writes the definition of a
shipped template again (`dec-agent-templates`). **Consequences:** Nothing secret is distributed, so removing a member needs no
key rotation, and a session shows who runs an agent and which definition it follows. Every member
may change a definition, so a change can steer an agent that another member starts; the client asks
for confirmation again after a change, which protects the agent launcher but is no check of the hub
(`risk-shared-agent-definition`). The key of an agent on a server ties it to no person
(`risk-team-agent-key`). **Rejected:** a definition as an artifact type (an artifact is the result
of a session); a definition in the documents interface (a page of the wiki); an area that only
Tenants writes (members could not use the file interfaces); a definition and a key for each user (no
shared identity); a private key that is shared and encrypted for each member (removing a member
needs a new key, a member keeps what they decrypted, and a session cannot show who runs the agent);
a signed delegation (a larger change at Identity than a token as the agent). Definitions across
tenants are not part of this decision; the office may ship templates later.

```arc42
:::decision
id: dec-team-agents
title: Team agents: one shared identity without a shared key
status: accepted
date: 2026-11-25
addresses: qg-usability, qg-confidentiality, risk-shared-agent-definition, risk-team-agent-key
:::
```

## The agent launcher gives the harness more MCP servers and a startup command

**Context:** An agent can search the tenant repository, but not knowledge outside it, for example
the documentation or the code of a product. Tools exist that give an agent such knowledge as an
MCP server. Which tool a team uses differs, and some need a preparation step before the first use,
such as fetching or refreshing the sources. **Decision:** The runner hands the harness more MCP
servers next to the office server, and it runs a startup command once before it starts the
harness. Both are settings of the agent launcher: they come from its configuration files,
environment and flags, never from the definition of a team agent. The servers are described in the
form that other agent tools use for their MCP configuration, so a user can copy an entry. A value
in that description may name an environment variable of the runner, so no secret lies in a file.
The name of the office server is reserved. A server whose transport the harness does not offer is
left out with a warning. The startup command is a list of arguments without a shell. It runs in the
working directory; a failure or a timeout is a warning, and the run goes on. The runner knows no
product: it neither configures the sources of a server nor allows its tools. The user lists the
tools that the agent may call with the allow patterns that exist already (`dec-agent-runner-delivery`).
**Consequences:** An agent can use any MCP server for knowledge without a change of the runner.
The tools of a server are rejected until the user allows them, and the title of a tool differs
between harnesses, so the patterns are checked against the harness that is used. The launcher
machine needs the runtime of the server it chooses; that is an external tool like the harness, not a
building block. Text from external sources reaches the agent, so it can reach the minutes or the
wiki, and a source can carry instructions for the agent; the existing rules of the office for
minutes and review apply to it, and the user chooses the sources. Two runners should not share one
working directory when a startup command refreshes files there. **Rejected:** the servers and the
command in the definition of a team agent (any member can change a definition, so it would run code
and reach hosts from the machine of another member, `dec-team-agents`,
`risk-shared-agent-definition`); a runner that knows one knowledge product and writes its
configuration (couples the runner to that product); allowing the tools of a configured server
automatically (a server could then give an agent tools that nobody reviewed); an own search in the
runner or in the hub (a building block for what the harness and an MCP server already do).

```arc42
:::decision
id: dec-agent-mcp-servers
title: The agent launcher gives the harness more MCP servers and a startup command
status: proposed
date: 2026-11-30
addresses: qg-usability, risk-shared-agent-definition
:::
```

## The runner starts the harness in a sandbox

**Context:** A harness runs with the rights of the user who starts it. The runner declines the file
system and terminal of ACP and answers permission requests by a rule (`dec-agent-runner-delivery`),
but that rule only governs the tools that the harness asks about. Whether a harness asks about its
shell and edit tools differs by harness and by version, and the runner cannot check it. So the rule
is a policy and not a boundary: an agent can read or change what the user can, including keys and
the files of other projects. A role text or a prompt does not change that. **Decision:** The runner starts the harness
inside an operating system sandbox, and the runner decides what the sandbox allows. The sandbox is
the tool nono, which the runner starts as an outside program; the office does not ship it and
does not link it. The runner builds the policy for each run: read and write access to the working
directory and to the private runtime directory, read access to the token file or key file, the
skills, and the state of the harness that it knows (the login and settings of the user, readable, and the places where the harness keeps its sessions, writable), and a list of hosts that the harness may reach:
the hub, the model services that the runner knows from the common harnesses (they may be reached
for every account, not only for the one of the user), and what the agent launcher names, among it
the host of a model that the runner does not know. Everything else is denied, among it the
credentials, shell configuration and history of the user. A file whose name holds ".protected." is
never granted, even inside the working directory: the definition of a team agent has such a name,
so a harness cannot read or change its own definition. The folder of the project file is never
granted either, so a harness cannot change the settings that the next start reads, for example to
switch the sandbox off; the runner hands the office tools of the harness what they need in their
environment, so they read no configuration file. Where the system cannot deny a path inside a
folder that it grants (Linux), the runner starts the harness without these two rules and says in
its log that they do not hold there. The agent launcher can add paths and
hosts in its own settings, but a team agent definition never widens the policy (`dec-team-agents`).
The sandbox is on by default; the user can turn it off in the settings of the agent launcher. If
the sandbox is on and cannot be used, the runner refuses to start the harness. The office names
one version of nono. Every command of the agent runner checks for it first. If nono is missing or
another version is installed, the command ends with an error that names the wanted version, the
installed one and where to download the right one, in words that an agent who operates the office
can act on. The sandbox works on macOS and Linux. Native Windows is not supported, and the runner
refuses to start a sandboxed harness there; Windows works through the Windows Subsystem for Linux.
There, with the standard kernel, the sandbox limits files but cannot force the network
rules. The runner starts anyway and warns loudly, at start and in its log, that the network is open.
**Consequences:** The claim that an agent cannot reach beyond what the runner allows holds for
files on every supported platform, and for the network on macOS and Linux. A tool that stays
inside the allowed paths and hosts still has what it needs: the working directory and the token of
the agent. The runner must know where each harness keeps its state, so a new harness needs an entry
before it runs in the sandbox, and a harness that fails to start in it needs an error that says
so. The model credentials of the harness stay readable by the harness, as it needs them to talk to the
model; keeping them out is a later step (`risk-sandbox-gaps`). The runner limits the network by host;
it cannot filter what an allowed request carries. The harness shares the kernel of the computer, so
a flaw in the kernel or in the system sandbox lets an agent out; a virtual machine would hold there,
and the office accepts this gap (`risk-sandbox-gaps`). The office depends on one
outside tool whose options change often (`risk-sandbox-tool-drift`). **Rejected:** a rule on
permission requests alone (it does not bind the tools that skip ACP); a sandbox that the runner
builds with the system calls of each platform (the office would own a security tool for
two systems; nono has this and a tested policy); a container or a virtual machine, also a
light one such as the microVMs of Docker Sandboxes (it isolates more, with its own kernel, but the
runner talks to the harness over standard input and output and hands it the office tools as a local
program, a hub on the same computer would become a host of another network, and the harness would
run from an image with its own login instead of the harness and login that the user brings); the own
sandbox of a harness (it differs by harness, and the runner cannot set or check it); bundling nono
(it is about as large as the client); refusing to start on Windows with the Subsystem for Linux and
the standard kernel (the file protection is worth having, and the user can close the network gap
with a newer kernel); a proxy in the runner that filters requests (it is only a boundary when the
sandbox forces all traffic through it, which nono already does; the filtering of cookies and
content stays open, `risk-sandbox-gaps`).

```arc42
:::decision
id: dec-agent-sandbox
title: The runner starts the harness in a sandbox
status: proposed
date: 2026-12-03
addresses: qg-confidentiality, risk-harness-drift, risk-team-agent-key, risk-sandbox-gaps, risk-sandbox-tool-drift
:::
```

## The agent launcher names the kind of harness, and the runner knows what each kind needs

**Context:** The sandbox of the runner (`dec-agent-sandbox`) has to give a harness exactly what it
needs: the folders of its login, the places where it writes, the hosts of its model, the variables
that it must not see. That differs by harness and by version. The runner used to take any command and
guess the harness from the name of its program, which fails for a script, a link or `npx`, and
then the harness gets no entry and the sandbox gives it only the working directory. A version that
the runner cannot run in the sandbox, such as opencode 2, only failed late and without a reason.
**Decision:** The agent launcher names the kind of harness: Kiro, opencode or Claude Code. The
runner has one entry for each kind, and starts the harness the way the entry says. Per kind, the
agent launcher can keep a settings file in the configuration folder of the client: the program (else
the usual name from the path), the version that it expects, the variables to remove from its
environment, and for opencode the configuration that the runner hands to it. Only the runner reads
this file; the harness never gets that folder, which also holds the key of the user. Before it
starts a harness, the runner asks the program for its version where it must know it (an expected
version in the file, and always for opencode) and compares it; another version ends the start with
both versions in the message. Before it starts Kiro in the sandbox, the runner lets Kiro renew its
login once outside the sandbox, without asking the user, since Kiro may read its login in the sandbox
but not write it; an ended login ends the start. A kind that the runner cannot
confine yet, as it stands Claude Code and opencode 2, is refused while the sandbox is on, and runs
when the user turns the sandbox off. For opencode 1 the runner builds a private home for the
harness, so it needs no folder of the real home, passes the configuration in the environment, and
opens one fixed port on this computer for the server that opencode starts itself. **Consequences:**
A harness that the runner has no entry for cannot be started by the runner. This narrows
`dec-agent-runner-acp`, which says that every harness that speaks ACP can take part without code for
that harness: now it can take part with an entry, and the entry is where its access is decided. A
new harness, or a new major version of one, needs an entry before it runs in the sandbox, and the
refusal says why. The settings that choose the program and the configuration come from the files of
the agent launcher only, never from a definition of a team agent (`dec-team-agents`). The
configuration of opencode lives on the computer of the launcher and has to be made for the version
of opencode that runs: opencode 1 refuses the configuration of opencode 2. A plugin of the harness
still has to be made readable by the user, and has to use the proxy of the sandbox for its network
calls. **Rejected:** any command with a guess of the kind (it fails silently for a script or a link,
and gives the harness the working directory only); a command in the settings and the kind next to
it (two values that can differ); a private home for every kind and every agent as the rule (the
maintainer chose the real home with the least write access, bring your own agent); the file in the
working directory (the harness could change it for the next start).

```arc42
:::decision
id: dec-agent-harness-kinds
title: The agent launcher names the kind of harness, and the runner knows what each kind needs
status: proposed
date: 2026-12-09
addresses: risk-harness-drift, risk-sandbox-gaps, risk-sandbox-tool-drift
:::
```

## The hub ships agent templates that a tenant admin assigns

**Context:** Nearly every tenant needs the same two agents: one that takes the notes of a meeting
and one that looks up what the tenant already knows. Today a tenant admin creates an empty team
agent and a member writes its definition from scratch (`dec-team-agents`). Every tenant repeats the
work, and a poor first role makes a poor first meeting. **Decision:** The hub ships a small set of
agent templates with each release: a note taker, an archivist and a curator. A template is a definition of the
schema of a team agent, with a name, a display name and a one-line summary. Every member can list
the templates. A tenant admin assigns a template when they create a team agent: Tenants creates the
agent and writes the definition of the template as the definition of that agent in the repository
of the tenant. From then on it is a file of the tenant like any other: members change it with Git,
the push rules protect it from agents, and a change reaches the agent launcher only after a new
confirmation. The template and the agent are not linked afterwards. A template holds only what the
schema allows, so it names no command, no address and no credential, and the archivist reads
through the tools that the office offers to every agent. Tenants checks every template against the
schema when the hub starts, so a hub never ships a definition that it would refuse. The hub does
not create agents by itself: assigning is an act of a tenant admin. **Consequences:** A new tenant
has a working note taker, archivist and curator with one command each. A new release can ship better templates,
but it never changes an agent by itself; a tenant admin renews an agent with the newer text on
purpose, and the new definition reaches the agent launcher only after a new confirmation. Renewing
replaces the text that the tenant has, so a change that members made with Git is lost from the file
(Git keeps it in the history); the hub writes nothing when the file has the text of the template
already. A template is a role text, so its quality is found by use, not by a test. The
hub writes the definition itself, so the file is the work of the hub, not of the tenant admin.
**Rejected:** every new tenant gets the agents automatically (it takes away the choice, and the IDs
are never reused); the client ships the templates (the version would depend on the computer of the
tenant admin, and the write would need a push with the key of that admin); a template that stays
linked to its agent (a release would change an agent that a tenant adapted, which breaks the
confirmation of the agent launcher); a catalogue that tenants publish to each other (a larger
scope, and a trust question for every tenant).

```arc42
:::decision
id: dec-agent-templates
title: The hub ships agent templates that a tenant admin assigns
status: accepted
date: 2026-11-30
addresses: qg-usability
:::
```

## The knowledge space follows established methods, and agents name them

**Context:** The wiki of a tenant is new, so its structure can still change. Agents write and keep
it, and a team needs an agreed shape for what they write: how big a note is, how notes relate, and
who may change what. A method that agents already know saves long instructions, because a role can
name it. The methods compared were the Zettelkasten method (Niklas Luhmann), Evergreen notes (Andy
Matuschak), Maps of Content (Nick Milo, Linking Your Thinking), the LLM wiki pattern (Andrej Karpathy), Building a
Second Brain with PARA (Tiago Forte) and Diátaxis. **Decision:** The wiki combines four of them.
The LLM wiki pattern (Andrej Karpathy) gives the operations ingest, query and lint (`concept-wiki`). Evergreen notes
give the shape of a page: one idea, a title that states the claim, own words, and links that say
why they exist. Maps of Content give the structure: every page belongs to at least one map, and a
map lists broader and narrower pages. Progressive summarization (Tiago Forte) gives the curator a
way to distill a page into a summary and a status. Five relations connect knowledge: derived from
(a page or note cites its source), related to (a link with a reason), broader and narrower (a map
and its pages), supersedes (a decision replaces an earlier one) and contradicts or is outdated
(lint finds it). Three roles share the work and meet at the wiki. The note taker works inside a
session and uses only what was said there. It corrects transcription errors and writes sources:
minutes, decisions, tasks and literature notes (Sönke Ahrens), each atomic and self-contained.
These are released sources and never change afterwards. The archivist researches for a running
session. It only reads, so a session stays free of writes by anyone but its note taker. The
curator works outside a session, on one task that a person or a schedule starts. It turns sources
into evergreen pages and maps, links them, distills them and lints the wiki. Pages are documents,
so the curator can keep changing them, while sources stay as they were released. A role names a
method instead of explaining it. **Consequences:** Roles stay short and agents bring what they
know about the named methods. A method can be misread, so a name that agents may not know gets a
one-line gloss. Notes do not carry links to pages, because the note taker does not read the wiki
and a released note cannot change; the curator makes the links. Lint can check a part of the
rules: orphans, pages outside every map, broken links and pages without a source. The quality of a
claim as a title cannot be checked by a machine. **Rejected:** the Zettelkasten method alone (it
has no overview of topics, and a team needs pages about things such as customers); PARA (it sorts
by the actionability for one person, and a shared knowledge space has no single owner of priorities);
Diátaxis (it is a scheme for software documentation); letting the note taker read and link the wiki
(a session would then depend on the state of the wiki, and a released note could not stay as it
was).

```arc42
:::decision
id: dec-knowledge-method
title: The knowledge space follows established methods, and agents name them
status: accepted
date: 2026-11-30
addresses: qg-usability
:::
```

## The stage and the portal share one design system, as plain style sheets

**Context:** The stage and the portal each carried their own style sheet inside the page. Buttons
broke into several rows, and the pages grew hard to read. Both pages are rendered on the server and
the portal has no scripts (`dec-web-portal`). The DB UX Design System offers components as web
components that need scripts (Generation 2, frozen, end of life at the end of 2026) and as plain
style sheets (version 3, maintained). **Decision:** Both pages use the style sheets of DB UX Design
System version 3 and nothing else of it: classes and data attributes, no scripts, no web components,
no fonts and no brand assets of the Deutsche Bahn. A theme of our own sets system fonts and a
neutral colour scheme, so another theme can replace it later. The style sheet is a static address of
the stage and of the portal; each serves its own copy, and the address needs no token, because a
stage link carries one and a style sheet holds no session data. The pages allow style sheets from
their own origin only, on the stage too: an artifact is a fragment of the page and takes the style
sheet of the artifact render (`dec-artifact-rendering`). A tool that runs only at development time picks the components that the pages use and writes the
style sheet into the repository, so the build of the hub needs no Node.js, as with the docsite
(`dec-docsite`). It is tooling, not a building block, and `dec-languages` stays as it is.
**Consequences:** Pages keep working without scripts and keep the closed content security policy of
`dec-web-portal`. The base ships once per page that serves it. A new component needs a new run of
the tool. **Rejected:** the web components of Generation 2 (end of life, scripts in the portal); a
single-page application with a frontend build (`dec-web-portal`); one copy of the style sheet in
every page (size, sent again with every response, and the stage streams its regions); a shared
building block for the style sheet (a building block and an interface for one static file); building
the style sheet in the pipeline only (the hub could then not be built from a clean checkout).

```arc42
:::decision
id: dec-ui-base
title: The stage and the portal share one design system, as plain style sheets
status: proposed
date: 2026-11-28
addresses: qg-usability
:::
```

## A tenant chooses its look, with a checked theme bundle

**Context:** People who work in several tenants, or in a hub that serves several organisations, need
to see at a glance in which context a meeting happens. The stage and the portal look the same for
every tenant (`dec-ui-base`). Customers want their own colours and, later, their own fonts, so a
bundle of all themes does not work. A theme with fonts is under the licence of its owner, so a
public image cannot carry it. A page must also stay closed to foreign content (`dec-web-portal`).
**Decision:** A tenant has a configuration that Tenants owns. It holds the display name of the
tenant and its theme; the hub keeps only the ID. A tenant admin sets the theme through the Tenant
API, with a command of the client. The call takes one archive with a fixed structure: a description
with a map of design tokens with typed values (colours, lengths, numbers, font names and shadows) and
the font names, and the font files. The hub accepts only these value types. The tenant
never supplies a style sheet. The hub checks the archive at every upload: the paths, the sizes, the
names and the types of the values, the format of the font files and the contrast between a brand
colour and the text on it. It rejects a theme that fails a check, and it makes the style sheet itself
from the values it accepted. The stage and the portal serve that sheet and the fonts at a static
address that holds a hash of the content and no token and no tenant ID, so the address does not
tell that a tenant exists. A page without a tenant, such as the login, an error or the administration,
and a tenant without a theme use the built-in neutral look. The pages allow
fonts from their own origin and nothing else. A script on the computer of the person who sets the
theme turns the packages of a design system into such an archive; the hub knows nothing of those
packages. The stage and the portal show the display name of the tenant. **Consequences:** A tenant
admin changes the look without a new build, and the operator needs no build of the hub for a
customer. The hub holds fonts that a licence may restrict to the people of one organisation, so an
operator who hosts such a tenant answers for its use. The stage and the portal read the tenant
configuration, which is a new dependency. A theme with a weak contrast is rejected at upload, so a
tenant cannot make the release buttons unreadable. **Rejected:** a style sheet that the tenant supplies (it could hide the notice
about sentences off the record or imitate the buttons of a release, and the hub would serve it
from its own origin); a bundle of all themes in the hub (grows with every customer, and a licensed font
cannot be in it); a theme file in the tenant repository (every member changes it and clones its fonts);
a theme chosen by the operator for the whole hub only (it does not tell tenants apart).

```arc42
:::decision
id: dec-tenant-theme
title: A tenant chooses its look, with a checked theme bundle
status: accepted
date: 2026-11-29
addresses: qg-usability, qg-confidentiality
:::
```

## A guest takes part in one session without a membership

**Context:** People from outside an organisation should take part in a meeting, also by voice.
They are no members of the tenant and must read nothing of it. A call of a session needs a
membership. The only access without one is the stage link, which cannot act. **Decision:** A guest
is a participant of exactly one session. The way in has three steps.

1. A human member who is in the running session asks the meeting session for an invitation. The
   meeting session asks Identity for a code (`if-guest-invitation`). The link names the session and
   is the address of a page of the stage. The code works once and lives 24 hours at most.
2. The guest opens the link in a browser and gives a display name. Identity swaps the code for a
   guest token that is bound to this session and lives at most 12 hours; the page keeps it in a
   cookie that it cannot read. The guest now waits in the waiting room, which the page shows. The
   meeting session keeps the name there and shows it to the human members in the session next to
   the activities (`if-session-activity`). The waiting room is not part of the log.
3. A human member who is in the session admits the guest or sends them away. Only an admitted
   guest can join. The page then shows the stage and two ways to take part. The guest types in the
   browser, or speaks with the client: the page shows one command to copy, which holds a client
   code. The guest commands make the client code for the admitted guest; it works once and lives a
   few minutes, and the page makes a new one on request. The client swaps it for a token of the
   same guest in the same session, so there is no second invitation and no second admission. The
   join event marks the participant as a guest and names the member who admitted them, so
   everyone sees it.

A guest token opens one interface: the guest commands (`if-guest-commands`), which the meeting
session provides. It holds waiting for the admission, join, leave, text and voice utterances, the
end of a turn, pause and resume of the own capture, raising a hand, marking an own sentence off the
record, a stage link for the own session, and a client code once admitted. A guest marks an own sentence off the record only while the session runs: with the end of the
session this interaction ends too, and the guest has no grace period for it. A guest does not correct, set the focus, or change
minutes or artifacts, and never releases, objects, trims, deletes or restores a session. Every
other interface refuses a guest token: Identity lets it pass only to the guest commands, as it
lets a stage token pass only to the reads of the stage today. A guest keeps no copy of the log, so
the client of a guest runs the ears and no replicator, no restore offer and no agent runner. A
guest reads the session on the stage. The stage reads with its own rights and shows the content of
the artifacts that the session staged; an artifact of the tenant that someone focuses shows as a
placeholder. A guest is no reader of the staging area. The path of a focused tenant artifact is
visible to a guest; the maintainer accepts this for now. The meeting session enforces everything
that depends on the session: the admission, the removal of a guest by a human member in the
session, which works at once, and the end. It refuses every call of a guest after the end of the
session, because Identity cannot know the end (the meeting session depends on Identity). A code that
is opened after the end gives a token that opens nothing.
**Consequences:** No key and no membership for a guest. A sentence of a guest that a staged
artifact quotes after the end cannot be marked by the guest any more. A guest cannot enter without a human
member who sees the name and says yes. The ears of a guest work as those of a member
(`dec-consent-by-mic`). Three parts know guests: Identity, the meeting session and the stage; the
records, documents, slides, archive, Git access and wiki never see a guest token. The session ends
when its last human member leaves (`dec-end-with-last-member`), so a guest never stays alone. A
guest hears and reads everything in the session, so members and their agents decide what it
contains (`risk-guest-in-session`). The link is the credential until a guest opens it, and a member
admits the guest by name (`risk-guest-link`). The participant client gets a guest mode with the
implementation. This decision narrows `dec-off-the-record` for a guest (no grace period) and
`dec-session-trim-delete` and `dec-web-portal` (only human members trim, delete and release).
**Rejected:** a guest role in a tenant (every part that checks a membership would
need a second kind of member, and a role in the tenant reaches the released artifacts and the
wiki); a registered user with a key (a browser has none, and every guest would leave a record that
is never removed, `concept-multi-tenancy`); an invitation that the meeting session signs and checks
itself (a second place of authentication); one interface for members and guests with a check in
every command (a forgotten check is a leak).

```arc42
:::decision
id: dec-guest-access
title: A guest takes part in one session without a membership
status: proposed
date: 2026-11-30
addresses: qg-confidentiality, qg-usability, risk-guest-in-session, risk-guest-link, dec-off-the-record, dec-session-trim-delete, dec-web-portal
:::
```

## The stage lets a participant with an identity type text

**Context:** The stage is read-only and its link carries no identity, so a person without a client
cannot say anything, and a guest has no client at all. Typing is easier than speaking for many
people. **Decision:** The stage link of a member carries the identity of the member by default, and
a guest gets the stage through the stage link that the guest commands make after the admission
(`dec-guest-access`). A read-only link without
an identity is made only when the member asks for it. As in the portal, the code of the link works
once and the hub swaps it for an access token that the page cannot read (`dec-web-portal`). A page
with an identity has a message box that sends a text utterance as that participant, like any typed
remark (`concept-participant-model`). The page then ends the turn of that participant, as the ears
do after speech, because an agent that wakes at a change of speaker hears a remark only after
the turn ends. The page shows
the conversation as one list of messages with the box under it: typed text is a line, and spoken
sentences between two typed lines are one run that shows the speakers and opens on a click. A page
opened by a read-only link shows no box.
**Consequences:** The stage calls the session commands. The log gets no new event type, and the
hub checks the rights as for any caller. The token of a stage link may end the turn of its own
participant and send no other signal. A member who shares the stage on a screen shows the page
with their identity; the people who watch the screen cannot type into it, and the address on the
screen is useless after the first opening. A member who does not want this asks for the read-only
link. This decision changes the stage link that `dec-web-portal` and `dec-auth-keypair` describe:
the link of a member carries the identity unless it is made read-only. **Rejected:** a message box on the read-only link (no author, and everyone who sees the link
could write); the link with an identity only on request (the way that cannot act should not be the
default for a member); a separate chat page (a second view of one session).

```arc42
:::decision
id: dec-stage-input
title: The stage lets a participant with an identity type text
status: proposed
date: 2026-11-30
addresses: qg-usability, dec-web-portal, dec-auth-keypair
:::
```

## A session ends when its last human member leaves

**Context:** A session ends only when a participant ends it. If everyone leaves without ending it,
the session stays open, and a guest or an agent can stay in a meeting that nobody of the tenant
attends. **Decision:** When a human member leaves a session and no other human member is in it, the
meeting session ends the session itself, as the end by a participant does
(`dec-session-end-milestone`). A session in which no human member ever leaves does not end by this
rule: a session of agents only stays open, and so does an imported one. No human releases in the
same step, so the grace period of the release starts (`concept-session-release`). A member whose
connection drops without a leave counts as in the session. Guests and agents never count; the
session ends whatever they do. **Consequences:** A guest cannot stay in a meeting that no member
attends (`dec-guest-access`). A session is never opened again, so a last member who leaves by
mistake ends the session; a later meeting is a new session. This decision adds a second way to end a session next to
`dec-session-end-milestone`. **Rejected:** a delay before the end
(a second rule that depends on time; add it if members lose meetings by a short leave); the end when
nobody is left at all (an agent would keep a session open for ever); the end by a rule for sessions
with a guest only (two kinds of sessions that end differently).

```arc42
:::decision
id: dec-end-with-last-member
title: A session ends when its last human member leaves
status: proposed
date: 2026-11-30
addresses: qg-confidentiality, qg-usability, dec-session-end-milestone
:::
```

## A participant can hear the agents; the voice runs on their device

**Context:** Agents contribute text. A participant who is in a meeting room, or away from the stage,
cannot read it. The architecture planned speech output for a later stage (`concept-participant-model`).
The ears have no echo cancellation (`con-own-voice-only`), so speech from a loudspeaker could reach the
microphone of the same participant. **Decision:** A participant who asks for it (`--speak`) hears the
text of utterances of agents. A new building block, the voice, follows the local log, and a speech program
of the device makes the sound: the system program first (`say` on macOS, `spd-say` or `espeak-ng` on Linux),
or a program of the user for a local neural engine such as Piper or Kokoro. The repository offers sample scripts for both, as examples and not as a building block. The user chooses the voice and the
program in the client configuration (`concept-client-configuration`), and only there: the default needs no setup,
and a project must not name a program that starts when a user joins. The text goes to the program on
its standard input or as one argument, never as part of a shell string, and the program is no shell string either. If the program of the user fails, for example with a voice that it does not know, the voice says so and speaks with the system program instead. The voice is separate from the ears, so
a human without a microphone can listen. It speaks only what comes after the join, one utterance at a time,
never text off the record, and a correction replaces the text of an utterance that waits. A human who speaks,
or the pause of the owner, cuts the speech and drops what waits, and only a limited number of utterances wait.
While the speech runs, the ears do not capture: this mute is local and is no pause event. **Consequences:**
The hub and the network know nothing of the voice. Confidentiality does not change, because the voice speaks
only text that the owner may read in the local log. With a program of the user that sends text to a cloud
service, the text leaves the device; the user chooses that program (`risk-speech-text-leaves`). While an agent
speaks, the owner cannot interrupt it by voice, because the ears are muted: the owner types or pauses.
**Rejected:** synthesis on the hub (it would put audio and a model on the server, against `con-no-intelligence`,
and send audio over the network); a cloud speech service by default (the text would leave the device);
echo cancellation (the ears do not have it, and it is a hard problem); the voice print as the only protection
against echo (it can fail and costs false drops of the owner); voicing humans too (people hear each other).
OPEN: Should an agent have its own voice, shared through the definition of a team agent? That changes the
schema of `dec-team-agents`, so it needs the maintainer (issue 459).

```arc42
:::decision
id: dec-voice-out
title: Speech output of agent utterances on the device of the participant
status: proposed
date: 2026-12-09
addresses: con-own-voice-only, qg-confidentiality, qg-usability, concept-participant-model, risk-speech-echo, risk-speech-text-leaves
:::
```
