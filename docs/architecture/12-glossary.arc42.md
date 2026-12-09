# Glossary

## Participant

The central role in the system. Humans and agents are treated the same way.

```arc42
:::glossary-term
id: term-participant
title: Participant
definition: A human or an agent in a session, with an identity, a kind (human or agent) and roles
:::
```

## Session

The frame of one meeting in the office.

```arc42
:::glossary-term
id: term-session
title: Session
definition: One meeting in the office, with its own event log, participants and stage
:::
```

## Session log

The shared source of truth of a session.

```arc42
:::glossary-term
id: term-session-log
title: Session log
definition: The append-only event log of a session; replicated locally as a JSONL file
:::
```

## Activity

What a participant is doing right now, shown on the stage.

```arc42
:::glossary-term
id: term-activity
title: Activity
definition: What a participant is doing right now, such as working with a tool, waiting, or ending its turn with a reply that nobody heard; short-lived and never part of the session log
:::
```

## Portal

The web view of the hub for every user.

```arc42
:::glossary-term
id: term-portal
title: Portal
definition: The web view of the hub for every user; it shows what the key of the user may see
:::
```

## Cursor

How a client knows where it stopped reading.

```arc42
:::glossary-term
id: term-cursor
title: Cursor
definition: The ID of the last event a client has read; used to resume after a drop
:::
```

## Utterance

The basic unit of what is said or written in the log.

```arc42
:::glossary-term
id: term-utterance
title: Utterance
definition: One finished contribution of a participant, spoken (voice) or written (text)
:::
```

## Raised hand

How participants, especially agents, ask to speak.

```arc42
:::glossary-term
id: term-hand-raise
title: Raised hand
definition: A signal on the stage that a participant wants to contribute; the moderator gives the floor
:::
```

## Stage

The visible presence of the office in the meeting.

```arc42
:::glossary-term
id: term-stage
title: Stage
definition: The web view of a session (minutes, raised hands, artifacts, capture status), shown by screen share
:::
```

## Ears

The audio connector of the office.

```arc42
:::glossary-term
id: term-ears
title: Ears
definition: The local audio pipeline of a human (VAD, voice print, Whisper) that sends only text
:::
```

## Single ear

The listening mode of the first stage.

```arc42
:::glossary-term
id: term-single-ear
title: Single ear
definition: A listening mode in which only the owner of the device is transcribed, with a headset or with a voice print
:::
```

## Voice print

What lets the ears tell the owner's voice from other voices.

```arc42
:::glossary-term
id: term-voice-print
title: Voice print
definition: A short list of numbers that describes the voice of the owner; it is made once on the device, with consent, never leaves it and lets the ears drop the speech of other voices (dec-voice-print)
:::
```

## Overlap hint

A mark on an utterance for the agents.

```arc42
:::glossary-term
id: term-overlap-hint
title: Overlap hint
definition: A yes-or-no mark on an utterance that says that the ears suspect another voice in it, so the text may be incomplete or may hold words of someone else (dec-overlap-hint)
:::
```

## Room ear

A later extension for meeting rooms.

```arc42
:::glossary-term
id: term-room-ear
title: Room ear
definition: A later listening mode for several speakers at one microphone, with speaker recognition
:::
```

## Artifact

The general word for what the stage shows. An artifact is a path in the repository of the
tenant and names its schema (`dec-artifacts`).

```arc42
:::glossary-term
id: term-artifact
title: Artifact
definition: A file in the repository of the tenant, identified by its path, that names its schema and that the stage can show, for example a slide deck
:::
```

## Mirror directory

The main directory of a local clone of the tenant repository.

```arc42
:::glossary-term
id: term-mirror
title: Mirror directory
definition: The main directory of a local clone of the tenant repository; the client only moves it to the branch main of the hub, and nobody commits there, because work happens in worktrees
:::
```

## Slide deck

One type of artifact of the hub.

```arc42
:::glossary-term
id: term-slide-deck
title: Slide deck
definition: A Markdown file in the Slidev format that holds slides, their layouts and speaker notes; the hub reads a defined subset, refuses what it cannot show and renders the deck as an HTML fragment (dec-slides-slidev)
:::
```

## Record

What the hub keeps for the team, one type per interface (`dec-records-per-type`).

```arc42
:::glossary-term
id: term-record
title: Record
definition: A decision, the minutes of a session or a note that the hub stores in the archive, with its author and whether the author is a human or an agent
:::
```

## Task

A work item of the team (`dec-records-per-type`).

```arc42
:::glossary-term
id: term-task
title: Task
definition: A work item with a title, a description, an assignee, a status (open, in progress, done or cancelled) and an optional link to a session; a local draft that the hub stores in the archive
:::
```

## Task reference

How clients name a task.

```arc42
:::glossary-term
id: term-task-reference
title: Task reference
definition: The stable name of a task, a text with a scheme such as local:42 for a draft of the hub or github:owner/repo#12 for an issue; clients keep it and pass it back but never build or read its parts
:::
```

## Actor

Who authenticates against the office.

```arc42
:::glossary-term
id: term-actor
title: Actor
definition: A participant that authenticates against the office; every human device and every personal agent is one actor with its own key pair, and a team agent is one without a key, unless a tenant admin registers one for a run without a human
:::
```

## Team agent

An agent that belongs to a tenant and not to a person (`dec-team-agents`). It has no private key, unless a tenant admin registers one for a run without a human.
Every member of the tenant may run it and change its definition.

```arc42
:::glossary-term
id: term-team-agent
title: Team agent
definition: An agent that belongs to a tenant, has no private key (unless a tenant admin registers one for a run without a human) and is run by any member of the tenant with a token as the agent; its definition is a versioned file with a schema in the repository of the tenant, and no agent changes it
:::
```

## Agent launcher

The member who starts a team agent on their own computer. The token as the team agent names the
agent launcher and the version of the definition, so a session can show who runs the agent.

```arc42
:::glossary-term
id: term-agent-launcher
title: Agent launcher
definition: The member of a tenant who starts a team agent on their own computer; the token as the team agent names the agent launcher and the version of the definition that the agent launcher confirmed
:::
```

## Agent harness

The program in which an agent runs and that holds its conversation with a model, for example
Claude Code, opencode or Kiro. We say "harness" and not "agent" when we mean the program that the
agent runner starts.

```arc42
:::glossary-term
id: term-agent-harness
title: Agent harness
definition: The program that runs an agent and its model, for example Claude Code, opencode or Kiro; the agent runner starts it and talks to it over ACP
:::
```

## Agent runner

The part of the participant client that keeps an agent in a meeting (`bb-agent-runner`).

```arc42
:::glossary-term
id: term-agent-runner
title: Agent runner
definition: The part of the client that follows the local log for an agent and starts the agent's turns in its harness over ACP, when the check after an utterance says it should act
:::
```

## Skill

A text in the open Agent Skills format that tells an agent a convention of the office
(`dec-skills`).

```arc42
:::glossary-term
id: term-skill
title: Skill
definition: A text in the Agent Skills format that tells an agent a convention of the office
:::
```

## Agent Client Protocol (ACP)

An open protocol between a client and a coding agent, published at agentclientprotocol.com. The
client starts the agent and talks JSON-RPC with it over standard input and output.

```arc42
:::glossary-term
id: term-acp
title: Agent Client Protocol (ACP)
definition: An open JSON-RPC protocol over standard input and output between a client, here the agent runner, and an agent harness
:::
```

## Decision model

A small model that the user brings for the agent runner (`dec-byo-decision-model`), for example
TypeSafe Jev or Cloudflare Clef. It is not the agent: it only answers questions about the
meeting, and the runner decides with its answers whether to wake the agent.

```arc42
:::glossary-term
id: term-decision-model
title: Decision model
definition: A small model, made to answer questions about a state with probabilities through the System One API, that the user brings; it tells the agent runner after each utterance how likely the agent should act and a block of topics has ended, and whom the speaker addressed
:::
```

## Forwarding judge

A model or program that the user brings for the agent runner (`dec-byo-decision-model`). The
runner forwards its question to it, and it judges. It is not the agent: it only decides whether
the agent should be woken.

```arc42
:::glossary-term
id: term-forwarding-judge
title: Forwarding judge
definition: A model or program that the user brings and to which the agent runner forwards its question, typically a general language model behind an OpenAI-compatible chat endpoint, or a command; it tells the agent runner after each utterance whether the agent should act, whom the speaker addressed and whether a block of topics has ended, with a short reason
:::
```

## Wake strategy

How the agent runner decides when to wake the agent (`dec-agent-runner-delivery`). The user
chooses one at the start of the runner.

```arc42
:::glossary-term
id: term-wake-strategy
title: Wake strategy
definition: The rule by which the agent runner wakes the agent; turn-end wakes it at each change of speaker, llm asks a forwarding judge and decision-model asks a decision model after each utterance; the last two fall back to turn-end when the model fails
:::
```

## Off the record

A later mark on an own sentence.

```arc42
:::glossary-term
id: term-off-the-record
title: Off the record
definition: A mark that the speaker puts on their own utterance after it was said; the interfaces then deliver it only as a placeholder without its text
:::
```

## Peer

A participant as a keeper of the session.

```arc42
:::glossary-term
id: term-peer
title: Peer
definition: A participant client that keeps a full copy of the session log and may publish it
:::
```

## Tree head

The fingerprint of a session log.

```arc42
:::glossary-term
id: term-tree-head
title: Tree head
definition: The root hash and size of the Merkle tree over the events of a session, signed by the hub
:::
```

## Hub

The central part of the office.

```arc42
:::glossary-term
id: term-hub
title: Office hub
definition: The separately deployed part that orders and distributes the events of a session, checks identities, renders the stage and is the gateway to the archive; its archive part writes sessions to a Git repository, which is the storage
:::
```


## Imported session

A session that was not held in the office.

```arc42
:::glossary-term
id: term-imported-session
title: Imported session
definition: A session whose log starts with a conversation that happened outside the office and that a participant imported; its first event marks it as imported and names the source
:::
```

## Vocabulary

Words that the ears give Whisper before each sentence.

```arc42
:::glossary-term
id: term-vocabulary
title: Vocabulary
definition: The names and terms of a project and the names of the participants, which the ears give Whisper as a prompt so that it writes them correctly (dec-vocabulary-prompt)
:::
```

## Named-entity recognition (NER)

A way to find names in text.

```arc42
:::glossary-term
id: term-ner
title: Named-entity recognition (NER)
definition: A model that marks the words of a text that name a person, an organisation or a place; it labels words and writes no text of its own (dec-ner-model)
:::
```

## Start directory

The folder in which a user starts a command of the client, usually the folder of a project.

```arc42
:::glossary-term
id: term-start-directory
title: Start directory
definition: The current folder when a user starts a command of the client; its folder .office holds the project file of the configuration and the vocabulary of the project (concept-client-configuration)
:::
```

## Tenant

The unit of separation in the hub.

```arc42
:::glossary-term
id: term-tenant
title: Tenant
definition: An organisation with its own git repository; its data is visible only to its members
:::
```

## Tenant admin

The person who runs one tenant.

```arc42
:::glossary-term
id: term-tenant-admin
title: Tenant admin
definition: A member of a tenant who manages its members
:::
```

## System admin

The person who runs the whole hub.

```arc42
:::glossary-term
id: term-system-admin
title: System admin
definition: A user who runs the whole hub: tenants, users and other system admins
:::
```

## Repository

The one local git repository of a tenant.

```arc42
:::glossary-term
id: term-repository
title: Repository
definition: The local git repository of a tenant, with a directory for each kind of content
:::
```

## Wiki

The knowledge of a tenant in linked artifacts (`concept-wiki`).

```arc42
:::glossary-term
id: term-wiki
title: Wiki
definition: All artifacts of a tenant with the links between them; agents keep its pages, the documents, up to date from its sources, the minutes, decisions and notes
:::
```

## Ingest

How knowledge enters the wiki (`concept-wiki`).

```arc42
:::glossary-term
id: term-ingest
title: Ingest
definition: An agent reads a new source and writes or updates the documents that it touches, with links between them and a citation of the source. The agent ends it by setting the ingested date of the session
:::
```

## Ingested date

How far agents have read the sources of a session (`dec-ingest-state`).

```arc42
:::glossary-term
id: term-ingested-date
title: Ingested date
definition: The time up to which an agent read the released sources of a target and brought into the pages what they add. A target is a released session, or a released source without a session. The records part keeps the date as the ingest state of the target
:::
```

## Ingest state

What the records part keeps about how far agents have read (`dec-ingest-state`).

```arc42
:::glossary-term
id: term-ingest-state
title: Ingest state
definition: The ingested date of a released session or of a released source without a session, or none. It is no record and no source and it can change. A participant sets it through the hub; no push writes it
:::
```

## Ingest queue

What agents still have to read (`dec-ingest-state`).

```arc42
:::glossary-term
id: term-ingest-queue
title: Ingest queue
definition: The released sources that no ingested date covers: a source is in it when it carries a time at or after the ingested date of its session, or of itself for a source without a session, or when no date exists
:::
```

## Lint of the wiki

How the wiki stays healthy (`concept-wiki`).

```arc42
:::glossary-term
id: term-wiki-lint
title: Lint of the wiki
definition: An agent checks the documents of the wiki for contradictions, outdated statements, missing links and missing pages, and fixes or reports what it finds
:::
```

## Reader of a session

Who may read a session (`concept-multi-tenancy`).

```arc42
:::glossary-term
id: term-session-reader
title: Reader of a session
definition: Everyone who ever joined the session, the participant who imported it, the tenant admins of its tenant, and a stage link of the session; an admitted guest reads on the stage while the session runs
:::
```

## Staging area

Where the artifacts of a session wait (`concept-session-release`).

```arc42
:::glossary-term
id: term-staging-area
title: Staging area
definition: The place of one session in the staging repository of its tenant: the artifacts the session created that are not released yet, read only by the readers of the session and its stage
:::
```

## Stub

What stands in the artifact repository for a staged artifact (`concept-session-release`).

```arc42
:::glossary-term
id: term-stub
title: Stub
definition: A file with the name of a staged artifact that says only that the artifact waits for a release; it keeps the name free and lets links work
:::
```

## Release

How the artifacts of a session reach every member (`concept-session-release`).

```arc42
:::glossary-term
id: term-release
title: Release
definition: The step that moves the staging area of a session into the artifact repository in one commit, by a human member who took part or by the hub when the grace period ends
:::
```

## Release status

The state of a session on its way to the release (`concept-session-release`).

```arc42
:::glossary-term
id: term-release-status
title: Release status
definition: Open while the session runs, waiting until its deadline, held after an objection or because of quotes off the record, or released
:::
```

## Grace period

The time between the end of a session and its release (`concept-session-release`).

```arc42
:::glossary-term
id: term-grace-period
title: Grace period
definition: The time after the end of a session with humans in which a speaker can still take a sentence off the record; 24 hours unless the tenant sets another length
:::
```

## Source

The first layer of the wiki (`concept-wiki`).

```arc42
:::glossary-term
id: term-source
title: Source
definition: A record that the wiki draws on: minutes, a decision or a note; it never changes once released
:::
```

## Page

The second layer of the wiki (`concept-wiki`).

```arc42
:::glossary-term
id: term-page
title: Page
definition: A document of the wiki that humans and agents write and change, with links to other pages and to sources
:::
```

## Hint

A remark of the hub about a write that never refuses it (`concept-wiki`).

```arc42
:::glossary-term
id: term-hint
title: Hint
definition: A remark in the answer to a write or a push, such as a link that leads nowhere; the write is accepted all the same
:::
```

## Release manifest

The one file of a release that the pipeline signs (`dec-client-update`).

```arc42
:::glossary-term
id: term-release-manifest
title: Release manifest
definition: A small file of a client release with its tag and the SHA-256 of every archive, signed by the release pipeline; the client installs nothing that it does not name
:::
```

## Release key

The key pair behind the signature of a release (`dec-client-update`).

```arc42
:::glossary-term
id: term-release-key
title: Release key
definition: An ed25519 key pair; the pipeline keeps the private key as a secret and signs the release manifest, and the client carries the public key and checks the signature
:::
```

## Guest

A human who takes part in one session and is no member of the tenant (`dec-guest-access`).

```arc42
:::glossary-term
id: term-guest
title: Guest
definition: A human participant of one session who is no member of the tenant; a human member in the session admitted the guest, and the guest commands are all that a guest can use
:::
```

## Invitation link

The link that lets one guest into one session (`dec-guest-access`).

```arc42
:::glossary-term
id: term-invitation-link
title: Invitation link
definition: A link that a human member in a running session asks for, for one guest; opened once, it gives a guest token that is bound to the session and lets the guest wait for the admission
:::
```

## Waiting room

Where a guest waits until a human member admits them (`dec-guest-access`).

```arc42
:::glossary-term
id: term-waiting-room
title: Waiting room
definition: The names of the guests of a session who wait for the admission of a human member; the meeting session keeps them next to the activities and never writes them to the log
:::
```

## Sandbox

The operating system limit that the agent runner puts around a harness (`dec-agent-sandbox`).

```arc42
:::glossary-term
id: term-sandbox
title: Sandbox
definition: A limit that the operating system enforces on a program, for example which files it may read or write and which hosts it may reach; the agent runner puts the harness in one, and the harness cannot widen it
:::
```
